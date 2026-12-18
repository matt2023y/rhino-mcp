package rhino

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

type rhinoRequest struct {
	Revisions map[string]string      `json:"revisions,omitempty"`
	Progress  string                 `json:"progress,omitempty"`
	FileKey   string                 `json:"fileKey,omitempty"`
	Model     string                 `json:"model,omitempty"`
	Part      string                 `json:"part,omitempty"`
	Previous  string                 `json:"previous,omitempty"`
	Target    string                 `json:"target,omitempty"`
	ID        string                 `json:"requestId,omitempty"`
	TimeoutMS int64                  `json:"timeoutMs,omitempty"`
	Action    string                 `json:"action"`
	Params    map[string]interface{} `json:"params"`
}
type rolledBackError struct{ error }
type uncertainError struct{ err error }

const (
	maxResponseBytes        = 24 << 20
	maxCaptureResponseBytes = 128 << 20 // Room for a 16 MP PNG, Base64 and JSON escaping.
)

func readPluginResponse(body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("response body interrupted: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("Rhino response exceeds %d-byte limit", limit)
	}
	return data, nil
}

func (e *uncertainError) Error() string {
	return "Rhino execution state is uncertain; inspect before retrying: " + e.err.Error()
}
func (e *uncertainError) Unwrap() error { return e.err }
func pluginCall(ctx context.Context, cfg settings, request rhinoRequest) (string, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	if len(body) > 2<<20 {
		return "", errors.New("serialized request exceeds plugin limit of 2 MiB")
	}
	client := &http.Client{Timeout: cfg.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			}
		}
		for _, ep := range cfg.Endpoints {
			url := "http://" + net.JoinHostPort(ep.Host, strconv.Itoa(ep.Port)) + "/mcp/v2"
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
			if err != nil {
				return "", err
			}
			req.Header.Set("Authorization", "Bearer "+ep.Token)
			req.Header.Set("Content-Type", "application/json")
			res, err := client.Do(req)
			if err != nil {
				var op *net.OpError
				if errors.As(err, &op) && op.Op == "dial" {
					last = errors.New("Rhino connection unavailable")
					continue
				}
				return "", &uncertainError{errors.New(redact(err.Error(), cfg))}
			}
			limit := int64(maxResponseBytes)
			if request.Action == "capture" {
				limit = maxCaptureResponseBytes
			}
			data, readErr := readPluginResponse(res.Body, limit)
			res.Body.Close()
			if readErr != nil {
				return "", &uncertainError{readErr}
			}
			switch res.StatusCode {
			case 404:
				return "", errors.New("plugin protocol v2 unavailable; update Rhino plugin")
			case 401, 503:
				last = fmt.Errorf("Rhino endpoint unavailable (HTTP %d)", res.StatusCode)
				continue
			}
			var result struct {
				Success    bool   `json:"success"`
				RolledBack bool   `json:"rolledBack"`
				Data       string `json:"data"`
				Error      string `json:"error"`
			}
			if json.Unmarshal(data, &result) != nil {
				return "", &uncertainError{errors.New("invalid Rhino response")}
			}
			if res.StatusCode != 200 || !result.Success {
				if result.Error == "" {
					result.Error = fmt.Sprintf("Rhino returned HTTP %d", res.StatusCode)
				}
				if result.RolledBack && (request.Action == "run_component" || request.Action == "run_parametric" || request.Action == "run_feature") {
					return "", &rolledBackError{errors.New(redact(result.Error, cfg))}
				}
				return "", errors.New(redact(result.Error, cfg))
			}
			return result.Data, nil
		}
	}
	if last == nil {
		last = errors.New("no Rhino endpoint")
	}
	return "", last
}
