package rhino

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type artifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}
type journalEvent struct {
	Tracked    bool   `json:"tracked,omitempty"`
	Planned    bool   `json:"planned,omitempty"`
	FileKey    string `json:"fileKey,omitempty"`
	Parametric bool   `json:"parametric,omitempty"`
	ComponentStep
	Units     string                 `json:"units,omitempty"`
	Tolerance float64                `json:"tolerance,omitempty"`
	Target    string                 `json:"target,omitempty"`
	V         int                    `json:"v"`
	Event     string                 `json:"event"`
	Model     string                 `json:"model"`
	ID        string                 `json:"id"`
	At        string                 `json:"at"`
	Label     string                 `json:"label,omitempty"`
	Kind      string                 `json:"kind,omitempty"`
	Tool      string                 `json:"tool,omitempty"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
	Replaces  []string               `json:"replaces"`
	Note      string                 `json:"note,omitempty"`
	Status    string                 `json:"status,omitempty"`
	Message   string                 `json:"message,omitempty"`
	Artifacts []artifact             `json:"artifacts,omitempty"`
}
type journalStep struct {
	Request journalEvent
	Result  *journalEvent
}

func logsDir(root string) string {
	if info, err := os.Stat(filepath.Join(root, "SKILL.md")); err == nil && !info.IsDir() {
		return filepath.Join(root, "models-logs")
	}
	return filepath.Join(root, "skills", "rhino-mcp-modeling", "models-logs")
}

func journalPath(root, model string) (string, error) {
	if !validSlug(model) {
		return "", errors.New("invalid model name; use letters, digits, underscores or hyphens (not Windows device names)")
	}
	return filepath.Join(logsDir(root), model+".jsonl"), nil
}
func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func acquireLock(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, fmt.Errorf("cannot lock journal (inspect any existing .lock before removing): %w", err)
	}
	_, err = fmt.Fprintf(f, "%d\n", os.Getpid())
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(path + ".lock")
		return nil, errors.New("cannot write journal lock")
	}
	return func() { _ = os.Remove(path + ".lock") }, nil
}
func appendEvent(path string, e journalEvent) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func readJournal(path string) ([]journalStep, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 65536), 32<<20)
	var steps []journalStep
	seen := map[string]int{}
	model := ""
	line := 0
	for scanner.Scan() {
		line++
		if strings.TrimSpace(scanner.Text()) == "" {
			continue
		}
		var e journalEvent
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("invalid JSON at line %d", line)
		}
		if e.V != 1 || !validSlug(e.Model) || !validSlug(e.ID) {
			return nil, fmt.Errorf("invalid event at line %d", line)
		}
		if model == "" {
			model = e.Model
		}
		if e.Model != model {
			return nil, errors.New("one model per journal is required")
		}
		switch e.Event {
		case "request":
			if _, ok := seen[e.ID]; ok {
				return nil, errors.New("duplicate request id")
			}
			if strings.TrimSpace(e.Label) == "" || (e.Kind != "model" && e.Kind != "check" && e.Kind != "view") {
				return nil, errors.New("request needs label and valid kind")
			}
			if _, err := prepareTool(e.Tool, e.Arguments); err != nil {
				return nil, err
			}
			replaced := map[string]bool{}
			for _, id := range e.Replaces {
				if _, ok := seen[id]; !ok || replaced[id] {
					return nil, errors.New("replaces must reference distinct earlier requests")
				}
				replaced[id] = true
			}
			if e.Tool == "verify_part" && (e.Arguments["model"] != e.Model || e.Arguments["part"] != e.Part) {
				return nil, errors.New("part snapshot mismatch")
			}
			if (e.Tool == "verify_assembly" || e.Tool == "check_fit") && e.Arguments["model"] != e.Model {
				return nil, errors.New("assembly model mismatch")
			}
			if err := e.ComponentStep.validate(seen); err != nil {
				return nil, err
			}
			seen[e.ID] = len(steps)
			steps = append(steps, journalStep{Request: e})
		case "result":
			index, ok := seen[e.ID]
			if !ok || steps[index].Result != nil {
				return nil, errors.New("orphan or duplicate result")
			}
			if e.Status == "rolled_back" && steps[index].Request.Tool != "script" {
				return nil, errors.New("unexpected rollback result")
			}
			if e.Status != "ok" && e.Status != "error" && e.Status != "uncertain" && e.Status != "rolled_back" {
				return nil, errors.New("invalid result status")
			}
			copy := e
			steps[index].Result = &copy
		default:
			return nil, errors.New("unknown journal event")
		}
	}
	if a, err := loadPlan(path); err == nil && a.Model == model {
		a.inferLegacy(steps)
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return steps, scanner.Err()
}
func saveImage(encoded, path, id string) (artifact, error) {
	data, err := decodeCapture(encoded)
	if err != nil {
		return artifact{}, err
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return artifact{}, err
	}
	filename := filepath.Join(path, id+".png")
	if err := os.WriteFile(filename, data, 0600); err != nil {
		return artifact{}, err
	}
	sum := sha256.Sum256(data)
	return artifact{Path: filename, SHA256: hex.EncodeToString(sum[:])}, nil
}

type callMeta struct {
	index, total int
	previous     string
	lockedPath   string // only set by rebuild while holding the journal lock
	ComponentStep
	Mode     string   `json:"mode"`
	Model    string   `json:"model"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"`
	Replaces []string `json:"replaces"`
	Note     string   `json:"note"`
}
type toolContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}
type toolResult struct {
	Content    []toolContent          `json:"content"`
	IsError    bool                   `json:"isError,omitempty"`
	Structured map[string]interface{} `json:"structuredContent,omitempty"`
}

func resultError(err error) toolResult {
	return toolResult{IsError: true, Content: []toolContent{{Type: "text", Text: err.Error()}}}
}
func (r toolResult) text() string {
	var s []string
	for _, c := range r.Content {
		if c.Type == "text" {
			s = append(s, c.Text)
		}
	}
	return strings.Join(s, "\n")
}

type runtime struct {
	bound    binding
	controls atomic.Pointer[settings]
	cache    journalCache
	root     string
	session  string
}

func (rt *runtime) invoke(tool string, args map[string]interface{}, meta callMeta) toolResult {
	if tool == "build_sequence" {
		return rt.sequence(args)
	}
	if tool == "component_library" {
		return rt.library(args)
	}
	if tool == "build_control" {
		return buildCommand(rt.root, args)
	}
	if tool == "project_status" {
		return rt.projectStatus(args)
	}
	if tool == "rebuild" {
		return rt.rebuild(args)
	}
	if tool == "plan" {
		return rt.plan(args)
	}
	if tool == "task_status" || tool == "task_cancel" {
		id, _ := args["id"].(string)
		if !validSlug(id) || len(args) != 1 {
			return resultError(errors.New("expected task id"))
		}
		cfg := rt.controls.Load()
		if cfg == nil {
			return resultError(errors.New("inspect to bind the target before querying tasks"))
		}
		v, err := pluginCall(context.Background(), *cfg, rhinoRequest{Action: tool, Params: map[string]interface{}{"id": id}})
		if err != nil {
			return resultError(err)
		}
		return toolResult{Content: []toolContent{{Type: "text", Text: v}}}
	}
	if args == nil {
		args = map[string]interface{}{}
	}
	if value, exists := args["journal"]; exists {
		if meta.Part != "" || meta.Stage != "" || len(meta.DependsOn) > 0 || meta.Model != "" || meta.Label != "" || meta.Kind != "" || meta.Mode != "" || len(meta.Replaces) > 0 || meta.Note != "" {
			return resultError(errors.New("provide journal arguments or journal metadata, not both"))
		}
		raw, err := json.Marshal(value)
		if err != nil || string(raw) == "null" || json.Unmarshal(raw, &meta) != nil || meta.Mode != "" {
			return resultError(errors.New("invalid journal arguments"))
		}
		clean := make(map[string]interface{}, len(args)-1)
		for key, item := range args {
			if key != "journal" {
				clean[key] = item
			}
		}
		args = clean
	}
	if tool == "check_fit" {
		if !validSlug(meta.Model) {
			return resultError(errors.New("check_fit requires journal.model"))
		}
		if _, exists := args["model"]; exists {
			return resultError(errors.New("use journal.model for check_fit"))
		}
		args["model"] = meta.Model
		meta.Kind = "check"
		meta.Stage = "verify"
	}
	if tool == "verify_assembly" || tool == "verify_part" {
		if len(args) != 0 || !validSlug(meta.Model) {
			return resultError(errors.New("verification requires journal.model and no other arguments"))
		}
		path, err := journalPath(rt.root, meta.Model)
		if err != nil {
			return resultError(err)
		}
		if meta.lockedPath != path {
			unlock, err := acquireLock(path)
			if err != nil {
				return resultError(err)
			}
			defer unlock()
			meta.lockedPath = path
		}
		a, err := loadPlan(path)
		if err != nil {
			return resultError(err)
		}
		if a.Model != meta.Model {
			return resultError(errors.New("plan model mismatch"))
		}
		expected := map[string]interface{}{}
		for _, p := range a.Parts {
			expected[p.ID] = float64(p.Quantity)
		}
		args = map[string]interface{}{"model": meta.Model, "expected": expected}
		if tool == "verify_part" {
			args = map[string]any{"model": meta.Model, "part": meta.Part, "quantity": expected[meta.Part]}
		}
		meta.Kind = "check"
		meta.Stage = "verify"
	}
	request, err := prepareTool(tool, args)
	if err != nil {
		return resultError(err)
	}
	cfg := rt.bound.cfg
	if rt.bound.doc.Target == "" {
		cfg, err = currentSettings(rt.root)
	}
	if err != nil {
		return resultError(err)
	}
	raw, _ := json.Marshal(struct {
		Args interface{}
		Meta callMeta
	}{args, meta})
	for _, ep := range cfg.Endpoints {
		if strings.Contains(string(raw), ep.Token) {
			return resultError(errors.New("request must not contain the Rhino token"))
		}
	}
	if meta.Mode != "" && meta.Mode != "replay" {
		return resultError(errors.New("unsupported journal mode"))
	}
	if meta.Label != "" && strings.TrimSpace(meta.Label) == "" {
		return resultError(errors.New("label cannot be whitespace"))
	}
	if meta.Mode == "replay" && (tool == "script" || tool == "exec") {
		return resultError(errors.New("use the standalone replay tool for recorded mutations"))
	}
	if meta.Mode == "replay" {
		if err := rt.bound.connect(cfg); err != nil {
			return resultError(err)
		}
		rt.controls.Store(&rt.bound.cfg)
		value, err := rt.bound.callStep(request, newID(), defaultStepInterval)
		if err != nil {
			out := resultError(err)
			var uncertain *uncertainError
			if errors.As(err, &uncertain) {
				out.Structured = map[string]interface{}{"status": "uncertain"}
			}
			return out
		}
		if tool == "capture" {
			if _, err := decodeCapture(value); err != nil {
				return resultError(err)
			}
			return toolResult{Content: []toolContent{{Type: "image", MimeType: "image/png", Data: value}}}
		}
		return toolResult{Content: []toolContent{{Type: "text", Text: firstNonEmpty(redact(value, cfg), "OK")}}}
	}
	if meta.Model == "" {
		meta.Model = rt.session
	}
	if meta.Label == "" {
		meta.Label = tool
	}
	if meta.Kind == "" {
		meta.Kind = "model"
		if tool == "capture" || tool == "inspect" {
			meta.Kind = "check"
		}
	}
	if meta.Kind != "model" && meta.Kind != "check" && meta.Kind != "view" {
		return resultError(errors.New("kind must be model, check or view"))
	}
	path, err := journalPath(rt.root, meta.Model)
	if err != nil {
		return resultError(err)
	}
	if meta.lockedPath != path {
		unlock, err := acquireLock(path)
		if err != nil {
			return resultError(err)
		}
		defer unlock()
	}
	steps, err := rt.cache.read(path)
	if err != nil && !os.IsNotExist(err) {
		return resultError(err)
	}
	ids := map[string]journalEvent{}
	for _, s := range steps {
		if s.Request.Model != meta.Model {
			return resultError(errors.New("journal model mismatch"))
		}
		ids[s.Request.ID] = s.Request
	}
	used := map[string]bool{}
	for _, id := range meta.Replaces {
		if _, exists := ids[id]; !exists || used[id] {
			return resultError(errors.New("replaces needs distinct earlier request ids"))
		}
		if ids[id].Kind == "model" && ids[id].Part != "" && ids[id].Stage != meta.Stage {
			return resultError(errors.New("replacement must preserve the modeling stage"))
		}
		if ids[id].Parametric && request.Action != "run_parametric" {
			return resultError(errors.New("parameterized replacements must retain parameters"))
		}
		if err := replacementAllowed(ids[id], journalEvent{Tool: tool, Kind: meta.Kind, ComponentStep: meta.ComponentStep, Arguments: args}); err != nil {
			return resultError(err)
		}
		used[id] = true
	}
	if meta.Replaces == nil {
		meta.Replaces = []string{}
	}
	id := newID()
	// Assembly checks must be repeated after a component is replaced.
	if tool == "verify_assembly" || tool == "check_fit" {
		excluded := map[string]bool{}
		for _, id := range meta.DependsOn {
			excluded[id] = true
		}
		for _, s := range steps {
			if s.Result != nil && s.Result.Status == "ok" {
				for _, rid := range s.Request.Replaces {
					excluded[rid] = true
				}
			}
		}
		for _, s := range steps {
			if s.Request.Kind == "model" && s.Result != nil && s.Result.Status == "ok" && !excluded[s.Request.ID] {
				meta.DependsOn = append(meta.DependsOn, s.Request.ID)
			}
		}
	}
	if (tool == "script" || tool == "exec") && meta.Part != "" && meta.Kind != "model" {
		return resultError(errors.New("part scripts must use kind=model; use verify_part for part checks"))
	}
	if meta.Kind == "model" && (meta.Part != "" || meta.Stage == "assembly") || tool == "verify_part" {
		a, err := loadPlan(path)
		if err != nil {
			return resultError(err)
		}
		if request.Action == "run_parametric" && meta.Stage == "shape" {
			linked, parent, err := a.lookup(meta.Part).linked(steps)
			if err != nil {
				return resultError(err)
			}
			addDependency(&meta.ComponentStep, parent)
			for key, v := range linked {
				if !dimensionEqual(args["parameters"].(map[string]any)[key], v) {
					return resultError(fmt.Errorf("linked dimension %s must equal %v", key, v))
				}
			}
		}
		if err := a.wire(&meta, tool, steps); err != nil {
			return resultError(err)
		}
	}
	if err := rt.validateStep(meta, steps); err != nil {
		return resultError(err)
	}
	if err := rt.bound.connect(cfg); err != nil {
		return resultError(err)
	}
	rt.controls.Store(&rt.bound.cfg)
	doc := rt.bound.doc
	event := journalEvent{Parametric: request.Action == "run_parametric", ComponentStep: meta.ComponentStep, Units: doc.Units, Tolerance: doc.Tolerance, Target: doc.Target, V: 1, Event: "request", Model: meta.Model, ID: id, At: now(), Label: meta.Label, Kind: meta.Kind, Tool: tool, Arguments: args, Replaces: meta.Replaces, Note: meta.Note}
	event.Planned = true
	event.FileKey = doc.FileKey
	if !observation(tool) {
		if err := checkOrigin(steps, event); err != nil {
			return resultError(err)
		}
		request.FileKey = doc.FileKey
	}
	if event.Kind == "model" && event.Part != "" && doc.FileKey != "" && event.Stage != "layout" {
		prior := latestRevision(steps, event.Part)
		if prior != "" {
			meta.previous = prior
		}
		if tool != "script" || request.Params["lang"] != "python" {
			if prior != "" || len(meta.Replaces) > 0 {
				return resultError(errors.New("use a tracked Python script to edit a saved part"))
			}
		} else {
			event.Tracked = true
			request.FileKey, request.Model, request.Part, request.Previous = doc.FileKey, event.Model, event.Part, meta.previous
			if meta.previous != "" {
				probe := request
				probe.Action = "check_revision"
				probe.Params = map[string]interface{}{}
				if _, err := rt.bound.call(probe, newID()); err != nil {
					return resultError(err)
				}
			}
			request.Action = "run_feature"
			if event.Parametric {
				request.Action = "run_component"
			}
		}
	} else if len(meta.Replaces) > 0 && event.Kind == "model" {
		for _, old := range meta.Replaces {
			if ids[old].Tracked || ids[old].Parametric && ids[old].FileKey != "" {
				return resultError(errors.New("saved component replacement requires original tracked file and stage"))
			}
		}

	}
	if !doc.Workflow && (request.Action == "run_feature" || tool == "verify_part") {
		return resultError(errors.New("install the 3.5 Rhino plugin and reconnect before this step"))
	}
	if doc.Workflow && doc.FileKey != "" && (tool == "verify_part" || tool == "verify_assembly" || tool == "check_fit" || event.Stage == "assembly") {
		request.Revisions = map[string]string{}
		for _, s := range steps {
			e := s.Request
			if (tool != "verify_part" || e.Part == event.Part) && e.Kind == "model" && e.Part != "" && (e.Tracked || e.Parametric) && e.FileKey != "" && s.Result != nil && s.Result.Status == "ok" {
				request.Revisions[e.Part] = e.ID
			}
		}
	}
	request.Model, request.Part = event.Model, event.Part
	if meta.index == 0 {
		meta.index = len(steps) + 1
	}
	request.Progress = stepLabel(event, meta.index, meta.total)
	interval := defaultStepInterval
	if !observation(tool) {
		interval, err = rt.bound.permit(path, request.Progress, defaultStepInterval, meta.total > 0, false)
		if err != nil {
			return resultError(err)
		}
	}
	if err := appendEvent(path, event); err != nil {
		if !observation(tool) {
			finishProgress(path, err)
		}
		return resultError(err)
	}
	value, callErr := rt.bound.callStep(request, id, interval)
	if !observation(tool) {
		finishProgress(path, callErr)
	}
	result := journalEvent{V: 1, Event: "result", Model: meta.Model, ID: id, At: now(), Status: "ok", Message: firstNonEmpty(redact(value, cfg), "OK")}
	if callErr == nil && tool == "capture" {
		result.Message = "PNG captured"
		a, err := saveImage(value, path+".artifacts", id)
		if err != nil {
			callErr = err
		} else {
			result.Artifacts = []artifact{a}
		}
	}
	if callErr != nil {
		result.Status = "error"
		var uncertain *uncertainError
		if errors.As(callErr, &uncertain) {
			result.Status = "uncertain"
		}
		var rolled *rolledBackError
		if errors.As(callErr, &rolled) {
			result.Status = "rolled_back"
		}
		result.Message = redact(callErr.Error(), cfg)
	}
	if len(result.Message) > 4000 && (callErr != nil || !json.Valid([]byte(result.Message))) {
		result.Message = result.Message[:4000]
	}
	if err := appendEvent(path, result); err != nil {
		return resultError(fmt.Errorf("operation finished but journal result could not be saved; inspect before retrying: %w", err))
	}
	rt.cache.update(path, steps, event, result)
	out := toolResult{IsError: callErr != nil, Content: []toolContent{{Type: "text", Text: result.Message}}, Structured: map[string]interface{}{"id": id, "journal": path, "status": result.Status, "artifacts": result.Artifacts}}
	out.Structured["document"] = doc
	if (callErr == nil || tool == "check_fit") && tool != "capture" {
		var data interface{}
		if json.Unmarshal([]byte(result.Message), &data) == nil {
			out.Structured["result"] = data
		}
	}
	if tool == "capture" && callErr == nil {
		out.Content = append(out.Content, toolContent{Type: "image", MimeType: "image/png", Data: value})
	}
	return out
}

// The modeling worker owns this cache under the journal lock. Keep only the
// last model's metadata. Replay always parses the complete source from disk.
func compactArguments(e *journalEvent) {
	if e.Parametric {
		e.Arguments = map[string]any{"parameters": e.Arguments["parameters"]}
	} else if e.Tool != "check_fit" && e.Tool != "verify_part" {
		e.Arguments = nil
	}
}

type journalCache struct {
	info  os.FileInfo
	steps []journalStep
}

func (c *journalCache) read(path string) ([]journalStep, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if c.info != nil && os.SameFile(c.info, info) && c.info.ModTime() == info.ModTime() && c.info.Size() == info.Size() {
		return c.steps, nil
	}
	steps, err := readJournal(path)
	for i := range steps {
		compactArguments(&steps[i].Request)
		if steps[i].Result != nil {
			steps[i].Result.Message = ""
		}
	}
	return steps, err
}
func (c *journalCache) update(path string, steps []journalStep, req, res journalEvent) {
	c.info, _ = os.Stat(path)
	compactArguments(&req)
	res.Message = ""
	c.steps = append(steps, journalStep{Request: req, Result: &res})
}
