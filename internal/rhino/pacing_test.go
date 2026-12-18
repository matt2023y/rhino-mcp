package rhino

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestVisibleStepIntervals(t *testing.T) {
	if defaultStepInterval != 300*time.Millisecond {
		t.Fatal(defaultStepInterval)
	}
	type timing struct{ start, finish time.Time }
	events := make(chan timing, 4)
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// A slow operation must not consume the pause that follows it.
		time.Sleep(50 * time.Millisecond)
		events <- timing{start, time.Now()}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": "OK"})
	})
	check := func(name string) {
		first, second := <-events, <-events
		gap := second.start.Sub(first.finish)
		t.Log(name, gap)
		if gap < defaultStepInterval {
			t.Errorf("%s interval too short: %s", name, gap)
		}
	}
	component(t, rt, "base")
	component(t, rt, "post")
	check("live")
	if err := runReplay(rt.root, []string{"--model", "demo"}); err != nil {
		t.Fatal(err)
	}
	check("replay")
}
