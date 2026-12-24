package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

const (
	// DefaultImageMaxEdge is the built-in maximum long edge (in pixels) for compressed images.
	// 3072px preserves crisp detail on high-DPI displays and phone photos while trimming oversized originals.
	DefaultImageMaxEdge = 3072

	// DefaultJPEGQuality is the built-in JPEG encoding quality (1-100).
	// 90 avoids noticeable compression artifacts and keeps text/textures sharp.
	DefaultJPEGQuality = 90

	minImageCompressBytes = 128 * 1024      // Skip already-small images (<128 KB)
	minVideoCompressBytes = 2 * 1024 * 1024 // Skip already-small videos (<2 MB)
	minSavingsRatio       = 0.95        // Require at least 5% size reduction to adopt compressed output
	maxInMemoryImageBytes = 64 * 1024 * 1024
)

// Result describes the outcome of attempting to compress an image or video before upload.
type Result struct {
	Data           []byte // Populated for in-memory compressed images
	TempPath       string // Populated for compressed video files stored in a temporary directory
	TempDir        string // Temporary directory owning TempPath (removed by Cleanup)
	Filename       string // Updated filename (e.g. .heic/.png -> .jpg, .mov -> .mp4)
	MediaType      string // Updated MIME type
	OriginalSize   int64
	CompressedSize int64
	Compressed     bool
}

// Cleanup removes any temporary files created during compression.
func (r *Result) Cleanup() {
	if r == nil {
		return
	}
	if r.TempDir != "" {
		_ = os.RemoveAll(r.TempDir)
		r.TempDir = ""
		r.TempPath = ""
		return
	}
	if r.TempPath != "" {
		_ = os.Remove(r.TempPath)
		r.TempPath = ""
	}
}

// FormatBytes formats a byte count into a compact human-readable label (e.g. "4.2 MB", "380 KB").
func FormatBytes(n int64) string {
	switch {
	case n >= 1024*1024*1024:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	case n >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	case n >= 1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// CompressFile compresses a local image or video file using built-in sensible defaults.
// Unsupported files, already-small files, or failures transparently return Compressed=false
// so callers always fall back to uploading the original file untouched.
func CompressFile(ctx context.Context, filePath string) Result {
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return Result{Filename: filepath.Base(filePath)}
	}
	origSize := info.Size()
	filename := filepath.Base(filePath)
	ext := strings.ToLower(filepath.Ext(filename))
	mediaType := detectMediaType(filename, "")

	res := Result{
		Filename:       filename,
		MediaType:      mediaType,
		OriginalSize:   origSize,
		CompressedSize: origSize,
	}

	if isHEIC(ext, mediaType) {
		if origSize < minImageCompressBytes {
			return res
		}
		return compressHEICFile(ctx, filePath, filename, origSize)
	}

	if isCompressibleImage(ext, mediaType) {
		if origSize < minImageCompressBytes || origSize > maxInMemoryImageBytes {
			return res
		}
		data, err := os.ReadFile(filePath)
		if err != nil {
			return res
		}
		return CompressBytes(ctx, filename, mediaType, data)
	}

	if isCompressibleVideo(ext, mediaType) {
		if origSize < minVideoCompressBytes {
			return res
		}
		return compressVideoFile(ctx, filePath, filename, origSize)
	}

	return res
}

// CompressBytes compresses in-memory image bytes (such as clipboard screenshots or local image files).
// Returns Compressed=false if the format is unsupported or compression does not save >= 5%.
func CompressBytes(ctx context.Context, filename, mediaType string, data []byte) Result {
	origSize := int64(len(data))
	mt := detectMediaType(filename, mediaType)
	ext := strings.ToLower(filepath.Ext(filename))

	res := Result{
		Filename:       filename,
		MediaType:      mt,
		OriginalSize:   origSize,
		CompressedSize: origSize,
	}
	if origSize < minImageCompressBytes {
		return res
	}
	if ctx != nil && ctx.Err() != nil {
		return res
	}

	// HEIC bytes on macOS: route through temp file + sips.
	if isHEIC(ext, mt) {
		tmpDir, err := os.MkdirTemp("", "rememos-heic-*")
		if err != nil {
			return res
		}
		defer os.RemoveAll(tmpDir)
		inPath := filepath.Join(tmpDir, "input.heic")
		if err := os.WriteFile(inPath, data, 0o600); err != nil {
			return res
		}
		return compressHEICFile(ctx, inPath, filename, origSize)
	}

	if !isCompressibleImage(ext, mt) {
		return res
	}

	orient := 1
	if isJPEG(ext, mt) || bytes.HasPrefix(data, []byte{0xFF, 0xD8}) {
		orient = readJPEGOrientation(data)
	}

	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return res
	}
	format = strings.ToLower(format)
	if format != "jpeg" && format != "png" {
		return res
	}

	if orient > 1 {
		img = applyOrientation(img, orient)
	}

	scaled := downscaleIfNeeded(img, DefaultImageMaxEdge)

	// Decide output format:
	// - Transparent PNG: keep PNG (with BestCompression) so alpha channel is preserved.
	// - JPEG or opaque PNG (e.g., screenshots/photos): encode as JPEG quality 82.
	if format == "png" && !isImageOpaque(scaled) {
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, scaled); err != nil {
			return res
		}
		out := buf.Bytes()
		if float64(len(out)) < float64(origSize)*minSavingsRatio {
			res.Data = out
			res.Filename = ensureExt(filename, ".png")
			res.MediaType = "image/png"
			res.CompressedSize = int64(len(out))
			res.Compressed = true
		}
		return res
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: DefaultJPEGQuality}); err != nil {
		return res
	}
	out := buf.Bytes()
	if float64(len(out)) < float64(origSize)*minSavingsRatio {
		res.Data = out
		res.Filename = replaceExt(filename, ".jpg", "image.jpg")
		res.MediaType = "image/jpeg"
		res.CompressedSize = int64(len(out))
		res.Compressed = true
	}
	return res
}

func compressHEICFile(ctx context.Context, filePath, filename string, origSize int64) Result {
	res := Result{
		Filename:       filename,
		MediaType:      "image/heic",
		OriginalSize:   origSize,
		CompressedSize: origSize,
	}
	if runtime.GOOS != "darwin" {
		return res
	}
	sipsPath, err := exec.LookPath("sips")
	if err != nil {
		return res
	}
	tmpDir, err := os.MkdirTemp("", "rememos-img-*")
	if err != nil {
		return res
	}
	defer os.RemoveAll(tmpDir)

	outPath := filepath.Join(tmpDir, "out.jpg")
	cctx, cancel := withDefaultTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		cctx,
		sipsPath,
		"-s", "format", "jpeg",
		"-s", "formatOptions", fmt.Sprintf("%d", DefaultJPEGQuality),
		"-Z", fmt.Sprintf("%d", DefaultImageMaxEdge),
		filePath,
		"--out", outPath,
	)
	if err := cmd.Run(); err != nil {
		return res
	}
	out, err := os.ReadFile(outPath)
	if err != nil || len(out) == 0 {
		return res
	}
	if int64(len(out)) < origSize {
		res.Data = out
		res.Filename = replaceExt(filename, ".jpg", "photo.jpg")
		res.MediaType = "image/jpeg"
		res.CompressedSize = int64(len(out))
		res.Compressed = true
	}
	return res
}

func compressVideoFile(ctx context.Context, filePath, filename string, origSize int64) Result {
	res := Result{
		Filename:       filename,
		MediaType:      detectMediaType(filename, ""),
		OriginalSize:   origSize,
		CompressedSize: origSize,
	}

	tmpDir, err := os.MkdirTemp("", "rememos-vid-*")
	if err != nil {
		return res
	}
	outName := replaceExt(filename, ".mp4", "video.mp4")
	outPath := filepath.Join(tmpDir, outName)

	cctx, cancel := withDefaultTimeout(ctx, 180*time.Second)
	defer cancel()

	var ok bool
	if ffmpegPath, err := exec.LookPath("ffmpeg"); err == nil {
		cmd := exec.CommandContext(
			cctx,
			ffmpegPath,
			"-y",
			"-i", filePath,
			"-vf", "scale='min(1920,iw)':'min(1080,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2",
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-crf", "23",
			"-pix_fmt", "yuv420p",
			"-c:a", "aac",
			"-b:a", "160k",
			"-movflags", "+faststart",
			outPath,
		)
		if err := cmd.Run(); err == nil {
			ok = true
		}
	} else if runtime.GOOS == "darwin" {
		if avcPath, err := exec.LookPath("avconvert"); err == nil {
			cmd := exec.CommandContext(
				cctx,
				avcPath,
				"--source", filePath,
				"--output", outPath,
				"--preset", "Preset1920x1080",
				"--replace",
			)
			if err := cmd.Run(); err == nil {
				ok = true
			}
		}
	}

	if !ok {
		_ = os.RemoveAll(tmpDir)
		return res
	}

	info, err := os.Stat(outPath)
	if err != nil || info.Size() <= 0 || float64(info.Size()) >= float64(origSize)*minSavingsRatio {
		_ = os.RemoveAll(tmpDir)
		return res
	}

	res.TempDir = tmpDir
	res.TempPath = outPath
	res.Filename = outName
	res.MediaType = "video/mp4"
	res.CompressedSize = info.Size()
	res.Compressed = true
	return res
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return context.WithTimeout(context.Background(), d)
	}
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}

func detectMediaType(filename, explicit string) string {
	if mt := strings.ToLower(strings.TrimSpace(explicit)); mt != "" {
		if semi := strings.IndexByte(mt, ';'); semi >= 0 {
			mt = strings.TrimSpace(mt[:semi])
		}
		return mt
	}
	if ext := strings.ToLower(filepath.Ext(filename)); ext != "" {
		switch ext {
		case ".heic":
			return "image/heic"
		case ".heif":
			return "image/heif"
		case ".mov":
			return "video/quicktime"
		case ".mp4", ".m4v":
			return "video/mp4"
		case ".mkv":
			return "video/x-matroska"
		case ".webm":
			return "video/webm"
		case ".avi":
			return "video/x-msvideo"
		}
		if mt := mime.TypeByExtension(ext); mt != "" {
			if semi := strings.IndexByte(mt, ';'); semi >= 0 {
				mt = strings.TrimSpace(mt[:semi])
			}
			return strings.ToLower(mt)
		}
	}
	return ""
}

func isJPEG(ext, mt string) bool {
	return ext == ".jpg" || ext == ".jpeg" || mt == "image/jpeg" || mt == "image/jpg"
}

func isHEIC(ext, mt string) bool {
	return ext == ".heic" || ext == ".heif" || mt == "image/heic" || mt == "image/heif"
}

func isCompressibleImage(ext, mt string) bool {
	if isJPEG(ext, mt) {
		return true
	}
	if ext == ".png" || mt == "image/png" {
		return true
	}
	return false
}

func isCompressibleVideo(ext, mt string) bool {
	switch ext {
	case ".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi":
		return true
	}
	return strings.HasPrefix(mt, "video/")
}

func replaceExt(filename, newExt, fallback string) string {
	name := strings.TrimSpace(filename)
	if name == "" {
		return fallback
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		return fallback
	}
	return base + newExt
}

func ensureExt(filename, ext string) string {
	name := strings.TrimSpace(filename)
	if name == "" {
		return "image" + ext
	}
	if filepath.Ext(name) == "" {
		return name + ext
	}
	return name
}

func downscaleIfNeeded(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxEdge && h <= maxEdge {
		return src
	}
	var newW, newH int
	if w >= h {
		newW = maxEdge
		newH = int(float64(h) * float64(maxEdge) / float64(w))
	} else {
		newH = maxEdge
		newW = int(float64(w) * float64(maxEdge) / float64(h))
	}
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, newW, newH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}

func isImageOpaque(img image.Image) bool {
	type opaquer interface {
		Opaque() bool
	}
	if o, ok := img.(opaquer); ok {
		return o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a < 0xffff {
				return false
			}
		}
	}
	return true
}

// readJPEGOrientation extracts EXIF Orientation tag (0x0112, values 1..8) from a JPEG stream.
// Returns 1 (normal) when absent or malformed.
func readJPEGOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			return 1
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			return 1
		}
		marker := data[pos]
		pos++
		// SOS (0xDA) or EOI (0xD9) ends metadata headers.
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		// Standalone markers without length payload.
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if pos+2 > len(data) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			return 1
		}
		segData := data[pos+2 : pos+segLen]
		if marker == 0xE1 && len(segData) >= 14 && bytes.Equal(segData[:6], []byte("Exif\x00\x00")) {
			if o := parseTIFFOrientation(segData[6:]); o >= 1 && o <= 8 {
				return o
			}
		}
		pos += segLen
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 0x002A {
		return 1
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < 8 || ifdOff+2 > len(tiff) {
		return 1
	}
	numEntries := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	entryPos := ifdOff + 2
	for i := 0; i < numEntries; i++ {
		if entryPos+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[entryPos : entryPos+2])
		typ := bo.Uint16(tiff[entryPos+2 : entryPos+4])
		count := bo.Uint32(tiff[entryPos+4 : entryPos+8])
		if tag == 0x0112 && typ == 3 && count == 1 {
			val := int(bo.Uint16(tiff[entryPos+8 : entryPos+10]))
			if val >= 1 && val <= 8 {
				return val
			}
			return 1
		}
		entryPos += 12
	}
	return 1
}

// applyOrientation transforms an image according to EXIF Orientation (2..8).
func applyOrientation(src image.Image, orient int) image.Image {
	if orient <= 1 || orient > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	// Convert to NRGBA once for fast direct byte-slice indexing.
	var nrgba *image.NRGBA
	if existing, ok := src.(*image.NRGBA); ok && b.Min.X == 0 && b.Min.Y == 0 {
		nrgba = existing
	} else {
		nrgba = image.NewNRGBA(image.Rect(0, 0, w, h))
		xdraw.Copy(nrgba, image.Point{}, src, b, xdraw.Src, nil)
	}

	var dstW, dstH int
	if orient >= 5 {
		dstW, dstH = h, w
	} else {
		dstW, dstH = w, h
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	for y := 0; y < h; y++ {
		srcRow := y * nrgba.Stride
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orient {
			case 2: // Flip horizontal
				dx, dy = w-1-x, y
			case 3: // Rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // Flip vertical
				dx, dy = x, h-1-y
			case 5: // Transpose
				dx, dy = y, x
			case 6: // Rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // Transverse
				dx, dy = h-1-y, w-1-x
			case 8: // Rotate 270 CW (90 CCW)
				dx, dy = y, w-1-x
			}
			si := srcRow + x*4
			di := dy*dst.Stride + dx*4
			copy(dst.Pix[di:di+4], nrgba.Pix[si:si+4])
		}
	}
	return dst
}
