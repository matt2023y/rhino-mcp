package rhino

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

func dimensions(v interface{}) (map[string]interface{}, error) {
	m, ok := v.(map[string]interface{})
	if !ok || len(m) == 0 {
		return nil, errors.New("parameters must be a nonempty numeric object")
	}
	for k, v := range m {
		n, ok := v.(float64)
		if !validSlug(k) || !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, errors.New("expected finite numeric parameters with stable names")
		}
	}
	return m, nil
}

type rebuildPreview struct {
	Model       string                 `json:"model"`
	Step        string                 `json:"step"`
	Part        string                 `json:"part"`
	Before      map[string]interface{} `json:"before"`
	After       map[string]interface{} `json:"after"`
	ReviewParts []string               `json:"reviewParts"`
	ReviewSteps []string               `json:"reviewSteps"`
	Code        string                 `json:"code"`
	Digest      string                 `json:"digest"`
}

// Preview and apply both hold the model lock. The digest covers the exact
// history and BOM, including changes made by other MCP sessions.
func previewRebuild(path, model, id string, changes map[string]interface{}) (rebuildPreview, journalEvent, error) {
	p := rebuildPreview{Model: model, Step: id, ReviewSteps: []string{}}
	var source journalEvent
	a, err := loadPlan(path)
	if err != nil {
		return p, source, err
	}
	steps, err := readJournal(path)
	if err != nil {
		return p, source, err
	}
	replaced := map[string]bool{}
	for _, s := range steps {
		if s.Result != nil && s.Result.Status == "ok" {
			for _, old := range s.Request.Replaces {
				replaced[old] = true
			}
		}
	}
	for _, s := range steps {
		if replaced[s.Request.ID] {
			continue
		}
		if s.Result != nil && s.Result.Status == "error" && (s.Request.Tool == "check_fit" || s.Request.Tool == "verify_assembly") {
			continue
		}
		if s.Result == nil || s.Result.Status != "ok" {
			return p, source, fmt.Errorf("inspect unresolved step %s first", s.Request.ID)
		}
		if s.Request.ID == id {
			source = s.Request
		}
	}
	if a.Model != model || source.Model != model || source.Tool != "script" || source.Part == "" || source.Kind != "model" || source.Target == "" || !a.has(source.Part) {
		return p, source, errors.New("expected an active parameterized component step")
	}
	p.Part = source.Part
	p.Code, _ = source.Arguments["code"].(string)
	p.Before, err = dimensions(source.Arguments["parameters"])
	if err != nil {
		return p, source, errors.New("script was not registered for parameterized rebuild")
	}
	p.After = map[string]interface{}{}
	for k, v := range p.Before {
		p.After[k] = v
	}
	changed := false
	for k, v := range changes {
		if _, ok := p.Before[k]; !ok {
			return p, source, fmt.Errorf("unknown dimension %q", k)
		}
		if p.Before[k] != v {
			changed = true
		}
		p.After[k] = v
	}
	if !changed {
		return p, source, errors.New("no dimensions changed")
	}
	// Follow both assembly placement and explicit step dependencies to a fixed point.
	affected := map[string]bool{source.Part: true}
	impacted := map[string]bool{id: true}
	for {
		n := len(affected) + len(impacted)
		for _, part := range a.Parts {
			if affected[part.Base] {
				affected[part.ID] = true
			}
		}
		for _, s := range steps {
			e := s.Request
			if replaced[e.ID] {
				continue
			}
			hit := affected[e.Part]
			for _, dep := range e.DependsOn {
				hit = hit || impacted[dep]
			}
			if hit {
				impacted[e.ID] = true
				if e.Part != "" {
					affected[e.Part] = true
				}
			}
		}
		if n == len(affected)+len(impacted) {
			break
		}
	}
	for _, part := range a.Parts {
		if affected[part.ID] {
			p.ReviewParts = append(p.ReviewParts, part.ID)
		}
	}
	for _, s := range steps {
		e := s.Request
		if !replaced[e.ID] && e.ID != id && (impacted[e.ID] || e.Stage == "assembly" || e.Stage == "verify") {
			p.ReviewSteps = append(p.ReviewSteps, e.ID)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return p, source, err
	}
	h := sha256.New()
	defer f.Close()
	if _, err = io.Copy(h, f); err != nil {
		return p, source, err
	}
	if err = json.NewEncoder(h).Encode([]interface{}{a, p}); err != nil {
		return p, source, err
	}
	p.Digest = fmt.Sprintf("%x", h.Sum(nil))
	return p, source, nil
}

func (rt *runtime) rebuild(args map[string]interface{}) toolResult {
	for k := range args {
		if k != "model" && k != "step" && k != "parameters" && k != "applyDigest" {
			return resultError(errors.New("unknown rebuild argument"))
		}
	}
	model, _ := args["model"].(string)
	id, _ := args["step"].(string)
	changes, err := dimensions(args["parameters"])
	if err != nil {
		return resultError(err)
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
	p, source, err := previewRebuild(path, model, id, changes)
	if err != nil {
		return resultError(err)
	}
	if digest, apply := args["applyDigest"]; !apply {
		raw, _ := json.Marshal(p)
		return toolResult{Content: []toolContent{{Type: "text", Text: string(raw)}}, Structured: map[string]interface{}{"preview": p}}
	} else if digest != p.Digest {
		return resultError(errors.New("preview changed; inspect a new preview before applying"))
	}
	if rt.bound.doc.Target != source.Target {
		return resultError(errors.New("inspect and bind the original Rhino document before rebuilding"))
	}
	source.Arguments["parameters"] = p.After
	meta := callMeta{Model: model, Label: "Rebuild " + source.Part, Kind: "model", ComponentStep: source.ComponentStep, Replaces: []string{id}, lockedPath: path}
	return rt.invoke("script", source.Arguments, meta)
}
