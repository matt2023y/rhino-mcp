using System;
using System.Collections.Generic;
using System.Linq;
using System.Text.Json;

namespace RhinoMcpPlugin
{
    internal static class AssemblyCheck
    {
        internal static string Verify(Dictionary<string, int> expected,
            IEnumerable<(string Part, string Instance, bool Valid)> items)
        {
            if (expected == null || expected.Count == 0 || expected.Values.Any(n => n < 1))
                throw new ArgumentException("Invalid BOM.");
            var ids = new HashSet<string>();
            var counts = expected.Keys.ToDictionary(id => id, _ => 0);
            var issues = new List<string>();
            foreach (var item in items)
            {
                if (string.IsNullOrWhiteSpace(item.Part) || !counts.ContainsKey(item.Part))
                {
                    issues.Add($"Unknown part: {item.Part}");
                    continue;
                }
                if (!item.Valid) issues.Add($"Invalid geometry: {item.Part} {item.Instance}");
                if (string.IsNullOrWhiteSpace(item.Instance)) issues.Add($"Missing instance id: {item.Part}");
                else if (!ids.Add(item.Instance)) issues.Add($"Duplicate instance id: {item.Instance}");
                else counts[item.Part]++;
            }
            foreach (var pair in expected)
                if (counts[pair.Key] != pair.Value)
                    issues.Add($"{pair.Key}: expected {pair.Value}, found {counts[pair.Key]}");
            if (issues.Count > 0)
                throw new InvalidOperationException("BOM check failed: " + string.Join(", ", issues.Take(20)));
            return JsonSerializer.Serialize(new { counts, valid = true });
        }
    }
}
