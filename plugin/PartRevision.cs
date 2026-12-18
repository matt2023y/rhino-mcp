using System;
using System.IO;
using System.Collections.Generic;
using Rhino.FileIO;
using System.Linq;
using System.Security.Cryptography;
using System.Text;
using Rhino;
using Rhino.DocObjects;

namespace RhinoMcpPlugin
{
    internal static class PartRevision
    {
        private const string Section = "RhinoMCP.Revisions";
        private static string Hash(string value) =>
            Convert.ToHexString(SHA256.HashData(Encoding.UTF8.GetBytes(value)));

        public static string FileKey(RhinoDoc doc)
        {
            if (string.IsNullOrEmpty(doc.Path) || !Path.IsPathFullyQualified(doc.Path)) return "";
            var path = Path.GetFullPath(doc.Path);
            if (OperatingSystem.IsWindows()) path = path.ToUpperInvariant();
            return Hash(System.Environment.MachineName + "\n" + path);
        }

        internal static IEnumerable<RhinoObject> Objects(RhinoDoc doc) =>
            doc.Objects.GetObjectList(new ObjectEnumeratorSettings { HiddenObjects = true, LockedObjects = true });

        private static IEnumerable<RhinoObject> Members(RhinoDoc doc, string model, string part) =>
            Objects(doc).Where(o => o.Attributes.GetUserString("model_id") == model &&
                                    o.Attributes.GetUserString("part_id") == part);

        public static string VerifyPart(RhinoDoc doc, string model, string part, int count) =>
            AssemblyCheck.Verify(new Dictionary<string,int> { [part] = count },
                Members(doc, model, part).Select(o => (part, o.Attributes.GetUserString("instance_id"), o.Geometry.IsValid)));

        // Bake nested blocks into world-space geometry without changing the source document.
        public static string Export(RhinoDoc doc, string model, string part, int count)
        {
            VerifyPart(doc, model, part, count);
            using var file = new File3dm();
            file.Settings.ModelUnitSystem = doc.ModelUnitSystem;
            file.Settings.ModelAbsoluteTolerance = doc.ModelAbsoluteTolerance;
            foreach (var obj in Members(doc, model, part))
            {
                using var attrs = new ObjectAttributes { Name = obj.Attributes.Name ?? part };
                foreach (var key in new[] { "model_id", "part_id", "instance_id" })
                    attrs.SetUserString(key, obj.Attributes.GetUserString(key));
                void Add(Rhino.Geometry.GeometryBase geometry)
                {
                    if (!geometry.IsValid || file.Objects.Add(geometry, attrs) == Guid.Empty)
                        throw new InvalidOperationException("Cannot archive this geometry.");
                }
                if (obj is InstanceObject block)
                {
                    block.Explode(true, out var pieces, out _, out var transforms);
                    if (pieces.Length == 0) throw new InvalidOperationException("Empty block.");
                    for (int i = 0; i < pieces.Length; i++)
                    {
                        using var geometry = pieces[i].Geometry.Duplicate();
                        if (!geometry.Transform(transforms[i])) throw new InvalidOperationException("Block transform failed.");
                        Add(geometry);
                    }
                }
                else Add(obj.Geometry);
            }
            var bytes = file.ToByteArray();
            if (bytes.Length > 16 * 1024 * 1024) throw new InvalidOperationException("Component exceeds 16 MiB.");
            return Convert.ToBase64String(bytes);
        }

        internal static string Fingerprint(RhinoDoc doc, string model, string part)
        {
            var items = Objects(doc)
                .Where(o => o.Attributes.GetUserString("model_id") == model &&
                            o.Attributes.GetUserString("part_id") == part)
                .OrderBy(o => o.Id).ToArray();
            if (items.Length == 0) return "";
            var data = new StringBuilder();
            foreach (var obj in items)
            {
                data.Append(obj.Id).Append(':').Append(obj.Attributes.GetUserString("instance_id"))
                    .Append(':').Append(obj.Geometry.DataCRC(0)).Append(';');
                if (obj is InstanceObject block)
                {
                    block.Explode(true, out var pieces, out _, out var transforms);
                    for (int i = 0; i < pieces.Length; i++)
                    {
                        using var geometry = pieces[i].Geometry.Duplicate();
                        if (!geometry.Transform(transforms[i])) return "";
                        data.Append(geometry.DataCRC(0)).Append(';');
                    }
                }
            }
            return Hash(data.ToString());
        }

        private static string Key(string model, string part) => Hash(model + "\n" + part);

        public static void Verify(RhinoDoc doc, string file, string model, string part, string previous)
        {
            if (string.IsNullOrEmpty(file) || file != FileKey(doc))
                throw new InvalidOperationException("Saved Rhino file changed. Reconnect to the original file.");
            if (string.IsNullOrEmpty(previous)) return;
            var fingerprint = Fingerprint(doc, model, part);
            if (fingerprint == "" || doc.Strings.GetValue(Section, Key(model, part)) != previous + ":" + fingerprint)
                throw new InvalidOperationException("Part revision missing or changed. Inspect the saved model before rebuilding.");
        }

        public static void Record(RhinoDoc doc, string model, string part, string id)
        {
            var fingerprint = Fingerprint(doc, model, part);
            if (fingerprint == "")
                throw new InvalidOperationException("Script finished without a verifiable tagged part. Inspect model_id and part_id before retrying.");
            doc.Strings.SetString(Section, Key(model, part), id + ":" + fingerprint);
        }
    }
}
