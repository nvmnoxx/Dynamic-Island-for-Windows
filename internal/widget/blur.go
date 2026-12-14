package widget

// Rozmyte tło przezroczystej wyspy: obraz ekranu spod wyspy jest zmniejszany, rozmywany i rysowany zamiast prześwitu.

import "math"

// blurOn: rozmycie widać tylko wtedy, gdy wyspa w ogóle przepuszcza tło.
func (is *Island) BlurOn() bool {
	return is.Cfg.Look.BlurOn && !is.NoBlur && is.Cfg.Look.Opacity < .995
}

// blurSigma: siła rozmycia w pikselach ekranu dla skali z.
func (is *Island) BlurSigma(z float32) float32 {
	v := float64(is.Cfg.Look.Blur)
	return float32(1+27*math.Pow(v, 1.5)) * z
}

// blurArea: obszar, który wyspa zajmuje teraz albo zajmie po animacji, z zapasem na rozmycie.
func (is *Island) BlurArea(z float32) (x, y, w, h int) {
	pad := 2 * is.BlurSigma(1)
	half := max(is.W.v, is.W.To)/2 + is.ear() + pad
	r := half
	if is.bub.v > 1 || is.bub.To > 1 {
		r += is.bubGap() + 2 + 38
	}
	b := max(is.Y.v, is.Y.To) + max(is.H.v, is.H.To) + pad
	x = int(math.Floor(float64(-half * z)))
	return x, 0, int(math.Ceil(float64(r*z))) - x, int(math.Ceil(float64(max(b, 1) * z)))
}

func (is *Island) setBlur(on bool) {
	l := &is.Cfg.Look
	l.BlurOn = on
	if on {
		if l.Opacity > .9 { // przy pełnym kryciu nie byłoby czego rozmywać
			l.Opacity = .6
		}
		is.blurNote = is.Now + 9000
	}
	is.stay = is.Now + 3000
	is.p.Save()
}
