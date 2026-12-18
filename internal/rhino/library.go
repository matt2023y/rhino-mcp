package rhino

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type componentVersion struct {
	Model     string         `json:"model"`
	Part      part           `json:"part"`
	Created   string         `json:"created"`
	Revision  string         `json:"revision"`
	Units     string         `json:"units"`
	Tolerance float64        `json:"tolerance"`
	Geometry  string         `json:"geometrySHA256"`
	Features  []journalEvent `json:"features"`
}

func digestBytes(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (rt *runtime) library(args map[string]any) toolResult {
	model, _ := args["model"].(string)
	id, _ := args["part"].(string)
	action, _ := args["action"].(string)
	path, err := journalPath(rt.root, model)
	if err != nil || !validSlug(id) {
		return resultError(errors.New("expected source model and part"))
	}
	dir := filepath.Join(logsDir(rt.root), "library", model, id)
	switch action {
	case "list":
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			return resultError(err)
		}
		versions := []string{}
		for _, entry := range entries {
			if entry.IsDir() && len(entry.Name()) == 64 && validSlug(entry.Name()) {
				versions = append(versions, entry.Name())
			}
		}
		return structured(map[string]any{"versions": versions, "directory": dir})
	case "snapshot":
		unlock, err := acquireLock(path)
		if err != nil {
			return resultError(err)
		}
		defer unlock()
		return rt.snapshot(path, dir, model, id)
	case "preview", "apply":
	default:
		return resultError(errors.New("unknown library action"))
	}
	version, _ := args["version"].(string)
	if len(version) != 64 || !validSlug(version) {
		return resultError(errors.New("expected snapshot hash"))
	}
	folder := filepath.Join(dir, version)
	raw, err := os.ReadFile(filepath.Join(folder, "manifest.json"))
	var v componentVersion
	if err != nil || digestBytes(raw) != version || json.Unmarshal(raw, &v) != nil || v.Model != model || v.Part.ID != id {
		return resultError(errors.New("snapshot manifest missing or changed"))
	}
	geometry, err := os.ReadFile(filepath.Join(folder, "model.3dm"))
	if err != nil || digestBytes(geometry) != v.Geometry {
		return resultError(errors.New("snapshot geometry missing or changed"))
	}
	target, _ := args["targetModel"].(string)
	dest, _ := args["targetPart"].(string)
	if target == "" {
		target = model
	}
	if dest == "" {
		dest = id
	}
	targetPath, err := journalPath(rt.root, target)
	if err != nil || !validSlug(dest) {
		return resultError(errors.New("invalid destination"))
	}
	unlock, err := acquireLock(targetPath)
	if err != nil {
		return resultError(err)
	}
	defer unlock()
	a, err := loadPlan(targetPath)
	if err != nil || a.Model != target || !a.has(dest) {
		return resultError(errors.New("plan the destination part first"))
	}
	journal, err := os.ReadFile(targetPath)
	if err != nil && !os.IsNotExist(err) {
		return resultError(err)
	}
	replace, _ := args["replace"].(string)
	index := 0
	if x, exists := args["index"]; exists {
		n, ok := x.(float64)
		if !ok || n != float64(int(n)) {
			return resultError(errors.New("expected integer feature index"))
		}
		index = int(n)
	}
	if index < 0 || index >= len(v.Features) {
		return resultError(errors.New("feature index out of bounds"))
	}
	feature := v.Features[index]
	if feature.Tool != "script" || feature.Arguments["lang"] == "rhinoscript" {
		return resultError(errors.New("only Python features can be restored"))
	}
	preview := map[string]any{"sourceVersion": version, "directory": folder, "index": index, "featureCount": len(v.Features), "feature": feature, "target": a, "targetPart": dest, "replace": replace, "history": digestBytes(journal), "units": v.Units, "tolerance": v.Tolerance}
	data, err := json.Marshal(preview)
	if err != nil {
		return resultError(err)
	}
	digest := digestBytes(data)
	if action == "preview" {
		return structured(map[string]any{"preview": preview, "digest": digest})
	}
	if args["applyDigest"] != digest {
		return resultError(errors.New("preview snapshot and destination again"))
	}
	doc := rt.bound.doc
	if !doc.Workflow || doc.FileKey == "" || doc.Units != v.Units || doc.Tolerance != v.Tolerance {
		return resultError(errors.New("inspect a saved destination with matching units and tolerance first"))
	}
	meta := callMeta{Model: target, Kind: "model", Label: "Restore " + version[:12], lockedPath: targetPath, ComponentStep: ComponentStep{Part: dest, Stage: feature.Stage}}
	if replace != "" {
		meta.Replaces = []string{replace}
	} else if feature.Stage == "shape" {
		steps, err := readJournal(targetPath)
		if err != nil && !os.IsNotExist(err) {
			return resultError(err)
		}
		for _, s := range steps {
			if s.Request.Part == dest && s.Request.Stage == "shape" && s.Result != nil && s.Result.Status == "ok" {
				return resultError(errors.New("destination exists; preview with explicit replace step"))
			}
		}
	}
	return rt.invoke("script", feature.Arguments, meta)
}

func (rt *runtime) snapshot(path, dir, model, id string) toolResult {
	a, err := loadPlan(path)
	if err != nil || a.Model != model || !a.has(id) {
		return resultError(errors.New("unknown part in plan"))
	}
	steps, err := readJournal(path)
	if err != nil {
		return resultError(err)
	}
	ordered, err := effectivePlan(steps, "")
	if err != nil {
		return resultError(err)
	}
	rev := latestRevision(steps, id)
	doc := rt.bound.doc
	if !doc.Workflow {
		return resultError(errors.New("snapshot requires 3.5 Rhino plugin"))
	}
	if doc.FileKey == "" || rev == "" {
		return resultError(errors.New("inspect the saved file and register a part revision before snapshot"))
	}
	if err = checkOrigin(steps, journalEvent{FileKey: doc.FileKey, Target: doc.Target, Units: doc.Units, Tolerance: doc.Tolerance}); err != nil {
		return resultError(err)
	}
	v := componentVersion{Model: model, Part: a.lookup(id), Created: now(), Revision: rev, Units: doc.Units, Tolerance: doc.Tolerance}
	for _, s := range ordered {
		e := s.Request
		if e.Part == id && e.Kind == "model" && e.Stage != "assembly" && e.Stage != "layout" {
			v.Features = append(v.Features, e)
		}
	}
	if len(v.Features) == 0 {
		return resultError(errors.New("no component features"))
	}
	payload, err := rt.bound.call(rhinoRequest{Action: "snapshot_part", Model: model, Part: id, FileKey: doc.FileKey, Previous: rev, Params: map[string]any{"quantity": v.Part.Quantity}}, newID())
	if err != nil {
		return resultError(err)
	}
	geometry, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || !strings.HasPrefix(string(geometry[:min(24, len(geometry))]), "3D Geometry File Format") {
		return resultError(errors.New("invalid Rhino archive"))
	}
	v.Geometry = digestBytes(geometry)
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return resultError(err)
	}
	version := digestBytes(raw)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return resultError(err)
	}
	tmp, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return resultError(err)
	}
	defer os.RemoveAll(tmp)
	files := map[string][]byte{"manifest.json": raw, "model.3dm": geometry}
	for i, f := range v.Features {
		prefix := fmt.Sprintf("%03d-", i)
		if i == 0 {
			prefix = ""
		}
		if code, ok := f.Arguments["code"].(string); ok && f.Arguments["lang"] != "rhinoscript" {
			files[prefix+"build.py"] = []byte(code)
		}
		params, _ := json.MarshalIndent(f.Arguments["parameters"], "", "  ")
		files[prefix+"parameters.json"] = params
	}
	for name, data := range files {
		if err = os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return resultError(err)
		}
	}
	dest := filepath.Join(dir, version)
	if err = os.Rename(tmp, dest); err != nil {
		return resultError(err)
	}
	return structured(map[string]any{"version": version, "directory": dest, "featureCount": len(v.Features)})
}
