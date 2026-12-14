//go:build !windows

package widget

import (
	"fmt"
	"testing"
)

func TestAnimFrames(t *testing.T) {
	is, _ := mk()
	is.SetMedia(sampleMedia())
	at := run(is, base, 5)
	is.Cfg.Timer.start(is.Now)
	shot := func(n string) {
		c, x, y := frame(is, 1)
		d := desk(430, 250)
		compose(d, c, x, y, 215, 0)
		savePNG("/tmp/prev/"+n+".png", d)
	}
	for i := 0; i < 4; i++ {
		at = run(is, at, .051)
		shot(fmt.Sprintf("a%d", i))
	}
	at = run(is, at, 1)
	is.Hover = true
	is.openPage(PgMedia)
	for i := 0; i < 6; i++ {
		at = run(is, at, .051)
		shot(fmt.Sprintf("b%d", i))
	}
	at = run(is, at, 1)
	is.Hover, is.open = false, false
	for i := 0; i < 2; i++ {
		at = run(is, at, .067)
		shot(fmt.Sprintf("c%d", i))
	}
}
