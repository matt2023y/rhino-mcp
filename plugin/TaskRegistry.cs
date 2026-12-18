using System;
using System.Collections.Generic;

namespace RhinoMcpPlugin
{
    // All state transitions, including cancellation vs. the UI callback, are atomic.
    internal sealed class TaskRegistry
    {
        private readonly Dictionary<string, string> states = new();
        private readonly Queue<string> finished = new();

        internal void Enqueue(string id)
        {
            lock (states)
            {
                if (string.IsNullOrEmpty(id) || id.Length > 100 || !states.TryAdd(id, "queued"))
                    throw new InvalidOperationException("Invalid or duplicate request id.");
            }
        }

        internal string Query(string id, bool cancel = false)
        {
            lock (states)
            {
                if (!states.TryGetValue(id, out var state)) return "unknown";
                if (cancel && state == "queued") Finish(id, "cancelled");
                return states[id];
            }
        }

        internal void Start(string id, bool expired)
        {
            lock (states)
            {
                if (Query(id, expired) != "queued")
                    throw new InvalidOperationException("Request cancelled or expired before execution.");
                states[id] = "running";
            }
        }

        internal void Finish(string id, string status)
        {
            lock (states)
            {
                if (!states.TryGetValue(id, out var state) || (state != "running" && state != "queued")) return;
                states[id] = status;
                finished.Enqueue(id);
                if (finished.Count > 1024) states.Remove(finished.Dequeue());
            }
        }
    }
}
