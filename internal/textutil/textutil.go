package textutil

import (
	"strings"
	"unicode"
)

// fold zostawia same litery i cyfry, żeby ozdobniki i emoji w nicku nie przeszkadzały.
func Fold(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
