package rhino

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

type ComponentStep struct {
	Part      string   `json:"part,omitempty"`
	Stage     string   `json:"stage,omitempty"`
	DependsOn []string `json:"dependsOn,omitempty"`
}

var stages = []string{"layout", "shape", "fit", "assembly", "detail", "verify"}

func (s ComponentStep) validate(ids map[string]int) error {
	if s.Part != "" && !validSlug(s.Part) {
		return errors.New("invalid part id")
	}
	ok := s.Stage == ""
	for _, stage := range stages {
		if s.Stage == stage {
			ok = true
		}
	}
	if !ok {
		return errors.New("invalid modeling stage")
	}
	seen := map[string]bool{}
	for _, id := range s.DependsOn {
		if _, exists := ids[id]; !exists || seen[id] {
			return errors.New("dependsOn requires distinct earlier step ids")
		}
		seen[id] = true
	}
	return nil
}

type part struct {
	Links    map[string]dimensionLink `json:"links,omitempty"`
	ID       string                   `json:"id"`
	Name     string                   `json:"name"`
	Quantity int                      `json:"quantity"`
	Base     string                   `json:"base,omitempty"`
	Fit      string                   `json:"fit,omitempty"`
}
type assembly struct {
	Requirements string `json:"requirements,omitempty"`
	Overview     string `json:"overview,omitempty"`
	Model        string `json:"model"`
	Datum        string `json:"datum"`
	Parts        []part `json:"parts"`
}

func (a assembly) validate() error {
	if validSlug(a.Model) && len(a.Parts) == 0 && strings.TrimSpace(a.Requirements) != "" {
		return nil
	}
	if !validSlug(a.Model) || strings.TrimSpace(a.Datum) == "" || len(a.Parts) == 0 {
		return errors.New("plan needs model, datum and parts")
	}
	seen := map[string]bool{}
	for i, p := range a.Parts {
		if !validSlug(p.ID) || seen[p.ID] || strings.TrimSpace(p.Name) == "" || p.Quantity < 1 || p.Quantity > 2147483647 {
			return fmt.Errorf("invalid or duplicate part at index %d", i)
		}
		if i == 0 && p.Base != "" || i > 0 && (!seen[p.Base] || strings.TrimSpace(p.Fit) == "") {
			return fmt.Errorf("part %s needs an earlier base and fit; first part must be root", p.ID)
		}
		for key, link := range p.Links {
			if p.Base == "" || !validSlug(key) || len(link.Terms) == 0 {
				return fmt.Errorf("invalid dimension link on %s", p.ID)
			}
			for _, t := range link.Terms {
				if !validSlug(t.Parameter) || t.Factor == 0 {
					return fmt.Errorf("invalid term in %s.%s", p.ID, key)
				}
			}
		}
		seen[p.ID] = true
	}
	return nil
}
func loadPlan(path string) (assembly, error) {
	var a assembly
	data, err := os.ReadFile(path + ".plan.json")
	if err != nil {
		return a, err
	}
	if err = json.Unmarshal(data, &a); err != nil {
		return a, err
	}
	return a, a.validate()
}

// Plans are local design records and never execute Rhino code.
func (rt *runtime) plan(args map[string]interface{}) toolResult {
	data, err := json.Marshal(args)
	if err != nil {
		return resultError(err)
	}
	var a assembly
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&a); err != nil {
		return resultError(err)
	}
	path, err := journalPath(rt.root, a.Model)
	if err != nil {
		return resultError(err)
	}
	unlock, err := acquireLock(path)
	if err != nil {
		return resultError(err)
	}
	defer unlock()
	if len(args) == 1 {
		a, err = loadPlan(path)
		if err != nil {
			return resultError(err)
		}
	} else {
		if old, e := loadPlan(path); e == nil {
			if _, set := args["requirements"]; !set {
				a.Requirements = old.Requirements
			}
			if _, set := args["overview"]; !set {
				a.Overview = old.Overview
			}
			if len(old.Parts) > 0 && len(a.Parts) == 0 {
				return resultError(errors.New("submit the complete existing BOM when revising a plan"))
			}
		}
		if err = a.validate(); err != nil {
			return resultError(err)
		}
		steps, err := readJournal(path)
		if err != nil && !os.IsNotExist(err) {
			return resultError(err)
		}
		old, loadErr := loadPlan(path)
		if loadErr != nil && !os.IsNotExist(loadErr) {
			return resultError(loadErr)
		}
		if len(a.Parts) > 1 && (loadErr != nil || old.Requirements != "" || old.Overview != "") && (strings.TrimSpace(a.Requirements) == "" || strings.TrimSpace(a.Overview) == "") {
			return resultError(errors.New("provide requirements and overview before the multi-part BOM"))
		}
		for _, s := range steps {
			if loadErr == nil && s.Request.Kind == "model" && s.Request.Part != "" && s.Result != nil && s.Result.Status == "ok" {
				before, after := old.lookup(s.Request.Part), a.lookup(s.Request.Part)
				if before.Base != after.Base || !reflect.DeepEqual(before.Links, after.Links) {
					return resultError(errors.New("cannot change recorded base or dimension links in place; use a new model"))
				}
			}
			if !a.has(s.Request.Part) {
				return resultError(errors.New("cannot remove a recorded part"))
			}
		}
		data, err = json.MarshalIndent(a, "", "  ")
		if err != nil {
			return resultError(err)
		}
		tmp, err := os.CreateTemp(filepath.Dir(path), ".plan-*")
		if err != nil {
			return resultError(err)
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(data)
		err = errors.Join(err, tmp.Close())
		if err == nil {
			err = os.Rename(tmp.Name(), path+".plan.json")
		}
		if err != nil {
			return resultError(err)
		}
	}
	data, _ = json.Marshal(a)
	return toolResult{Content: []toolContent{{Type: "text", Text: string(data)}}, Structured: map[string]interface{}{"plan": a}}
}
func (a assembly) has(id string) bool {
	if id == "" {
		return true
	}
	for _, p := range a.Parts {
		if p.ID == id {
			return true
		}
	}
	return false
}
func (rt *runtime) validateStep(m callMeta, steps []journalStep) error {
	ids := map[string]int{}
	for i, s := range steps {
		ids[s.Request.ID] = i
	}
	if err := m.ComponentStep.validate(ids); err != nil {
		return err
	}
	hist, err := traceHistory(steps)
	if err != nil {
		return err
	}
	if err := hist.checkReplacement(m, steps, ids); err != nil {
		return err
	}
	stale := hist.staleSteps(steps)
	replaced := map[string]bool{}
	for id := range hist.next {
		replaced[id] = true
	}
	for _, id := range m.Replaces {
		if replaced[id] {
			return fmt.Errorf("step %s already replaced", id)
		}
		replaced[id] = true
	}
	for _, id := range m.DependsOn {
		s := steps[ids[id]]
		if stale[id] || replaced[id] || s.Result == nil || s.Result.Status != "ok" {
			return fmt.Errorf("dependency %s is unresolved or replaced", id)
		}
	}
	path, _ := journalPath(rt.root, m.Model)
	a, err := loadPlan(path)
	if os.IsNotExist(err) && m.Part == "" {
		return nil
	}
	if err != nil {
		return err
	}
	if a.Model != m.Model || !a.has(m.Part) {
		return errors.New("unknown part or wrong model in plan")
	}
	if len(a.Parts) == 0 && m.Kind == "model" {
		return errors.New("finish overview and BOM before modeling")
	}
	if m.Kind == "model" && m.Stage == "verify" {
		return errors.New("use verify_part or verify_assembly to record checks")
	}
	if m.Kind == "model" && (m.Stage == "" || m.Part == "" && m.Stage != "layout" && m.Stage != "assembly") {
		return errors.New("planned modeling requires stage and part (part optional for layout/assembly)")
	}
	return nil
}
