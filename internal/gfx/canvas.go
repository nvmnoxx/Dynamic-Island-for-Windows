package gfx

// Programowe rysowanie: bufor BGRA (premultiplied), maska kształtu, tekst, ikony, obrazy.

import (
	"image"
	"math"
)

type RGB struct{ R, G, B uint8 }

type Canvas struct {
	W, H    int
	Pix     []byte  // BGRA premultiplied
	Mask    []uint8 // przycięcie do kształtu wyspy
	S       float32 // skala DPI
	Ox      float32 // przesunięcie układu (px)
	Oy      float32
	Alpha   float32   // krycie całej warstwy treści
	Back    *Backdrop // rozmyte tło pod wyspą
	Sx, Sy  int       // pozycja obrazu na ekranie
	ClipEnd int       // >0: nic nie rysuj od tego indeksu piksela w dół (treść strony nad paskiem stron)
}

// --- wypełnianie wielokątów z dokładnym pokryciem pikseli ---

type raster struct {
	w, h int
	a    []float32
}

func (r *raster) reset(w, h int) {
	r.w, r.h = w, h
	n := (w + 2) * (h + 1)
	if cap(r.a) < n {
		r.a = make([]float32, n)
	}
	r.a = r.a[:n]
	clear(r.a)
}

func (r *raster) line(p0, p1 pt) {
	if p0.y == p1.y {
		return
	}
	dir := float32(1)
	if p0.y > p1.y {
		dir = -1
		p0, p1 = p1, p0
	}
	dxdy := (p1.x - p0.x) / (p1.y - p0.y)
	x := p0.x
	if p0.y < 0 {
		x -= p0.y * dxdy
	}
	st := r.w + 2
	y0 := int(max(p0.y, 0))
	y1 := min(r.h, int(math.Ceil(float64(p1.y))))
	lim := float32(r.w)
	for y := y0; y < y1; y++ {
		ls := y * st
		dy := min(float32(y+1), p1.y) - max(float32(y), p0.y)
		if dy <= 0 {
			continue
		}
		xn := x + dxdy*dy
		d := dy * dir
		a, b := x, xn
		if a > b {
			a, b = b, a
		}
		a = min(max(a, 0), lim)
		b = min(max(b, 0), lim)
		af := float32(math.Floor(float64(a)))
		ai := int(af)
		bc := float32(math.Ceil(float64(b)))
		bi := int(bc)
		if bi <= ai+1 {
			xm := 0.5*(a+b) - af
			r.a[ls+ai] += d - d*xm
			r.a[ls+ai+1] += d * xm
		} else {
			s := 1 / (b - a)
			x0f := a - af
			a0 := 0.5 * s * (1 - x0f) * (1 - x0f)
			x1f := b - bc + 1
			am := 0.5 * s * x1f * x1f
			r.a[ls+ai] += d * a0
			if bi == ai+2 {
				r.a[ls+ai+1] += d * (1 - a0 - am)
			} else {
				a1 := s * (1.5 - x0f)
				r.a[ls+ai+1] += d * (a1 - a0)
				for xi := ai + 2; xi < bi-1; xi++ {
					r.a[ls+xi] += d * s
				}
				a2 := a1 + float32(bi-ai-3)*s
				r.a[ls+bi-1] += d * (1 - a2 - am)
			}
			r.a[ls+bi] += d * am
		}
		x = xn
	}
}

func (r *raster) finish() []uint8 {
	out := make([]uint8, r.w*r.h)
	for y := 0; y < r.h; y++ {
		var acc float32
		ls := y * (r.w + 2)
		for x := 0; x < r.w; x++ {
			acc += r.a[ls+x]
			v := acc
			if v < 0 {
				v = -v
			}
			if v > 1 {
				v = 1
			}
			out[y*r.w+x] = uint8(v*255 + 0.5)
		}
	}
	return out
}

var ras raster

type Sprite struct {
	x, y, w, h int
	a          []uint8
}

func fillPolys(polys [][]pt) *Sprite {
	x0, y0, x1, y1 := float32(1e9), float32(1e9), float32(-1e9), float32(-1e9)
	for _, c := range polys {
		for _, p := range c {
			x0, y0, x1, y1 = min(x0, p.x), min(y0, p.y), max(x1, p.x), max(y1, p.y)
		}
	}
	if x1 < x0 || x1-x0 > 4000 || y1-y0 > 4000 {
		return &Sprite{}
	}
	ix, iy := int(math.Floor(float64(x0))), int(math.Floor(float64(y0)))
	w, h := int(math.Ceil(float64(x1)))-ix+1, int(math.Ceil(float64(y1)))-iy+1
	ras.reset(w, h)
	for _, c := range polys {
		for i := range c {
			a, b := c[i], c[(i+1)%len(c)]
			ras.line(pt{a.x - float32(ix), a.y - float32(iy)}, pt{b.x - float32(ix), b.y - float32(iy)})
		}
	}
	return &Sprite{ix, iy, w, h, ras.finish()}
}

// --- mieszanie ---

func (c *Canvas) put(i int, col RGB, a uint32) {
	if c.ClipEnd > 0 && i >= c.ClipEnd {
		return
	}
	a = a * uint32(c.Mask[i]) / 255
	if a == 0 {
		return
	}
	o := i * 4
	p := c.Pix[o : o+4 : o+4]
	ia := 255 - a
	p[0] = uint8((uint32(col.B)*a + uint32(p[0])*ia + 127) / 255)
	p[1] = uint8((uint32(col.G)*a + uint32(p[1])*ia + 127) / 255)
	p[2] = uint8((uint32(col.R)*a + uint32(p[2])*ia + 127) / 255)
	p[3] = uint8((255*a + uint32(p[3])*ia + 127) / 255)
}

func (c *Canvas) blit(sp *Sprite, dx, dy int, col RGB, alpha float32) {
	al := uint32(alpha*c.Alpha*255 + 0.5)
	if al == 0 {
		return
	}
	for y := 0; y < sp.h; y++ {
		Y := y + sp.y + dy
		if Y < 0 || Y >= c.H {
			continue
		}
		for x := 0; x < sp.w; x++ {
			v := sp.a[y*sp.w+x]
			if v == 0 {
				continue
			}
			X := x + sp.x + dx
			if X < 0 || X >= c.W {
				continue
			}
			c.put(Y*c.W+X, col, uint32(v)*al/255)
		}
	}
}

func Clamp01(v float32) float32 { return min(max(v, 0), 1) }

func SDRound(px, py, hx, hy, r float32) float32 {
	if px < 0 {
		px = -px
	}
	if py < 0 {
		py = -py
	}
	qx, qy := px-hx+r, py-hy+r
	if qx <= 0 || qy <= 0 {
		return max(qx, qy) - r
	}
	return float32(math.Sqrt(float64(qx*qx+qy*qy))) - r
}

// rect rysuje zaokrąglony prostokąt we współrzędnych logicznych.
func (c *Canvas) Rect(x, y, w, h, r float32, col RGB, alpha float32) {
	x, y, w, h, r = x*c.S+c.Ox, y*c.S+c.Oy, w*c.S, h*c.S, r*c.S
	if w <= 0 || h <= 0 {
		return
	}
	r = min(r, w/2, h/2)
	al := alpha * c.Alpha * 255
	cx, cy := x+w/2, y+h/2
	for Y := max(0, int(y)-1); Y < min(c.H, int(y+h)+2); Y++ {
		for X := max(0, int(x)-1); X < min(c.W, int(x+w)+2); X++ {
			d := SDRound(float32(X)+.5-cx, float32(Y)+.5-cy, w/2, h/2, r)
			if d < .5 {
				c.put(Y*c.W+X, col, uint32(al*Clamp01(.5-d)))
			}
		}
	}
}

// fill zamalowuje całe płótno jednym kolorem (tło okna).
func (c *Canvas) Fill(col RGB) {
	for i := 0; i+3 < len(c.Pix); i += 4 {
		c.Pix[i], c.Pix[i+1], c.Pix[i+2], c.Pix[i+3] = col.B, col.G, col.R, 255
	}
}

func (c *Canvas) Circle(cx, cy, r float32, col RGB, alpha float32) {
	c.Rect(cx-r, cy-r, 2*r, 2*r, r, col, alpha)
}

// ring rysuje łuk postępu (frac 0..1) od godziny 12, zgodnie z zegarem.
func (c *Canvas) Ring(cx, cy, r, th, frac float32, col RGB, alpha float32) {
	frac = Clamp01(frac)
	if frac <= 0 {
		return
	}
	cx, cy, r, th = cx*c.S+c.Ox, cy*c.S+c.Oy, r*c.S, th*c.S/2
	end := float64(frac) * 2 * math.Pi
	ex, ey := float32(math.Sin(end))*r, -float32(math.Cos(end))*r
	al := alpha * c.Alpha * 255
	R := int(r+th) + 2
	for Y := max(0, int(cy)-R); Y < min(c.H, int(cy)+R); Y++ {
		for X := max(0, int(cx)-R); X < min(c.W, int(cx)+R); X++ {
			px, py := float32(X)+.5-cx, float32(Y)+.5-cy
			l := float32(math.Hypot(float64(px), float64(py)))
			d := float32(math.Abs(float64(l - r)))
			if d > th+1 {
				continue
			}
			if frac < 1 {
				a := math.Atan2(float64(px), float64(-py))
				if a < 0 {
					a += 2 * math.Pi
				}
				if a > end {
					d = min(float32(math.Hypot(float64(px), float64(py+r))), float32(math.Hypot(float64(px-ex), float64(py-ey))))
				}
			}
			if v := Clamp01(th - d + .5); v > 0 {
				c.put(Y*c.W+X, col, uint32(al*v))
			}
		}
	}
}

// vgrad rysuje pionowy gradient koloru: od krycia a0 u góry do a1 u dołu (łagodnie, z kwadratem).
func (c *Canvas) Vgrad(x, y, w, h float32, col RGB, a0, a1 float32) {
	x, y, w, h = x*c.S+c.Ox, y*c.S+c.Oy, w*c.S, h*c.S
	if w <= 0 || h <= 0 {
		return
	}
	for Y := max(0, int(y)); Y < min(c.H, int(y+h)); Y++ {
		t := Clamp01((float32(Y) + .5 - y) / h)
		al := uint32((a0 + (a1-a0)*t*t) * c.Alpha * 255)
		if al == 0 {
			continue
		}
		for X := max(0, int(x)); X < min(c.W, int(x+w)); X++ {
			c.put(Y*c.W+X, col, al)
		}
	}
}

// Kierunki gradientu tła (Look.Grad).
const (
	GradOff = iota
	GradVertical
	GradHorizontal
	GradDiagonal
)

// GradAt: położenie 0..1 w gradiencie dla punktu (u, v) liczonego w ułamkach prostokąta.
func GradAt(dir int, u, v float32) float32 {
	switch dir {
	case GradHorizontal:
		return Clamp01(u)
	case GradDiagonal:
		return Clamp01((u + v) / 2)
	}
	return Clamp01(v)
}

// Mix: kolor pomiędzy a i b.
func Mix(a, b RGB, t float32) RGB {
	f := func(x, y uint8) uint8 { return uint8(float32(x)*(1-t) + float32(y)*t + .5) }
	return RGB{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B)}
}

// GradRect: zaokrąglony prostokąt wypełniony gradientem od c0 do c1 (np. podgląd tła motywu).
func (c *Canvas) GradRect(x, y, w, h, r float32, c0, c1 RGB, dir int, alpha float32) {
	if dir == GradOff {
		c.Rect(x, y, w, h, r, c0, alpha)
		return
	}
	X0, Y0, W, H := x*c.S+c.Ox, y*c.S+c.Oy, w*c.S, h*c.S
	R := min(r*c.S, W/2, H/2)
	al := alpha * c.Alpha * 255
	for Y := max(0, int(Y0)); Y < min(c.H, int(Y0+H)+1); Y++ {
		for X := max(0, int(X0)); X < min(c.W, int(X0+W)+1); X++ {
			px, py := float32(X)+.5-X0, float32(Y)+.5-Y0
			v := Clamp01(.5 - SDRound(px-W/2, py-H/2, W/2, H/2, R))
			if v == 0 {
				continue
			}
			c.put(Y*c.W+X, Mix(c0, c1, GradAt(dir, px/W, py/H)), uint32(al*v))
		}
	}
}

// Line: odcinek o grubości w z zaokrąglonymi końcami (np. wskazówki zegara).
func (c *Canvas) Line(x0, y0, x1, y1, w float32, col RGB, alpha float32) {
	ax, ay, bx, by := x0*c.S+c.Ox, y0*c.S+c.Oy, x1*c.S+c.Ox, y1*c.S+c.Oy
	hw := w * c.S / 2
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	al := alpha * c.Alpha * 255
	for Y := max(0, int(min(ay, by)-hw)-1); Y < min(c.H, int(max(ay, by)+hw)+2); Y++ {
		for X := max(0, int(min(ax, bx)-hw)-1); X < min(c.W, int(max(ax, bx)+hw)+2); X++ {
			px, py := float32(X)+.5-ax, float32(Y)+.5-ay
			t := float32(0)
			if l2 > 0 {
				t = Clamp01((px*dx + py*dy) / l2)
			}
			ex, ey := px-dx*t, py-dy*t
			v := Clamp01(hw - float32(math.Sqrt(float64(ex*ex+ey*ey))) + .5)
			if v > 0 {
				c.put(Y*c.W+X, col, uint32(al*v))
			}
		}
	}
}

// pie rysuje wycinek koła od ułamka a do b obrotu (od godziny 12).
func (c *Canvas) Pie(cx, cy, r, a, b float32, col RGB) {
	cx, cy, r = cx*c.S+c.Ox, cy*c.S+c.Oy, r*c.S
	for Y := max(0, int(cy-r)-1); Y < min(c.H, int(cy+r)+2); Y++ {
		for X := max(0, int(cx-r)-1); X < min(c.W, int(cx+r)+2); X++ {
			px, py := float32(X)+.5-cx, float32(Y)+.5-cy
			t := float32(math.Atan2(float64(px), float64(-py)) / (2 * math.Pi))
			if t < 0 {
				t++
			}
			if v := Clamp01(r - float32(math.Hypot(float64(px), float64(py))) + .5); v > 0 && t >= a && t < b {
				c.put(Y*c.W+X, col, uint32(v*c.Alpha*255))
			}
		}
	}
}

// pic to obraz z gotowymi miniaturami w potrzebnych rozmiarach.
type Pic struct {
	src    *image.NRGBA
	scaled map[int]*image.NRGBA
	Accent RGB
}

func NewPic(m image.Image) *Pic {
	b := m.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return nil
	}
	// wycinamy środkowy kwadrat i ograniczamy rozmiar
	n := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-n)/2, b.Min.Y+(b.Dy()-n)/2
	k := min(n, 320)
	out := image.NewNRGBA(image.Rect(0, 0, k, k))
	boxScale(out, n, func(x, y int) (uint32, uint32, uint32, uint32) { return m.At(x0+x, y0+y).RGBA() })
	p := &Pic{src: out, scaled: map[int]*image.NRGBA{}}
	p.Accent = accentOf(out)
	return p
}

func boxScale(dst *image.NRGBA, n int, at func(x, y int) (uint32, uint32, uint32, uint32)) {
	k := dst.Rect.Dx()
	for y := 0; y < k; y++ {
		sy0, sy1 := y*n/k, max((y+1)*n/k, y*n/k+1)
		for x := 0; x < k; x++ {
			sx0, sx1 := x*n/k, max((x+1)*n/k, x*n/k+1)
			var r, g, b, a, c uint64
			stx, sty := max(1, (sx1-sx0)/4), max(1, (sy1-sy0)/4)
			for sy := sy0; sy < sy1 && sy < n; sy += sty {
				for sx := sx0; sx < sx1 && sx < n; sx += stx {
					R, G, B, A := at(sx, sy)
					r += uint64(R)
					g += uint64(G)
					b += uint64(B)
					a += uint64(A)
					c++
				}
			}
			if c == 0 || a == 0 {
				continue
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i] = uint8(min(255, r*255/a))
			dst.Pix[i+1] = uint8(min(255, g*255/a))
			dst.Pix[i+2] = uint8(min(255, b*255/a))
			dst.Pix[i+3] = uint8(a / c >> 8)
		}
	}
}

func (p *Pic) at(k int) *image.NRGBA {
	if m := p.scaled[k]; m != nil {
		return m
	}
	if len(p.scaled) > 12 {
		clear(p.scaled)
	}
	m := image.NewNRGBA(image.Rect(0, 0, k, k))
	n := p.src.Rect.Dx()
	if k >= n { // powiększenie: dwuliniowo
		for y := 0; y < k; y++ {
			for x := 0; x < k; x++ {
				fx := (float32(x)+.5)*float32(n)/float32(k) - .5
				fy := (float32(y)+.5)*float32(n)/float32(k) - .5
				fx, fy = min(max(fx, 0), float32(n-1)), min(max(fy, 0), float32(n-1))
				x0, y0 := int(fx), int(fy)
				x1, y1 := min(x0+1, n-1), min(y0+1, n-1)
				tx, ty := fx-float32(x0), fy-float32(y0)
				a, b := p.src.PixOffset(x0, y0), p.src.PixOffset(x1, y0)
				c, d := p.src.PixOffset(x0, y1), p.src.PixOffset(x1, y1)
				o := m.PixOffset(x, y)
				for i := 0; i < 4; i++ {
					u := float32(p.src.Pix[a+i])*(1-tx) + float32(p.src.Pix[b+i])*tx
					v := float32(p.src.Pix[c+i])*(1-tx) + float32(p.src.Pix[d+i])*tx
					m.Pix[o+i] = uint8(u*(1-ty) + v*ty + .5)
				}
			}
		}
	} else {
		boxScale(m, n, func(x, y int) (uint32, uint32, uint32, uint32) { return p.src.NRGBAAt(x, y).RGBA() })
	}
	p.scaled[k] = m
	return m
}

func accentOf(m *image.NRGBA) RGB {
	var r, g, b, w float64
	n := m.Rect.Dx()
	st := max(1, n/40)
	for y := 0; y < n; y += st {
		for x := 0; x < n; x += st {
			i := m.PixOffset(x, y)
			R, G, B := float64(m.Pix[i]), float64(m.Pix[i+1]), float64(m.Pix[i+2])
			hi, lo := max(R, G, B), min(R, G, B)
			if hi < 30 {
				continue
			}
			k := math.Pow((hi-lo)/hi, 1.5)*hi/255 + .004
			r, g, b, w = r+R*k, g+G*k, b+B*k, w+k
		}
	}
	if w == 0 {
		return RGB{235, 235, 245}
	}
	r, g, b = r/w, g/w, b/w
	// rozjaśnienie, żeby słupki były czytelne na czarnym tle
	if hi := max(r, g, b); hi < 225 {
		k := 225 / hi
		r, g, b = r*k, g*k, b*k
	}
	if l := .3*r + .59*g + .11*b; l < 130 {
		t := (130 - l) / (255 - l)
		r, g, b = r+(255-r)*t, g+(255-g)*t, b+(255-b)*t
	}
	return RGB{uint8(min(r, 255)), uint8(min(g, 255)), uint8(min(b, 255))}
}

func (c *Canvas) Image(p *Pic, x, y, sz, r, alpha float32) {
	X0, Y0 := int(math.Round(float64(x*c.S+c.Ox))), int(math.Round(float64(y*c.S+c.Oy)))
	k := int(math.Round(float64(sz * c.S)))
	if k < 1 {
		return
	}
	m := p.at(k)
	al := alpha * c.Alpha
	h := float32(k) / 2
	for yy := 0; yy < k; yy++ {
		Y := Y0 + yy
		if Y < 0 || Y >= c.H {
			continue
		}
		for xx := 0; xx < k; xx++ {
			X := X0 + xx
			if X < 0 || X >= c.W {
				continue
			}
			d := SDRound(float32(xx)+.5-h, float32(yy)+.5-h, h, h, r*c.S)
			v := Clamp01(.5 - d)
			if v == 0 {
				continue
			}
			i := m.PixOffset(xx, yy)
			c.put(Y*c.W+X, RGB{m.Pix[i], m.Pix[i+1], m.Pix[i+2]}, uint32(float32(m.Pix[i+3])*v*al))
		}
	}
}

// --- tekst ---

const (
	Reg = iota
	Semi
	Bold
	Heavy // najgrubsza: tekst piosenki
)

type FontSet struct {
	Main     [4]*TTF
	FbPaths  []string
	fb       []*TTF
	fbLoaded int
	Cache    map[GlyphKey]*Sprite
	Picked   map[rune]*TTF
}

type GlyphKey struct {
	f   *TTF
	g   uint16
	sz  int16
	sub int8
}

var Fonts *FontSet

func Invisible(r rune) bool {
	return r == 0xFE0F || r == 0xFE0E || r == 0x200D || r == 0x200B || r == 0x200E || r == 0x200F || r == 0x2060 ||
		(r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r < 32 || (r >= 0x1F3FB && r <= 0x1F3FF)
}

// find: czcionka i glif dla znaku r oraz mnożnik wielkości (patrz face). Znaki, których nie ma w czcionce
// rodziny, bierze czcionka systemowa, a dalej czcionki zapasowe (emoji, inne pisma).
func (fs *FontSet) find(r rune, w int, size float32) (*TTF, uint16, float32) {
	if f, k := fs.face(w, size); f != nil {
		if g := f.gid(r); g != 0 {
			return f, g, k
		}
	}
	f, g := fs.findSys(r, w)
	return f, g, 1
}

func (fs *FontSet) findSys(r rune, w int) (*TTF, uint16) {
	if f := fs.Main[w]; f != nil {
		if g := f.gid(r); g != 0 {
			return f, g
		}
	}
	if f, ok := fs.Picked[r]; ok {
		if f == nil {
			return fs.Main[w], 0
		}
		return f, f.gid(r)
	}
	for i := 0; ; i++ {
		for i >= len(fs.fb) {
			if fs.fbLoaded >= len(fs.FbPaths) {
				fs.Picked[r] = nil
				return fs.Main[w], 0
			}
			if f, err := LoadTTF(fs.FbPaths[fs.fbLoaded]); err == nil {
				fs.fb = append(fs.fb, f)
			}
			fs.fbLoaded++
		}
		if g := fs.fb[i].gid(r); g != 0 {
			fs.Picked[r] = fs.fb[i]
			return fs.fb[i], g
		}
	}
}

func (fs *FontSet) glyph(f *TTF, g uint16, px float32, sub int) *Sprite {
	k := GlyphKey{f, g, int16(px*8 + .5), int8(sub)}
	if s := fs.Cache[k]; s != nil {
		return s
	}
	if len(fs.Cache) > 4000 {
		clear(fs.Cache)
	}
	sc := px / float32(f.upem)
	ps := f.outline(g, 0)
	for _, c := range ps {
		for i, p := range c {
			c[i] = pt{p.x*sc + float32(sub)/4, -p.y * sc}
		}
	}
	s := fillPolys(ps)
	fs.Cache[k] = s
	return s
}

func Measure(s string, size float32, w int) float32 {
	var x float32
	ps := pickSize(s, size)
	for _, r := range s {
		if Invisible(r) {
			continue
		}
		if _, ok := inlineRune(r); ok {
			x += inlineW(size) / size
			continue
		}
		f, g, k := Fonts.find(r, w, ps)
		x += float32(f.adv(g)) / float32(f.upem) * k
	}
	return x * size
}

func Ellipsis(s string, size float32, w int, maxW float32) string {
	if Measure(s, size, w) <= maxW {
		return s
	}
	maxW -= Measure("…", size, w)
	var x float32
	ps := pickSize(s, size)
	for i, r := range s {
		if Invisible(r) {
			continue
		}
		if _, ok := inlineRune(r); ok {
			x += inlineW(size)
		} else {
			f, g, k := Fonts.find(r, w, ps)
			x += float32(f.adv(g)) / float32(f.upem) * size * k
		}
		if x > maxW {
			for i > 0 && s[i-1] == ' ' {
				i--
			}
			return s[:i] + "…"
		}
	}
	return s
}

// text rysuje napis; y to linia bazowa, al: 0 lewo, .5 środek, 1 prawo.
func (c *Canvas) Text(x, y float32, s string, size float32, w int, al float32, col RGB, alpha float32) float32 {
	wd := Measure(s, size, w)
	px := size * c.S
	X := (x-wd*al)*c.S + c.Ox
	Y := int(math.Round(float64(y*c.S + c.Oy)))
	ps := pickSize(s, size)
	for _, r := range s {
		if Invisible(r) {
			continue
		}
		if p, ok := inlineRune(r); ok { // obrazek w tekście (własna emotka)
			iw := inlineW(size)
			lx := (X - c.Ox) / c.S
			e := size * 1.15
			if p != nil {
				pw, ph := p.Fit(e, e)
				c.Picture(p, AnimNow, lx+(iw-pw)/2, y-size*.9+(e-ph)/2, pw, ph, 2, alpha)
			} else {
				c.Rect(lx+(iw-e)/2, y-size*.9, e, e, 4, col, alpha*.15)
			}
			X += iw * c.S
			continue
		}
		f, g, k := Fonts.find(r, w, ps)
		q := int(math.Floor(float64(X*4 + .5)))
		sub := q & 3
		ix := (q - sub) / 4
		if ls := f.layers(g); ls != nil {
			for _, l := range ls {
				lc := RGB{l.r, l.gr, l.b}
				if l.fg {
					lc = col
				}
				c.blit(Fonts.glyph(f, l.g, px*k, sub), ix, Y, lc, alpha*float32(l.a)/255)
			}
		} else {
			c.blit(Fonts.glyph(f, g, px*k, sub), ix, Y, col, alpha)
		}
		X += float32(f.adv(g)) / float32(f.upem) * px * k
	}
	return wd
}

// wrap dzieli tekst na najwyżej n wierszy.
func Wrap(s string, size float32, w int, maxW float32, n int) []string {
	var out []string
	line := ""
	words := SplitWords(s)
	for i := 0; i < len(words); i++ {
		t := words[i]
		if line != "" {
			t = line + " " + words[i]
		}
		if Measure(t, size, w) <= maxW {
			line = t
			continue
		}
		if len(out) == n-1 {
			rest := line
			for ; i < len(words); i++ {
				if rest != "" {
					rest += " "
				}
				rest += words[i]
				if Measure(rest, size, w) > maxW {
					break
				}
			}
			return append(out, Ellipsis(rest, size, w, maxW))
		}
		if line == "" { // pojedyncze bardzo długie słowo
			out = append(out, Ellipsis(words[i], size, w, maxW))
			continue
		}
		out = append(out, line)
		line = ""
		i--
	}
	if line != "" && len(out) < n {
		out = append(out, line)
	}
	return out
}

func SplitWords(s string) []string {
	var out []string
	cur := []rune{}
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' || r == 0xA0 {
			if len(cur) > 0 {
				out = append(out, string(cur))
				cur = cur[:0]
			}
			continue
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

// Hole rysuje f tak, że w prostokącie x0..x1, y0..y1 nic nie widać, a po bokach w pasie band
// rysunek łagodnie wraca. Daje to tło za napisem, które z lewej i prawej przechodzi w treść.
func (c *Canvas) Hole(x0, y0, x1, y1, band float32, f func()) {
	a := max(0, int(y0*c.S+c.Oy)) * c.W
	b := min(c.H, int(y1*c.S+c.Oy)+1) * c.W
	if a >= b {
		f()
		return
	}
	old := append([]uint8(nil), c.Mask[a:b]...)
	for x := 0; x < c.W; x++ {
		u := (float32(x) + .5 - c.Ox) / c.S
		k := Clamp01(max(x0-u, u-x1) / band)
		if k == 1 {
			continue
		}
		for i := a + x; i < b; i += c.W {
			c.Mask[i] = uint8(float32(c.Mask[i]) * k)
		}
	}
	f()
	copy(c.Mask[a:b], old)
}

// FadeEdges rysuje f z miękko wygaszonymi bokami, dalej niż x0..x1.
func (c *Canvas) FadeEdges(y, h, x0, x1, band float32, f func()) {
	a := max(0, int(y*c.S+c.Oy)-1) * c.W
	b := min(c.H, int((y+h)*c.S+c.Oy)+2) * c.W
	if a >= b {
		return
	}
	old := append([]uint8(nil), c.Mask[a:b]...)
	for x := 0; x < c.W; x++ {
		u := (float32(x) + .5 - c.Ox) / c.S
		k := Clamp01(1 - max(x0-u, u-x1)/band)
		if k == 1 {
			continue
		}
		for i := a + x; i < b; i += c.W {
			c.Mask[i] = uint8(float32(c.Mask[i]) * k)
		}
	}
	f()
	copy(c.Mask[a:b], old)
}

// Spark: wykres historii (wartości 0–1, najnowsza po prawej, n miejsc na szerokości w): wypełnienie
// gasnące ku dołowi i linia na górze.
func (c *Canvas) Spark(x, y, w, h float32, v []float32, n int, col RGB, alpha float32) {
	if len(v) < 2 || n < 2 {
		return
	}
	step := w / float32(n-1)
	x0 := x + w - step*float32(len(v)-1)
	at := func(fx float32) float32 { // wartość w miejscu fx (w krokach od x0)
		i := int(fx)
		t := fx - float32(i)
		if i >= len(v)-1 {
			i, t = len(v)-2, 1
		}
		return Clamp01(v[i] + (v[i+1]-v[i])*t)
	}
	top, bot := y*c.S+c.Oy, (y+h)*c.S+c.Oy
	for X := max(0, int(x0*c.S+c.Ox)); X < min(c.W, int(math.Ceil(float64((x+w)*c.S+c.Ox)))); X++ {
		fx := ((float32(X)+.5-c.Ox)/c.S - x0) / step
		if fx < 0 {
			continue
		}
		yv := top + (bot-top)*(1-at(fx))
		for Y := max(0, int(yv)); Y < min(c.H, int(math.Ceil(float64(bot)))); Y++ {
			t := Clamp01((float32(Y) + .5 - yv) / max(bot-yv, 1))
			cov := Clamp01(float32(Y) + 1 - yv) // brzeg pod linią
			c.put(Y*c.W+X, col, uint32((.26-.22*t)*cov*alpha*c.Alpha*255))
		}
	}
	for i := 1; i < len(v); i++ {
		c.Line(x0+step*float32(i-1), y+h*(1-Clamp01(v[i-1])), x0+step*float32(i), y+h*(1-Clamp01(v[i])), 1.5, col, alpha)
	}
}

// DashRRect: przerywana ramka zaokrąglonego prostokąta. Kreski (z okrągłymi końcami) są rozłożone równo
// na całym obwodzie, także na łukach rogów; ich liczba jest parzysta, a jedna kreska wypada na środku
// górnej krawędzi, więc wzór jest symetryczny w poziomie i w pionie.
func (c *Canvas) DashRRect(x, y, w, h, r, th, dash, gap float32, col RGB, alpha float32) {
	S := c.S
	r = min(r, w/2, h/2)
	ax, ay := (w/2-r)*S, (h/2-r)*S // połowy prostych odcinków
	R, T := r*S, th*S
	per := 4*(ax+ay) + 2*math.Pi*R // obwód w pikselach
	n := int(math.Round(float64(per/((dash+gap)*S)/2))) * 2
	if n < 4 || R < T {
		return
	}
	period := per / float32(n)
	dl := period * dash / (dash + gap) // długość kreski
	core := max(dl-T, 0)               // odcinek między okrągłymi końcami
	cx, cy := (x+w/2)*S+c.Ox, (y+h/2)*S+c.Oy
	arc := func(a float32) float32 { return R * a } // długość łuku dla kąta
	q := float32(math.Pi / 2)
	x0, x1 := max(0, int(cx-ax-R-T)), min(c.W, int(cx+ax+R+T)+2)
	y0, y1 := max(0, int(cy-ay-R-T)), min(c.H, int(cy+ay+R+T)+2)
	al := alpha * c.Alpha * 255
	for Y := y0; Y < y1; Y++ {
		for X := x0; X < x1; X++ {
			dx, dy := float32(X)+.5-cx, float32(Y)+.5-cy
			kx, ky := max(-ax, min(ax, dx)), max(-ay, min(ay, dy))
			vx, vy := dx-kx, dy-ky
			l := float32(math.Hypot(float64(vx), float64(vy)))
			d := abs32(l - R) // odległość od linii ramki
			if d > T || l == 0 {
				continue
			}
			// położenie na obwodzie, zgodnie z ruchem wskazówek zegara od środka górnej krawędzi
			var s float32
			switch {
			case vx == 0 && vy < 0: // góra
				s = kx
				if s < 0 {
					s += per
				}
			case vy == 0 && vx > 0: // prawa
				s = ax + q*R + ay + ky
			case vx == 0 && vy > 0: // dół
				s = ax + q*R + 2*ay + q*R + ax - kx
			case vy == 0 && vx < 0: // lewa
				s = 3*ax + 2*q*R + 2*ay + q*R + ay - ky
			default: // łuki rogów
				a := float32(math.Atan2(float64(vy), float64(vx))) // 0 = w prawo, w dół dodatnio
				switch {
				case vx > 0 && vy < 0:
					s = ax + arc(a+q)
				case vx > 0:
					s = ax + q*R + 2*ay + arc(a)
				case vy > 0:
					s = 3*ax + q*R*2 + 2*ay + arc(a-q)
				default:
					if a < 0 {
						a += 2 * math.Pi
					}
					s = 3*ax + 3*q*R + 4*ay + arc(a-2*q)
				}
			}
			m := float32(math.Mod(float64(s+dl/2), float64(period)))
			if m < 0 {
				m += period
			}
			u := max(0, abs32(m-dl/2)-core/2) // odległość od środkowego odcinka kreski wzdłuż ramki
			v := Clamp01(T/2 - float32(math.Hypot(float64(u), float64(d))) + .5)
			if v > 0 {
				c.put(Y*c.W+X, col, uint32(al*v))
			}
		}
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
