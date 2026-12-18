package rhino

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Only two read-only operations: authenticate and bind the active document.
func diagnose(cfg settings) (map[string]any, error) {
	selected, err := selectInstance(cfg)
	if err != nil {
		return nil, err
	}
	ep := selected.Endpoints[0]
	address := net.JoinHostPort(ep.Host, strconv.Itoa(ep.Port))
	report := map[string]any{"endpoint": address, "clientVersion": serverVersion, "source": ep.Source}
	cfg.Timeout = min(cfg.Timeout, 5*time.Second)
	client := &http.Client{Timeout: cfg.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest("GET", "http://"+address+"/health", nil)
	if err != nil {
		return report, errors.New("invalid endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+ep.Token)
	res, err := client.Do(req)
	if err != nil {
		return report, fmt.Errorf("health connection failed: %s", redact(err.Error(), selected))
	}
	defer res.Body.Close()
	report["health"] = res.StatusCode
	switch res.StatusCode {
	case 401:
		return report, errors.New("authentication failed: check the configured token")
	case 403:
		return report, errors.New("client address denied by plugin")
	case 200:
	default:
		return report, fmt.Errorf("health returned HTTP %d", res.StatusCode)
	}
	var health struct {
		Success           bool
		Protocol          int
		PluginVersion     string
		PartRevision      bool
		ContainmentCheck  bool
		ComponentRollback bool
		Workflow          bool
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&health) != nil || !health.Success {
		return report, errors.New("invalid health response")
	}
	if health.Protocol != 0 && health.Protocol != 2 {
		return report, fmt.Errorf("incompatible plugin protocol %d", health.Protocol)
	}
	report["pluginVersion"] = firstNonEmpty(redact(health.PluginVersion, selected), "unknown")
	report["partRevision"] = health.PartRevision
	report["workflow"] = health.Workflow
	report["componentRollback"] = health.ComponentRollback
	report["containmentCheck"] = health.ContainmentCheck
	var b binding
	if err = b.connect(cfg); err != nil {
		return report, err
	}
	report["protocol"] = 2
	report["units"] = b.doc.Units
	report["tolerance"] = b.doc.Tolerance
	report["fileKeyAvailable"] = b.doc.FileKey != ""
	return report, nil
}
