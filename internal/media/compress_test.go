package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func makeNoisyImage(w, h int, withAlpha bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if withAlpha && x < w/4 && y < h/4 {
				a = 128
			}
			// Deterministic pseudo-photo gradient + subtle high-frequency detail
			r := uint8((x*255/w + (x^y)&31) & 255)
			g := uint8((y*255/h + (x*3+y)&31) & 255)
			b := uint8(((x+y)*127/(w+h) + (x+y*5)&31) & 255)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func injectEXIFOrientation(jpegData []byte, orientation uint16) []byte {
	// Build minimal APP1 EXIF segment with big-endian TIFF header + 1 IFD entry (Orientation 0x0112).
	var tiff bytes.Buffer
	tiff.WriteString("MM")
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0x002A))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8)) // IFD0 offset
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1)) // 1 entry
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0x0112))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(3)) // SHORT
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1)) // count
	_ = binary.Write(&tiff, binary.BigEndian, orientation)
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0)) // padding
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0)) // next IFD

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(jpegData[:2]) // SOI
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(jpegData[2:])
	return out.Bytes()
}

func TestCompressLargeJPEG(t *testing.T) {
	src := makeNoisyImage(4000, 2600, false)
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, src, &jpeg.Options{Quality: 98}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	res := CompressBytes(context.Background(), "IMG_0001.JPG", "image/jpeg", raw.Bytes())
	if !res.Compressed {
		t.Fatalf("expected large JPEG to be compressed (orig=%d)", raw.Len())
	}
	if res.CompressedSize >= res.OriginalSize {
		t.Fatalf("expected compressed size (%d) < original (%d)", res.CompressedSize, res.OriginalSize)
	}
	if res.Filename != "IMG_0001.jpg" || res.MediaType != "image/jpeg" {
		t.Fatalf("unexpected metadata: filename=%q mediaType=%q", res.Filename, res.MediaType)
	}

	decoded, _, err := image.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode compressed jpeg: %v", err)
	}
	b := decoded.Bounds()
	if b.Dx() != DefaultImageMaxEdge || b.Dy() > DefaultImageMaxEdge {
		t.Fatalf("expected max edge %d, got %dx%d", DefaultImageMaxEdge, b.Dx(), b.Dy())
	}
}

func TestCompressJPEGOrientation6(t *testing.T) {
	// 3600x2400 landscape image with EXIF Orientation=6 (90° CW -> should become 2048x3072 portrait).
	src := makeNoisyImage(3600, 2400, false)
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, src, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	withExif := injectEXIFOrientation(raw.Bytes(), 6)
	if got := readJPEGOrientation(withExif); got != 6 {
		t.Fatalf("readJPEGOrientation = %d, want 6", got)
	}

	res := CompressBytes(context.Background(), "portrait.jpg", "image/jpeg", withExif)
	if !res.Compressed {
		t.Fatalf("expected oriented JPEG to be compressed")
	}
	decoded, _, err := image.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode compressed jpeg: %v", err)
	}
	b := decoded.Bounds()
	if b.Dy() <= b.Dx() {
		t.Fatalf("expected portrait dimensions after Orientation=6 rotation, got %dx%d", b.Dx(), b.Dy())
	}
	if b.Dy() != DefaultImageMaxEdge {
		t.Fatalf("expected portrait height %d, got %d", DefaultImageMaxEdge, b.Dy())
	}
}

func TestCompressOpaquePNGConvertsToJPEG(t *testing.T) {
	src := makeNoisyImage(1600, 1000, false)
	var raw bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&raw, src); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	res := CompressBytes(context.Background(), "screenshot.png", "image/png", raw.Bytes())
	if !res.Compressed {
		t.Fatalf("expected opaque screenshot PNG to compress to JPEG")
	}
	if res.Filename != "screenshot.jpg" || res.MediaType != "image/jpeg" {
		t.Fatalf("expected conversion to .jpg / image/jpeg, got %q / %q", res.Filename, res.MediaType)
	}
	if res.CompressedSize >= res.OriginalSize {
		t.Fatalf("expected compressed size < original, orig=%d compressed=%d", res.OriginalSize, res.CompressedSize)
	}
}

func TestCompressTransparentPNGPreservesAlpha(t *testing.T) {
	src := makeNoisyImage(2600, 1300, true)
	var raw bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&raw, src); err != nil {
		t.Fatalf("encode transparent png: %v", err)
	}

	res := CompressBytes(context.Background(), "logo.png", "image/png", raw.Bytes())
	if !res.Compressed {
		t.Fatalf("expected large transparent PNG to be compressed")
	}
	if res.MediaType != "image/png" || res.Filename != "logo.png" {
		t.Fatalf("expected transparent PNG to stay PNG, got %q / %q", res.Filename, res.MediaType)
	}
	decoded, format, err := image.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode compressed png: %v", err)
	}
	if format != "png" {
		t.Fatalf("expected png format, got %q", format)
	}
	if isImageOpaque(decoded) {
		t.Fatalf("expected alpha transparency to be preserved")
	}
}

func TestCompressSkipsSmallAndUnsupported(t *testing.T) {
	small := make([]byte, 1024)
	res := CompressBytes(context.Background(), "tiny.jpg", "image/jpeg", small)
	if res.Compressed {
		t.Fatalf("expected tiny file to skip compression")
	}

	doc := make([]byte, 200*1024)
	resDoc := CompressBytes(context.Background(), "notes.pdf", "application/pdf", doc)
	if resDoc.Compressed {
		t.Fatalf("expected non-media file to skip compression")
	}
}
