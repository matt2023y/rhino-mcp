package rhino

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	ID       string `json:"id"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Base     string `json:"base,omitempty"`
	Fit      string `json:"fit,omitempty"`
}
type assembly struct {
	Model string `json:"model"`
	Datum string `json:"datum"`
	Parts []part `json:"parts"`
}

func (a assembly) validate() error {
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
		if err = a.validate(); err != nil {
			return resultError(err)
		}
		steps, err := readJournal(path)
		if err != nil && !os.IsNotExist(err) {
			return resultError(err)
		}
		for _, s := range steps {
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
	replaced := map[string]bool{}
	for _, s := range steps {
		if s.Result != nil && s.Result.Status == "ok" {
			for _, id := range s.Request.Replaces {
				replaced[id] = true
			}
		}
	}
	for _, id := range m.Replaces {
		replaced[id] = true
	}
	for _, id := range m.DependsOn {
		s := steps[ids[id]]
		if replaced[id] || s.Result == nil || s.Result.Status != "ok" {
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
	if m.Kind == "model" && (m.Stage == "" || m.Part == "" && m.Stage != "layout" && m.Stage != "assembly") {
		return errors.New("planned modeling requires stage and part (part optional for layout/assembly)")
	}
	return nil
}
