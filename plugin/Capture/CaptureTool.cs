using System;
using System.IO;
using Rhino;

namespace RhinoMcpPlugin.Capture
{
    public static class CaptureTool
    {
        private const int MaxDimension = 4096;
        private const long MaxPixels = 16_000_000;
        private static readonly string CapturePath = Path.Combine(
            Path.GetTempPath(), $"rhino-mcp-screencapture_{Environment.ProcessId}.png");

        public static string Go(int width, int height)
        {
            if (width < 1 || height < 1 || width > MaxDimension || height > MaxDimension ||
                (long)width * height > MaxPixels)
            {
                throw new ArgumentOutOfRangeException(nameof(width),
                    $"Capture dimensions must be positive, at most {MaxDimension} per side, and at most {MaxPixels} pixels total.");
            }

            var view = RhinoDoc.ActiveDoc?.Views.ActiveView;
            if (view == null)
                throw new InvalidOperationException("No active Rhino viewport is available.");

            view.Redraw();
            var path = CapturePath;
            // Reuse one process-scoped path. Delete first so Rhino never
            // stops for an interactive overwrite confirmation.
            if (File.Exists(path))
                File.Delete(path);

            // Rhino's native ScreenCaptureToFile path uses the same renderer
            // as the working interactive command, including the active
            // display mode's background transparency and grid settings.
            var command = $"-_ScreenCaptureToFile \"{path}\" _Enter";
            try
            {
                if (!RhinoApp.RunScript(command, false))
                    throw new InvalidOperationException("Rhino rejected ScreenCaptureToFile.");
                var info = new FileInfo(path);
                if (!info.Exists || info.Length == 0 || info.Length > 80 * 1024 * 1024)
                    throw new InvalidOperationException("Missing, empty or oversized viewport capture.");
                return Convert.ToBase64String(File.ReadAllBytes(path));
            }
            finally
            {
                try { File.Delete(path); } catch { }
            }
        }
    }
}
