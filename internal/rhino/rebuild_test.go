package rhino

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func testAssemblyRuntime(t *testing.T, handler http.HandlerFunc) *runtime {
	t.Helper()
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RHINO_CONNECTION", "auto")
	t.Setenv("RHINO_INSTANCE_PID", "")
	server := mockPlugin(handler)
	t.Cleanup(server.Close)
	ep := testSettings(t, server).Endpoints[0]
	ep.ProcessID = 11
	data, _ := json.Marshal(ep)
	writeTestFile(t, filepath.Join(home, ".rhino-mcp", "plugin-port-11-aa.json"), string(data))
	rt := &runtime{root: root, session: "demo"}
	var args map[string]interface{}
	json.Unmarshal([]byte(`{"model":"demo","requirements":"fixture","overview":"test assembly","datum":"XY","parts":[{"id":"base","name":"Plate","quantity":1},{"id":"post","name":"Post","quantity":2,"base":"base","fit":"flush"},{"id":"lid","name":"Cover","quantity":1,"base":"post","fit":"on top"}]}`), &args)
	if r := rt.plan(args); r.IsError {
		t.Fatal(r.text())
	}
	return rt
}

func TestRebuildPreviewAndReplay(t *testing.T) {
	var calls atomic.Int32
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Action != "run_parametric" {
			t.Error(req.Action)
			return
		}
		dims := req.Params["parameters"].(map[string]interface{})
		width := float64(20)
		if calls.Add(1) > 1 {
			width = 25
		}
		if dims["width"] != width || dims["height"] != float64(2) {
			t.Error(dims)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": "OK"})
	})
	src := rt.invoke("script", map[string]interface{}{"code": "import json\np=json.loads(mcp_params_json)", "parameters": map[string]interface{}{"width": 20.0, "height": 2.0}}, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: "base", Stage: "shape"}})
	if src.IsError {
		t.Fatal(src.text())
	}
	args := map[string]interface{}{"model": "demo", "step": src.Structured["id"], "parameters": map[string]interface{}{"width": 25.0}}
	result := rt.rebuild(args)
	if result.IsError {
		t.Fatal(result.text())
	}
	p := result.Structured["preview"].(rebuildPreview)
	if strings.Join(p.ReviewParts, ",") != "base,post,lid" || calls.Load() != 1 {
		t.Fatal(p)
	}
	args["applyDigest"] = p.Digest
	args["parameters"] = map[string]interface{}{"width": 26.0}
	if !rt.rebuild(args).IsError {
		t.Fatal("accepted mismatched digest")
	}
	args["parameters"] = map[string]interface{}{"width": 25.0}
	rt.bound.doc.Target = "other"
	if !rt.rebuild(args).IsError {
		t.Fatal("target changed")
	}
	rt.bound.doc.Target = "fixture"
	if r := rt.rebuild(args); r.IsError {
		t.Fatal(r.text())
	}
	if !rt.rebuild(args).IsError || calls.Load() != 2 {
		t.Fatal("duplicate rebuild")
	}
	if err := runReplay(rt.root, []string{"--model", "demo", "--step", "0"}); err != nil || calls.Load() != 3 {
		t.Fatal("incorrect replay", err)
	}
}

func TestFitReport(t *testing.T) {
	var calls atomic.Int32
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Action != "check_fit" || req.Params["model"] != "demo" {
			t.Error(req)
		}
		calls.Add(1)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": `{"valid":false,"summedIntersectionVolume":12,"matched":false}`})
	})
	args := map[string]interface{}{"first": "base-1", "second": "lid-1", "mode": "gap"}
	if r := rt.invoke("check_fit", args, callMeta{Model: "demo"}); !r.IsError || calls.Load() != 0 {
		t.Fatal("incomplete constraint accepted")
	}
	args = map[string]interface{}{"first": "base-1", "second": "lid-1", "mode": "gap", "axis": "z", "expected": 2.0, "tolerance": 0.1}
	r := rt.invoke("check_fit", args, callMeta{Model: "demo"})
	if !r.IsError || r.Structured["result"] == nil || calls.Load() != 1 {
		t.Fatal("interference not reported", r)
	}
	if err := runReplay(rt.root, []string{"--model", "demo", "--dry-run"}); err == nil {
		t.Fatal("failed fit ignored")
	}
}

func TestRebuildInvalidatesAssemblyChecks(t *testing.T) {
	rt := testAssemblyRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": `{"valid":true}`})
	})
	src := rt.invoke("script", map[string]interface{}{"code": "pass", "parameters": map[string]interface{}{"width": 20.0}}, callMeta{Model: "demo", ComponentStep: ComponentStep{Part: "base", Stage: "shape"}})
	if src.IsError {
		t.Fatal(src.text())
	}
	args := map[string]interface{}{"model": "demo", "step": src.Structured["id"], "parameters": map[string]interface{}{"width": 25.0}}
	preview := rt.rebuild(args)
	if preview.IsError {
		t.Fatal(preview.text())
	}
	check := rt.invoke("verify_assembly", nil, callMeta{Model: "demo"})
	if check.IsError {
		t.Fatal(check.text())
	}
	args["applyDigest"] = preview.Structured["preview"].(rebuildPreview).Digest
	if r := rt.rebuild(args); !r.IsError || !strings.Contains(r.text(), "preview changed") {
		t.Fatal("applied stale preview", r.text())
	}
	delete(args, "applyDigest")
	preview = rt.rebuild(args)
	if preview.IsError {
		t.Fatal(preview.text())
	}
	args["applyDigest"] = preview.Structured["preview"].(rebuildPreview).Digest
	if r := rt.rebuild(args); r.IsError {
		t.Fatal(r.text())
	}
	path, _ := journalPath(rt.root, "demo")
	steps, err := readJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = effectivePlan(steps, ""); err == nil {
		t.Fatal("stale assembly verification reused")
	}
	if r := rt.invoke("verify_assembly", nil, callMeta{Model: "demo", Replaces: []string{check.Structured["id"].(string)}}); r.IsError {
		t.Fatal(r.text())
	}
	steps, err = readJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if plan, err := effectivePlan(steps, ""); err != nil || len(plan) != 2 {
		t.Fatal("fresh verification did not resolve dependency", err)
	}
}
