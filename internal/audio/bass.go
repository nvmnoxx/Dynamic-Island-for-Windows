package audio

// Bas do pulsowania gradientu na stronie muzyki z napisami: filtr pasmowy wokół 125 Hz
// i obwiednia odniesiona do ostatnich mocnych uderzeń (głośność muzyki nie ma znaczenia).

import "math"
import "wyspa/internal/gfx"

const (
	bassHz = 125 // środek pasma
	bassQ  = 1.4 // szerokość pasma: mniej więcej 85–170 Hz
)

// bassMeter liczy poziom pasma 125 Hz z próbek mono.
type BassMeter struct {
	Rate               float64
	b0, b2, a1, a2     float64 // filtr pasmowy (biquad, wzmocnienie 0 dB w środku pasma)
	x1, x2, y1, y2     float64
	att, rel, fall     float64 // współczynniki obwiedni na jedną próbkę
	Env, peak, quietAt float64
}

func NewBassMeter(rate float64) *BassMeter {
	w := 2 * math.Pi * bassHz / rate
	al := math.Sin(w) / (2 * bassQ)
	a0 := 1 + al
	k := func(sec float64) float64 { return 1 - math.Exp(-1/(sec*rate)) }
	return &BassMeter{Rate: rate, b0: al / a0, b2: -al / a0, a1: -2 * math.Cos(w) / a0, a2: (1 - al) / a0,
		att: k(.004), rel: k(.14), fall: k(1.5)}
}

// feed przepuszcza próbki przez filtr: obwiednia rośnie od razu, opada w ~140 ms,
// a poziom odniesienia (ostatnie mocne uderzenie) opada przez 1–2 sekundy.
func (b *BassMeter) Feed(x []float32) {
	for _, s := range x {
		v := float64(s)
		y := b.b0*v + b.b2*b.x2 - b.a1*b.y1 - b.a2*b.y2
		b.x2, b.x1, b.y2, b.y1 = b.x1, v, b.y1, y
		a := math.Abs(y)
		if a > b.Env {
			b.Env += (a - b.Env) * b.att
		} else {
			b.Env += (a - b.Env) * b.rel
		}
		if b.Env > b.peak {
			b.peak = b.Env
		} else {
			b.peak += (b.Env - b.peak) * b.fall
		}
	}
}

// level: siła bieżącego uderzenia basu względem ostatnich (0..1); cisza i stały szum dają mało.
func (b *BassMeter) Level() float32 {
	if b.peak < 2e-4 {
		return 0
	}
	return float32(gfx.Clamp01(float32((b.Env/b.peak - .35) / .65)))
}
