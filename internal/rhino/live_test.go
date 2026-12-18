//go:build rhinolive

package rhino

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// Opt-in only. The fixture creates, reopens and removes a unique headless
// document on the Rhino host. Never run against the user's active geometry.
func TestLiveRhino(t *testing.T) {
	root, err := packageRoot()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := currentSettings(root)
	if err != nil {
		t.Fatal(err)
	}
	var b binding
	if err := b.connect(cfg); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("../../scripts/live_rhino.py")
	if err != nil {
		t.Fatal(err)
	}
	req, err := prepareTool("script", map[string]interface{}{"code": string(source)})
	if err != nil {
		t.Fatal(err)
	}
	value, err := b.call(req, newID())
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]json.RawMessage
	if err = json.Unmarshal([]byte(value), &result); err != nil {
		t.Fatal(err)
	}
	fields := []string{"clean", "drift", "headlessUndo"}
	if b.doc.Workflow || result["archive_base"] != nil {
		fields = append(fields, "archive_base", "archive_cover")
		t.Log("testing 3dm snapshot roundtrip")
	}
	for _, field := range fields {
		if string(result[field]) != "true" {
			t.Errorf("%s failed", field)
		}
	}
	for name, expected := range map[string]float64{"gap": 0, "mismatch": 0, "contact": 0, "overlap": 64, "inside": 128, "reverse": 128, "identical": 400, "separate": 0} {
		var row struct {
			Valid                    *bool
			Matched                  *bool
			Measured                 *float64
			SummedIntersectionVolume *float64
		}
		if err := json.Unmarshal(result[name], &row); err != nil {
			t.Error(name, err)
			continue
		}
		if row.Valid == nil || *row.Valid != (expected == 0 && name != "mismatch") || row.Matched == nil || *row.Matched != (name != "mismatch") || row.SummedIntersectionVolume == nil || math.Abs(*row.SummedIntersectionVolume-expected) > 1e-6 {
			t.Errorf("%s: expected volume %g and corresponding fit status, got %s", name, expected, result[name])
		}
		if name == "gap" && (row.Measured == nil || math.Abs(*row.Measured-1) > 1e-6) {
			t.Error("wrong gap")
		}
	}
}
