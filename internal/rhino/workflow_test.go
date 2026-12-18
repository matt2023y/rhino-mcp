package rhino

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func feature(rt *runtime, part, stage string, replace ...string) toolResult {
	return rt.invoke("script", map[string]any{"code": "pass"}, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: part, Stage: stage}, Replaces: replace})
}
func controlTest(t *testing.T, rt *runtime, action string) {
	t.Helper()
	r := rt.invoke("build_control", map[string]any{"model": "demo", "action": action, "seconds": 0.0}, callMeta{})
	if r.IsError {
		t.Fatal(r.text())
	}
}
func TestWorkflowAssemblyAndDependencies(t *testing.T) {
	rt, calls := consistencyFixture(t)
	controlTest(t, rt, "speed")
	for _, r := range []toolResult{feature(rt, "", "assembly"), feature(rt, "lid", "shape"), feature(rt, "base", "detail")} {
		if !r.IsError {
			t.Fatal("stage accepted", r.text())
		}
	}
	if calls.Load() != 0 {
		t.Fatal("preflight reached Rhino")
	}
	body := component(t, rt, "base")
	detail := feature(rt, "base", "detail")
	if detail.IsError {
		t.Fatal(detail.text())
	}
	post := component(t, rt, "post")
	component(t, rt, "lid")
	if !feature(rt, "", "assembly").IsError {
		t.Fatal("unchecked assembly")
	}
	for _, p := range []string{"base", "post", "lid"} {
		if r := rt.invoke("verify_part", nil, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: p}}); r.IsError {
			t.Fatal(r.text())
		}
	}
	if r := feature(rt, "", "assembly"); r.IsError {
		t.Fatal(r.text())
	}
	if r := rt.invoke("verify_assembly", nil, callMeta{Model: "demo"}); r.IsError {
		t.Fatal(r.text())
	}
	status := func() toolResult { return rt.projectStatus(map[string]any{"model": "demo"}) }
	if s := status(); s.Structured["workflow"].(workflow).Phase != "verified" {
		t.Fatal(s.text())
	}
	if r := applyChange(t, rt, body, 15); r.IsError {
		t.Fatal(r.text())
	}
	s := status()
	stale := strings.Join(s.Structured["staleSteps"].([]string), ",")
	if !strings.Contains(stale, post) || !strings.Contains(stale, detail.Structured["id"].(string)) || s.Structured["replayReady"] != false {
		t.Fatal(s.text())
	}
	if !feature(rt, "", "assembly").IsError {
		t.Fatal("accepted stale parts")
	}
}
func TestLinkedRoundoff(t *testing.T) {
	width, gap := 10.1, 0.3
	if !dimensionEqual(width-gap, 9.8) || dimensionEqual(width-gap, 9.8001) || dimensionEqual(nil, 0.0) {
		t.Fatal("wrong dimension tolerance")
	}
}
func TestStructuredRollbackAndDirectRevision(t *testing.T) {
	var state atomic.Int32
	var checks atomic.Int32
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Action == "check_revision" {
			checks.Add(1)
		} else if state.Load() != 0 {
			if req.Previous == "" {
				t.Error("missing revision")
			}
			json.NewEncoder(w).Encode(map[string]any{"success": false, "error": "Component undo confirmed.", "rolledBack": state.Load() == 1})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": "OK"})
	})
	controlTest(t, rt, "speed")
	cfg, _ := currentSettings(rt.root)
	if err := rt.bound.connect(cfg); err != nil {
		t.Fatal(err)
	}
	rt.bound.doc.FileKey = "original"
	body := component(t, rt, "base")
	for _, i := range []int32{1, 2} {
		state.Store(i)
		r := rt.invoke("script", map[string]any{"code": "pass", "parameters": map[string]any{"width": 20.0}}, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: "base", Stage: "shape"}, Replaces: []string{body}})
		if !r.IsError || (r.Structured["status"] == "rolled_back") != (i == 1) {
			t.Fatal(r)
		}
		s := rt.projectStatus(map[string]any{"model": "demo"})
		if s.Structured["replayReady"] != (i == 1) {
			t.Fatal(s.text())
		}
		if i == 1 {
			state.Store(0)
			r := applyChange(t, rt, body, 12)
			if r.IsError {
				t.Fatal(r.text())
			}
			body = r.Structured["id"].(string)
		}
	}
	if checks.Load() != 3 {
		t.Fatal("missing checks", checks.Load())
	}
}
func TestBuildControls(t *testing.T) {
	rt, calls := consistencyFixture(t)
	controlTest(t, rt, "speed")
	controlTest(t, rt, "pause")
	if !feature(rt, "base", "shape").IsError || calls.Load() != 0 {
		t.Fatal("pause ignored")
	}
	controlTest(t, rt, "step")
	if feature(rt, "base", "shape").IsError || !feature(rt, "post", "shape").IsError || calls.Load() != 1 {
		t.Fatal("single step")
	}
	controlTest(t, rt, "resume")
	component(t, rt, "post")
	controlTest(t, rt, "pause")
	done := make(chan error, 1)
	go func() { done <- runReplay(rt.root, []string{"--model", "demo"}) }()
	defer controlTest(t, rt, "resume")
	time.Sleep(150 * time.Millisecond)
	if calls.Load() != 2 {
		t.Fatal("replay ignored pause")
	}
	controlTest(t, rt, "step")
	deadline := time.Now().Add(3 * time.Second)
	for calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(140 * time.Millisecond)
	if calls.Load() != 3 {
		t.Fatal("replay did not stop after one step", calls.Load())
	}
	controlTest(t, rt, "resume")
	select {
	case err := <-done:
		if err != nil || calls.Load() != 4 {
			t.Fatal(err, calls.Load())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("resume timeout")
	}
}
func TestComponentSnapshot(t *testing.T) {
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		data := "OK"
		if req.Action == "snapshot_part" {
			data = base64.StdEncoding.EncodeToString([]byte("3D Geometry File Format       80"))
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
	})
	cfg, _ := currentSettings(rt.root)
	rt.bound.connect(cfg)
	rt.bound.doc.FileKey = "archive"
	controlTest(t, rt, "speed")
	body := component(t, rt, "base")
	args := map[string]any{"action": "snapshot", "model": "demo", "part": "base"}
	r := rt.library(args)
	if r.IsError {
		t.Fatal(r.text())
	}
	dir := r.Structured["directory"].(string)
	for _, name := range []string{"model.3dm", "manifest.json", "build.py", "parameters.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	args["action"] = "preview"
	args["version"] = r.Structured["version"]
	args["replace"] = body
	p := rt.library(args)
	if p.IsError {
		t.Fatal(p.text())
	}
	args["action"] = "apply"
	args["applyDigest"] = p.Structured["digest"]
	if r = rt.library(args); r.IsError {
		t.Fatal(r.text())
	}
	if !rt.library(args).IsError {
		t.Fatal("reused preview")
	}
	os.WriteFile(filepath.Join(dir, "model.3dm"), []byte("changed"), 0600)
	args["action"] = "preview"
	if !rt.library(args).IsError {
		t.Fatal("corruption accepted")
	}
}

func TestDraftAndSequence(t *testing.T) {
	rt, calls := consistencyFixture(t)
	for _, in := range []map[string]any{{"model": "new", "requirements": "frame"}, {"model": "new", "overview": "two parts"}} {
		if r := rt.plan(in); r.IsError {
			t.Fatal(r.text())
		}
		if r := rt.invoke("script", map[string]any{"code": "pass"}, callMeta{Model: "new", ComponentStep: ComponentStep{Stage: "layout"}}); !r.IsError {
			t.Fatal("draft allowed mutation")
		}
	}
	if r := rt.plan(map[string]any{"model": "new", "datum": "XY", "parts": []any{map[string]any{"id": "a", "name": "A", "quantity": 1}, map[string]any{"id": "b", "name": "B", "quantity": 1, "base": "a", "fit": "flush"}}}); r.IsError {
		t.Fatal(r.text())
	}
	controlTest(t, rt, "speed")
	r := rt.sequence(map[string]any{"model": "demo", "steps": []any{map[string]any{"label": "panel", "part": "base", "stage": "shape", "code": "pass"}, map[string]any{"label": "edge", "part": "base", "stage": "detail", "code": "pass"}}})
	if r.IsError || calls.Load() != 2 {
		t.Fatal(r.text())
	}
	status := rt.invoke("build_control", map[string]any{"action": "status", "model": "demo"}, callMeta{})
	if !strings.Contains(status.text(), "2/2 100%") {
		t.Fatal(status.text())
	}
}
