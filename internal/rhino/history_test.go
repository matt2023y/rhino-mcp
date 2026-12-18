package rhino

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func component(t *testing.T, rt *runtime, part string, deps ...string) string {
	t.Helper()
	r := rt.invoke("script", map[string]interface{}{"code": "pass", "parameters": map[string]interface{}{"width": 10.0}}, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: part, Stage: "shape", DependsOn: deps}})
	if r.IsError {
		t.Fatal(r.text())
	}
	return r.Structured["id"].(string)
}
func applyChange(t *testing.T, rt *runtime, id string, width float64) toolResult {
	t.Helper()
	args := map[string]interface{}{"model": "demo", "step": id, "parameters": map[string]interface{}{"width": width}}
	preview := rt.rebuild(args)
	if preview.IsError {
		t.Fatal(preview.text())
	}
	args["applyDigest"] = preview.Structured["preview"].(rebuildPreview).Digest
	return rt.rebuild(args)
}

func TestComponentOrderingAndReplacement(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		var n atomic.Int32
		rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
			n.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"success": true, "data": "OK"})
		})
		base := component(t, rt, "base")
		var deps []string
		if explicit {
			deps = []string{base}
		}
		post := component(t, rt, "post", deps...)
		for _, tool := range []string{"capture", "inspect"} {
			r := rt.invoke(tool, nil, callMeta{Model: "demo", Kind: "model", ComponentStep: ComponentStep{Part: "base", Stage: "shape"}, Replaces: []string{base}})
			if !r.IsError || n.Load() != 2 {
				t.Fatal("read replaced mutation", r)
			}
		}
		for _, w := range []float64{11, 12} {
			r := applyChange(t, rt, base, w)
			if r.IsError {
				t.Fatal(r.text())
			}
			base = r.Structured["id"].(string)
		}
		{
			if status := rt.projectStatus(map[string]any{"model": "demo"}); status.Structured["replayReady"] != false {
				t.Fatal("missing propagated dependency", status.text())
			}
			r := applyChange(t, rt, post, 10)
			if r.IsError {
				t.Fatal(r.text())
			}
			post = r.Structured["id"].(string)
		}
		path, _ := journalPath(rt.root, "demo")
		steps, err := readJournal(path)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := effectivePlan(steps, "")
		if err != nil || len(plan) != 2 || plan[0].Request.ID != base || plan[1].Request.ID != post {
			t.Fatalf("unexpected order: %v %v", plan, err)
		}
		if explicit && plan[1].Request.DependsOn[0] != base {
			t.Fatal("old dependency retained")
		}
	}
}

func TestImportedJournalRejectsInspectionReplacement(t *testing.T) {
	steps := []journalStep{{Request: journalEvent{Tool: "script", Kind: "model", ID: "a"}, Result: &journalEvent{Status: "ok"}},
		{Request: journalEvent{Tool: "inspect", Kind: "model", ID: "b", Replaces: []string{"a"}}, Result: &journalEvent{Status: "ok"}}}
	if _, err := effectivePlan(steps, ""); err == nil {
		t.Fatal("read-only replacement accepted")
	}
}

func TestSavedRevisionAfterReconnect(t *testing.T) {
	var valid atomic.Bool
	var calls atomic.Int32
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "demo" || req.Part != "base" || req.FileKey != "path-hash" {
			t.Error("missing identity")
		}
		if req.Action == "check_revision" {
			if req.Previous == "" {
				t.Error("missing previous revision")
			}
			if !valid.Load() {
				json.NewEncoder(w).Encode(map[string]any{"success": false, "error": "geometry changed"})
				return
			}
		} else if req.Action == "run_component" {
			if calls.Add(1) > 1 && req.Previous == "" {
				t.Error("missing atomic recheck")
			}
		} else {
			t.Error("unexpected action", req.Action)
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": "OK"})
	})
	cfg, _ := currentSettings(rt.root)
	if err := rt.bound.connect(cfg); err != nil {
		t.Fatal(err)
	}
	rt.bound.doc.FileKey = "path-hash"
	id := component(t, rt, "base")
	rt = &runtime{root: rt.root, bound: rt.bound}
	rt.bound.doc.Target = "new-session"
	rt.bound.doc.FileKey = "copy"
	if r := applyChange(t, rt, id, 12); !r.IsError {
		t.Fatal("copy accepted")
	}
	rt.bound.doc.FileKey = "path-hash"
	if r := applyChange(t, rt, id, 12); !r.IsError || !strings.Contains(r.text(), "geometry changed") || calls.Load() != 1 {
		t.Fatal("changed geometry accepted", r)
	}
	status := rt.invoke("project_status", map[string]interface{}{"model": "demo"}, callMeta{})
	if status.IsError || !strings.Contains(status.text(), "unchecked") {
		t.Fatal(status.text())
	}
	status = rt.invoke("project_status", map[string]interface{}{"model": "demo", "live": true}, callMeta{})
	if status.IsError || !strings.Contains(status.text(), "unverified") {
		t.Fatal(status.text())
	}
	valid.Store(true)
	status = rt.invoke("project_status", map[string]interface{}{"model": "demo", "live": true}, callMeta{})
	if status.IsError || !strings.Contains(status.text(), "matched") {
		t.Fatal(status.text())
	}
	if r := applyChange(t, rt, id, 12); r.IsError || calls.Load() != 2 {
		t.Fatal("reopened file rejected", r)
	}
}

func TestDoctor(t *testing.T) {
	t.Setenv("RHINO_INSTANCE_PID", "")
	for _, status := range []int{200, 401, 403} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				w.WriteHeader(status)
				json.NewEncoder(w).Encode(map[string]any{"success": true, "protocol": 2, "pluginVersion": "v-test", "partRevision": true})
				return
			}
			var req rhinoRequest
			json.NewDecoder(r.Body).Decode(&req)
			if req.Action != "bind" {
				t.Error("unexpected action")
			}
			json.NewEncoder(w).Encode(map[string]any{"success": true, "data": `{"target":"session","units":"Millimeters","tolerance":0.01}`})
		}))
		cfg := testSettings(t, server)
		report, err := diagnose(cfg)
		server.Close()
		if (err == nil) != (status == 200) || report["health"] != status {
			t.Fatal(report, err)
		}
		data, _ := json.Marshal(report)
		if strings.Contains(string(data), cfg.Endpoints[0].Token) {
			t.Fatal("credential exposed")
		}
	}
}

func TestReplayRespectsPrerequisiteBeforeReplacementSlot(t *testing.T) {
	step := func(id string, deps, replaces []string) journalStep {
		return journalStep{Request: journalEvent{ID: id, Kind: "model", Tool: "script", ComponentStep: ComponentStep{Part: "base", DependsOn: deps}, Replaces: replaces}, Result: &journalEvent{Status: "ok"}}
	}
	steps := []journalStep{
		step("a", nil, nil),
		step("setup", nil, nil),
		step("detail", nil, nil),
		step("a2", []string{"setup"}, []string{"a"}),
	}
	plan, err := effectivePlan(steps, "")
	if err != nil || len(plan) != 3 || plan[0].Request.ID != "setup" || plan[1].Request.ID != "a2" || plan[2].Request.ID != "detail" {
		t.Fatal(plan, err)
	}
	suffix, err := effectivePlan(steps, "a2")
	if err != nil || len(suffix) != 2 || suffix[1].Request.ID != "detail" {
		t.Fatal(suffix, err)
	}
}

func TestReplacementBoundaries(t *testing.T) {
	original := journalEvent{Tool: "check_fit", Kind: "check", ComponentStep: ComponentStep{Part: "post"}, Arguments: map[string]any{"first": "a", "second": "b", "axis": "z", "mode": "gap"}}
	for _, key := range []string{"first", "second", "mode", "axis", "part", "kind", "tool"} {
		next := original
		next.Arguments = map[string]any{}
		for k, v := range original.Arguments {
			next.Arguments[k] = v
		}
		switch key {
		case "part":
			next.Part = "lid"
		case "kind":
			next.Kind = "model"
		case "tool":
			next.Tool = "inspect"
		default:
			next.Arguments[key] = "different"
		}
		if replacementAllowed(original, next) == nil {
			t.Errorf("accepted different %s", key)
		}
	}
}

func TestIndirectDependenciesNeedRefreshInOrder(t *testing.T) {
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": "OK"})
	})
	a := component(t, rt, "base")
	b := component(t, rt, "post", a)
	c := component(t, rt, "lid", b)
	if r := applyChange(t, rt, a, 11); r.IsError {
		t.Fatal(r.text())
	}
	status := rt.projectStatus(map[string]any{"model": "demo"})
	if status.IsError || strings.Join(status.Structured["staleSteps"].([]string), ",") != b+","+c {
		t.Fatal(status.text())
	}
	r := rt.rebuild(map[string]any{"model": "demo", "step": c, "parameters": map[string]any{"width": 11.0}})
	if !r.IsError || !strings.Contains(r.text(), b) {
		t.Fatal("indirect rebuild not blocked", r.text())
	}
	for _, step := range []string{b, c} {
		if r := applyChange(t, rt, step, 10); r.IsError {
			t.Fatal(r.text())
		}
	}
	status = rt.projectStatus(map[string]any{"model": "demo"})
	if status.IsError || status.Structured["replayReady"] != true {
		t.Fatal(status.text())
	}
}
