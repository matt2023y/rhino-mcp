using System;
using System.Linq;
using System.Text.Json;
using System.Threading.Tasks;
using Rhino;
using Rhino.Geometry;

namespace RhinoMcpPlugin.Exec
{
    public static class Executor
    {
        // Called only inside the plugin's document-checked UI callback.
        public static string Run(string command)
        {
            if (string.IsNullOrWhiteSpace(command) || !RhinoApp.RunScript(command, false))
                throw new InvalidOperationException("Rhino rejected the command.");
            return "OK";
        }

        public static string RunScript(RhinoDoc doc, string code, string language, string parameters = "{}", string model = "", string part = "")
        {
            if (string.IsNullOrWhiteSpace(code))
                throw new ArgumentException("Script code cannot be empty.", nameof(code));
            if (language == "rhinoscript") return Run("_-RunScript (\n" + code + "\n)");
            if (language != "python") throw new ArgumentException("Unsupported script language.");

            var script = Rhino.Runtime.PythonScript.Create()
                ?? throw new InvalidOperationException("Cannot create Python script context.");
            script.SetupScriptContext(doc);
            script.SetVariable("mcp_result", "");
            script.SetVariable("mcp_params_json", parameters);
            script.SetVariable("mcp_model_id", model ?? "");
            script.SetVariable("mcp_part_id", part ?? "");
            if (!script.ExecuteScript(code))
                throw new InvalidOperationException("Rhino Python script execution failed. Inspect geometry before retrying.");
            var result = script.GetVariable("mcp_result");
            if (result is string text && text.Length == 0) return "OK";
            if (result is not string json || json.Length > 262144)
                throw new InvalidOperationException("Expected mcp_result = json.dumps(data), up to 262144 characters.");
            using var parsed = JsonDocument.Parse(json);
            return parsed.RootElement.GetRawText();
        }

        public static string Inspect(RhinoDoc doc, string part, bool selected, int offset)
        {
            var objects = (selected ? doc.Objects.GetSelectedObjects(false, false) : doc.Objects.AsEnumerable())
                .Where(o => part == "" || o.Attributes.GetUserString("part_id") == part)
                .Skip(offset).Take(101).ToArray();
            var rows = objects.Take(100).Select(o =>
            {
                var g = o.Geometry;
                var box = g.GetBoundingBox(true);
                bool? solid = g switch { Brep b => b.IsSolid, Mesh m => m.IsClosed,
                    Extrusion e => e.IsSolid, _ => null };
                return new {
                    name = o.Attributes.Name, model = o.Attributes.GetUserString("model_id"), part = o.Attributes.GetUserString("part_id"),
                    instance = o.Attributes.GetUserString("instance_id"),
                    layer = doc.Layers[o.Attributes.LayerIndex]?.FullPath,
                    type = g.ObjectType.ToString(), valid = g.IsValid, solid,
                    selected = o.IsSelected(false) != 0,
                    min = box.IsValid ? new[] {box.Min.X, box.Min.Y, box.Min.Z} : null,
                    max = box.IsValid ? new[] {box.Max.X, box.Max.Y, box.Max.Z} : null,
                    size = box.IsValid ? new[] {box.Diagonal.X, box.Diagonal.Y, box.Diagonal.Z} : null
                };
            });
            return JsonSerializer.Serialize(new { name = doc.Name, units = doc.ModelUnitSystem.ToString(),
                tolerance = doc.ModelAbsoluteTolerance, objects = rows, more = objects.Length > 100 });
        }

        public static Task<T> InvokeOnUiThreadAsync<T>(Func<T> action)
        {
            var completion = new TaskCompletionSource<T>(TaskCreationOptions.RunContinuationsAsynchronously);
            RhinoApp.InvokeOnUiThread((Action)(() =>
            {
                try { completion.TrySetResult(action()); }
                catch (Exception ex) { completion.TrySetException(ex); }
            }));
            return completion.Task;
        }
    }
}
