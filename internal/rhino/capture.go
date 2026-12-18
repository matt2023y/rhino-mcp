package rhino

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
)

// Decode before publishing an artifact: a PNG signature alone also accepts
// truncated images and the fully transparent buffers returned by failed captures.
func decodeCapture(encoded string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("invalid capture base64")
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("capture is not a valid PNG: %w", err)
	}
	if config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 ||
		int64(config.Width)*int64(config.Height) > maxCapturePixels {
		return nil, errors.New("capture PNG dimensions exceed the allowed limits")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("capture PNG is corrupt or incomplete: %w", err)
	}
	for y := 0; y < config.Height; y++ {
		for x := 0; x < config.Width; x++ {
			if _, _, _, alpha := img.At(x, y).RGBA(); alpha != 0 {
				return data, nil
			}
		}
	}
	return nil, errors.New("capture PNG is fully transparent; check that the Rhino viewport can render")
}

type captureError struct{ error }

// Rhino supplies its native screen PNG. Keep the physical aspect ratio and
// pad the requested canvas, independent of platform drawing libraries.
func fitCapture(encoded string, w, h int) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", &captureError{errors.New("invalid capture base64")}
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > 40_000_000 {
		return "", &captureError{errors.New("invalid or oversized native PNG")}
	}
	if cfg.Width == w && cfg.Height == h {
		return encoded, nil
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", &captureError{err}
	}
	scale := math.Min(float64(w)/float64(cfg.Width), float64(h)/float64(cfg.Height))
	dw, dh := max(1, int(math.Round(float64(cfg.Width)*scale))), max(1, int(math.Round(float64(cfg.Height)*scale)))
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			dst.Set((w-dw)/2+x, (h-dh)/2+y, src.At((2*x+1)*cfg.Width/(2*dw), (2*y+1)*cfg.Height/(2*dh)))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return "", &captureError{err}
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
