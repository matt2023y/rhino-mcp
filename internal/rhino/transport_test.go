package rhino

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type interruptedResponse struct{}

func (interruptedResponse) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestPluginResponseLimits(t *testing.T) {
	const body = `{"success":true,"data":"OK"}`
	data, err := readPluginResponse(strings.NewReader(body), int64(len(body)))
	if err != nil || string(data) != body {
		t.Fatal("exact limit rejected", err)
	}
	if _, err := readPluginResponse(strings.NewReader(body+" "), int64(len(body))); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatal("oversized response silently truncated", err)
	}
	if _, err := readPluginResponse(io.MultiReader(strings.NewReader(body), interruptedResponse{}), 100); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatal("interrupted response accepted", err)
	}
}

func TestLargeCaptureResponseAndNonCaptureLimit(t *testing.T) {
	// The PNG travels as Base64 in JSON. Exercise a data field larger than the
	// old 24 MiB response limit, without depending on compression ratios.
	value := strings.Repeat("A", maxResponseBytes+1024)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.Copy(io.Discard, r.Body)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": value})
	}))
	defer server.Close()
	cfg := testSettings(t, server)
	cfg.Timeout = 15 * time.Second
	got, err := pluginCall(context.Background(), cfg, rhinoRequest{Action: "capture"})
	if err != nil || got != value || calls.Load() != 1 {
		t.Fatal("large capture truncated or retried", err)
	}
	_, err = pluginCall(context.Background(), cfg, rhinoRequest{Action: "run_script"})
	var uncertain *uncertainError
	if !errors.As(err, &uncertain) || !strings.Contains(err.Error(), "exceeds") || calls.Load() != 2 {
		t.Fatal("non-capture limit lost or oversized operation retried", err)
	}
}
