package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	DefaultMaxUploadBytes int64 = 10 << 20 // 10 MiB
	DefaultMaxWidth       int   = 1600
	MaxImageDimension     int   = 10000
	MaxImagePixels        int64 = 40_000_000 // 40 MP cap against decompression bombs
)

var (
	ErrFileTooLarge    = errors.New("file exceeds maximum allowed size")
	ErrUnsupportedType = errors.New("unsupported image format")
	ErrInvalidImage    = errors.New("invalid or corrupted image")
	ErrImageTooLarge   = errors.New("image dimensions exceed maximum allowed limits")
)

// Result describes a processed and stored WebP image.
type Result struct {
	Filename    string
	StoragePath string // relative path with forward slashes: YYYY/MM/<hash>.webp
	URL         string // public URL path: /uploads/YYYY/MM/<hash>.webp
	MimeType    string
	SizeBytes   int64
	Width       int
	Height      int
}

// Processor validates, resizes, converts to WebP (pure Go), and saves uploaded images.
type Processor struct {
	uploadsDir string
	maxBytes   int64
	maxWidth   int
	nowFn      func() time.Time
}

// NewProcessor constructs a media Processor storing WebP files under uploadsDir.
func NewProcessor(uploadsDir string, maxBytes int64, maxWidth int) *Processor {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxUploadBytes
	}
	if maxWidth <= 0 {
		maxWidth = DefaultMaxWidth
	}
	return &Processor{
		uploadsDir: uploadsDir,
		maxBytes:   maxBytes,
		maxWidth:   maxWidth,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// ProcessAndSave reads an image from r, validates its magic bytes, resizes if wider
// than maxWidth, encodes to WebP (stripping EXIF/polyglots), and writes to disk.
func (p *Processor) ProcessAndSave(r io.Reader, origFilename string) (Result, error) {
	limited := io.LimitReader(r, p.maxBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return Result{}, fmt.Errorf("read upload: %w", err)
	}
	if int64(len(raw)) > p.maxBytes {
		return Result{}, ErrFileTooLarge
	}
	if len(raw) == 0 {
		return Result{}, ErrInvalidImage
	}

	mimeType := http.DetectContentType(raw)
	switch mimeType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return Result{}, fmt.Errorf("%w: %s", ErrUnsupportedType, mimeType)
	}

	// Guard against decompression bombs (pixel flood OOM) before full decode.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension ||
		int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
		return Result{}, ErrImageTooLarge
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}

	resized := resizeIfNeeded(img, p.maxWidth)
	bounds := resized.Bounds()

	var webpBuf bytes.Buffer
	if err := nativewebp.Encode(&webpBuf, resized, nil); err != nil {
		return Result{}, fmt.Errorf("encode webp: %w", err)
	}

	webpBytes := webpBuf.Bytes()
	sum := sha256.Sum256(webpBytes)
	hashName := hex.EncodeToString(sum[:8]) + ".webp"

	now := p.nowFn()
	relDir := fmt.Sprintf("%04d/%02d", now.Year(), now.Month())
	relPath := relDir + "/" + hashName

	absDir := filepath.Join(p.uploadsDir, filepath.FromSlash(relDir))
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("create upload dir: %w", err)
	}
	absPath := filepath.Join(absDir, hashName)
	if err := os.WriteFile(absPath, webpBytes, 0o644); err != nil {
		return Result{}, fmt.Errorf("write webp file: %w", err)
	}

	cleanName := sanitizeFilename(origFilename)
	return Result{
		Filename:    cleanName,
		StoragePath: relPath,
		URL:         "/uploads/" + relPath,
		MimeType:    "image/webp",
		SizeBytes:   int64(len(webpBytes)),
		Width:       bounds.Dx(),
		Height:      bounds.Dy(),
	}, nil
}

// DeleteFile removes a stored upload by its relative storagePath safely.
func (p *Processor) DeleteFile(storagePath string) error {
	trimmed := strings.TrimSpace(storagePath)
	if trimmed == "" {
		return errors.New("invalid storage path")
	}
	clean := filepath.Clean(filepath.FromSlash(trimmed))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return errors.New("invalid storage path")
	}
	err := os.Remove(filepath.Join(p.uploadsDir, clean))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove media file: %w", err)
	}
	return nil
}

func resizeIfNeeded(src image.Image, maxWidth int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxWidth || w <= 0 || h <= 0 {
		return src
	}
	newW := maxWidth
	newH := int(float64(h) * (float64(newW) / float64(w)))
	if newH < 1 {
		newH = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range base {
		if r < 32 || r == 127 {
			continue
		}
		switch r {
		case '\'', '"', '\\', '`', '[', ']', '(', ')', '<', '>':
			continue
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" || cleaned == "." || cleaned == "/" {
		return "image.webp"
	}
	return cleaned
}
