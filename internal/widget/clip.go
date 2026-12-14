package widget

// Strona „Schowek”: ostatnio skopiowane teksty. Historia jest tylko w pamięci i znika po zamknięciu programu.
// Teksty z menedżerów haseł (flagi schowka Windows) są pomijane, a treść nigdy nie trafia do dziennika.

import (
	"fmt"
	"strings"

	"wyspa/internal/gfx"
)

// clipEntry: jeden skopiowany tekst; At to czas skopiowania w ms.
type clipEntry struct {
	Text string
	At   int64
}

const (
	clipW     = 520 // szerokość strony
	clipRows  = 5   // tyle wpisów widać naraz
	clipRowH  = 34
	clipGap   = 4
	clipX     = 190 // początek listy
	clipMaxN  = 20  // tyle wpisów pamiętamy
	clipMaxB  = 100000
	clipEvery = 400 // co ile ms sprawdzamy schowek
)

// tickClip dopisuje do historii to, co użytkownik właśnie skopiował.
func (is *Island) tickClip() {
	if !is.Cfg.ClipOn || is.Now-is.clipPoll < clipEvery {
		return
	}
	is.clipPoll = is.Now
	seq := is.p.ClipSeq()
	if !is.clipInit { // to, co leżało w schowku przed włączeniem, nie trafia do historii
		is.clipInit, is.clipSeq = true, seq
		return
	}
	if seq == is.clipSeq {
		return
	}
	is.clipSeq = seq
	if s, ok := is.p.ClipText(); ok {
		is.addClip(s)
	}
}

// addClip dodaje tekst na początek historii; ten sam tekst nie powtarza się.
func (is *Island) addClip(s string) {
	if strings.TrimSpace(s) == "" || len(s) > clipMaxB {
		return
	}
	out := make([]clipEntry, 0, clipMaxN)
	out = append(out, clipEntry{s, is.Now})
	for _, c := range is.clips {
		if c.Text != s && len(out) < clipMaxN {
			out = append(out, c)
		}
	}
	is.clips = out
	is.cscroll = 0
}

// setClipOn włącza albo wyłącza historię; wyłączenie czyści zapamiętane teksty.
func (is *Island) setClipOn(on bool) {
	is.Cfg.ClipOn = on
	is.clipInit = false
	if on {
		is.setTabOn(pgClip, true)
	} else {
		is.clips, is.cscroll = nil, 0
	}
	is.p.Save()
}

func (is *Island) clickClip(id string, arg int) {
	switch id {
	case "clipuse":
		if arg >= 0 && arg < len(is.clips) {
			is.p.SetClip(is.clips[arg].Text)
			is.clipSeq = is.p.ClipSeq()
			is.clipFlash, is.clipFlashAt = is.clips[arg].At, is.Now+1400
		}
	case "clipdel":
		if arg >= 0 && arg < len(is.clips) {
			is.clips = append(is.clips[:arg:arg], is.clips[arg+1:]...)
			is.cscroll = max(0, min(is.cscroll, len(is.clips)-clipRows))
		}
	case "clipclear":
		is.clips, is.cscroll = nil, 0
	case "clipon":
		is.setClipOn(true)
	}
}

func (is *Island) clipPageH() float32 {
	return 16 + float32(clipRows)*(clipRowH+clipGap) + 50
}

// clipLine: pierwsza niepusta linijka tekstu, bez tabulatorów.
func clipLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(strings.ReplaceAll(l, "\t", " ")); l != "" {
			return l
		}
	}
	return ""
}

// clipAge: jak dawno skopiowano, krótko.
func clipAge(at, now int64) string {
	d := (now - at) / 1000
	switch {
	case d < 60:
		return Tr("now")
	case d < 3600:
		return fmt.Sprintf(Tr("%d min"), d/60)
	}
	return fmt.Sprintf(Tr("%d h"), d/3600)
}

func (is *Island) pageClip(c *gfx.Canvas) {
	l := is.clips
	c.Text(22, 34, Tr("Clipboard"), 14, gfx.Semi, 0, White, 1)
	if !is.Cfg.ClipOn {
		c.Text(22, 96, "–", 44, gfx.Semi, 0, gray, 1)
		c.Text(22, 120, Tr("History is off"), 12.5, gfx.Reg, 0, gray, 1)
		w := float32(clipW - clipX - 18)
		cx := float32(clipX) + w/2
		for i, s := range gfx.Wrap(Tr("Remembers the last copied texts. Kept in memory only, never saved."), 13, gfx.Reg, w-40, 3) {
			c.Text(cx, 80+float32(i)*19, s, 13, gfx.Reg, .5, gray, 1)
		}
		by := float32(150)
		a := float32(.9)
		if is.zone(cx-60, by, 120, 34, "clipon", 0) {
			a = 1
		}
		c.Rect(cx-60, by, 120, 34, 17, blue, a)
		c.Text(cx, by+22, Tr("Turn on"), 13, gfx.Semi, .5, White, 1)
		return
	}
	c.Text(22, 96, fmt.Sprintf("%d", len(l)), 44, gfx.Semi, 0, White, 1)
	c.Text(22, 120, Tr("Copied texts"), 12.5, gfx.Reg, 0, gray, 1)
	if len(l) > 0 {
		a := float32(.5)
		if is.zone(22, 134, 80, 24, "clipclear", 0) {
			a = .9
		}
		c.Text(22, 150, Tr("Clear all"), 12.5, gfx.Reg, 0, White, a)
	}
	w := float32(clipW - clipX - 18)
	y := float32(16)
	if len(l) == 0 {
		c.Text(clipX+w/2, y+90, Tr("Copy some text and it appears here."), 13, gfx.Reg, .5, gray, 1)
	}
	is.cscroll = max(0, min(is.cscroll, len(l)-clipRows))
	for i := is.cscroll; i < len(l) && i < is.cscroll+clipRows; i++ {
		e := l[i]
		hot := is.zone(clipX, y, w-36, clipRowH, "clipuse", i)
		ba := float32(.06)
		if hot {
			ba = .1
		}
		cy := y + clipRowH/2
		if e.At == is.clipFlash && is.Now < is.clipFlashAt {
			c.Rect(clipX, y, w, clipRowH, 12, green, .16)
			c.Icon("check", clipX+18, cy, 12, green, 1)
			c.Text(clipX+36, cy+4.6, Tr("Copied. Paste it with Ctrl+V."), 13, gfx.Reg, 0, White, 1)
		} else {
			c.Rect(clipX, y, w, clipRowH, 12, White, ba)
			c.Icon("clip", clipX+18, cy, 13, White, .55)
			age := clipAge(e.At, is.Now)
			aw := gfx.Measure(age, 11, gfx.Reg)
			txt := gfx.Ellipsis(clipLine(e.Text), 13, gfx.Reg, w-36-44-aw)
			c.Text(clipX+36, cy+4.6, txt, 13, gfx.Reg, 0, White, 1)
			c.Text(clipX+w-40-aw, cy+4, age, 11, gfx.Reg, 0, gray, .8)
		}
		dx := clipX + w - 18
		if is.zone(dx-14, y+3, 28, clipRowH-6, "clipdel", i) {
			c.Circle(dx, cy, 12, White, .12)
		}
		c.Icon("x", dx, cy, 11, White, map[bool]float32{true: .9, false: .35}[hot])
		y += clipRowH + clipGap
	}
	if n := len(l); n > clipRows { // pasek przewijania
		h := float32(clipRows*(clipRowH+clipGap)) - clipGap
		c.Rect(clipW-10, 16, 3, h, 1.5, White, .1)
		c.Rect(clipW-10, 16+h*float32(is.cscroll)/float32(n), 3, h*clipRows/float32(n), 1.5, White, .4)
	}
}
