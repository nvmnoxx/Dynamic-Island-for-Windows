package gfx

// Obrazki o dowolnych proporcjach (np. z wiadomości Discorda), także animowane GIF-y. Dekodowanie biblioteką
// standardową (PNG, JPEG, GIF); klatki są od razu zmniejszane, żeby animacja nie zajmowała dużo pamięci.

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
)

// Picture: obraz albo animacja; klatki w NRGBA o rozmiarze W×H.
type Picture struct {
	Frames []*image.NRGBA
	Delays []int // ms na klatkę
	W, H   int
	total  int // długość całej animacji (ms)
}

const (
	maxFrames = 90
	maxPixels = 4096 * 4096
)

var errImage = errors.New("unsupported image")

// DecodePicture dekoduje PNG, JPEG albo GIF (z animacją) i zmniejsza go tak, żeby dłuższy bok miał najwyżej maxSide.
func DecodePicture(b []byte, maxSide int) (*Picture, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > maxPixels {
		return nil, errImage
	}
	if format == "gif" {
		return decodeGIF(b, maxSide)
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	f := shrink(m, maxSide)
	return &Picture{Frames: []*image.NRGBA{f}, Delays: []int{0}, W: f.Rect.Dx(), H: f.Rect.Dy()}, nil
}

// NewPicture: nieruchomy obraz zmniejszony tak, żeby dłuższy bok miał najwyżej maxSide.
func NewPicture(m image.Image, maxSide int) *Picture {
	if b := m.Bounds(); b.Dx() < 1 || b.Dy() < 1 {
		return nil
	}
	f := shrink(m, maxSide)
	return &Picture{Frames: []*image.NRGBA{f}, Delays: []int{0}, W: f.Rect.Dx(), H: f.Rect.Dy()}
}

// decodeGIF składa klatki GIF-a (z ich sposobem usuwania) w pełne obrazy.
func decodeGIF(b []byte, maxSide int) (*Picture, error) {
	g, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if len(g.Image) == 0 {
		return nil, errImage
	}
	W, H := g.Config.Width, g.Config.Height
	if W < 1 || H < 1 {
		W, H = g.Image[0].Rect.Dx(), g.Image[0].Rect.Dy()
	}
	if W*H > maxPixels {
		return nil, errImage
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, W, H))
	p := &Picture{}
	for i, fr := range g.Image {
		if i >= maxFrames {
			break
		}
		var prev *image.NRGBA
		disp := byte(0)
		if i < len(g.Disposal) {
			disp = g.Disposal[i]
		}
		if disp == gif.DisposalPrevious {
			prev = image.NewNRGBA(canvas.Rect)
			copy(prev.Pix, canvas.Pix)
		}
		draw.Draw(canvas, fr.Rect, fr, fr.Rect.Min, draw.Over)
		f := shrink(canvas, maxSide)
		d := 100
		if i < len(g.Delay) && g.Delay[i] > 1 {
			d = g.Delay[i] * 10
		}
		p.Frames = append(p.Frames, f)
		p.Delays = append(p.Delays, d)
		p.total += d
		switch disp {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Rect, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, prev.Pix)
		}
	}
	p.W, p.H = p.Frames[0].Rect.Dx(), p.Frames[0].Rect.Dy()
	if len(p.Frames) == 1 {
		p.total = 0
	}
	return p, nil
}

// shrink: kopia obrazu zmniejszona tak, żeby dłuższy bok miał najwyżej maxSide (uśrednianie pikseli).
func shrink(m image.Image, maxSide int) *image.NRGBA {
	b := m.Bounds()
	w, h := b.Dx(), b.Dy()
	k := min(1, float64(maxSide)/float64(max(w, h)))
	dw, dh := max(1, int(float64(w)*k+.5)), max(1, int(float64(h)*k+.5))
	out := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy0, sy1 := y*h/dh, max((y+1)*h/dh, y*h/dh+1)
		for x := 0; x < dw; x++ {
			sx0, sx1 := x*w/dw, max((x+1)*w/dw, x*w/dw+1)
			var r, g, bl, a, c uint64
			stx, sty := max(1, (sx1-sx0)/3), max(1, (sy1-sy0)/3)
			for sy := sy0; sy < sy1; sy += sty {
				for sx := sx0; sx < sx1; sx += stx {
					R, G, B, A := m.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, a, c = r+uint64(R), g+uint64(G), bl+uint64(B), a+uint64(A), c+1
				}
			}
			if a == 0 {
				continue
			}
			i := out.PixOffset(x, y)
			out.Pix[i] = uint8(min(255, r*255/a))
			out.Pix[i+1] = uint8(min(255, g*255/a))
			out.Pix[i+2] = uint8(min(255, bl*255/a))
			out.Pix[i+3] = uint8(a / c >> 8)
		}
	}
	return out
}

// Animated: czy obraz ma więcej klatek.
func (p *Picture) Animated() bool { return p != nil && len(p.Frames) > 1 && p.total > 0 }

// frame: klatka na chwilę t (ms od dowolnego początku; animacja się zapętla).
func (p *Picture) frame(t int64) *image.NRGBA {
	if !p.Animated() {
		return p.Frames[0]
	}
	t %= int64(p.total)
	if t < 0 {
		t += int64(p.total)
	}
	for i, d := range p.Delays {
		if t < int64(d) {
			return p.Frames[i]
		}
		t -= int64(d)
	}
	return p.Frames[len(p.Frames)-1]
}

// Fit: wymiary obrazu wpisanego w prostokąt w×h z zachowaniem proporcji.
func (p *Picture) Fit(w, h float32) (float32, float32) {
	k := min(w/float32(p.W), h/float32(p.H))
	return float32(p.W) * k, float32(p.H) * k
}

// Picture rysuje obraz (klatkę na chwilę t) w prostokącie x, y, w, h z zaokrąglonymi rogami r.
// Skalowanie dwuliniowe w locie, bez pamięci podręcznej (obrazki są małe).
func (c *Canvas) Picture(p *Picture, t int64, x, y, w, h, r, alpha float32) {
	if p == nil || len(p.Frames) == 0 {
		return
	}
	m := p.frame(t)
	X0, Y0 := int(math.Round(float64(x*c.S+c.Ox))), int(math.Round(float64(y*c.S+c.Oy)))
	pw, ph := int(math.Round(float64(w*c.S))), int(math.Round(float64(h*c.S)))
	if pw < 1 || ph < 1 {
		return
	}
	sw, sh := m.Rect.Dx(), m.Rect.Dy()
	al := alpha * c.Alpha
	hx, hy := float32(pw)/2, float32(ph)/2
	for yy := 0; yy < ph; yy++ {
		Y := Y0 + yy
		if Y < 0 || Y >= c.H {
			continue
		}
		fy := min(max((float32(yy)+.5)*float32(sh)/float32(ph)-.5, 0), float32(sh-1))
		y0 := int(fy)
		y1, ty := min(y0+1, sh-1), fy-float32(y0)
		for xx := 0; xx < pw; xx++ {
			X := X0 + xx
			if X < 0 || X >= c.W {
				continue
			}
			v := Clamp01(.5 - SDRound(float32(xx)+.5-hx, float32(yy)+.5-hy, hx, hy, r*c.S))
			if v == 0 {
				continue
			}
			fx := min(max((float32(xx)+.5)*float32(sw)/float32(pw)-.5, 0), float32(sw-1))
			x0 := int(fx)
			x1, tx := min(x0+1, sw-1), fx-float32(x0)
			a, b := m.PixOffset(x0, y0), m.PixOffset(x1, y0)
			cc, d := m.PixOffset(x0, y1), m.PixOffset(x1, y1)
			var px [4]float32
			for i := 0; i < 4; i++ {
				u := float32(m.Pix[a+i])*(1-tx) + float32(m.Pix[b+i])*tx
				q := float32(m.Pix[cc+i])*(1-tx) + float32(m.Pix[d+i])*tx
				px[i] = u*(1-ty) + q*ty
			}
			if px[3] < 1 {
				continue
			}
			c.put(Y*c.W+X, RGB{uint8(px[0] + .5), uint8(px[1] + .5), uint8(px[2] + .5)}, uint32(px[3]*v*al))
		}
	}
}

// Inline: obrazki wstawiane w tekst w miejsce znaków z prywatnego obszaru Unicode (własne emotki Discorda).
// Measure i Text rezerwują dla nich miejsce jak dla jednego znaku i rysują obrazek na linii tekstu.
var Inline func(r rune) *Picture

// InlineBase: pierwszy znak zarezerwowany na obrazki w tekście (prywatny obszar Unicode, płaszczyzna 15).
const InlineBase = 0xF0000

// inlineRune: znak zarezerwowany na obrazek (sam obrazek może się jeszcze pobierać: wtedy nil).
func inlineRune(r rune) (*Picture, bool) {
	if r < InlineBase || r > InlineBase+0xFFF || Inline == nil {
		return nil, false
	}
	return Inline(r), true
}

// inlineW: szerokość obrazka w tekście danej wielkości.
func inlineW(size float32) float32 { return size * 1.3 }

// AnimNow: chwila (ms) dla animowanych obrazków w tekście; ustawia ją wyspa przed rysowaniem.
var AnimNow int64
