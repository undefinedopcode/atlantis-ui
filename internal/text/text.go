// Package text draws text on the CPU: OpenType fonts rasterized with
// x/image's opentype, glyphs cached at four horizontal subpixel
// positions, kerning, and word wrapping. There is no shaping (no
// ligatures, no complex scripts) and no font fallback yet.
//
// Light text on dark backgrounds is thickened a little, as zeropoint does,
// since blending in sRGB thins it.
package text

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Font is a parsed font file, from which faces of any size are made.
type Font struct {
	otf   *opentype.Font
	mu    sync.Mutex
	faces map[float32]*Face
}

// Parse reads a TrueType or OpenType font.
func Parse(data []byte) (*Font, error) {
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return &Font{otf: f, faces: map[float32]*Face{}}, nil
}

// Load reads a font file.
func Load(path string) (*Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func builtin(data []byte) func() *Font {
	return sync.OnceValue(func() *Font {
		f, err := Parse(data)
		if err != nil {
			panic(err) // the Go fonts are known good
		}
		return f
	})
}

// The Go fonts, always available.
var (
	GoRegular = builtin(goregular.TTF)
	GoBold    = builtin(gobold.TTF)
	GoMono    = builtin(gomono.TTF)
)

// Match finds a system font by fontconfig pattern ("sans-serif",
// "monospace:bold", "Inter"), with fc-match.
func Match(pattern string) (*Font, error) {
	out, err := exec.Command("fc-match", "-f", "%{file}", pattern).Output()
	if err != nil {
		return nil, fmt.Errorf("text: fc-match %s: %w", pattern, err)
	}
	path := string(bytes.TrimSpace(out))
	if path == "" {
		return nil, fmt.Errorf("text: no font matches %q", pattern)
	}
	return Load(path)
}

// Face is a font at a size in pixels. It isn't safe for concurrent use.
type Face struct {
	face   font.Face
	size   float32
	glyphs map[glyphKey]*glyph

	// Ascent and Descent are the font's extent above and below the
	// baseline; LineHeight is the distance between baselines.
	Ascent, Descent, LineHeight float32
}

type glyphKey struct {
	r   rune
	sub uint8 // quarter pixels right of the dot
}

type glyph struct {
	mask *image.Alpha // nil for nothing to draw (a space)
	at   image.Point  // the mask's top left, from the dot
	adv  fixed.Int26_6
}

// Face gives the font at size pixels, made once per size.
func (f *Font) Face(size float32) *Face {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fc, ok := f.faces[size]; ok {
		return fc
	}
	ff, err := opentype.NewFace(f.otf, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err) // only for a bad size
	}
	m := ff.Metrics()
	fc := &Face{face: ff, size: size, glyphs: map[glyphKey]*glyph{},
		Ascent: fx(m.Ascent), Descent: fx(m.Descent), LineHeight: fx(m.Height)}
	f.faces[size] = fc
	return fc
}

func fx(v fixed.Int26_6) float32 { return float32(v) / 64 }

// Size is the face's size in pixels.
func (f *Face) Size() float32 { return f.size }

func (f *Face) glyph(r rune, sub uint8) *glyph {
	k := glyphKey{r, sub}
	if g, ok := f.glyphs[k]; ok {
		return g
	}
	g := &glyph{}
	dot := fixed.Point26_6{X: fixed.Int26_6(sub) * 16}
	dr, mask, mp, adv, ok := f.face.Glyph(dot, r)
	if !ok && r != unicode.ReplacementChar {
		g2 := *f.glyph(unicode.ReplacementChar, sub)
		f.glyphs[k] = &g2
		return &g2
	}
	g.adv = adv
	if ok && !dr.Empty() {
		m := image.NewAlpha(image.Rect(0, 0, dr.Dx(), dr.Dy()))
		for y := 0; y < dr.Dy(); y++ {
			for x := 0; x < dr.Dx(); x++ {
				_, _, _, a := mask.At(mp.X+x, mp.Y+y).RGBA()
				m.Pix[y*m.Stride+x] = uint8(a >> 8)
			}
		}
		g.mask, g.at = m, dr.Min
	}
	f.glyphs[k] = g
	return g
}

// Advance is how far s moves the pen.
func (f *Face) Advance(s string) float32 {
	var x fixed.Int26_6
	prev := rune(-1)
	for _, r := range s {
		if prev >= 0 {
			x += f.face.Kern(prev, r)
		}
		x += f.glyph(r, 0).adv
		prev = r
	}
	return fx(x)
}

// Draw paints s with its baseline at y, starting at x, clipped to dst,
// and gives the x it ends at.
func (f *Face) Draw(dst *image.RGBA, x, y float32, s string, c color.RGBA) float32 {
	lut := coverageLUT(c)
	pen := fixed.Int26_6(math.Round(float64(x) * 64))
	base := int(math.Round(float64(y)))
	clip := dst.Bounds()
	prev := rune(-1)
	for _, r := range s {
		if prev >= 0 {
			pen += f.face.Kern(prev, r)
		}
		prev = r
		ix := int(pen >> 6)
		sub := uint8((pen&63 + 8) / 16)
		if sub == 4 {
			ix, sub = ix+1, 0
		}
		g := f.glyph(r, sub)
		pen += g.adv
		if g.mask == nil {
			continue
		}
		at := image.Pt(ix+g.at.X, base+g.at.Y)
		r := g.mask.Rect.Add(at).Intersect(clip)
		for py := r.Min.Y; py < r.Max.Y; py++ {
			mrow := g.mask.Pix[(py-at.Y)*g.mask.Stride:]
			off := dst.PixOffset(r.Min.X, py)
			for px := r.Min.X; px < r.Max.X; px, off = px+1, off+4 {
				a := lut[mrow[px-at.X]]
				if a == 0 {
					continue
				}
				p := dst.Pix[off : off+4]
				p[0] = uint8((uint32(p[0])*(255-a) + uint32(c.R)*a + 127) / 255)
				p[1] = uint8((uint32(p[1])*(255-a) + uint32(c.G)*a + 127) / 255)
				p[2] = uint8((uint32(p[2])*(255-a) + uint32(c.B)*a + 127) / 255)
				p[3] = 255
			}
		}
	}
	return fx(pen)
}

// coverageLUT maps glyph coverage to alpha for colour c: scaled by c's
// alpha, and raised to a power below 1 for light colours (0.6 for white).
func coverageLUT(c color.RGBA) *[256]uint32 {
	lum := (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
	exp := 1 - 0.4*lum
	var lut [256]uint32
	for i := range lut {
		lut[i] = uint32(math.Pow(float64(i)/255, exp)*float64(c.A) + 0.5)
	}
	return &lut
}

// Wrap breaks s into lines no wider than width: at newlines, then
// between words, and inside a word only when it alone is too wide.
// Width 0 or less only breaks at newlines.
func (f *Face) Wrap(s string, width float32) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		if width <= 0 {
			lines = append(lines, para)
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if f.Advance(try) <= width {
				line = try
				continue
			}
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			for f.Advance(word) > width && utf8.RuneCountInString(word) > 1 {
				cut := f.fit(word, width)
				lines = append(lines, word[:cut])
				word = word[cut:]
			}
			line = word
		}
		lines = append(lines, line)
	}
	return lines
}

// fit is how many bytes of s fit in width: at least one rune.
func (f *Face) fit(s string, width float32) int {
	n := 0
	for i, r := range s {
		end := i + utf8.RuneLen(r)
		if n > 0 && f.Advance(s[:end]) > width {
			break
		}
		n = end
	}
	return n
}

// Measure is the size of s wrapped to width (see Wrap).
func (f *Face) Measure(s string, width float32) (w, h float32) {
	lines := f.Wrap(s, width)
	for _, l := range lines {
		w = max(w, f.Advance(l))
	}
	return w, float32(len(lines)) * f.LineHeight
}

// DrawBox paints s wrapped to r's width, from r's top, clipped to dst
// and to r's bottom.
func (f *Face) DrawBox(dst *image.RGBA, x0, y0, x1, y1 float32, s string, c color.RGBA) {
	clip := image.Rect(int(math.Floor(float64(x0))), int(math.Floor(float64(y0))),
		int(math.Ceil(float64(x1))), int(math.Ceil(float64(y1)))).Intersect(dst.Bounds())
	if clip.Empty() {
		return
	}
	sub := dst.SubImage(clip).(*image.RGBA)
	y := y0 + f.Ascent
	for _, l := range f.Wrap(s, x1-x0) {
		if y-f.Ascent >= y1 {
			break
		}
		f.Draw(sub, x0, y, l, c)
		y += f.LineHeight
	}
}
