package rhino

import (
	"errors"
	"fmt"
	"slices"
)

func observation(tool string) bool { return tool == "inspect" || tool == "capture" }
func (s journalStep) failedObservation() bool {
	return observation(s.Request.Tool) && (s.Result == nil || s.Result.Status != "ok")
}

// Only compare source documents. A deliberate full replay may target a new document.
func checkOrigin(steps []journalStep, current journalEvent) error {
	var first journalEvent
	check := func(e journalEvent) error {
		if e.Target == "" || observation(e.Tool) {
			return nil
		}
		if first.Target == "" {
			first = e
			return nil
		}
		same := first.Target == e.Target
		if first.FileKey != "" && e.FileKey != "" {
			same = first.FileKey == e.FileKey
		}
		if !same || first.Units != e.Units || first.Tolerance != e.Tolerance {
			return fmt.Errorf("project document mismatch with step %s; open the original file or use a separate model", first.ID)
		}
		if first.FileKey == "" && e.FileKey != "" {
			first = e
		}
		return nil
	}
	for _, s := range steps {
		if s.rolledBack() || s.Result != nil && s.Result.Status == "error" {
			continue
		}
		if err := check(s.Request); err != nil {
			return err
		}
	}
	return check(current)
}

// Follow logical replacements, including indirect dependencies of the new inputs.
func (h history) checkReplacement(m callMeta, steps []journalStep, ids map[string]int) error {
	if len(m.Replaces) == 0 {
		return nil
	}
	seen := map[string]bool{}
	queue := slices.Clone(m.DependsOn)
	for len(queue) > 0 {
		id := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		if slices.Contains(m.Replaces, id) {
			return errors.New("replacement would create a dependency cycle")
		}
		if next := h.next[id]; next != "" {
			queue = append(queue, next)
			continue
		}
		queue = append(queue, steps[ids[id]].Request.DependsOn...)
	}
	return nil
}

func addDependency(c *ComponentStep, id string) {
	if id != "" && !slices.Contains(c.DependsOn, id) {
		c.DependsOn = append(c.DependsOn, id)
	}
}

// Reconstruct old placement edges using only the parent known at that time.
func (a assembly) inferLegacy(steps []journalStep) {
	latest := map[string]string{}
	for i := range steps {
		s := &steps[i]
		e := &s.Request
		if e.Kind != "model" || e.Part == "" || s.Result == nil || s.Result.Status != "ok" {
			continue
		}
		if len(e.Replaces) == 0 && e.Stage != "assembly" && e.Stage != "layout" {
			addDependency(&e.ComponentStep, latest[e.Part])
		}
		if !e.Planned {
			addDependency(&e.ComponentStep, latest[a.lookup(e.Part).Base])
		}
		if e.Stage != "assembly" && e.Stage != "layout" {
			latest[e.Part] = e.ID
		}
	}
}
