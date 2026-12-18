package rhino

import (
	"encoding/json"
	"errors"
	"os"
)

type partStatus struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Step       string      `json:"step,omitempty"`
	Parameters interface{} `json:"parameters,omitempty"`
	Revision   string      `json:"revision"`
	Detail     string      `json:"detail,omitempty"`
}

// Report journal readiness separately from document checks. A valid replay
// plan does not imply that the current Rhino geometry matches it.
func (rt *runtime) projectStatus(args map[string]interface{}) toolResult {
	model, _ := args["model"].(string)
	live, ok := args["live"].(bool)
	if _, exists := args["live"]; exists && !ok {
		return resultError(errors.New("live must be boolean"))
	}
	for key := range args {
		if key != "model" && key != "live" {
			return resultError(errors.New("unknown project_status argument"))
		}
	}
	path, err := journalPath(rt.root, model)
	if err != nil {
		return resultError(err)
	}
	unlock, err := acquireLock(path)
	if err != nil {
		return resultError(err)
	}
	defer unlock()
	a, err := loadPlan(path)
	if err != nil {
		return resultError(err)
	}
	if a.Model != model {
		return resultError(errors.New("plan model mismatch"))
	}
	steps, err := readJournal(path)
	if err != nil && !os.IsNotExist(err) {
		return resultError(err)
	}
	history, err := traceHistory(steps)
	if err != nil {
		return resultError(err)
	}
	if live && rt.bound.doc.Target == "" {
		cfg, err := currentSettings(rt.root)
		if err != nil {
			return resultError(err)
		}
		if err = rt.bound.connect(cfg); err != nil {
			return resultError(err)
		}
		rt.controls.Store(&rt.bound.cfg)
	}
	outdated := history.staleSteps(steps)
	latest := map[string]journalEvent{}
	verification := "missing"
	stale := []string{}
	unresolved := []string{}
	observations := []string{}
	rolled := []string{}
	recovered := map[string]string{}
	for _, s := range steps {
		e := s.Request
		if history.next[e.ID] != "" {
			if s.Result == nil || s.Result.Status != "ok" {
				recovered[e.ID] = history.next[e.ID]
			}
			continue
		}
		if s.rolledBack() {
			rolled = append(rolled, e.ID)
			continue
		}
		if s.failedObservation() {
			observations = append(observations, e.ID)
			continue
		}
		if e.Kind == "model" && verification != "missing" {
			verification = "recheck"
		}
		if e.Tool == "verify_assembly" {
			verification = "failed"
			if s.Result != nil && s.Result.Status == "ok" {
				verification = "passed"
				expected, _ := e.Arguments["expected"].(map[string]any)
				if outdated[e.ID] || len(expected) != len(a.Parts) {
					verification = "recheck"
				}
				for _, p := range a.Parts {
					if expected[p.ID] != float64(p.Quantity) {
						verification = "recheck"
					}
				}
			}
		}
		if s.Result == nil || s.Result.Status != "ok" {
			unresolved = append(unresolved, e.ID)
			continue
		}
		if outdated[e.ID] {
			stale = append(stale, e.ID)
		}
		if e.Kind == "model" && e.Part != "" && (e.Parametric || e.Tracked && latest[e.Part].ID == "") {
			latest[e.Part] = e
		}
	}
	parts := []partStatus{}
	for _, part := range a.Parts {
		row := partStatus{ID: part.ID, Name: part.Name, Revision: "untracked"}
		if e, exists := latest[part.ID]; exists {
			row.Step = e.ID
			row.Parameters = e.Arguments["parameters"]
			doc := rt.bound.doc
			switch {
			case e.FileKey == "":
				row.Revision = "session-only"
			case !live:
				row.Revision = "unchecked"
			case e.FileKey != doc.FileKey || e.Units != doc.Units || e.Tolerance != doc.Tolerance:
				row.Revision = "document-mismatch"
			default:
				_, err := rt.bound.call(rhinoRequest{Action: "check_revision", Model: model, Part: part.ID, Previous: latestRevision(steps, part.ID), FileKey: e.FileKey, Params: map[string]interface{}{}}, newID())
				if err != nil {
					row.Revision = "unverified"
					row.Detail = err.Error()
				} else {
					row.Revision = "matched"
				}
			}
		}
		parts = append(parts, row)
	}
	_, planErr := effectivePlan(steps, "")
	data := map[string]interface{}{"model": model, "parts": parts, "assemblyCheck": verification, "staleSteps": stale, "failedObservations": observations, "unresolvedSteps": unresolved, "replayReady": planErr == nil}
	flow := a.flow(steps, history)
	if live {
		for _, row := range parts {
			if row.Revision == "document-mismatch" || row.Revision == "unverified" {
				if verification == "passed" {
					verification = "recheck"
					data["assemblyCheck"] = verification
				}
			}
		}
	}
	if flow.Phase == "acceptance" && verification == "passed" && planErr == nil {
		flow.Phase = "verified"
	}
	data["workflow"] = flow
	data["rolledBackSteps"] = rolled
	data["recoveredSteps"] = recovered
	if planErr != nil {
		data["replayError"] = planErr.Error()
	}
	raw, _ := json.Marshal(data)
	return toolResult{Content: []toolContent{{Type: "text", Text: string(raw)}}, Structured: data}
}
