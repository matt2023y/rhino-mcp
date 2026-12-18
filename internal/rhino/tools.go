package rhino

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const maxCapturePixels = int64(16_000_000)

func stringSlice(value interface{}) []string {
	values, ok := value.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(values))
	for _, item := range values {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func captureDimension(arguments map[string]interface{}, name string, fallback int) (int, error) {
	value, exists := arguments[name]
	if !exists {
		return fallback, nil
	}
	number, ok := value.(float64)
	if !ok || number < 1 || number > 4096 || number != float64(int(number)) {
		return 0, fmt.Errorf("capture %s must be an integer from 1 to 4096", name)
	}
	return int(number), nil
}

func formatCommand(command string, arguments []string, enter bool) string {
	parts := []string{command}
	for _, argument := range arguments {
		if strings.ContainsAny(argument, " \t\r\n") && !(strings.HasPrefix(argument, "\"") && strings.HasSuffix(argument, "\"")) {
			argument = `"` + argument + `"`
		}
		parts = append(parts, argument)
	}
	result := strings.Join(parts, " ")
	if enter {
		result += " _Enter"
	}
	return result
}

func firstNonEmpty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func prepareTool(name string, args map[string]interface{}) (rhinoRequest, error) {
	r := rhinoRequest{Params: map[string]interface{}{}}
	allowed := map[string]map[string]bool{"verify_part": {"model": true, "part": true, "quantity": true}, "check_fit": {"first": true, "second": true, "model": true, "axis": true, "expected": true, "mode": true, "tolerance": true}, "verify_assembly": {"model": true, "expected": true}, "inspect": {"part": true, "selected": true, "offset": true}, "script": {"code": true, "lang": true, "parameters": true}, "exec": {"cmd": true, "args": true, "enter": true}, "capture": {"width": true, "height": true}}
	fields, ok := allowed[name]
	if !ok {
		return r, errors.New("unknown tool")
	}
	for k := range args {
		if !fields[k] {
			return r, fmt.Errorf("unknown %s argument: %s", name, k)
		}
	}
	switch name {
	case "verify_part":
		model, _ := args["model"].(string)
		part, _ := args["part"].(string)
		n, _ := args["quantity"].(float64)
		if !validSlug(model) || !validSlug(part) || n < 1 || n > 2147483647 || n != float64(int(n)) {
			return r, errors.New("invalid part snapshot")
		}
		r.Action = name
		r.Params = args
	case "check_fit":
		model, _ := args["model"].(string)
		a, _ := args["first"].(string)
		b, _ := args["second"].(string)
		if !validSlug(model) || strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" || a == b {
			return r, errors.New("expected model and two distinct instance ids")
		}
		if len(args) > 3 {
			axis, _ := args["axis"].(string)
			mode, _ := args["mode"].(string)
			_, hasExpected := args["expected"].(float64)
			tol, hasTolerance := args["tolerance"].(float64)
			if (axis != "x" && axis != "y" && axis != "z") || (mode != "center" && mode != "gap") || !hasExpected || !hasTolerance || tol < 0 {
				return r, errors.New("measurement requires axis, mode, expected and nonnegative tolerance")
			}
		}
		r.Action = name
		r.Params = args
	case "verify_assembly":
		model, _ := args["model"].(string)
		expected, _ := args["expected"].(map[string]interface{})
		if !validSlug(model) || len(expected) == 0 {
			return r, errors.New("missing assembly snapshot")
		}
		for id, v := range expected {
			n, ok := v.(float64)
			if !validSlug(id) || !ok || n < 1 || n > 2147483647 || n != float64(int(n)) {
				return r, errors.New("invalid assembly snapshot")
			}
		}
		r.Action = name
		r.Params = args
	case "inspect":
		if v, ok := args["part"]; ok {
			if s, ok := v.(string); !ok || !validSlug(s) {
				return r, errors.New("invalid part")
			}
		}
		if v, ok := args["selected"]; ok {
			if _, ok := v.(bool); !ok {
				return r, errors.New("selected must be boolean")
			}
		}
		if v, ok := args["offset"]; ok {
			if n, ok := v.(float64); !ok || n < 0 || n > 2147483647 || n != float64(int(n)) {
				return r, errors.New("invalid offset")
			}
		}
		r.Action = "inspect"
		r.Params = args
	case "script":
		code, ok := args["code"].(string)
		if !ok || strings.TrimSpace(code) == "" {
			return r, errors.New("script requires nonempty code")
		}
		lang := "python"
		if value, exists := args["lang"]; exists {
			lang, ok = value.(string)
			if !ok || (lang != "python" && lang != "rhinoscript") {
				return r, errors.New("lang must be python or rhinoscript")
			}
		}
		r.Action = "run_script"
		r.Params = map[string]interface{}{"code": code, "lang": lang}
		if v, exists := args["parameters"]; exists {
			if lang != "python" {
				return r, errors.New("parameters require Python")
			}
			params, err := dimensions(v)
			if err != nil {
				return r, err
			}
			r.Action = "run_parametric"
			r.Params["parameters"] = params
		}
	case "exec":
		cmd, ok := args["cmd"].(string)
		if !ok || strings.TrimSpace(cmd) == "" {
			return r, errors.New("exec requires cmd")
		}
		var list []string
		if value, exists := args["args"]; exists {
			values, ok := value.([]interface{})
			if !ok {
				return r, errors.New("args must be a string array")
			}
			for _, v := range values {
				s, ok := v.(string)
				if !ok {
					return r, errors.New("args must contain only strings")
				}
				list = append(list, s)
			}
		}
		enter := true
		if v, exists := args["enter"]; exists {
			enter, ok = v.(bool)
			if !ok {
				return r, errors.New("enter must be boolean")
			}
		}
		r.Action = "run_command"
		r.Params["command"] = formatCommand(cmd, list, enter)
	case "capture":
		w, err := captureDimension(args, "width", 1200)
		if err != nil {
			return r, err
		}
		h, err := captureDimension(args, "height", 900)
		if err != nil {
			return r, err
		}
		if int64(w)*int64(h) > maxCapturePixels {
			return r, errors.New("capture exceeds pixel limit")
		}
		r.Action = "capture"
		r.Params = map[string]interface{}{"width": w, "height": h}
	}
	return r, nil
}
func toolDefinitions() interface{} {
	var tools []interface{}
	if err := json.Unmarshal([]byte(`[
 {"name":"verify_part","description":"Check one finished part before assembly. Supply journal.model and journal.part.","inputSchema":{"type":"object","properties":{},"required":["journal"],"additionalProperties":false}},
 {"name":"check_fit","description":"Read-only solid interference test of two instance_id values under journal.model. Optionally check world-axis bounding box gap or center offset from first to second.","inputSchema":{"type":"object","properties":{"first":{"type":"string"},"second":{"type":"string"},"axis":{"enum":["x","y","z"],"type":"string"},"mode":{"enum":["gap","center"],"type":"string"},"expected":{"type":"number"},"tolerance":{"type":"number","minimum":0}},"required":["first","second","journal"],"additionalProperties":false}},
 {"name":"verify_assembly","description":"Check tagged geometry, instance identities and quantities against the BOM. Set journal.model.","inputSchema":{"type":"object","properties":{},"required":["journal"],"additionalProperties":false}},
 {"name":"inspect","description":"Read document, layers, selected or named part geometry, dimensions and validity. Pages of 100 objects.","inputSchema":{"type":"object","properties":{"part":{"type":"string"},"selected":{"type":"boolean"},"offset":{"type":"integer","minimum":0}},"additionalProperties":false}},
 {"name":"script","description":"Execute one Rhino Python/RhinoScript step. For Python set mcp_result = json.dumps(data) to return JSON.","inputSchema":{"type":"object","properties":{"parameters":{"type":"object","additionalProperties":{"type":"number"},"description":"Only for self-contained idempotent part rebuild scripts. Read json.loads(mcp_params_json)."},"code":{"type":"string"},"lang":{"type":"string","enum":["python","rhinoscript"]}},"required":["code"],"additionalProperties":false}},
 {"name":"exec","description":"Execute a complete noninteractive Rhino macro and record it.","inputSchema":{"type":"object","properties":{"cmd":{"type":"string"},"args":{"type":"array","items":{"type":"string"}},"enter":{"type":"boolean"}},"required":["cmd"],"additionalProperties":false}},
 {"name":"capture","description":"Capture active viewport; PNG is stored beside the model journal.","inputSchema":{"type":"object","properties":{"width":{"type":"integer","minimum":1,"maximum":4096},"height":{"type":"integer","minimum":1,"maximum":4096}},"additionalProperties":false}}
 ]`), &tools); err != nil {
		panic(err)
	}
	journal := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"part":      map[string]string{"type": "string", "description": "BOM part id"},
			"stage":     map[string]interface{}{"type": "string", "enum": stages},
			"dependsOn": map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "Earlier journal step IDs"},
			"model":     map[string]string{"type": "string"},
			"label":     map[string]string{"type": "string"},
			"kind":      map[string]interface{}{"type": "string", "enum": []string{"model", "check", "view"}},
			"note":      map[string]string{"type": "string"},
			"replaces":  map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
		},
		"additionalProperties": false,
	}
	for _, item := range tools {
		schema := item.(map[string]interface{})["inputSchema"].(map[string]interface{})
		schema["properties"].(map[string]interface{})["journal"] = journal
	}
	var extra []interface{}
	if err := json.Unmarshal([]byte(`[
 {"name":"build_sequence","description":"Run explicit Python features one at a time with separate redraws, progress, pause and undo. Halts on the first error. Use only for new features.","inputSchema":{"type":"object","properties":{"model":{"type":"string"},"steps":{"type":"array","minItems":1,"maxItems":100,"items":{"type":"object","properties":{"part":{"type":"string"},"label":{"type":"string"},"stage":{"type":"string","enum":["shape","fit","detail"]},"code":{"type":"string"},"parameters":{"type":"object","additionalProperties":{"type":"number"}}},"required":["part","label","stage","code"],"additionalProperties":false}}},"required":["model","steps"],"additionalProperties":false}},
 {"name":"component_library","description":"Snapshot a saved, bound part, list its versions, preview or apply one reviewed Python feature. index is zero-based. Use explicit replace for an existing shape.","inputSchema":{"type":"object","properties":{"model":{"type":"string"},"part":{"type":"string"},"action":{"type":"string","enum":["list","snapshot","preview","apply"]},"version":{"type":"string"},"targetModel":{"type":"string"},"targetPart":{"type":"string"},"replace":{"type":"string"},"index":{"type":"integer","minimum":0},"applyDigest":{"type":"string"}},"required":["model","part","action"],"additionalProperties":false}},
 {"name":"build_control","description":"Control a live build or CLI replay between steps. step permits one operation, speed sets seconds, reset restores default speed.","inputSchema":{"type":"object","properties":{"model":{"type":"string"},"action":{"type":"string","enum":["pause","step","resume","stop","speed","reset","status"]},"seconds":{"type":"number","minimum":0,"maximum":3600}},"required":["model","action"],"additionalProperties":false}},
 {"name":"project_status","description":"Report current parameterized step IDs, dimensions, stale dependencies and replay readiness. Set live=true to check saved component revisions in Rhino without running scripts.","inputSchema":{"type":"object","properties":{"model":{"type":"string"},"live":{"type":"boolean"}},"required":["model"],"additionalProperties":false}},
 {"name":"rebuild","description":"Preview a parameterized part replacement and affected steps. Review the source and dimensions before passing back applyDigest to execute only that part.","inputSchema":{"type":"object","properties":{"model":{"type":"string"},"step":{"type":"string"},"parameters":{"type":"object","additionalProperties":{"type":"number"}},"applyDigest":{"type":"string"}},"required":["model","step","parameters"],"additionalProperties":false}},
 {"name":"plan","description":"Read a plan with model alone. New multi-part plans require requirements, overview, datum and ordered parts. First part is root. Each later part needs an earlier base id and fit description.","inputSchema":{"type":"object","properties":{"model":{"type":"string"},"requirements":{"type":"string"},"overview":{"type":"string"},"datum":{"type":"string"},"parts":{"type":"array","items":{"type":"object","properties":{"id":{"type":"string"},"name":{"type":"string"},"quantity":{"type":"integer","minimum":1},"base":{"type":"string"},"fit":{"type":"string"},"links":{"type":"object","description":"Derived dimensions from the base part. Each value is offset plus the sum of parameter times factor.","additionalProperties":{"type":"object","properties":{"offset":{"type":"number"},"terms":{"type":"array","minItems":1,"items":{"type":"object","properties":{"parameter":{"type":"string"},"factor":{"type":"number"}},"required":["parameter","factor"],"additionalProperties":false}}},"required":["terms"],"additionalProperties":false}}},"required":["id","name","quantity"],"additionalProperties":false}}},"required":["model"],"additionalProperties":false}},
 {"name":"task_status","description":"Read recent plugin task status by request id.","inputSchema":{"type":"object","properties":{"id":{"type":"string"}},"required":["id"],"additionalProperties":false}},
 {"name":"task_cancel","description":"Cancel a queued task by request id. Running Rhino code cannot be interrupted.","inputSchema":{"type":"object","properties":{"id":{"type":"string"}},"required":["id"],"additionalProperties":false}}
 ]`), &extra); err != nil {
		panic(err)
	}
	return append(tools, extra...)
}
