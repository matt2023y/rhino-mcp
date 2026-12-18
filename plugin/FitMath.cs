using System;

namespace RhinoMcpPlugin
{
    // Directed offsets in world coordinates. A positive gap means B starts
    // beyond the high face of A along the chosen positive axis.
    internal static class FitMath
    {
        internal static double Measure(string mode, double aMin, double aMax, double bMin, double bMax)
        {
            return mode switch
            {
                "gap" => bMin - aMax,
                "center" => ((bMin - aMin) + (bMax - aMax)) / 2,
                _ => throw new ArgumentException("Expected gap or center.")
            };
        }

        internal static bool Within(double measured, double expected, double tolerance)
        {
            if (!double.IsFinite(measured) || !double.IsFinite(expected) ||
                !double.IsFinite(tolerance) || tolerance < 0)
                throw new ArgumentException("Invalid fit measurement or tolerance.");
            return Math.Abs(measured - expected) <= tolerance;
        }
    }
}
