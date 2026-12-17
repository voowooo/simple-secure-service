package images

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func encodePNGImage(t *testing.T, width, height int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestProcessKeepsPNGAndBoundsSize(t *testing.T) {
	raw := encodePNGImage(t, 3200, 1600)

	processed, err := Process(raw)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.ContentType != "image/png" || processed.Extension != "png" {
		t.Fatalf("unexpected output: %s .%s", processed.ContentType, processed.Extension)
	}
	if processed.Width != MaxStoredSide || processed.Height != MaxStoredSide/2 {
		t.Fatalf("size = %dx%d", processed.Width, processed.Height)
	}
	if _, _, err := Detect(processed.Data); err != nil {
		t.Fatalf("detect stored image: %v", err)
	}
}

func TestProcessRejectsSVGAndGIF(t *testing.T) {
	inputs := [][]byte{
		[]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		[]byte(`<html><script>alert(1)</script></html>`),
	}

	var gifData bytes.Buffer
	palette := color.Palette{color.Black, color.White}
	if err := gif.Encode(&gifData, image.NewPaletted(image.Rect(0, 0, 4, 4), palette), nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	inputs = append(inputs, gifData.Bytes())

	for _, input := range inputs {
		if _, err := Process(input); err == nil {
			t.Fatal("unsupported input was accepted")
		}
	}
}

func TestProcessRejectsHugeDimensions(t *testing.T) {
	// A tiny PNG can declare huge dimensions in its header without allocating
	// pixel data. The limit must be checked before full decoding.
	raw := encodePNGImage(t, 8, 8)

	// Patch IHDR width/height and recompute the chunk CRC.
	binary.BigEndian.PutUint32(raw[16:20], 9000)
	binary.BigEndian.PutUint32(raw[20:24], 9000)
	crc := crc32.ChecksumIEEE(raw[12:29])
	binary.BigEndian.PutUint32(raw[29:33], crc)

	if _, err := Process(raw); err != ErrTooLarge {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestProcessConvertsJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	processed, err := Process(buf.Bytes())
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.ContentType != "image/jpeg" || processed.Extension != "jpg" {
		t.Fatalf("unexpected output: %s .%s", processed.ContentType, processed.Extension)
	}
}

func TestDetectRejectsNonImageBytes(t *testing.T) {
	if _, _, err := Detect([]byte("not an image")); err == nil {
		t.Fatal("Detect accepted arbitrary bytes")
	}
}
