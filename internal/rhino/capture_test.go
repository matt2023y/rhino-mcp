package rhino

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func capturePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestSaveCaptureValidatesPixelsAndPNG(t *testing.T) {
	blank := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	blank.SetNRGBA(1, 1, color.NRGBA{R: 255, A: 0})
	visible := image.NewNRGBA(blank.Bounds())
	visible.SetNRGBA(2, 1, color.NRGBA{R: 255, A: 1})
	black := image.NewGray(blank.Bounds())
	opaquePNG := capturePNG(t, black)
	corrupt := append([]byte(nil), opaquePNG...)
	corrupt[len(corrupt)-1] ^= 1 // IEND checksum, after the complete pixel data.
	oversize := func(width, height uint32) []byte {
		data := append([]byte(nil), opaquePNG...)
		binary.BigEndian.PutUint32(data[16:20], width)
		binary.BigEndian.PutUint32(data[20:24], height)
		binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
		return data
	}
	for _, tc := range []struct {
		name  string
		data  []byte
		valid bool
	}{
		{"opaque black", opaquePNG, true},
		{"visible last pixel", capturePNG(t, visible), true},
		{"transparent with hidden RGB", capturePNG(t, blank), false},
		{"PNG signature only", opaquePNG[:8], false},
		{"truncated pixel data", opaquePNG[:len(opaquePNG)/2], false},
		{"corrupt checksum", corrupt, false},
		{"dimension limit", oversize(4097, 1), false},
		{"pixel limit", oversize(4096, 4096), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "artifacts")
			a, err := saveImage(base64.StdEncoding.EncodeToString(tc.data), dir, "capture")
			if !tc.valid {
				if err == nil {
					t.Fatal("invalid capture was accepted")
				}
				if _, err := os.Stat(dir); !os.IsNotExist(err) {
					t.Fatal("invalid capture created artifacts")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(a.Path)
			sum := sha256.Sum256(tc.data)
			if err != nil || !bytes.Equal(saved, tc.data) || a.SHA256 != hex.EncodeToString(sum[:]) {
				t.Fatal("capture bytes or digest changed", err)
			}
		})
	}
	if _, err := decodeCapture("not base64!"); err == nil {
		t.Fatal("accepted invalid base64")
	}
}

func TestInvalidCaptureNeverReturnsImage(t *testing.T) {
	for _, mode := range []string{"", "replay"} {
		t.Run("mode="+mode, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			blank := base64.StdEncoding.EncodeToString(capturePNG(t, image.NewNRGBA(image.Rect(0, 0, 2, 2))))
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": blank})
			}))
			defer server.Close()
			u, _ := url.Parse(server.URL)
			writeTestFile(t, filepath.Join(root, ".env"), "RHINO_HOST="+u.Hostname()+"\nRHINO_PORT="+u.Port()+"\nRHINO_TOKEN="+strings.Repeat("t", 32))
			rt := runtime{root: root, session: "capture"}
			result := rt.invoke("capture", map[string]interface{}{}, callMeta{Model: "capture", Mode: mode})
			if !result.IsError || !strings.Contains(result.text(), "fully transparent") || calls.Load() != 1 {
				t.Fatalf("blank image accepted or retried: %+v, calls=%d", result, calls.Load())
			}
			for _, content := range result.Content {
				if content.Type == "image" {
					t.Fatal("failed capture returned an image")
				}
			}
			path, _ := journalPath(root, "capture")
			if mode == "replay" {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("legacy replay mode wrote a journal")
				}
				return
			}
			steps, err := readJournal(path)
			if err != nil || len(steps) != 1 || steps[0].Result.Status != "error" || len(steps[0].Result.Artifacts) != 0 {
				t.Fatal("capture failure was not recorded correctly", err)
			}
		})
	}
}

func TestIndependentReplayStopsOnBlankCapture(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(root, "skills", "rhino-mcp-modeling", "SKILL.md"), "fixture")
	blank := base64.StdEncoding.EncodeToString(capturePNG(t, image.NewNRGBA(image.Rect(0, 0, 2, 2))))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": blank})
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	writeTestFile(t, filepath.Join(root, ".env"), "RHINO_HOST="+u.Hostname()+"\nRHINO_PORT="+u.Port()+"\nRHINO_TOKEN="+strings.Repeat("t", 32))
	events := fixtureEvents()
	events[0].Tool = "capture"
	events[0].Arguments = map[string]interface{}{}
	source := eventFile(t, events)
	before, _ := os.ReadFile(source)
	out, err := commandIn(root, home, "replay", "--log", source, "--step", "0").CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte("fully transparent")) {
		t.Fatalf("replay accepted blank capture: %s, %v", out, err)
	}
	after, _ := os.ReadFile(source)
	if !bytes.Equal(before, after) {
		t.Fatal("replay changed the source journal")
	}
	receipts, _ := filepath.Glob(filepath.Join(logsDir(root), "*.last-replay.json"))
	if len(receipts) != 1 {
		t.Fatal("missing failure receipt")
	}
	receipt, _ := os.ReadFile(receipts[0])
	if !bytes.Contains(receipt, []byte(`"status": "artifact-error"`)) {
		t.Fatalf("wrong replay failure status: %s", receipt)
	}
	artifacts, _ := filepath.Glob(filepath.Join(logsDir(root), "*.replay-artifacts", "*.png"))
	if len(artifacts) != 0 {
		t.Fatal("replay saved a blank capture")
	}
}
