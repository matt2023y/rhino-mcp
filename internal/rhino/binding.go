package rhino

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type document struct {
	Workflow  bool    `json:"workflow,omitempty"`
	FileKey   string  `json:"fileKey,omitempty"`
	Target    string  `json:"target"`
	Units     string  `json:"units"`
	Tolerance float64 `json:"tolerance"`
	Name      string  `json:"name"`
}

// A session owns one immutable endpoint. The plugin checks the document again
// inside the UI callback, where a queued operation actually starts.
type binding struct {
	lastStep time.Time
	cfg      settings
	doc      document
}

func (b *binding) connect(cfg settings) error {
	if b.doc.Target != "" {
		return nil
	}
	cfg, err := selectInstance(cfg)
	if err != nil {
		return err
	}
	raw, err := pluginCall(context.Background(), cfg, rhinoRequest{Action: "bind", Params: map[string]interface{}{}})
	if err != nil {
		return fmt.Errorf("cannot bind active document; check Rhino and update the plugin: %w", err)
	}
	var d document
	if json.Unmarshal([]byte(raw), &d) != nil || d.Target == "" || d.Units == "" || d.Tolerance <= 0 {
		return errors.New("invalid document binding; update the Rhino plugin")
	}
	b.cfg, b.doc = cfg, d
	return nil
}

const defaultStepInterval = 300 * time.Millisecond

// Only the serial modeling worker or the independent replay loop calls this.
// Wait off Rhino's UI thread. Internal probes and task controls bypass pacing.
func (b *binding) callStep(req rhinoRequest, id string, interval time.Duration) (string, error) {
	if remaining := interval - time.Since(b.lastStep); remaining > 0 {
		time.Sleep(remaining)
	}
	value, err := b.call(req, id)
	b.lastStep = time.Now()
	return value, err
}

func (b *binding) call(req rhinoRequest, id string) (string, error) {
	req.Target = b.doc.Target
	req.ID = id
	req.TimeoutMS = b.cfg.Timeout.Milliseconds()
	value, err := pluginCall(context.Background(), b.cfg, req)
	if err == nil && (req.Action == "check_fit" || req.Action == "verify_part" || req.Action == "verify_assembly") {
		var result struct {
			Valid *bool `json:"valid"`
		}
		if json.Unmarshal([]byte(value), &result) != nil || result.Valid == nil {
			return "", fmt.Errorf("invalid %s report", req.Action)
		}
		if !*result.Valid {
			return "", errors.New(redact(value, b.cfg))
		}
	}
	if err == nil && req.Action == "capture" {
		return fitCapture(value, req.Params["width"].(int), req.Params["height"].(int))
	}
	return value, err
}

func selectInstance(cfg settings) (settings, error) {
	if pid := os.Getenv("RHINO_INSTANCE_PID"); pid != "" {
		n, err := strconv.Atoi(pid)
		if err != nil || n < 1 {
			return cfg, errors.New("invalid RHINO_INSTANCE_PID")
		}
		var matches []endpoint
		for _, ep := range cfg.Endpoints {
			if ep.ProcessID == n {
				matches = append(matches, ep)
			}
		}
		cfg.Endpoints = matches
	}
	if len(cfg.Endpoints) != 1 {
		return cfg, fmt.Errorf("expected one Rhino instance, found %d; select RHINO_INSTANCE_PID using rhino-tool config", len(cfg.Endpoints))
	}
	return cfg, nil
}
