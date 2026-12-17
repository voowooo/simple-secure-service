// Package images validates and re-encodes user-supplied post images.
//
// The API never trusts the client's file name, MIME type or bytes. Every
// upload is decoded with a small set of Go decoders, checked against strict
// dimension limits, optionally rotated according to EXIF orientation, scaled
// down and re-encoded. Re-encoding strips EXIF metadata, embedded scripts and
// appended payloads, so only clean pixels reach storage.
package images

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/jpeg"
	"image/png"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register the WebP decoder
)

const (
	// MaxUploadBytes is the largest request body the API accepts.
	MaxUploadBytes = 5 << 20
	// MaxPixels bounds decoder memory before the image is fully decoded.
	MaxPixels = 24_000_000
	// MaxDimension bounds a single edge before the image is fully decoded.
	MaxDimension = 8192
	// MaxStoredSide is the longest edge of a re-encoded image.
	MaxStoredSide = 1600
	// maxEncodedBytes keeps every stored object below the bucket limit.
	maxEncodedBytes = 4 << 20

	jpegQuality = 82
)

var (
	// ErrUnsupported means the bytes are not a supported, well-formed image.
	ErrUnsupported = errors.New("images: unsupported image")
	// ErrTooLarge means the decoded dimensions exceed the safety limits.
	ErrTooLarge = errors.New("images: image dimensions too large")
)

// Processed is a clean image ready to be stored.
type Processed struct {
	Data        []byte
	ContentType string
	Extension   string
	Width       int
	Height      int
}

// Process validates the upload, re-encodes it and returns a bounded image.
//
// Accepted inputs are JPEG, PNG and WebP. JPEG and WebP become JPEG; PNG
// stays PNG so transparency survives. Anything else, including SVG and GIF,
// is rejected.
func Process(raw []byte) (Processed, error) {
	if len(raw) == 0 {
		return Processed{}, ErrUnsupported
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return Processed{}, ErrUnsupported
	}
	if !isSupported(format) {
		return Processed{}, ErrUnsupported
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return Processed{}, ErrUnsupported
	}
	if cfg.Width > MaxDimension || cfg.Height > MaxDimension {
		return Processed{}, ErrTooLarge
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return Processed{}, ErrTooLarge
	}

	source, decodedFormat, err := image.Decode(bytes.NewReader(raw))
	if err != nil || decodedFormat != format {
		return Processed{}, ErrUnsupported
	}

	if format == "jpeg" {
		if orientation := jpegOrientation(raw); orientation > 1 {
			source = orient(source, orientation)
		}
	}

	source = fit(source, MaxStoredSide)

	if format == "png" {
		encoded, err := encodePNG(source)
		if err == nil && len(encoded) <= maxEncodedBytes {
			return processed(encoded, "image/png", "png", source), nil
		}
	}

	encoded, err := encodeJPEG(source)
	if err != nil {
		return Processed{}, fmt.Errorf("images: encode: %w", err)
	}
	if len(encoded) > maxEncodedBytes {
		// Noisy PNG screenshots can be surprisingly large as JPEG too.
		smaller := fit(source, MaxStoredSide/2)
		encoded, err = encodeJPEG(smaller)
		if err != nil {
			return Processed{}, fmt.Errorf("images: encode: %w", err)
		}
		source = smaller
	}
	if len(encoded) > MaxUploadBytes {
		return Processed{}, ErrTooLarge
	}

	return processed(encoded, "image/jpeg", "jpg", source), nil
}

// Detect verifies stored bytes before they are served. It returns the real
// content type from the file signature, never from database metadata.
func Detect(raw []byte) (contentType, extension string, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return "", "", ErrUnsupported
	}
	if !isSupported(format) || cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > MaxDimension || cfg.Height > MaxDimension {
		return "", "", ErrUnsupported
	}

	switch format {
	case "jpeg":
		return "image/jpeg", "jpg", nil
	case "png":
		return "image/png", "png", nil
	default:
		return "", "", ErrUnsupported
	}
}

func isSupported(format string) bool {
	switch format {
	case "jpeg", "png", "webp":
		return true
	default:
		return false
	}
}

func processed(data []byte, contentType, extension string, img image.Image) Processed {
	bounds := img.Bounds()
	return Processed{
		Data:        data,
		ContentType: contentType,
		Extension:   extension,
		Width:       bounds.Dx(),
		Height:      bounds.Dy(),
	}
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := encoder.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeJPEG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flattenOnWhite(img), &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// flattenOnWhite removes transparency before JPEG encoding. Without it the
// transparent parts of a PNG or WebP would turn black.
func flattenOnWhite(img image.Image) *image.RGBA {
	bounds := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	stddraw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, stddraw.Src)
	stddraw.Draw(dst, dst.Bounds(), img, bounds.Min, stddraw.Over)
	return dst
}

// fit shrinks an image so its longest edge is at most maxSide. Smaller images
// are returned unchanged.
func fit(img image.Image, maxSide int) image.Image {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= maxSide && height <= maxSide {
		return img
	}

	var newWidth, newHeight int
	if width >= height {
		newWidth = maxSide
		newHeight = max(1, height*maxSide/width)
	} else {
		newHeight = maxSide
		newWidth = max(1, width*maxSide/height)
	}

	dst := image.NewRGBA(image.Rect(0, 0, newWidth, newHeight))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, xdraw.Src, nil)
	return dst
}

// orient applies an EXIF orientation (2–8) to the decoded pixels.
func orient(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}

	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	dstWidth, dstHeight := width, height
	if orientation >= 5 {
		dstWidth, dstHeight = height, width
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstWidth, dstHeight))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = width-1-x, y
			case 3:
				dx, dy = width-1-x, height-1-y
			case 4:
				dx, dy = x, height-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = height-1-y, x
			case 7:
				dx, dy = height-1-y, width-1-x
			case 8:
				dx, dy = y, width-1-x
			}
			dst.Set(dx, dy, src.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}

	return dst
}

// jpegOrientation reads the EXIF orientation tag from a JPEG. Any malformed
// or missing metadata yields 1 (no rotation).
func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}

	for i := 2; i+4 <= len(raw); {
		if raw[i] != 0xFF {
			return 1
		}

		marker := raw[i+1]
		if marker == 0xD9 || marker == 0xDA {
			return 1
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}

		size := int(raw[i+2])<<8 | int(raw[i+3])
		if size < 2 || i+2+size > len(raw) {
			return 1
		}

		segment := raw[i+4 : i+2+size]
		if marker == 0xE1 && len(segment) >= 6 &&
			string(segment[:4]) == "Exif" && segment[4] == 0 && segment[5] == 0 {
			return parseTIFFOrientation(segment[6:])
		}

		i += 2 + size
	}

	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}

	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}

	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}

	ifd := int(order.Uint32(tiff[4:8]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return 1
	}

	count := int(order.Uint16(tiff[ifd : ifd+2]))
	if count > 512 {
		return 1
	}

	for n, pos := 0, ifd+2; n < count; n, pos = n+1, pos+12 {
		if pos+12 > len(tiff) {
			return 1
		}

		tag := order.Uint16(tiff[pos : pos+2])
		typ := order.Uint16(tiff[pos+2 : pos+4])
		items := order.Uint32(tiff[pos+4 : pos+8])
		if tag == 0x0112 && typ == 3 && items >= 1 {
			value := int(order.Uint16(tiff[pos+8 : pos+10]))
			if value >= 1 && value <= 8 {
				return value
			}
			return 1
		}
	}

	return 1
}
