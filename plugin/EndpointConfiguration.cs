using System;
using System.IO;
using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace RhinoMcpPlugin
{
    // Has no Rhino dependency so startup configuration can be tested separately.
    internal sealed class EndpointConfiguration
    {
        [JsonPropertyName("allowLan")]
        public bool AllowLan { get; set; } = true;

        // A broken config could contain an explicit opt-out. Fail closed in that case.
        internal static bool ShouldListenOnLan(EndpointConfiguration config, bool readFailed) =>
            !readFailed && (config?.AllowLan ?? true);

        [JsonPropertyName("port")]
        public int Port { get; set; }
        [JsonPropertyName("token")]
        public string Token { get; set; }

        internal static bool IsAllowedRemoteAddress(IPAddress address)
        {
            if (address == null)
                return false;
            if (address.IsIPv4MappedToIPv6)
                address = address.MapToIPv4();

            var bytes = address.GetAddressBytes();
            if (bytes.Length != 4)
                return false;

            return address.Equals(IPAddress.Loopback) ||
                (bytes[0] == 192 && bytes[1] == 168) ||
                (bytes[0] == 172 && bytes[1] >= 16 && bytes[1] <= 31) ||
                bytes[0] == 10;
        }

        internal static string ConfigPath(string profile) =>
            Path.Combine(profile, ".rhino-mcp", "config.json");

        private static EndpointConfiguration Validate(EndpointConfiguration value)
        {
            if (value == null || value.Port < 1 || value.Port > 65535 ||
                string.IsNullOrWhiteSpace(value.Token) || value.Token.Length < 32 ||
                value.Token.IndexOfAny(new[] { '\r', '\n' }) >= 0)
                throw new InvalidDataException("Rhino MCP configuration requires port 1..65535 and a token of at least 32 characters.");
            return value;
        }

        internal static EndpointConfiguration LoadSaved(string profile)
        {
            var path = ConfigPath(profile);
            try { return Validate(JsonSerializer.Deserialize<EndpointConfiguration>(File.ReadAllText(path))); }
            catch (FileNotFoundException) { return null; }
            catch (DirectoryNotFoundException) { return null; }
            catch (JsonException) { throw new InvalidDataException("Invalid JSON in Rhino MCP config.json."); }
        }

        internal static bool SaveIfMissing(string profile, int port, string token)
        {
            var value = Validate(new EndpointConfiguration { Port = port, Token = token });
            var destination = ConfigPath(profile);
            if (File.Exists(destination)) return false;
            var directory = Path.GetDirectoryName(destination);
            Directory.CreateDirectory(directory);
            var temporary = Path.Combine(directory, "config-" + Guid.NewGuid().ToString("N") + ".tmp");
            try
            {
                File.WriteAllText(temporary, JsonSerializer.Serialize(value), new UTF8Encoding(false));
                // Atomic publish without overwrite, including concurrent first starts.
                try { File.Move(temporary, destination); }
                catch (IOException) when (File.Exists(destination)) { return false; }
                return true;
            }
            finally
            {
                if (File.Exists(temporary)) File.Delete(temporary);
            }
        }
    }
}
