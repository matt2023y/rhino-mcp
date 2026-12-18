package rhino

import (
	"errors"
	"fmt"
)

// Only explicit feature boundaries are safe to split; never fragment Python
// source or move an operation across a loop or exception handler.
func (rt *runtime) sequence(args map[string]any) toolResult {
	model, _ := args["model"].(string)
	path, err := journalPath(rt.root, model)
	if err != nil {
		return resultError(err)
	}
	items, ok := args["steps"].([]any)
	if !ok || len(items) < 1 || len(items) > 100 || len(args) != 2 {
		return resultError(errors.New("provide model and 1-100 Python features"))
	}
	unlock, err := acquireLock(path)
	if err != nil {
		return resultError(err)
	}
	defer unlock()
	a, err := loadPlan(path)
	if err != nil || a.Model != model {
		return resultError(errors.New("save the assembly plan before building"))
	}
	type featureCall struct {
		args map[string]any
		meta callMeta
	}
	calls := make([]featureCall, len(items))
	for i, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			return resultError(errors.New("invalid feature"))
		}
		part, _ := obj["part"].(string)
		stage, _ := obj["stage"].(string)
		label, _ := obj["label"].(string)
		if part == "" || !a.has(part) || (stage != "shape" && stage != "detail" && stage != "fit") || label == "" {
			return resultError(fmt.Errorf("feature %d needs a planned part, shape/fit/detail stage and label", i+1))
		}
		payload := map[string]any{"code": obj["code"]}
		if v, exists := obj["parameters"]; exists {
			payload["parameters"] = v
		}
		if len(obj) != len(payload)+3 {
			return resultError(errors.New("unknown sequence feature field"))
		}
		if _, err = prepareTool("script", payload); err != nil {
			return resultError(err)
		}
		calls[i] = featureCall{payload, callMeta{Model: model, Label: label, Kind: "model", lockedPath: path, index: i + 1, total: len(items), ComponentStep: ComponentStep{Part: part, Stage: stage}}}
	}
	ids := []string{}
	for i, call := range calls {
		r := rt.invoke("script", call.args, call.meta)
		if r.IsError {
			if r.Structured == nil {
				r.Structured = map[string]any{}
			}
			r.Structured["completedIDs"] = ids
			r.Structured["stoppedAt"] = i + 1
			r.Content = append(r.Content, toolContent{Type: "text", Text: fmt.Sprintf("Stopped at %d/%d. Completed %v. Inspect before continuing.", i+1, len(items), ids)})
			return r
		}
		ids = append(ids, r.Structured["id"].(string))
	}
	return structured(map[string]any{"model": model, "completedIDs": ids})
}
