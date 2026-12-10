package main

// Ikony rysowane wektorowo w polu 24x24.

import "math"

type icon struct {
	strokes [][]pt
	fills   [][]pt
	sw      float32
}

func arc(cx, cy, r, a0, a1 float64) []pt { // stopnie, 0 = prawo, zgodnie z zegarem
	n := max(6, int(math.Abs(a1-a0)/10))
	out := make([]pt, 0, n+1)
	for i := 0; i <= n; i++ {
		a := (a0 + (a1-a0)*float64(i)/float64(n)) * math.Pi / 180
		out = append(out, pt{float32(cx + r*math.Cos(a)), float32(cy + r*math.Sin(a))})
	}
	return out
}

func ln(v ...float32) []pt {
	out := make([]pt, 0, len(v)/2)
	for i := 0; i+1 < len(v); i += 2 {
		out = append(out, pt{v[i], v[i+1]})
	}
	return out
}

func bez(a, b, c, d pt) []pt {
	out := make([]pt, 0, 13)
	for i := 0; i <= 12; i++ {
		t := float32(i) / 12
		u := 1 - t
		out = append(out, pt{u*u*u*a.x + 3*u*u*t*b.x + 3*u*t*t*c.x + t*t*t*d.x, u*u*u*a.y + 3*u*u*t*b.y + 3*u*t*t*c.y + t*t*t*d.y})
	}
	return out
}

func cat(ps ...[]pt) []pt {
	var out []pt
	for _, p := range ps {
		out = append(out, p...)
	}
	return out
}

var bellBody = cat(
	bez(pt{4.5, 17}, pt{6.3, 15.3}, pt{6.5, 13.5}, pt{6.5, 10}),
	bez(pt{6.5, 10}, pt{6.5, 2.2}, pt{17.5, 2.2}, pt{17.5, 10}),
	bez(pt{17.5, 10}, pt{17.5, 13.5}, pt{17.7, 15.3}, pt{19.5, 17}),
	ln(4.5, 17))

var icons = map[string]*icon{
	"note": {strokes: [][]pt{ln(9, 17.5, 9, 5.5, 19, 3.5, 19, 15.5), arc(6.5, 17.5, 2.5, 0, 360), arc(16.5, 15.5, 2.5, 0, 360)}},
	// klepsydra - minutnik
	"timer": {strokes: [][]pt{ln(6, 3, 18, 3), ln(6, 21, 18, 21),
		cat(ln(7.5, 3, 7.5, 6.5), bez(pt{7.5, 6.5}, pt{7.5, 9.5}, pt{12, 10}, pt{12, 12}), bez(pt{12, 12}, pt{12, 14}, pt{7.5, 14.5}, pt{7.5, 17.5}), ln(7.5, 21)),
		cat(ln(16.5, 3, 16.5, 6.5), bez(pt{16.5, 6.5}, pt{16.5, 9.5}, pt{12, 10}, pt{12, 12}), bez(pt{12, 12}, pt{12, 14}, pt{16.5, 14.5}, pt{16.5, 17.5}), ln(16.5, 21))}},
	"stoper":  {strokes: [][]pt{arc(12, 13.5, 7.7, 0, 360), ln(9.5, 2.5, 14.5, 2.5), ln(12, 2.5, 12, 5.5), ln(12, 13.5, 12, 9.2), ln(18.4, 6.6, 19.6, 5.4)}},
	"alarm":   {strokes: [][]pt{arc(12, 13, 7.5, 0, 360), ln(12, 9, 12, 13, 14.8, 14.8), ln(2.8, 6.2, 6, 3.2), ln(21.2, 6.2, 18, 3.2)}},
	"bell":    {strokes: [][]pt{bellBody, arc(12, 18.6, 2.3, 25, 155)}},
	"belloff": {strokes: [][]pt{bellBody, arc(12, 18.6, 2.3, 25, 155), ln(3.5, 3.5, 20.5, 20.5)}},
	"gear": {strokes: [][]pt{ln(4, 7, 13, 7), ln(18.4, 7, 20, 7), arc(15.7, 7, 2.6, 0, 360),
		ln(4, 17, 5.6, 17), ln(11, 17, 20, 17), arc(8.3, 17, 2.6, 0, 360)}},
	"play":  {fills: [][]pt{ln(7.5, 4.6, 19.5, 12, 7.5, 19.4)}, strokes: [][]pt{ln(7.5, 4.6, 19.5, 12, 7.5, 19.4, 7.5, 4.6)}, sw: 2.2},
	"pause": {strokes: [][]pt{ln(8.2, 5.8, 8.2, 18.2), ln(15.8, 5.8, 15.8, 18.2)}, sw: 4.4},
	"next": {fills: [][]pt{ln(2.8, 6.6, 11.3, 12, 2.8, 17.4), ln(12.4, 6.6, 20.9, 12, 12.4, 17.4)},
		strokes: [][]pt{ln(2.8, 6.6, 11.3, 12, 2.8, 17.4, 2.8, 6.6), ln(12.4, 6.6, 20.9, 12, 12.4, 17.4, 12.4, 6.6)}, sw: 1.6},
	"prev": {fills: [][]pt{ln(21.2, 6.6, 12.7, 12, 21.2, 17.4), ln(11.6, 6.6, 3.1, 12, 11.6, 17.4)},
		strokes: [][]pt{ln(21.2, 6.6, 12.7, 12, 21.2, 17.4, 21.2, 6.6), ln(11.6, 6.6, 3.1, 12, 11.6, 17.4, 11.6, 6.6)}, sw: 1.6},
	"plus":   {strokes: [][]pt{ln(12, 5, 12, 19), ln(5, 12, 19, 12)}, sw: 2.3},
	"minus":  {strokes: [][]pt{ln(5, 12, 19, 12)}, sw: 2.3},
	"x":      {strokes: [][]pt{ln(6, 6, 18, 18), ln(18, 6, 6, 18)}, sw: 2.4},
	"back":   {strokes: [][]pt{ln(14.5, 5, 7.5, 12, 14.5, 19)}, sw: 2.6},
	"fwd":    {strokes: [][]pt{ln(9.5, 5, 16.5, 12, 9.5, 19)}, sw: 2.6},
	"mark":   {fills: [][]pt{ln(12, 5.5, 20, 18.5, 4, 18.5)}, strokes: [][]pt{ln(12, 5.5, 20, 18.5, 4, 18.5, 12, 5.5)}, sw: 4},
	"up":     {strokes: [][]pt{ln(6, 15, 12, 9, 18, 15)}, sw: 2.4},
	"down":   {strokes: [][]pt{ln(6, 9, 12, 15, 18, 9)}, sw: 2.4},
	"flag":   {strokes: [][]pt{ln(6, 21, 6, 4, 18.5, 4, 15.5, 8.5, 18.5, 13, 6, 13)}},
	"reset":  {strokes: [][]pt{cat(arc(12, 12, 8, 180, -132), ln(4, 8.6)), ln(4, 3.4, 4, 8.6, 9.2, 8.6)}, sw: 2.2},
	"send":   {strokes: [][]pt{ln(12, 20, 12, 4.5), ln(5.5, 11, 12, 4.5, 18.5, 11)}, sw: 2.6},
	"reply":  {strokes: [][]pt{ln(9.5, 5, 4, 10.5, 9.5, 16), cat(ln(4, 10.5, 13, 10.5), bez(pt{13, 10.5}, pt{18, 10.5}, pt{20, 13.5}, pt{20, 19}))}, sw: 2.2},
	"pencil": {strokes: [][]pt{ln(4, 20, 5.2, 15.2, 16, 4.4, 19.6, 8, 8.8, 18.8, 4, 20), ln(13.4, 7, 17, 10.6)}, sw: 2},
	"vol":    {fills: [][]pt{ln(3, 9, 7, 9, 12, 4.8, 12, 19.2, 7, 15, 3, 15)}, strokes: [][]pt{ln(3, 9, 7, 9, 12, 4.8, 12, 19.2, 7, 15, 3, 15, 3, 9), arc(11.5, 12, 5, -42, 42), arc(11.5, 12, 8.6, -45, 45)}, sw: 1.7},
	"mute":   {fills: [][]pt{ln(3, 9, 7, 9, 12, 4.8, 12, 19.2, 7, 15, 3, 15)}, strokes: [][]pt{ln(3, 9, 7, 9, 12, 4.8, 12, 19.2, 7, 15, 3, 15, 3, 9), ln(16, 9.5, 21, 14.5), ln(21, 9.5, 16, 14.5)}, sw: 1.7},
	"check":  {strokes: [][]pt{ln(5, 12.5, 10, 17.5, 19, 7)}, sw: 2.4},
	// kształty do wyboru w ustawieniach wyglądu
	"square": {fills: [][]pt{cat(arc(7.8, 7.8, 5.4, 180, 270), arc(16.2, 7.8, 5.4, 270, 360), arc(16.2, 16.2, 5.4, 0, 90), arc(7.8, 16.2, 5.4, 90, 180))}},
	"round":  {fills: [][]pt{arc(12, 12, 9.6, 0, 360)}},
	"island": {fills: [][]pt{cat(arc(8, 14.5, 4, 90, 270), arc(16, 14.5, 4, -90, 90))}, strokes: [][]pt{ln(1.5, 5.5, 22.5, 5.5)}, sw: 1.6},
	"notch": {fills: [][]pt{cat(arc(2, 8, 2.5, -90, 0), arc(8, 14.5, 3.5, 180, 90), arc(16, 14.5, 3.5, 90, 0), arc(22, 8, 2.5, 180, 270))},
		strokes: [][]pt{ln(1.5, 5.5, 22.5, 5.5)}, sw: 1.6},
	// pasek stron: ikony (trzy małe kwadraty) albo kreska i kropki
	"navi": {strokes: [][]pt{cat(arc(4.5, 10, 1.5, 180, 270), arc(7.5, 10, 1.5, 270, 360), arc(7.5, 14, 1.5, 0, 90), arc(4.5, 14, 1.5, 90, 180), ln(3, 10)),
		cat(arc(10.5, 10, 1.5, 180, 270), arc(13.5, 10, 1.5, 270, 360), arc(13.5, 14, 1.5, 0, 90), arc(10.5, 14, 1.5, 90, 180), ln(9, 10)),
		cat(arc(16.5, 10, 1.5, 180, 270), arc(19.5, 10, 1.5, 270, 360), arc(19.5, 14, 1.5, 0, 90), arc(16.5, 14, 1.5, 90, 180), ln(15, 10))}, sw: 1.5},
	"navd": {fills: [][]pt{cat(arc(4.5, 12, 1.8, 90, 270), arc(10.5, 12, 1.8, -90, 90)), arc(15.5, 12, 1.8, 0, 360), arc(20.5, 12, 1.8, 0, 360)}},
	// strony: kropla wody, lista zadań, chmura (pogoda)
	"drop":  {strokes: [][]pt{cat(bez(pt{12, 3}, pt{12, 3}, pt{5.5, 10}, pt{5.5, 14.5}), arc(12, 14.5, 6.5, 180, 0), bez(pt{18.5, 14.5}, pt{18.5, 10}, pt{12, 3}, pt{12, 3}))}},
	"todo":  {strokes: [][]pt{arc(5.5, 6.5, 1.8, 0, 360), ln(10, 6.5, 20, 6.5), arc(5.5, 12, 1.8, 0, 360), ln(10, 12, 20, 12), arc(5.5, 17.5, 1.8, 0, 360), ln(10, 17.5, 20, 17.5)}},
	"cloud": {strokes: [][]pt{cat(arc(7.5, 14.5, 4, 90, 250), arc(12.5, 11, 5.2, 205, 335), arc(17, 14.8, 3.7, 285, 450), ln(7.5, 18.5))}},
	// błyskawica: ładowanie baterii
	"bolt": {fills: [][]pt{ln(13.8, 2.5, 5.5, 13.6, 11.2, 13.6, 10.2, 21.5, 18.5, 10.2, 12.8, 10.2, 13.8, 2.5)}},
	// dymek z wierszami tekstu: napisy do muzyki
	"lyrics": {strokes: [][]pt{cat(arc(7, 8, 4, 180, 270), arc(17, 8, 4, 270, 360), arc(17, 13, 4, 0, 90), ln(11, 17, 6.8, 20.8, 7, 17),
		arc(7, 13, 4, 90, 180), ln(3, 8)), ln(7.6, 9.4, 16.4, 9.4), ln(7.6, 12.8, 13.4, 12.8)}, sw: 1.9},
	"update": {strokes: [][]pt{ln(12, 3.5, 12, 14.5), ln(7.5, 10, 12, 14.5, 16.5, 10), ln(4.5, 14.5, 4.5, 19.5, 19.5, 19.5, 19.5, 14.5)}, sw: 2.1},
}

type iconKey struct {
	n  string
	px int
}

var iconCache = map[iconKey]*sprite{}

func iconSprite(name string, px float32) *sprite {
	k := iconKey{name, int(px*4 + .5)}
	if s := iconCache[k]; s != nil {
		return s
	}
	ic := icons[name]
	n := int(math.Ceil(float64(px))) + 2
	sc := px / 24
	sw := ic.sw
	if sw == 0 {
		sw = 1.9
	}
	hw := max(sw*sc/2, .55)
	out := &sprite{0, 0, n, n, make([]uint8, n*n)}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px, py := float32(x)+.5, float32(y)+.5
			best := float32(1e9)
			for _, s := range ic.strokes {
				for i := 0; i+1 < len(s); i++ {
					ax, ay, bx, by := s[i].x*sc, s[i].y*sc, s[i+1].x*sc, s[i+1].y*sc
					vx, vy, wx, wy := bx-ax, by-ay, px-ax, py-ay
					t := float32(0)
					if l := vx*vx + vy*vy; l > 0 {
						t = clamp01((wx*vx + wy*vy) / l)
					}
					dx, dy := wx-vx*t, wy-vy*t
					best = min(best, dx*dx+dy*dy)
				}
			}
			out.a[y*n+x] = uint8(clamp01(hw-float32(math.Sqrt(float64(best)))+.5) * 255)
		}
	}
	if len(ic.fills) > 0 {
		var ps [][]pt
		for _, f := range ic.fills {
			q := make([]pt, len(f))
			for i, p := range f {
				q[i] = pt{p.x * sc, p.y * sc}
			}
			ps = append(ps, q)
		}
		f := fillPolys(ps)
		for y := 0; y < f.h; y++ {
			for x := 0; x < f.w; x++ {
				X, Y := x+f.x, y+f.y
				if X >= 0 && Y >= 0 && X < n && Y < n {
					out.a[Y*n+X] = max(out.a[Y*n+X], f.a[y*f.w+x])
				}
			}
		}
	}
	iconCache[k] = out
	return out
}

// icon rysuje ikonę wyśrodkowaną w punkcie (cx, cy).
func (c *canvas) icon(name string, cx, cy, size float32, col rgb, alpha float32) {
	px := size * c.s
	x := int(math.Round(float64(cx*c.s + c.ox - px/2)))
	y := int(math.Round(float64(cy*c.s + c.oy - px/2)))
	c.blit(iconSprite(name, px), x, y, col, alpha)
}
