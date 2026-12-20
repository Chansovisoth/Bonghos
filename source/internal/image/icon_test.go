package image

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"testing"
)

func TestCropBoundsCheckWithoutIntegerOverflow(t *testing.T) {
	var in bytes.Buffer
	if err := png.Encode(&in, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if _, err := Process(in.Bytes(), CropSpec{X: math.MaxInt, Y: 1, Size: 2}); err == nil {
		t.Fatal("crop outside the image was accepted")
	}
	icon, err := Process(in.Bytes(), CropSpec{X: 1, Y: 1, Size: 2})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(icon))
	if err != nil || cfg.Width != IconSize || cfg.Height != IconSize {
		t.Fatalf("icon configuration %+v: %v", cfg, err)
	}
}
