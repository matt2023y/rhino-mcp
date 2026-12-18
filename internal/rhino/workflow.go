package rhino

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

func dimensionEqual(x, y any) bool {
	a, ok := x.(float64)
	b, ok2 := y.(float64)
	return ok && ok2 && math.Abs(a-b) <= max(1e-12, 8*0x1p-52*max(math.Abs(a), math.Abs(b)))
}

// A feature chain is ordered by logical position, not by the time a
// replacement was appended. A rebuilt body must never depend on its fillet.
type workflow struct {
	Heads    map[string]string `json:"features"`
	Checked  map[string]string `json:"checked"`
	Missing  []string          `json:"missing"`
	Phase    string            `json:"phase"`
	Total    int               `json:"totalParts"`
	Assembly string            `json:"assembly,omitempty"`
	Layout   string            `json:"layout,omitempty"`
}

func (a assembly) flow(steps []journalStep, h history) workflow {
	w := workflow{Heads: map[string]string{}, Checked: map[string]string{}, Missing: []string{}, Total: len(a.Parts), Phase: "modeling"}
	if w.Total == 0 {
		w.Phase = "overview"
		if a.Overview != "" {
			w.Phase = "breakdown"
		}
		return w
	}
	stale := h.staleSteps(steps)
	var assemblyDeps []string
	for _, s := range steps {
		e := s.Request
		if h.next[e.ID] != "" || s.Result == nil || s.Result.Status != "ok" {
			continue
		}
		if e.Kind == "model" {
			if e.Stage == "assembly" {
				w.Assembly = e.ID
				assemblyDeps = e.DependsOn
				continue
			}
			if e.Stage == "layout" {
				w.Layout = e.ID
				continue
			}
			if e.Part != "" && (w.Heads[e.Part] == "" || h.rank[e.ID] > h.rank[w.Heads[e.Part]]) {
				w.Heads[e.Part] = e.ID
				delete(w.Checked, e.Part)
			}
		}
		if e.Tool == "verify_part" && !stale[e.ID] && slices.Contains(e.DependsOn, w.Heads[e.Part]) && e.Arguments["quantity"] == float64(a.lookup(e.Part).Quantity) {
			w.Checked[e.Part] = e.ID
		}
	}
	for _, p := range a.Parts {
		if !slices.Contains(assemblyDeps, w.Checked[p.ID]) {
			w.Assembly = ""
		}
		if w.Heads[p.ID] == "" || stale[w.Heads[p.ID]] {
			w.Missing = append(w.Missing, p.ID)
			delete(w.Checked, p.ID)
		}
	}
	if len(w.Missing) == 0 {
		w.Phase = "part-check"
		if len(w.Checked) == w.Total {
			w.Phase = "assembly"
			if w.Assembly != "" && !stale[w.Assembly] {
				w.Phase = "acceptance"
			}
		}
	}
	return w
}

func (a assembly) wire(m *callMeta, tool string, steps []journalStep) error {
	h, err := traceHistory(steps)
	if err != nil {
		return err
	}
	w := a.flow(steps, h)
	if tool == "verify_part" {
		head := w.Heads[m.Part]
		if head == "" {
			return errors.New("build part before verification")
		}
		addDependency(&m.ComponentStep, head)
		return nil
	}
	if m.Kind != "model" {
		return nil
	}
	if m.Stage == "assembly" {
		for _, s := range steps {
			if s.Request.Kind == "model" && !s.rolledBack() && h.next[s.Request.ID] == "" && (s.Result == nil || s.Result.Status != "ok") && !slices.Contains(m.Replaces, s.Request.ID) {
				return fmt.Errorf("resolve modeling step %s before assembly", s.Request.ID)
			}
		}
		for _, p := range a.Parts {
			if w.Checked[p.ID] == "" {
				return fmt.Errorf("build and verify_part %s before assembly", p.ID)
			}
			addDependency(&m.ComponentStep, w.Checked[p.ID])
		}
		return nil
	}
	if m.Part == "" {
		return nil
	}
	if base := a.lookup(m.Part).Base; base != "" {
		if w.Heads[base] == "" {
			return fmt.Errorf("build base %s before %s", base, m.Part)
		}
		addDependency(&m.ComponentStep, w.Heads[base])
	}
	if m.Stage != "layout" {
		addDependency(&m.ComponentStep, w.Layout)
	}
	previous := ""
	before := len(steps)
	for _, id := range m.Replaces {
		for _, s := range steps {
			if s.Request.ID == id && s.Result != nil && s.Result.Status == "ok" {
				before = min(before, h.rank[id])
				for _, dep := range h.resolve(s.Request.DependsOn) {
					if !slices.Contains(m.Replaces, dep) {
						addDependency(&m.ComponentStep, dep)
					}
				}
			}
		}
	}
	for _, s := range steps {
		e := s.Request
		if e.Part == m.Part && e.Kind == "model" && e.Stage != "assembly" && h.next[e.ID] == "" && s.Result != nil && s.Result.Status == "ok" && h.rank[e.ID] < before && (previous == "" || h.rank[e.ID] > h.rank[previous]) {
			previous = e.ID
		}
	}
	if previous == "" && (m.Stage == "detail" || m.Stage == "fit") {
		return errors.New("build shape before fit or detail")
	}
	addDependency(&m.ComponentStep, previous)
	return nil
}

func (s journalStep) rolledBack() bool { return s.Result != nil && s.Result.Status == "rolled_back" }
func latestRevision(steps []journalStep, part string) string {
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		e := s.Request
		if e.Kind == "model" && e.Part == part && e.FileKey != "" && (e.Tracked || e.Parametric) && s.Result != nil && s.Result.Status == "ok" {
			return e.ID
		}
	}
	return ""
}
