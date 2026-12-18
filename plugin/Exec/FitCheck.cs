using System;
using System.Collections.Generic;
using System.Linq;
using System.Text.Json;
using Rhino;
using Rhino.DocObjects;
using Rhino.Geometry;

namespace RhinoMcpPlugin.Exec
{
    internal static class FitCheck
    {
        // Operate exclusively on owned copies, including nested block geometry.
        private static void AddSolid(List<Brep> solids, RhinoObject obj, Transform transform)
        {
            var solid = obj.Geometry switch
            {
                Brep b => b.DuplicateBrep(),
                Extrusion e => e.ToBrep(),
                _ => throw new InvalidOperationException("Fit inconclusive: expected solid Brep or extrusion.")
            };
            if (solid == null) throw new InvalidOperationException("Solid conversion failed.");
            solids.Add(solid);
            if (!solid.Transform(transform) || !solid.IsValid || !solid.IsSolid || !solid.IsManifold)
                throw new InvalidOperationException("Fit inconclusive: invalid or open solid.");
            if (solid.SolidOrientation == BrepSolidOrientation.Inward) solid.Flip();
            if (solid.SolidOrientation != BrepSolidOrientation.Outward)
                throw new InvalidOperationException("Fit inconclusive: unknown solid orientation.");
        }

        private static BoundingBox Collect(List<Brep> solids, RhinoObject obj)
        {
            if (obj is InstanceObject block)
            {
                block.Explode(true, out var pieces, out _, out var transforms);
                for (var i = 0; i < pieces.Length; i++) AddSolid(solids, pieces[i], transforms[i]);
            }
            else AddSolid(solids, obj, Transform.Identity);
            var box = BoundingBox.Empty;
            foreach (var s in solids) box.Union(s.GetBoundingBox(true));
            if (!box.IsValid) throw new InvalidOperationException("No usable solid geometry.");
            return box;
        }

        private static double Volume(Brep solid)
        {
            if (solid == null || !solid.IsValid || !solid.IsSolid)
                throw new InvalidOperationException("Fit inconclusive: invalid intersection.");
            using var properties = VolumeMassProperties.Compute(solid)
                ?? throw new InvalidOperationException("Fit inconclusive: volume calculation failed.");
            var value = Math.Abs(properties.Volume);
            if (!double.IsFinite(value) || value == 0)
                throw new InvalidOperationException("Fit inconclusive: invalid volume.");
            return value;
        }

        // With disjoint, connected boundaries, a boundary sample determines which
        // solid contains the other. A centroid can lie in a hole, so use a vertex.
        private static bool Inside(Brep candidate, Brep container, double tolerance)
        {
            var components = candidate.GetConnectedComponents();
            if (components.Length != 0)
            {
                foreach (var component in components) component.Dispose();
                throw new InvalidOperationException("Fit inconclusive: check disconnected shells separately.");
            }
            if (candidate.Vertices.Count == 0)
                throw new InvalidOperationException("Fit inconclusive: no boundary sample.");
            var point = candidate.Vertices[0].Location;
            if (container.IsPointInside(point, tolerance, true)) return true;
            if (container.IsPointInside(point, tolerance, false))
                throw new InvalidOperationException("Fit inconclusive: boundary within document tolerance.");
            return false;
        }

        private static double IntersectionVolume(Brep a, Brep b, double tolerance)
        {
            var box = BoundingBox.Intersection(a.GetBoundingBox(true), b.GetBoundingBox(true));
            if (!box.IsValid || box.Min.X >= box.Max.X || box.Min.Y >= box.Max.Y || box.Min.Z >= box.Max.Z)
                return 0;
            if (GeometryBase.GeometryEquals(a, b)) return Volume(a);
            var pieces = Brep.CreateBooleanIntersection(a, b, tolerance)
                ?? throw new InvalidOperationException("Fit inconclusive: boolean intersection failed.");
            if (pieces.Length != 0)
            {
                try { return pieces.Sum(Volume); }
                finally { foreach (var piece in pieces) piece?.Dispose(); }
            }

            // Rhino may return an empty result for full containment as well as
            // separation. Never infer clearance from the empty array alone.
            var ok = Rhino.Geometry.Intersect.Intersection.BrepBrep(a, b, tolerance,
                out var curves, out var points);
            try
            {
                if (!ok || curves == null || points == null || curves.Length != 0 || points.Length != 0)
                    throw new InvalidOperationException("Fit inconclusive: empty boolean with unresolved surface contact.");
            }
            finally { if (curves != null) foreach (var curve in curves) curve?.Dispose(); }
            var aInside = Inside(a, b, tolerance);
            var bInside = Inside(b, a, tolerance);
            if (aInside && bInside)
                throw new InvalidOperationException("Fit inconclusive: inconsistent containment.");
            return aInside ? Volume(a) : bInside ? Volume(b) : 0;
        }

        internal static string Check(RhinoDoc doc, Dictionary<string, JsonElement> args)
        {
            var model = args["model"].GetString();
            var first = args["first"].GetString();
            var second = args["second"].GetString();
            if (string.IsNullOrWhiteSpace(model) || string.IsNullOrWhiteSpace(first) ||
                string.IsNullOrWhiteSpace(second) || first == second)
                throw new ArgumentException("Specify model and two distinct instance ids.");
            RhinoObject Find(string id)
            {
                var matches = doc.Objects.Where(o => o.Attributes.GetUserString("model_id") == model &&
                    o.Attributes.GetUserString("instance_id") == id).Take(2).ToArray();
                if (matches.Length != 1) throw new InvalidOperationException($"Missing or duplicate instance: {id}");
                return matches[0];
            }
            var left = new List<Brep>();
            var right = new List<Brep>();
            try
            {
                var a = Collect(left, Find(first));
                var b = Collect(right, Find(second));
                if ((long)left.Count * right.Count > 4096)
                    throw new InvalidOperationException("Too many solid pairs. Check smaller subassemblies.");
                double? measured = null;
                var matched = true;
                if (args.TryGetValue("axis", out var axis))
                {
                    var index = axis.GetString() switch { "x" => 0, "y" => 1, "z" => 2,
                        _ => throw new ArgumentException("Invalid axis.") };
                    measured = FitMath.Measure(args["mode"].GetString(), a.Min[index], a.Max[index], b.Min[index], b.Max[index]);
                    matched = FitMath.Within(measured.Value, args["expected"].GetDouble(), args["tolerance"].GetDouble());
                }
                double volume = 0;
                foreach (var x in left)
                    foreach (var y in right) volume += IntersectionVolume(x, y, doc.ModelAbsoluteTolerance);
                return JsonSerializer.Serialize(new { model, first, second, units = doc.ModelUnitSystem.ToString(),
                    measured, matched, summedIntersectionVolume = volume, valid = matched && volume == 0 });
            }
            finally
            {
                foreach (var s in left) s.Dispose();
                foreach (var s in right) s.Dispose();
            }
        }
    }
}
