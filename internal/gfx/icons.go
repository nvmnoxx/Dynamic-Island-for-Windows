package gfx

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

// cloud: obrys chmury (przesunięty i przeskalowany), jak ikona „cloud”.
func cloud(dx, dy, k float32) []pt {
	p := cat(arc(7.5, 14.5, 4, 90, 250), arc(12.5, 11, 5.2, 205, 335), arc(17, 14.8, 3.7, 285, 450), ln(7.5, 18.5))
	for i := range p {
		p[i] = pt{12 + (p[i].x-12)*k + dx, 12 + (p[i].y-12)*k + dy}
	}
	return p
}

// crescent: sierp księżyca: łuk koła (cx, cy, r) poza kołem (ox, oy, r2) i powrót po brzegu tego drugiego.
func crescent(cx, cy, r, ox, oy, r2 float64) []pt {
	in := func(x, y, ax, ay, ar float64) bool { return math.Hypot(x-ax, y-ay) < ar }
	// zewnętrzny łuk: zaczynamy tuż za wcięciem, żeby punkty szły jednym ciągiem
	start := 0.0
	for a := 0.0; a < 360; a += 2 {
		t, u := a*math.Pi/180, (a+2)*math.Pi/180
		if in(cx+r*math.Cos(t), cy+r*math.Sin(t), ox, oy, r2) && !in(cx+r*math.Cos(u), cy+r*math.Sin(u), ox, oy, r2) {
			start = a + 2
		}
	}
	var out []pt
	for a := start; a < start+360; a += 3 {
		t := a * math.Pi / 180
		if x, y := cx+r*math.Cos(t), cy+r*math.Sin(t); !in(x, y, ox, oy, r2) {
			out = append(out, pt{float32(x), float32(y)})
		}
	}
	// wewnętrzny łuk: punkty drugiego koła leżące w pierwszym, od końca zewnętrznego łuku
	var inner []pt
	for a := 0.0; a < 360; a += 3 {
		t := a * math.Pi / 180
		if x, y := ox+r2*math.Cos(t), oy+r2*math.Sin(t); in(x, y, cx, cy, r) {
			inner = append(inner, pt{float32(x), float32(y)})
		}
	}
	if n := len(inner); n > 1 && len(out) > 0 {
		e := out[len(out)-1]
		d := func(p pt) float64 { return math.Hypot(float64(p.x-e.x), float64(p.y-e.y)) }
		// koło mogło zacząć się w środku wewnętrznego łuku: obracamy tak, żeby był ciągły
		for i := 1; i < n; i++ {
			if math.Hypot(float64(inner[i].x-inner[i-1].x), float64(inner[i].y-inner[i-1].y)) > r2*.2 {
				inner = append(inner[i:], inner[:i]...)
				break
			}
		}
		if d(inner[0]) > d(inner[n-1]) {
			for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
				inner[i], inner[j] = inner[j], inner[i]
			}
		}
	}
	return append(out, inner...)
}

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
	"navn": {strokes: [][]pt{arc(12, 12, 8, 0, 360), ln(6.4, 17.6, 17.6, 6.4)}, sw: 1.8},
	"navd": {fills: [][]pt{cat(arc(4.5, 12, 1.8, 90, 270), arc(10.5, 12, 1.8, -90, 90)), arc(15.5, 12, 1.8, 0, 360), arc(20.5, 12, 1.8, 0, 360)}},
	// strony: kropla wody, lista zadań, chmura (pogoda)
	"drop":     {strokes: [][]pt{cat(bez(pt{12, 3}, pt{12, 3}, pt{5.5, 10}, pt{5.5, 14.5}), arc(12, 14.5, 6.5, 180, 0), bez(pt{18.5, 14.5}, pt{18.5, 10}, pt{12, 3}, pt{12, 3}))}},
	"todo":     {strokes: [][]pt{arc(5.5, 6.5, 1.8, 0, 360), ln(10, 6.5, 20, 6.5), arc(5.5, 12, 1.8, 0, 360), ln(10, 12, 20, 12), arc(5.5, 17.5, 1.8, 0, 360), ln(10, 17.5, 20, 17.5)}},
	"tray":     {strokes: [][]pt{ln(3.5, 13.5, 3.5, 19.5, 20.5, 19.5, 20.5, 13.5), ln(12, 4, 12, 14.5), ln(8, 10.8, 12, 14.8, 16, 10.8)}},
	"file":     {strokes: [][]pt{ln(6.5, 3.5, 13.5, 3.5, 17.5, 7.5, 17.5, 20.5, 6.5, 20.5, 6.5, 3.5), ln(13.5, 3.5, 13.5, 7.5, 17.5, 7.5)}},
	"folder":   {strokes: [][]pt{ln(3.5, 6.5, 9.5, 6.5, 11.5, 8.5, 20.5, 8.5, 20.5, 19.5, 3.5, 19.5, 3.5, 6.5)}},
	"copy":     {strokes: [][]pt{ln(8.5, 8.5, 19.5, 8.5, 19.5, 20, 8.5, 20, 8.5, 8.5), ln(5.5, 15.5, 4.5, 15.5, 4.5, 4.5, 15.5, 4.5, 15.5, 5.5)}},
	"calendar": {strokes: [][]pt{ln(4.5, 6.5, 19.5, 6.5, 19.5, 20, 4.5, 20, 4.5, 6.5), ln(4.5, 10.5, 19.5, 10.5), ln(8.5, 3.5, 8.5, 7.5), ln(15.5, 3.5, 15.5, 7.5), arc(8.5, 14.5, .6, 0, 360), arc(12, 14.5, .6, 0, 360), arc(15.5, 14.5, .6, 0, 360)}},
	"image":    {strokes: [][]pt{ln(4, 5.5, 20, 5.5, 20, 18.5, 4, 18.5, 4, 5.5), ln(4.5, 17, 10, 11, 13.5, 14.5, 15.5, 12.5, 19.5, 16.5)}, fills: [][]pt{arc(15.5, 9, 1.7, 0, 360)}},
	"globe":    {strokes: [][]pt{arc(12, 12, 8.5, 0, 360), ln(3.5, 12, 20.5, 12), ln(12, 3.5, 12, 20.5), cat(arc(12, 12, 8.5, 0, 0), bez(pt{12, 3.5}, pt{7.5, 7}, pt{7.5, 17}, pt{12, 20.5})), bez(pt{12, 3.5}, pt{16.5, 7}, pt{16.5, 17}, pt{12, 20.5})}},
	"habit":    {strokes: [][]pt{ln(4, 6, 20, 6, 20, 20, 4, 20, 4, 6), ln(4, 10, 20, 10), ln(8.5, 3.5, 8.5, 7.5), ln(15.5, 3.5, 15.5, 7.5), ln(8.5, 15, 11, 17.5, 15.5, 12.5)}},
	"food":     {strokes: [][]pt{ln(6.5, 3.5, 6.5, 20.5), ln(4.5, 3.5, 4.5, 8.5), ln(8.5, 3.5, 8.5, 8.5), cat(arc(6.5, 8.5, 2, 0, 180)), cat(ln(16.5, 20.5, 16.5, 3.5), bez(pt{16.5, 3.5}, pt{13, 5}, pt{13, 12}, pt{16.5, 12.5}))}},
	"perf":     {strokes: [][]pt{arc(12, 14, 8.5, 180, 360), ln(12, 14, 16, 9), ln(3.5, 14, 5, 14), ln(19, 14, 20.5, 14), ln(12, 5.5, 12, 7)}, fills: [][]pt{arc(12, 14, 1.6, 0, 360)}},
	// ikony nawyków
	"book": {strokes: [][]pt{ln(12, 6.5, 12, 19.5),
		cat(bez(pt{12, 6.5}, pt{9.5, 4.8}, pt{6, 4.6}, pt{3.5, 5.6}), ln(3.5, 5.6, 3.5, 18.2), bez(pt{3.5, 18.2}, pt{6, 17.3}, pt{9.5, 17.6}, pt{12, 19.5})),
		cat(bez(pt{12, 6.5}, pt{14.5, 4.8}, pt{18, 4.6}, pt{20.5, 5.6}), ln(20.5, 5.6, 20.5, 18.2), bez(pt{20.5, 18.2}, pt{18, 17.3}, pt{14.5, 17.6}, pt{12, 19.5}))}},
	"run": {strokes: [][]pt{ln(13.2, 8.2, 10.8, 13.6), ln(7.2, 10.4, 10, 8.4, 13.2, 8.2, 15.4, 11, 18, 11.4), ln(10.8, 13.6, 14.2, 15.6, 13.2, 20.2), ln(10.8, 13.6, 9, 16.8, 5.2, 17.4)},
		fills: [][]pt{arc(15, 4.8, 1.9, 0, 360)}},
	"dumbbell": {strokes: [][]pt{ln(7.5, 12, 16.5, 12), ln(5, 7.5, 7.5, 7.5, 7.5, 16.5, 5, 16.5, 5, 7.5), ln(16.5, 7.5, 19, 7.5, 19, 16.5, 16.5, 16.5, 16.5, 7.5),
		ln(2.8, 10, 2.8, 14), ln(21.2, 10, 21.2, 14)}},
	"paw": {fills: [][]pt{arc(6.6, 10, 1.9, 0, 360), arc(10, 6.2, 1.9, 0, 360), arc(14, 6.2, 1.9, 0, 360), arc(17.4, 10, 1.9, 0, 360),
		cat(bez(pt{12, 11.2}, pt{9.2, 11.2}, pt{6.4, 15.2}, pt{7.6, 17.8}), bez(pt{7.6, 17.8}, pt{8.8, 20}, pt{10.6, 18.8}, pt{12, 18.8}),
			bez(pt{12, 18.8}, pt{13.4, 18.8}, pt{15.2, 20}, pt{16.4, 17.8}), bez(pt{16.4, 17.8}, pt{17.6, 15.2}, pt{14.8, 11.2}, pt{12, 11.2}))}},
	"heart": {strokes: [][]pt{cat(bez(pt{12, 19.5}, pt{5, 14.5}, pt{2.6, 10.6}, pt{4.6, 7}), bez(pt{4.6, 7}, pt{6.8, 3.6}, pt{10.8, 4.4}, pt{12, 7.6}),
		bez(pt{12, 7.6}, pt{13.2, 4.4}, pt{17.2, 3.6}, pt{19.4, 7}), bez(pt{19.4, 7}, pt{21.4, 10.6}, pt{19, 14.5}, pt{12, 19.5}))}},
	"leaf":  {strokes: [][]pt{cat(bez(pt{5, 19}, pt{4.4, 10}, pt{10.5, 4.6}, pt{19.5, 4.5}), bez(pt{19.5, 4.5}, pt{19.8, 13.5}, pt{14, 19.6}, pt{5, 19})), ln(4, 20, 13.5, 10.5)}},
	"code":  {strokes: [][]pt{ln(8, 7, 3.5, 12, 8, 17), ln(16, 7, 20.5, 12, 16, 17), ln(13.6, 4.8, 10.4, 19.2)}},
	"theme": {strokes: [][]pt{arc(12, 12, 8.2, 0, 360)}, fills: [][]pt{arc(12, 12, 8.2, 90, 270)}},
	"keys":  {strokes: [][]pt{ln(3.5, 6.5, 20.5, 6.5, 20.5, 17.5, 3.5, 17.5, 3.5, 6.5), ln(8, 14, 16, 14)}, fills: [][]pt{arc(7, 10, 1, 0, 360), arc(10.3, 10, 1, 0, 360), arc(13.7, 10, 1, 0, 360), arc(17, 10, 1, 0, 360)}},
	"clip":  {strokes: [][]pt{ln(6.5, 5, 17.5, 5, 17.5, 20.5, 6.5, 20.5, 6.5, 5), ln(9.5, 2.8, 14.5, 2.8, 14.5, 6.8, 9.5, 6.8, 9.5, 2.8), ln(9.5, 11.5, 14.5, 11.5), ln(9.5, 15.5, 14.5, 15.5)}},
	"cloud": {strokes: [][]pt{cat(arc(7.5, 14.5, 4, 90, 250), arc(12.5, 11, 5.2, 205, 335), arc(17, 14.8, 3.7, 285, 450), ln(7.5, 18.5))}},
	// pogoda
	"sun": {strokes: [][]pt{arc(12, 12, 4.6, 0, 360), ln(12, 2.5, 12, 5), ln(12, 19, 12, 21.5), ln(2.5, 12, 5, 12), ln(19, 12, 21.5, 12),
		ln(5.3, 5.3, 7.1, 7.1), ln(16.9, 16.9, 18.7, 18.7), ln(5.3, 18.7, 7.1, 16.9), ln(16.9, 7.1, 18.7, 5.3)}},
	"moon": {fills: [][]pt{crescent(12, 12, 8.2, 16.2, 8.2, 6.6)}},
	// wypełnione części ikon pogody (kompaktowa pogoda): rysowane warstwami w różnych kolorach
	"cloudF":    {fills: [][]pt{cloud(0, 0, 1.05)}},
	"cloudUpF":  {fills: [][]pt{cloud(0, -2.5, 1)}},
	"cloudLowF": {fills: [][]pt{cloud(2.5, 2.8, .82)}},
	"sunF":      {fills: [][]pt{arc(12, 12, 5, 0, 360)}, strokes: [][]pt{ln(12, 2.5, 12, 4.8), ln(12, 19.2, 12, 21.5), ln(2.5, 12, 4.8, 12), ln(19.2, 12, 21.5, 12), ln(5.3, 5.3, 6.9, 6.9), ln(17.1, 17.1, 18.7, 18.7), ln(5.3, 18.7, 6.9, 17.1), ln(17.1, 6.9, 18.7, 5.3)}},
	"sunHighF":  {fills: [][]pt{arc(8.5, 8.5, 3.6, 0, 360)}, strokes: [][]pt{ln(8.5, 2.2, 8.5, 3.6), ln(2.2, 8.5, 3.6, 8.5), ln(4, 4, 5, 5), ln(13, 4, 12, 5)}},
	"drops":     {strokes: [][]pt{ln(8.5, 18, 7.5, 21), ln(12.5, 18, 11.5, 21), ln(16.5, 18, 15.5, 21)}, sw: 2},
	"flakes":    {fills: [][]pt{arc(8, 19.5, 1, 0, 360), arc(12, 20.5, 1, 0, 360), arc(16, 19.5, 1, 0, 360)}},
	"boltF":     {fills: [][]pt{ln(12.5, 15.5, 9.5, 19.5, 11.8, 19.5, 10.8, 23, 14.5, 18.5, 12.2, 18.5, 13.5, 15.5)}},
	"cloudsun":  {strokes: [][]pt{arc(8.5, 8.5, 3.2, 120, 330), ln(8.5, 2.5, 8.5, 3.6), ln(2.5, 8.5, 3.6, 8.5), ln(4.2, 4.2, 5, 5), ln(12.8, 4.2, 12, 5), cloud(3.5, 2.5, .85)}},
	"rain":      {strokes: [][]pt{cloud(0, -2.5, 1), ln(8.5, 18, 7.5, 21), ln(12.5, 18, 11.5, 21), ln(16.5, 18, 15.5, 21)}},
	"snow":      {strokes: [][]pt{cloud(0, -2.5, 1), arc(8, 19.5, .7, 0, 360), arc(12, 20.5, .7, 0, 360), arc(16, 19.5, .7, 0, 360)}},
	"fog":       {strokes: [][]pt{ln(4, 8, 20, 8), ln(3, 12, 21, 12), ln(5, 16, 19, 16), ln(7, 20, 17, 20)}},
	"storm":     {strokes: [][]pt{cloud(0, -2.5, 1)}, fills: [][]pt{ln(12.5, 15.5, 9.5, 19.5, 11.8, 19.5, 10.8, 23, 14.5, 18.5, 12.2, 18.5, 13.5, 15.5)}},
	// strzałka położenia (wybrane miasto)
	"nav": {fills: [][]pt{ln(20, 4, 4, 11, 11, 13, 13, 20)}},
	// błyskawica: ładowanie baterii
	"bolt": {fills: [][]pt{ln(13.8, 2.5, 5.5, 13.6, 11.2, 13.6, 10.2, 21.5, 18.5, 10.2, 12.8, 10.2, 13.8, 2.5)}},
	// dymek z wierszami tekstu: napisy do muzyki
	"lyrics": {strokes: [][]pt{cat(arc(7, 8, 4, 180, 270), arc(17, 8, 4, 270, 360), arc(17, 13, 4, 0, 90), ln(11, 17, 6.8, 20.8, 7, 17),
		arc(7, 13, 4, 90, 180), ln(3, 8)), ln(7.6, 9.4, 16.4, 9.4), ln(7.6, 12.8, 13.4, 12.8)}, sw: 1.9},
	// okno ustawień: lupa, pędzel (wygląd), strony, dymek (Discord), informacja, wyłącznik, okno
	"search": {strokes: [][]pt{arc(10.5, 10.5, 6, 0, 360), ln(15, 15, 20, 20)}, sw: 2.2},
	"brush": {strokes: [][]pt{ln(20, 4, 11.5, 12.5), cat(bez(pt{10.5, 13.5}, pt{8, 13}, pt{6.5, 14.5}, pt{6.3, 16.5}), bez(pt{6.3, 16.5}, pt{6, 18.5}, pt{5, 19.5}, pt{3.8, 20}),
		bez(pt{3.8, 20}, pt{7, 20.6}, pt{10, 20}, pt{11, 17.5}), bez(pt{11, 17.5}, pt{11.6, 16}, pt{11.4, 14.6}, pt{10.5, 13.5}))}, sw: 2},
	"pages": {strokes: [][]pt{cat(arc(6.5, 6.5, 2, 180, 270), arc(8.5, 6.5, 2, 270, 360), arc(8.5, 8.5, 2, 0, 90), arc(6.5, 8.5, 2, 90, 180), ln(4.5, 6.5)),
		cat(arc(15.5, 6.5, 2, 180, 270), arc(17.5, 6.5, 2, 270, 360), arc(17.5, 8.5, 2, 0, 90), arc(15.5, 8.5, 2, 90, 180), ln(13.5, 6.5)),
		cat(arc(6.5, 15.5, 2, 180, 270), arc(8.5, 15.5, 2, 270, 360), arc(8.5, 17.5, 2, 0, 90), arc(6.5, 17.5, 2, 90, 180), ln(4.5, 15.5)),
		cat(arc(15.5, 15.5, 2, 180, 270), arc(17.5, 15.5, 2, 270, 360), arc(17.5, 17.5, 2, 0, 90), arc(15.5, 17.5, 2, 90, 180), ln(13.5, 15.5))}, sw: 1.9},
	"chat": {strokes: [][]pt{cat(arc(8, 8, 4.5, 180, 270), arc(16, 8, 4.5, 270, 360), arc(16, 12.5, 4.5, 0, 90), ln(10, 17, 6, 20.5, 6.5, 16.6),
		arc(8, 12.5, 4.5, 110, 180), ln(3.5, 8))}, fills: [][]pt{arc(8.8, 10.3, 1.3, 0, 360), arc(15.2, 10.3, 1.3, 0, 360)}, sw: 1.9},
	"info":   {strokes: [][]pt{arc(12, 12, 9, 0, 360), ln(12, 11, 12, 17)}, fills: [][]pt{arc(12, 7.6, 1.3, 0, 360)}, sw: 2},
	"power":  {strokes: [][]pt{arc(12, 13, 8, -55, 235), ln(12, 3, 12, 12)}, sw: 2.2},
	"window": {strokes: [][]pt{cat(arc(6, 6, 2.5, 180, 270), arc(18, 6, 2.5, 270, 360), arc(18, 18, 2.5, 0, 90), arc(6, 18, 2.5, 90, 180), ln(3.5, 6)), ln(3.5, 9, 20.5, 9)}, sw: 1.9},
	"sparkle": {fills: [][]pt{cat(bez(pt{12, 2.5}, pt{12.8, 8}, pt{16, 11.2}, pt{21.5, 12}), bez(pt{21.5, 12}, pt{16, 12.8}, pt{12.8, 16}, pt{12, 21.5}),
		bez(pt{12, 21.5}, pt{11.2, 16}, pt{8, 12.8}, pt{2.5, 12}), bez(pt{2.5, 12}, pt{8, 11.2}, pt{11.2, 8}, pt{12, 2.5}))}},
	"update": {strokes: [][]pt{ln(12, 3.5, 12, 14.5), ln(7.5, 10, 12, 14.5, 16.5, 10), ln(4.5, 14.5, 4.5, 19.5, 19.5, 19.5, 19.5, 14.5)}, sw: 2.1},
}

type iconKey struct {
	n  string
	px int
}

var iconCache = map[iconKey]*Sprite{}

func iconSprite(name string, px float32) *Sprite {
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
	out := &Sprite{0, 0, n, n, make([]uint8, n*n)}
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
						t = Clamp01((wx*vx + wy*vy) / l)
					}
					dx, dy := wx-vx*t, wy-vy*t
					best = min(best, dx*dx+dy*dy)
				}
			}
			out.a[y*n+x] = uint8(Clamp01(hw-float32(math.Sqrt(float64(best)))+.5) * 255)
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
func (c *Canvas) Icon(name string, cx, cy, size float32, col RGB, alpha float32) {
	px := size * c.S
	x := int(math.Round(float64(cx*c.S + c.Ox - px/2)))
	y := int(math.Round(float64(cy*c.S + c.Oy - px/2)))
	c.blit(iconSprite(name, px), x, y, col, alpha)
}
