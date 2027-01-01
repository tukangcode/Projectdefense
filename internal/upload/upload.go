package upload

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register WEBP decoder
)

const (
	// MaxSize is the largest accepted upload (before re-encoding).
	MaxSize = 2 * 1024 * 1024
	// MaxDimension is the longest edge kept after downscaling.
	MaxDimension = 1600
	// MaxInputDimension and MaxInputPixels guard against image decompression
	// bombs that fit in 2MB compressed but expand to gigabytes of RGBA RAM.
	MaxInputDimension = 10000
	MaxInputPixels    = 40_000_000
	jpegQuality       = 85
)

var allowed = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// SaveImage validates, downscales and re-encodes an uploaded image, then writes
// it to uploadDir. Re-encoding strips EXIF (including GPS) and keeps files small
// on a 2GB VPS. Returns the path relative to the web root ("uploads/xxx.jpg").
func SaveImage(fileHeader *multipart.FileHeader, uploadDir string) (relPath string, err error) {
	if fileHeader == nil {
		return "", nil
	}
	if fileHeader.Size > MaxSize {
		return "", fmt.Errorf("file terlalu besar (maks 2MB)")
	}

	src, err := fileHeader.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()

	raw, err := io.ReadAll(io.LimitReader(src, MaxSize+1))
	if err != nil {
		return "", err
	}
	if len(raw) > MaxSize {
		return "", fmt.Errorf("file terlalu besar (maks 2MB)")
	}

	return SaveImageBytes(raw, uploadDir)
}

// SaveImageBytes is the same pipeline for images that do not arrive as a
// multipart upload — Telegram downloads, imports, fixtures. The bytes are
// equally untrusted: the type is sniffed, the image is decoded, and the output
// is always a freshly encoded file, never the original bytes.
func SaveImageBytes(raw []byte, uploadDir string) (relPath string, err error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("gambar kosong")
	}
	if len(raw) > MaxSize {
		return "", fmt.Errorf("file terlalu besar (maks 2MB)")
	}

	mime := http.DetectContentType(raw)
	if _, ok := allowed[mime]; !ok {
		return "", fmt.Errorf("format tidak diizinkan (JPG/PNG/WEBP)")
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("gambar tidak bisa dibaca: %v", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > MaxInputDimension || cfg.Height > MaxInputDimension ||
		int64(cfg.Width)*int64(cfg.Height) > MaxInputPixels {
		return "", fmt.Errorf("dimensi gambar terlalu besar (maks %dx%d)", MaxInputDimension, MaxInputDimension)
	}

	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("gambar tidak bisa dibaca: %v", err)
	}

	img = fit(img, MaxDimension)

	// Keep PNG only when it actually carries transparency (logos, cut-outs);
	// everything else becomes JPEG.
	keepPNG := format == "png" && !isOpaque(img)

	var out bytes.Buffer
	ext := ".jpg"
	if keepPNG {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&out, img); err != nil {
			return "", err
		}
		ext = ".png"
	} else {
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return "", err
		}
	}

	if out.Len() > MaxSize {
		if ext == ".jpg" {
			out.Reset()
			if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 70}); err != nil {
				return "", err
			}
		}
		if out.Len() > MaxSize {
			return "", fmt.Errorf("gambar masih terlalu besar setelah dikompresi (maks 2MB)")
		}
	}

	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		return "", err
	}

	name := strings.ReplaceAll(uuid.New().String(), "-", "")[:16] + "_" + fmt.Sprintf("%d", time.Now().Unix()) + ext
	dstPath := filepath.Join(uploadDir, name)
	if err := os.WriteFile(dstPath, out.Bytes(), 0o644); err != nil {
		return "", err
	}
	return "uploads/" + name, nil
}

// fit downscales img so its longest edge is at most max. Smaller images are
// returned untouched.
func fit(img image.Image, max int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		return img
	}
	nw, nh := w, h
	if w >= h {
		nw = max
		nh = h * max / w
	} else {
		nh = max
		nw = w * max / h
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

// isOpaque samples pixels and reports whether the image is fully opaque.
func isOpaque(img image.Image) bool {
	b := img.Bounds()
	step := 3
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			if _, _, _, a := img.At(x, y).RGBA(); a < 0xffff {
				return false
			}
		}
	}
	return true
}

func DeleteIfExists(uploadDir, relPath string) {
	if relPath == "" {
		return
	}
	base := filepath.Base(relPath)
	_ = os.Remove(filepath.Join(uploadDir, base))
}
