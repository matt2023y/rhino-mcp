package rhino

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func consistencyFixture(t *testing.T) (*runtime, *atomic.Int32) {
	var calls atomic.Int32
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		data := "OK"
		if req.Action == "verify_part" || req.Action == "verify_assembly" {
			data = `{"valid":true}`
		}
		json.NewEncoder(w).Encode(map[string]any{"success": req.Action != "inspect", "data": data, "error": "inspection failed"})
	})
	return rt, &calls
}
func TestRejectCycleAndDocumentSwitchBeforeDispatch(t *testing.T) {
	rt, calls := consistencyFixture(t)
	cfg, _ := currentSettings(rt.root)
	if err := rt.bound.connect(cfg); err != nil {
		t.Fatal(err)
	}
	rt.bound.doc.FileKey = "file-a"
	a := component(t, rt, "base")
	component(t, rt, "post")
	c := component(t, rt, "lid")
	args := map[string]any{"code": "pass", "parameters": map[string]any{"width": 11.0}}
	r := rt.invoke("script", args, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: "base", Stage: "shape", DependsOn: []string{c}}, Replaces: []string{a}})
	if !r.IsError || !strings.Contains(r.text(), "cycle") {
		t.Fatal(r.text())
	}
	other := &runtime{root: rt.root, bound: rt.bound}
	other.bound.doc.Target = "other"
	other.bound.doc.FileKey = "file-b"
	r = other.invoke("script", args, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: "post", Stage: "shape"}})
	if !r.IsError || !strings.Contains(r.text(), "document mismatch") || calls.Load() != 3 {
		t.Fatal(r.text(), calls.Load())
	}
}
func TestFailedReadDoesNotBlockChanges(t *testing.T) {
	rt, _ := consistencyFixture(t)
	id := component(t, rt, "base")
	if !rt.invoke("inspect", nil, callMeta{Model: "demo"}).IsError {
		t.Fatal("expected failure")
	}
	if r := applyChange(t, rt, id, 12); r.IsError {
		t.Fatal(r.text())
	}
	s := rt.projectStatus(map[string]any{"model": "demo"})
	if s.Structured["replayReady"] != true || len(s.Structured["failedObservations"].([]string)) != 1 {
		t.Fatal(s.text())
	}
}
func TestLinkedPreviewAndAssemblyDrift(t *testing.T) {
	rt, calls := consistencyFixture(t)
	var plan map[string]any
	if err := json.Unmarshal([]byte(`{"model":"demo","requirements":"fixture","overview":"test assembly","datum":"XY","parts":[{"id":"base","name":"Panel","quantity":1},{"id":"post","name":"Beam","quantity":1,"base":"base","fit":"inside","links":{"width":{"terms":[{"parameter":"width","factor":1},{"parameter":"thickness","factor":-2}]}}}]}`), &plan); err != nil {
		t.Fatal(err)
	}
	if r := rt.plan(plan); r.IsError {
		t.Fatal(r.text())
	}
	script := func(id string, params map[string]any) toolResult {
		return rt.invoke("script", map[string]any{"code": "pass", "parameters": params}, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: id, Stage: "shape"}})
	}
	a := script("base", map[string]any{"width": 14.0, "thickness": 2.0})
	if a.IsError {
		t.Fatal(a.text())
	}
	if !script("post", map[string]any{"width": 11.0}).IsError || calls.Load() != 1 {
		t.Fatal("invalid link accepted")
	}
	b := component(t, rt, "post")
	projection := rt.rebuild(map[string]any{"model": "demo", "step": a.Structured["id"], "parameters": map[string]any{"width": 20.0}})
	if projection.IsError || projection.Structured["preview"].(rebuildPreview).LinkedDimensions["post"]["width"] != 16.0 {
		t.Fatal(projection.text())
	}
	if r := applyChange(t, rt, a.Structured["id"].(string), 20); r.IsError {
		t.Fatal(r.text())
	}
	args := map[string]any{"model": "demo", "step": b, "parameters": map[string]any{"width": 10.0}}
	r := rt.rebuild(args)
	if r.IsError {
		t.Fatal(r.text())
	}
	preview := r.Structured["preview"].(rebuildPreview)
	if preview.After["width"] != 16.0 {
		t.Fatal(preview)
	}
	args["applyDigest"] = preview.Digest
	if r = rt.rebuild(args); r.IsError {
		t.Fatal(r.text())
	}
	if r = rt.invoke("verify_assembly", nil, callMeta{Model: "demo"}); r.IsError {
		t.Fatal(r.text())
	}
	status := func() toolResult { return rt.projectStatus(map[string]any{"model": "demo"}) }
	s := status()
	if s.Structured["assemblyCheck"] != "passed" || s.Structured["parts"].([]partStatus)[1].Parameters.(map[string]any)["width"] != 16.0 {
		t.Fatal(s.text())
	}
	plan["parts"].([]any)[1].(map[string]any)["quantity"] = 2.0
	if r = rt.plan(plan); r.IsError {
		t.Fatal(r.text())
	}
	if s = status(); s.Structured["assemblyCheck"] != "recheck" {
		t.Fatal(s.text())
	}
}

func TestLegacyBOMUsesHistoricalBase(t *testing.T) {
	rt, _ := consistencyFixture(t)
	path, _ := journalPath(rt.root, "demo")
	for i, part := range []string{"base", "post", "lid", "base"} {
		events := fixtureEvents()
		id := []string{"a", "b", "c", "a2"}[i]
		events[0].Part = part
		events[0].Stage = "shape"
		events[0].ID = id
		events[1].ID = id
		if id == "a2" {
			events[0].Replaces = []string{"a"}
		}
		for _, e := range events {
			if err := appendEvent(path, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	s := rt.projectStatus(map[string]any{"model": "demo"})
	if s.IsError || s.Structured["replayReady"] != false || strings.Join(s.Structured["staleSteps"].([]string), ",") != "b,c" {
		t.Fatal(s.text())
	}
}
