package rhino

import (
	"fmt"
	"maps"
	"math"
)

// Ordered terms keep floating point results and preview digests deterministic.
type dimensionLink struct {
	Offset float64 `json:"offset,omitempty"`
	Terms  []struct {
		Parameter string  `json:"parameter"`
		Factor    float64 `json:"factor"`
	} `json:"terms"`
}

func (a assembly) lookup(id string) part {
	for _, p := range a.Parts {
		if p.ID == id {
			return p
		}
	}
	return part{}
}

func (p part) linked(steps []journalStep) (map[string]any, string, error) {
	if len(p.Links) == 0 {
		return nil, "", nil
	}
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		e := s.Request
		if e.Part != p.Base || e.Stage != "shape" || !e.Parametric || e.Kind != "model" || s.Result == nil || s.Result.Status != "ok" {
			continue
		}
		values, err := dimensions(e.Arguments["parameters"])
		if err != nil {
			return nil, "", err
		}
		out, err := p.evaluate(values)
		return out, e.ID, err
	}
	return nil, "", fmt.Errorf("build parameterized base %s first", p.Base)
}

func (p part) evaluate(values map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for key, link := range p.Links {
		n := link.Offset
		for _, term := range link.Terms {
			v, ok := values[term.Parameter].(float64)
			if !ok {
				return nil, fmt.Errorf("missing dimension %s.%s", p.Base, term.Parameter)
			}
			n += v * term.Factor
		}
		if math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, fmt.Errorf("nonfinite linked dimension %s", key)
		}
		out[key] = n
	}

	return out, nil
}

// Predict only configured dimensions. Never mutate journal arguments or run scripts.
func (a assembly) projectLinks(id string, after map[string]any, steps []journalStep) (map[string]map[string]any, error) {
	values := map[string]map[string]any{id: after}
	result := map[string]map[string]any{}
	current := map[string]map[string]any{}
	for _, s := range steps {
		e := s.Request
		if e.Kind == "model" && e.Stage == "shape" && e.Parametric && s.Result != nil && s.Result.Status == "ok" {
			current[e.Part], _ = e.Arguments["parameters"].(map[string]any)
		}
	}
	for _, p := range a.Parts {
		if len(p.Links) == 0 || values[p.Base] == nil || current[p.ID] == nil {
			continue
		}
		linked, err := p.evaluate(values[p.Base])
		if err != nil {
			return nil, err
		}
		merged := maps.Clone(current[p.ID])
		maps.Copy(merged, linked)
		values[p.ID] = merged
		result[p.ID] = linked
	}
	return result, nil
}
