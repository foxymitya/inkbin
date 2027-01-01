package ogimage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	CardWidth  = 1200
	CardHeight = 630
)

// Card holds the text rendered onto an OpenGraph preview image.
type Card struct {
	Slug      string
	Title     string
	BlogTitle string
	Meta      string // e.g. date + reading time
}

// Generator renders 1200x630 OpenGraph PNG cards in pure Go and caches them on disk.
type Generator struct {
	cacheDir    string
	boldFont    *opentype.Font
	regularFont *opentype.Font
	mu          sync.Mutex
}

// NewGenerator loads embedded TTF fonts and configures the disk cache directory.
func NewGenerator(fontsFS fs.FS, cacheDir string) (*Generator, error) {
	boldBytes, err := fs.ReadFile(fontsFS, "PTSans-Bold.ttf")
	if err != nil {
		return nil, fmt.Errorf("read bold font: %w", err)
	}
	regBytes, err := fs.ReadFile(fontsFS, "PTSans-Regular.ttf")
	if err != nil {
		return nil, fmt.Errorf("read regular font: %w", err)
	}

	boldF, err := opentype.Parse(boldBytes)
	if err != nil {
		return nil, fmt.Errorf("parse bold font: %w", err)
	}
	regF, err := opentype.Parse(regBytes)
	if err != nil {
		return nil, fmt.Errorf("parse regular font: %w", err)
	}

	return &Generator{
		cacheDir:    cacheDir,
		boldFont:    boldF,
		regularFont: regF,
	}, nil
}

// RenderOrCached returns the PNG bytes for card, reading from disk cache when fresh
// or generating and caching a new PNG image.
func (g *Generator) RenderOrCached(c Card) ([]byte, error) {
	key := cacheKey(c)
	cachePath := filepath.Join(g.cacheDir, key+".png")

	if g.cacheDir != "" {
		if data, err := os.ReadFile(cachePath); err == nil && len(data) > 0 {
			return data, nil
		}
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	// Double-check after acquiring lock.
	if g.cacheDir != "" {
		if data, err := os.ReadFile(cachePath); err == nil && len(data) > 0 {
			return data, nil
		}
	}

	pngBytes, err := g.renderPNG(c)
	if err != nil {
		return nil, err
	}

	if g.cacheDir != "" {
		if err := os.MkdirAll(g.cacheDir, 0o755); err == nil {
			// Write atomically via temp file + rename so concurrent readers never see partial PNGs.
			if tmp, err := os.CreateTemp(g.cacheDir, "og-*.tmp"); err == nil {
				tmpName := tmp.Name()
				_, wErr := tmp.Write(pngBytes)
				cErr := tmp.Close()
				if wErr == nil && cErr == nil {
					if rErr := os.Rename(tmpName, cachePath); rErr != nil {
						_ = os.Remove(tmpName)
					}
				} else {
					_ = os.Remove(tmpName)
				}
			}
		}
	}
	return pngBytes, nil
}

func cacheKey(c Card) string {
	h := sha256.Sum256([]byte(c.Slug + "\x00" + c.Title + "\x00" + c.BlogTitle + "\x00" + c.Meta))
	return hex.EncodeToString(h[:12])
}

func (g *Generator) renderPNG(c Card) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, CardWidth, CardHeight))

	// Subtle dark editorial gradient background (#14161D -> #1B2030)
	for y := 0; y < CardHeight; y++ {
		t := float64(y) / float64(CardHeight)
		col := color.RGBA{
			R: uint8(20 + t*8),
			G: uint8(22 + t*10),
			B: uint8(29 + t*19),
			A: 255,
		}
		for x := 0; x < CardWidth; x++ {
			img.SetRGBA(x, y, col)
		}
	}

	// Top Inkbin blue-to-teal gradient accent bar (10px tall)
	for x := 0; x < CardWidth; x++ {
		t := float64(x) / float64(CardWidth)
		col := color.RGBA{
			R: uint8(34 + (22-34)*t),
			G: uint8(91 + (186-91)*t),
			B: uint8(255 + (170-255)*t),
			A: 255,
		}
		for y := 0; y < 10; y++ {
			img.SetRGBA(x, y, col)
		}
	}

	// Subtle bottom separator line
	sepCol := color.RGBA{R: 46, G: 52, B: 68, A: 255}
	draw.Draw(img, image.Rect(88, 505, CardWidth-88, 507), &image.Uniform{sepCol}, image.Point{}, draw.Src)

	titleFace, err := opentype.NewFace(g.boldFont, &opentype.FaceOptions{
		Size:    60,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, fmt.Errorf("create title face: %w", err)
	}
	defer titleFace.Close()

	brandFace, err := opentype.NewFace(g.boldFont, &opentype.FaceOptions{
		Size:    32,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, fmt.Errorf("create brand face: %w", err)
	}
	defer brandFace.Close()

	metaFace, err := opentype.NewFace(g.regularFont, &opentype.FaceOptions{
		Size:    26,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, fmt.Errorf("create meta face: %w", err)
	}
	defer metaFace.Close()

	// Word-wrap post title up to 4 lines within 1024px width
	title := strings.TrimSpace(c.Title)
	if title == "" {
		title = c.BlogTitle
	}
	lines := wrapText(titleFace, title, CardWidth-176, 4)

	// Vertically center title block inside the upper canvas (y: 90..470)
	lineHeight := 76
	totalH := len(lines) * lineHeight
	startY := 90 + (380-totalH)/2 + 54

	white := color.RGBA{R: 245, G: 246, B: 250, A: 255}
	accent := color.RGBA{R: 88, G: 196, B: 214, A: 255}
	muted := color.RGBA{R: 158, G: 166, B: 184, A: 255}

	for i, line := range lines {
		drawString(img, titleFace, white, 88, startY+i*lineHeight, line)
	}

	// Footer: Blog title on the left, Meta (date / reading time) on the right
	brand := strings.TrimSpace(c.BlogTitle)
	if brand == "" {
		brand = "Inkbin"
	}
	drawString(img, brandFace, accent, 88, 566, brand)

	if meta := strings.TrimSpace(c.Meta); meta != "" {
		metaW := font.MeasureString(metaFace, meta).Round()
		drawString(img, metaFace, muted, CardWidth-88-metaW, 564, meta)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode og png: %w", err)
	}
	return buf.Bytes(), nil
}

func drawString(dst draw.Image, face font.Face, col color.Color, x, y int, s string) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(s)
}

func wrapText(face font.Face, text string, maxWidth, maxLines int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := words[0]

	for _, w := range words[1:] {
		candidate := cur + " " + w
		if font.MeasureString(face, candidate).Round() <= maxWidth {
			cur = candidate
			continue
		}
		lines = append(lines, cur)
		cur = w
		if len(lines) == maxLines-1 {
			break
		}
	}

	// If remaining words exist on the last line, join and truncate with ellipsis if needed.
	if len(lines) == maxLines-1 {
		usedWords := 0
		for _, l := range lines {
			usedWords += len(strings.Fields(l))
		}
		rest := strings.Join(words[usedWords:], " ")
		if font.MeasureString(face, rest).Round() > maxWidth {
			runes := []rune(rest)
			for len(runes) > 1 && font.MeasureString(face, string(runes)+"…").Round() > maxWidth {
				runes = runes[:len(runes)-1]
			}
			rest = strings.TrimSpace(string(runes)) + "…"
		}
		lines = append(lines, rest)
	} else {
		lines = append(lines, cur)
	}
	return lines
}
