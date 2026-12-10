package main

// Rozmyte tło przezroczystej wyspy: obraz ekranu spod wyspy jest zmniejszany, rozmywany i rysowany zamiast prześwitu.

import "math"

// backdrop to rozmyty wycinek ekranu w kratkach f×f pikseli.
type backdrop struct {
	x0, y0, f, w, h int
	p               []float32 // b, g, r na kratkę
}

// blurOn: rozmycie widać tylko wtedy, gdy wyspa w ogóle przepuszcza tło.
func (is *island) blurOn() bool {
	return is.cfg.Look.BlurOn && !is.noBlur && is.cfg.Look.Opacity < .995
}

// blurSigma: siła rozmycia w pikselach ekranu dla skali z.
func (is *island) blurSigma(z float32) float32 {
	v := float64(is.cfg.Look.Blur)
	return float32(1+27*math.Pow(v, 1.5)) * z
}

// blurArea: obszar, który wyspa zajmuje teraz albo zajmie po animacji, z zapasem na rozmycie.
func (is *island) blurArea(z float32) (x, y, w, h int) {
	pad := 2 * is.blurSigma(1)
	half := max(is.w.v, is.w.to)/2 + is.ear() + pad
	r := half
	if is.bub.v > 1 || is.bub.to > 1 {
		r += is.bubGap() + 2 + 38
	}
	b := max(is.y.v, is.y.to) + max(is.h.v, is.h.to) + pad
	x = int(math.Floor(float64(-half * z)))
	return x, 0, int(math.Ceil(float64(r*z))) - x, int(math.Ceil(float64(max(b, 1) * z)))
}

func blurCell(sigma float32) int {
	switch {
	case sigma < 2.5:
		return 1
	case sigma < 8:
		return 2
	case sigma < 20:
		return 4
	}
	return 8
}

// shrink uśrednia obraz BGRA do kratek f×f.
func shrink(src []byte, stride, w, h, f int) ([]float32, int, int) {
	cw, ch := (w+f-1)/f, (h+f-1)/f
	p := make([]float32, cw*ch*3)
	for j := 0; j < ch; j++ {
		y0, y1 := j*f, min(j*f+f, h)
		for i := 0; i < cw; i++ {
			x0, x1 := i*f, min(i*f+f, w)
			var b, g, r int
			for y := y0; y < y1; y++ {
				for o := y*stride + x0*4; o < y*stride+x1*4; o += 4 {
					b += int(src[o])
					g += int(src[o+1])
					r += int(src[o+2])
				}
			}
			k := 1 / float32((y1-y0)*(x1-x0))
			o := (j*cw + i) * 3
			p[o], p[o+1], p[o+2] = float32(b)*k, float32(g)*k, float32(r)*k
		}
	}
	return p, cw, ch
}

// boxLine: średnia krocząca o promieniu R (także ułamkowym) po n kratkach co step; brzegi są powielane.
func boxLine(dst, src []float32, at, step, n int, R float32) {
	r := int(R)
	a := R - float32(r)
	k := 1 / (2*R + 1)
	px := func(i int) float32 { return src[at+min(max(i, 0), n-1)*step] }
	var sum float32
	for i := -r; i <= r; i++ {
		sum += px(i)
	}
	for i := 0; i < n; i++ {
		dst[at+i*step] = (sum + a*(px(i-r-1)+px(i+r+1))) * k
		sum += px(i+r+1) - px(i-r)
	}
}

// blurCells: trzy średnie kroczące w każdą stronę, czyli prawie Gauss.
func blurCells(p []float32, w, h int, sigma float32) []float32 {
	R := (float32(math.Sqrt(float64(4*sigma*sigma+1))) - 1) / 2
	q := make([]float32, len(p))
	for n := 0; n < 3; n++ {
		for y := 0; y < h; y++ {
			for c := 0; c < 3; c++ {
				boxLine(q, p, y*w*3+c, 3, w, R)
			}
		}
		for x := 0; x < w*3; x++ {
			boxLine(p, q, x, w*3, h, R)
		}
	}
	return p
}

// at: kolor w pikselu ekranu, płynnie między kratkami.
func (b *backdrop) at(x, y int) (float32, float32, float32) {
	f := float32(b.f)
	u := min(max((float32(x-b.x0)+.5)/f-.5, 0), float32(b.w-1))
	v := min(max((float32(y-b.y0)+.5)/f-.5, 0), float32(b.h-1))
	i, j := int(u), int(v)
	u, v = u-float32(i), v-float32(j)
	dx, dy := 3, b.w*3
	if i == b.w-1 {
		dx = 0
	}
	if j == b.h-1 {
		dy = 0
	}
	o := (j*b.w + i) * 3
	p := b.p
	mix := func(o int) float32 {
		t := p[o] + (p[o+dx]-p[o])*u
		return t + (p[o+dy]+(p[o+dy+dx]-p[o+dy])*u-t)*v
	}
	return mix(o), mix(o + 1), mix(o + 2)
}

func (is *island) setBlur(on bool) {
	l := &is.cfg.Look
	l.BlurOn = on
	if on {
		if l.Opacity > .9 { // przy pełnym kryciu nie byłoby czego rozmywać
			l.Opacity = .6
		}
		is.blurNote = is.now + 9000
	}
	is.stay = is.now + 3000
	is.p.Save()
}
