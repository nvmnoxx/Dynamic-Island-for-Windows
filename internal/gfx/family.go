package gfx

// Rodziny czcionek wyspy (Ustawienia → Wygląd): systemowa (Segoe UI), „Nothing” z kropkową Doto
// do dużych napisów i Space Mono. Doto i Space Mono są wbudowane w program (licencja OFL, fonts/).

import (
	"embed"
	"sync"
)

const (
	FamSystem  = iota // Segoe UI (na podglądzie Open Sans)
	FamNothing        // duże napisy kropkami (Doto), reszta systemowa
	FamMono           // Space Mono
	FamN
)

// Family: rodzina, którą rysuje teraz Text i mierzy Measure. Wyspa ustawia ją przed każdą klatką
// (Look.Apply), okna ustawień i powitania rysują zawsze czcionką systemową.
var Family int

// DotMin: od tej wielkości (punkty) napisy w stylu Nothing są kropkowe, czyli prawie wszystkie; tylko
// najmniejsze dopiski zostają czcionką systemową. Same liczby są kropkowe już od DotNum.
const (
	DotMin = 10.5
	DotNum = 9.5
)

// pickSize: wielkość, według której wybieramy czcionkę dla całego napisu (żeby jeden napis nie mieszał
// kropek ze zwykłymi literami). W stylu Nothing liczby są kropkowe od mniejszej wielkości.
func pickSize(s string, size float32) float32 {
	if Family != FamNothing || size >= DotMin || size < DotNum {
		return size
	}
	digit := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digit = true
		case r == ':' || r == '.' || r == ',' || r == ' ' || r == '-' || r == '−' || r == '+' || r == '%' || r == '°' || r == '/':
		default:
			return size
		}
	}
	if digit {
		return DotMin
	}
	return size
}

//go:embed fonts/*.ttf
var fontFiles embed.FS

var extra = sync.OnceValue(func() (e struct {
	mono [2]*TTF
	dot  *TTF
}) {
	load := func(n string) *TTF {
		b, err := fontFiles.ReadFile("fonts/" + n)
		if err != nil {
			return nil
		}
		f, _ := parseTTF(b)
		return f
	}
	e.mono[0], e.mono[1] = load("SpaceMono-Regular.ttf"), load("SpaceMono-Bold.ttf")
	e.dot = load("Doto-ExtraBold.ttf")
	return
})

// face: czcionka dla grubości w i wielkości size w bieżącej rodzinie oraz mnożnik wielkości,
// który wyrównuje szerokość napisów do czcionki systemowej (układ wyspy jest pod nią liczony).
func (fs *FontSet) face(w int, size float32) (*TTF, float32) {
	switch Family {
	case FamMono:
		e := extra()
		f := e.mono[1]
		if w == Reg {
			f = e.mono[0]
		}
		if f != nil {
			return f, .84
		}
	case FamNothing:
		if size >= DotMin {
			if f := extra().dot; f != nil {
				if size < 16 { // drobny tekst: kropkowa czcionka jest szersza od Segoe UI, więc nie powiększamy
					return f, 1
				}
				return f, 1.08
			}
		}
	}
	return fs.Main[w], 1
}

// WithFamily rysuje f inną rodziną czcionek (np. podgląd motywu w oknie ustawień).
func WithFamily(fam int, f func()) {
	old := Family
	Family = fam
	defer func() { Family = old }()
	f()
}
