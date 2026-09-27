using System;
using System.Drawing;
using System.Drawing.Imaging;
using System.IO;
using Rhino;
using Rhino.Display;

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
            if (!RhinoApp.RunScript(command, false))
                throw new InvalidOperationException("Rhino rejected ScreenCaptureToFile.");
            if (!File.Exists(path) || new FileInfo(path).Length == 0)
                throw new InvalidOperationException("Rhino did not create a viewport capture.");

            try
            {
                string encoded;
                using (var source = new Bitmap(path))
                using (var bitmap = new Bitmap(width, height, PixelFormat.Format32bppArgb))
                {
                    using (var graphics = Graphics.FromImage(bitmap))
                    {
                        graphics.Clear(Color.Transparent);
                        graphics.DrawImage(source, new Rectangle(0, 0, width, height));
                    }

                    using var stream = new MemoryStream();
                    bitmap.Save(stream, ImageFormat.Png);
                    encoded = Convert.ToBase64String(stream.ToArray());
                }

                return encoded;
            }
            finally
            {
                // The source bitmap is disposed before deleting the file so
                // Windows does not keep the temporary capture locked.
                try { File.Delete(path); } catch { }
            }
        }
    }
}
