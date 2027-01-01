package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/webp"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 34, G: 91, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestProcessAndSaveResizeAndWebP(t *testing.T) {
	dir := t.TempDir()
	proc := NewProcessor(dir, 1<<20, 400)

	// 800x400 PNG should be resized to 400x200 WebP.
	raw := makeTestPNG(t, 800, 400)
	res, err := proc.ProcessAndSave(bytes.NewReader(raw), "photo.png")
	if err != nil {
		t.Fatalf("ProcessAndSave PNG: %v", err)
	}
	if res.Width != 400 || res.Height != 200 || res.MimeType != "image/webp" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.HasPrefix(res.URL, "/uploads/") || !strings.HasSuffix(res.StoragePath, ".webp") {
		t.Fatalf("unexpected paths: %+v", res)
	}

	// Verify saved file decodes as valid WebP with expected dimensions.
	saved, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(res.StoragePath)))
	if err != nil {
		t.Fatalf("read saved webp: %v", err)
	}
	decoded, err := webp.Decode(bytes.NewReader(saved))
	if err != nil {
		t.Fatalf("decode saved webp: %v", err)
	}
	if decoded.Bounds().Dx() != 400 || decoded.Bounds().Dy() != 200 {
		t.Fatalf("decoded bounds = %v, want 400x200", decoded.Bounds())
	}

	// JPEG should also convert cleanly without upscaling.
	rawJPG := makeTestJPEG(t, 120, 80)
	res2, err := proc.ProcessAndSave(bytes.NewReader(rawJPG), "small.jpg")
	if err != nil {
		t.Fatalf("ProcessAndSave JPEG: %v", err)
	}
	if res2.Width != 120 || res2.Height != 80 {
		t.Fatalf("expected no upscaling, got %dx%d", res2.Width, res2.Height)
	}

	// Delete file & reject traversal.
	if err := proc.DeleteFile("../escape.webp"); err == nil {
		t.Fatal("expected error for path traversal")
	}
	if err := proc.DeleteFile(res.StoragePath); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
}

func TestProcessAndSaveValidationErrors(t *testing.T) {
	proc := NewProcessor(t.TempDir(), 1024, 400)

	// Too large
	big := bytes.Repeat([]byte("a"), 2048)
	if _, err := proc.ProcessAndSave(bytes.NewReader(big), "big.png"); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}

	// Unsupported MIME (HTML/script)
	htmlPayload := []byte("<html><script>alert(1)</script></html>")
	if _, err := proc.ProcessAndSave(bytes.NewReader(htmlPayload), "evil.png"); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType, got %v", err)
	}

	// Corrupted PNG magic header
	corruptPNG := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01, 0x02}
	if _, err := proc.ProcessAndSave(bytes.NewReader(corruptPNG), "broken.png"); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage, got %v", err)
	}

	// B4: Decompression bomb (valid-CRC 20000x20000 PNG IHDR rejected before full decode)
	ihdr := []byte{
		'I', 'H', 'D', 'R',
		0x00, 0x00, 0x4e, 0x20, // width = 20000
		0x00, 0x00, 0x4e, 0x20, // height = 20000
		0x08, 0x02, 0x00, 0x00, 0x00,
	}
	var bombBuf bytes.Buffer
	bombBuf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	_ = binary.Write(&bombBuf, binary.BigEndian, uint32(13))
	bombBuf.Write(ihdr)
	_ = binary.Write(&bombBuf, binary.BigEndian, crc32.ChecksumIEEE(ihdr))
	if _, err := proc.ProcessAndSave(bytes.NewReader(bombBuf.Bytes()), "bomb.png"); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("expected ErrImageTooLarge for pixel bomb, got %v", err)
	}

	// B2: Filename sanitization strips quotes/parens/brackets
	if got := sanitizeFilename(`a')+alert(1)+('.png`); strings.ContainsAny(got, `'"\()[]`) {
		t.Fatalf("expected dangerous chars stripped from filename, got %q", got)
	}
}
