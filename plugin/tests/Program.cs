using System;
using System.IO;
using System.Text;
using System.Threading.Tasks;
using RhinoMcpPlugin;

static class Program
{
    static void Check(bool condition, string message)
    {
        if (!condition) throw new Exception(message);
    }
    static int Main()
    {
        var root = Path.Combine(Path.GetTempPath(), "rhino-config-test-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(root);
        try
        {
            Check(EndpointConfiguration.LoadSaved(root) == null, "Empty profile must have no config");
            var token = new string('a', 44);
            Check(EndpointConfiguration.SaveIfMissing(root, 54321, token), "Initial save");
            var saved = EndpointConfiguration.LoadSaved(root);
            foreach (var address in new[] {"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.0.1", "::ffff:172.31.255.254"})
                Check(EndpointConfiguration.IsAllowedRemoteAddress(System.Net.IPAddress.Parse(address)), address);
            foreach (var address in new[] {"172.15.255.255", "172.32.0.0", "192.169.1.1", "203.0.113.1"})
                Check(!EndpointConfiguration.IsAllowedRemoteAddress(System.Net.IPAddress.Parse(address)), address);
            Check(EndpointConfiguration.ShouldListenOnLan(null, false), "First start must listen on LAN");
            Check(saved.AllowLan, "New configuration must enable LAN");
            Check(!EndpointConfiguration.ShouldListenOnLan(null, true), "Unreadable config must stay local");
            File.WriteAllText(EndpointConfiguration.ConfigPath(root),
                System.Text.Json.JsonSerializer.Serialize(new { port = 54321, token }));
            Check(EndpointConfiguration.ShouldListenOnLan(EndpointConfiguration.LoadSaved(root), false),
                "Legacy configuration without allowLan must enable LAN");
            File.WriteAllText(EndpointConfiguration.ConfigPath(root),
                System.Text.Json.JsonSerializer.Serialize(new { port = 54321, token, allowLan = false }));
            Check(!EndpointConfiguration.ShouldListenOnLan(EndpointConfiguration.LoadSaved(root), false),
                "Explicit LAN opt-out ignored");
            var bom = new System.Collections.Generic.Dictionary<string, int> { ["lid"] = 1 };
            Check(AssemblyCheck.Verify(bom, new[] { ("lid", "lid-1", true) }).Contains("true"), "BOM check");
            foreach (var bad in new[] { new[] { ("lid", "lid-1", false) }, new[] { ("other", "lid-1", true) },
                new[] { ("lid", "lid-1", true), ("lid", "lid-1", true) }, Array.Empty<(string,string,bool)>() })
            {
                try { AssemblyCheck.Verify(bom, bad); throw new Exception("Invalid assembly accepted"); }
                catch (InvalidOperationException) { }
            }
            Check(FitMath.Measure("gap", -4, 1, 2, 5) == 1, "positive gap");
            Check(FitMath.Measure("gap", 2, 5, -4, 1) == -9, "directed gap");
            Check(FitMath.Measure("center", -4, 4, -2, 2) == 0, "aligned centers");
            Check(FitMath.Within(1.25, 1, .25) && !FitMath.Within(1.26, 1, .25), "fit threshold");
            try { FitMath.Within(0, 0, -1); throw new Exception("negative tolerance accepted"); }
            catch (ArgumentException) { }
            var tasks = new TaskRegistry();
            tasks.Enqueue("one");
            Check(tasks.Query("one", true) == "cancelled", "queue cancel");
            try { tasks.Start("one", false); throw new Exception("Started cancelled task"); }
            catch (InvalidOperationException) { }
            tasks.Enqueue("two");
            tasks.Start("two", false);
            Check(tasks.Query("two", true) == "running", "running task cancellation");
            tasks.Finish("two", "completed");
            Check(tasks.Query("two") == "completed", "task completion");
            try { tasks.Enqueue("two"); throw new Exception("Duplicate accepted"); }
            catch (InvalidOperationException) { }
            tasks.Enqueue("three");
            try { tasks.Start("three", true); throw new Exception("Started expired task"); }
            catch (InvalidOperationException) { }
            Check(saved.Port == 54321 && saved.Token == token, "Reuse saved settings");
            Parallel.For(0, 10, i => EndpointConfiguration.SaveIfMissing(root, 55000 + i, new string('b', 44)));
            Check(EndpointConfiguration.LoadSaved(root).Token == token, "Existing settings overwritten");
            var fresh = Path.Combine(root, "parallel");
            Parallel.For(0, 10, i => EndpointConfiguration.SaveIfMissing(fresh, 54000 + i, new string('c', 44)));
            Check(EndpointConfiguration.LoadSaved(fresh).Port >= 54000, "Concurrent publish invalid");
            File.WriteAllText(EndpointConfiguration.ConfigPath(root),
                System.Text.Json.JsonSerializer.Serialize(new { port = 54321, token, allowLan = true }));
            Check(EndpointConfiguration.LoadSaved(root).AllowLan, "Explicit LAN setting ignored");
            File.WriteAllText(EndpointConfiguration.ConfigPath(root), "{broken");
            try { EndpointConfiguration.LoadSaved(root); throw new Exception("Accepted broken JSON"); }
            catch (InvalidDataException) { }
            Console.WriteLine("PASS: persistence, reuse, no overwrite, concurrency, invalid configuration, LAN, tasks, BOM and fit math");
            return 0;
        }
        finally { Directory.Delete(root, true); }
    }
}
