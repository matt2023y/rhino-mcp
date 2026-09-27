package rhino

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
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
