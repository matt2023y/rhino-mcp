package rhino

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAssemblyPlanAndSteps(t *testing.T) {
	root := t.TempDir()
	rt := runtime{root: root}
	var args map[string]interface{}
	json.Unmarshal([]byte(`{"model":"frame","requirements":"fixture","overview":"test assembly","datum":"XY","parts":[{"id":"body","name":"Body","quantity":1},{"id":"lid","name":"Lid","quantity":1,"base":"body","fit":"flush"}]}`), &args)
	if r := rt.plan(args); r.IsError {
		t.Fatal(r.text())
	}
	args["parts"].([]interface{})[1].(map[string]interface{})["base"] = "lid"
	if !rt.plan(args).IsError {
		t.Fatal("cyclic plan saved")
	}
	if r := rt.plan(map[string]interface{}{"model": "frame"}); r.IsError || !strings.Contains(r.text(), `"base":"body"`) {
		t.Fatal("lost original plan")
	}
	m := callMeta{Model: "frame", Kind: "model", ComponentStep: ComponentStep{Stage: "shape", Part: "lid"}}
	if err := rt.validateStep(m, nil); err != nil {
		t.Fatal(err)
	}
	m.Part = "missing"
	if rt.validateStep(m, nil) == nil {
		t.Fatal("accepted unknown part")
	}
	m.Part = "lid"
	m.DependsOn = []string{"missing"}
	if rt.validateStep(m, nil) == nil {
		t.Fatal("accepted unknown dependency")
	}
}

func TestReplacedDependencyBlocksReplay(t *testing.T) {
	var events []journalEvent
	for _, id := range []string{"a", "b", "c"} {
		pair := fixtureEvents()
		pair[0].ID = id
		pair[1].ID = id
		events = append(events, pair...)
	}
	events[2].DependsOn = []string{"a"}
	events[4].Replaces = []string{"a"}
	steps, err := readJournal(eventFile(t, events))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = effectivePlan(steps, "c"); err == nil {
		t.Fatal("skipped stale dependency")
	}
}

func TestPinnedSessionAndLabel(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RHINO_CONNECTION", "auto")
	t.Setenv("RHINO_INSTANCE_PID", "")
	var first, second atomic.Int32
	server := mockPlugin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Target != "fixture" || req.ID == "" || req.TimeoutMS <= 0 || r.URL.Path != "/mcp/v2" {
			t.Error("missing request protection")
		}
		first.Add(1)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": `{"count":42}`})
	}))
	defer server.Close()
	other := mockPlugin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { second.Add(1) }))
	defer other.Close()
	publish := func(name string, cfg settings, pid int) {
		ep := cfg.Endpoints[0]
		ep.ProcessID = pid
		raw, _ := json.Marshal(ep)
		writeTestFile(t, filepath.Join(home, ".rhino-mcp", name), string(raw))
	}
	publish("plugin-port-11-aa.json", testSettings(t, server), 11)
	rt := runtime{root: root, session: "demo"}
	if !rt.invoke("inspect", nil, callMeta{Label: "   "}).IsError {
		t.Fatal("accepted whitespace")
	}
	path, _ := journalPath(root, "demo")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("wrote invalid event")
	}
	for i := 0; i < 2; i++ {
		if i == 1 {
			publish("plugin-port-22-bb.json", testSettings(t, other), 22)
		}
		r := rt.invoke("inspect", nil, callMeta{})
		if r.IsError || r.Structured["result"] == nil {
			t.Fatal(r.text())
		}
	}
	fresh := runtime{root: root, session: "new"}
	if !fresh.invoke("inspect", nil, callMeta{}).IsError {
		t.Fatal("ambiguous session")
	}
	t.Setenv("RHINO_INSTANCE_PID", "11")
	if r := fresh.invoke("inspect", nil, callMeta{}); r.IsError {
		t.Fatal(r.text())
	}
	if first.Load() != 3 || second.Load() != 0 {
		t.Fatal("switched targets")
	}
	steps, err := readJournal(path)
	if err != nil || len(steps) != 2 {
		t.Fatal("bad journal", err)
	}
	steps[0].Request.Tolerance = 1
	log := eventFile(t, []journalEvent{steps[0].Request, *steps[0].Result})
	if err := runReplay(root, []string{"--log", log}); err == nil || !strings.Contains(err.Error(), "tolerance mismatch") || first.Load() != 3 {
		t.Fatal("replay ignored tolerance", err)
	}
}

func TestFitCapturePadsWithoutStretch(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	encoded, err := fitCapture(base64.StdEncoding.EncodeToString(capturePNG(t, src)), 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	data, err := decodeCapture(encoded)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	alpha := func(y int) uint8 { return color.NRGBAModel.Convert(out.At(2, y)).(color.NRGBA).A }
	if alpha(1) != 0 || alpha(2) != 255 || alpha(5) != 255 || alpha(6) != 0 {
		t.Fatal("unexpected content rectangle")
	}
}

func TestAssemblySnapshotReplaysWithoutPlanFile(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RHINO_CONNECTION", "auto")
	t.Setenv("RHINO_INSTANCE_PID", "")
	var calls atomic.Int32
	srv := mockPlugin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rhinoRequest
		json.NewDecoder(r.Body).Decode(&req)
		raw, _ := json.Marshal(req.Params)
		if req.Action != "verify_assembly" || string(raw) != `{"expected":{"pin":2},"model":"demo"}` {
			t.Error("unexpected BOM", string(raw))
		}
		calls.Add(1)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": `{"valid":true}`})
	}))
	defer srv.Close()
	ep := testSettings(t, srv).Endpoints[0]
	ep.ProcessID = 11
	data, _ := json.Marshal(ep)
	writeTestFile(t, filepath.Join(home, ".rhino-mcp", "plugin-port-11-aa.json"), string(data))
	rt := runtime{root: root, session: "demo"}
	var args map[string]interface{}
	json.Unmarshal([]byte(`{"model":"demo","datum":"XY","parts":[{"id":"pin","name":"Pin","quantity":2}]}`), &args)
	if r := rt.invoke("plan", args, callMeta{}); r.IsError {
		t.Fatal(r.text())
	}
	if r := rt.invoke("verify_assembly", map[string]interface{}{"journal": map[string]interface{}{"model": "demo"}}, callMeta{}); r.IsError {
		t.Fatal(r.text())
	}
	path, _ := journalPath(root, "demo")
	if err := os.Remove(path + ".plan.json"); err != nil {
		t.Fatal(err)
	}
	if err := runReplay(root, []string{"--model", "demo"}); err != nil || calls.Load() != 2 {
		t.Fatal(err, calls.Load())
	}
}

func TestReplayStaysOnOriginalInstance(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RHINO_CONNECTION", "auto")
	t.Setenv("RHINO_INSTANCE_PID", "")
	var calls, switched atomic.Int32
	other := mockPlugin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switched.Add(1)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": "OK"})
	}))
	defer other.Close()
	publish := func(ep endpoint, pid int, file string) error {
		ep.ProcessID = pid
		raw, _ := json.Marshal(ep)
		return os.WriteFile(filepath.Join(home, ".rhino-mcp", file), raw, 0600)
	}
	if err := os.MkdirAll(filepath.Join(home, ".rhino-mcp"), 0700); err != nil {
		t.Fatal(err)
	}
	later := testSettings(t, other).Endpoints[0]
	srv := mockPlugin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			if err := publish(later, 22, "plugin-port-22-bb.json"); err != nil {
				t.Error(err)
			}
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": "OK"})
	}))
	defer srv.Close()
	if err := publish(testSettings(t, srv).Endpoints[0], 11, "plugin-port-11-aa.json"); err != nil {
		t.Fatal(err)
	}
	next := fixtureEvents()
	next[0].ID = "two"
	next[1].ID = "two"
	path := eventFile(t, append(fixtureEvents(), next...))
	if err := runReplay(root, []string{"--log", path, "--step", "0"}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || switched.Load() != 0 {
		t.Fatal("replay switched targets")
	}
}
