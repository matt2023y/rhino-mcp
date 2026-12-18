package rhino

import (
	"container/heap"
	"errors"
	"fmt"
)

// Replacements inherit the logical position of a modeling step. Verification
// remains at the time it ran, after the operations it actually checked.
type history struct {
	next map[string]string
	rank map[string]int
}

func replacementAllowed(old, current journalEvent) error {
	if old.Part != current.Part || old.Kind != current.Kind || old.Tool != current.Tool {
		return fmt.Errorf("replacement of %s requires the same part, kind and tool", old.ID)
	}
	if old.Tool == "check_fit" {
		for _, key := range []string{"first", "second", "axis", "mode"} {
			if old.Arguments[key] != current.Arguments[key] {
				return fmt.Errorf("fit check %s targets another pair or measurement", old.ID)
			}
		}
	}
	return nil
}

func traceHistory(steps []journalStep) (history, error) {
	h := history{map[string]string{}, map[string]int{}}
	byID := map[string]int{}
	for i, s := range steps {
		e := s.Request
		h.rank[e.ID] = i
		for _, old := range e.Replaces {
			j, ok := byID[old]
			if !ok {
				return h, fmt.Errorf("unknown replacement %s", old)
			}
			if err := replacementAllowed(steps[j].Request, e); err != nil {
				return h, err
			}
			if s.Result == nil || s.Result.Status != "ok" {
				continue
			}
			if h.next[old] != "" {
				return h, fmt.Errorf("step %s already replaced", old)
			}
			h.next[old] = e.ID
			if e.Kind == "model" {
				h.rank[e.ID] = min(h.rank[e.ID], h.rank[old])
			}
		}
		byID[e.ID] = i
	}
	return h, nil
}

func (h history) resolve(ids []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		for h.next[id] != "" {
			id = h.next[id]
		}
		if !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out
}

// Journal dependencies always point backwards. Mark every descendant of a
// replaced step in one chronological pass, even if its direct parent still exists.
func (h history) staleSteps(steps []journalStep) map[string]bool {
	stale := map[string]bool{}
	for _, s := range steps {
		e := s.Request
		if h.next[e.ID] != "" {
			continue
		}
		for _, id := range e.DependsOn {
			if h.next[id] != "" || stale[id] {
				stale[e.ID] = true
				break
			}
		}
	}
	return stale
}

type positions []int

func (p positions) Len() int           { return len(p) }
func (p positions) Less(i, j int) bool { return p[i] < p[j] }
func (p positions) Swap(i, j int)      { p[i], p[j] = p[j], p[i] }
func (p *positions) Push(v any)        { *p = append(*p, v.(int)) }
func (p *positions) Pop() any          { a := *p; *p = a[:len(a)-1]; return a[len(a)-1] }

func effectivePlan(steps []journalStep, from string) ([]journalStep, error) {
	if len(steps) == 0 {
		return nil, errors.New("journal is empty")
	}
	if err := checkOrigin(steps, journalEvent{}); err != nil {
		return nil, err
	}
	h, err := traceHistory(steps)
	if err != nil {
		return nil, err
	}
	active := map[int]journalStep{}
	pending := map[string]int{}
	users := map[string][]string{}
	ready := &positions{}
	for _, s := range steps {
		e := s.Request
		if h.next[e.ID] != "" {
			continue
		}
		if s.failedObservation() || s.rolledBack() {
			continue
		}
		if s.Result == nil {
			return nil, fmt.Errorf("unresolved step %s: pending", e.ID)
		}
		if s.Result.Status != "ok" {
			return nil, fmt.Errorf("unresolved step %s: %s", e.ID, s.Result.Status)
		}
		active[h.rank[e.ID]] = s
		for _, dep := range e.DependsOn {
			if h.next[dep] != "" {
				return nil, fmt.Errorf("step %s depends on replaced step %s; rebuild or recheck it", e.ID, dep)
			}
			pending[e.ID]++
			users[dep] = append(users[dep], e.ID)
		}
		if pending[e.ID] == 0 {
			heap.Push(ready, h.rank[e.ID])
		}
	}
	var ordered []journalStep
	for ready.Len() > 0 {
		s := active[heap.Pop(ready).(int)]
		ordered = append(ordered, s)
		for _, id := range users[s.Request.ID] {
			pending[id]--
			if pending[id] == 0 {
				heap.Push(ready, h.rank[id])
			}
		}
	}
	if len(ordered) != len(active) {
		return nil, errors.New("unresolved or cyclic replay dependencies")
	}
	for i, s := range ordered {
		if from == "" || s.Request.ID == from {
			return ordered[i:], nil
		}
	}
	return nil, errors.New("--from is not an effective step")
}
