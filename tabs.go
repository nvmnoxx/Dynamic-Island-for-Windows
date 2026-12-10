package main

// Katalogi (zakładki) wyspy, zakładka ustawień General oraz lista i edycja alarmów.

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	tabGeneral = 3
	alarmRows  = 4
	maxAlarms  = 20
)

type tabItem struct {
	ID int  `json:"id"`
	On bool `json:"widoczny"`
}

// tabIcons i tabNames według numeru strony (pgMedia…pgWeather; 5 to ustawienia).
var tabIcons = []string{"note", "timer", "stoper", "alarm", "bell", "gear", "drop", "todo", "cloud"}
var tabNames = []string{"Music", "Timer", "Stopwatch", "Alarm", "Notifications", "Settings", "Water", "To-Do", "Weather"}

// fixTabs pilnuje, żeby każdy katalog był na liście dokładnie raz.
func (is *island) fixTabs() {
	var out []tabItem
	seen := map[int]bool{}
	for _, t := range is.cfg.Tabs {
		if slices.Contains(tabPages, t.ID) && !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	for _, i := range tabPages { // nowe strony dochodzą na koniec listy, widoczne
		if !seen[i] {
			out = append(out, tabItem{i, true})
		}
	}
	is.cfg.Tabs = out
}

func (is *island) visibleTabs() []int {
	var out []int
	for _, t := range is.cfg.Tabs {
		if t.On {
			out = append(out, t.ID)
		}
	}
	return out
}

func (is *island) tabOn(p int) bool {
	for _, t := range is.cfg.Tabs {
		if t.ID == p {
			return t.On
		}
	}
	return false
}

// homeTab: co otworzyć, gdy nic się nie dzieje.
func (is *island) homeTab() int {
	v := is.visibleTabs()
	for _, p := range v {
		if p != pgMedia || is.media != nil {
			return p
		}
	}
	if len(v) > 0 {
		return v[0]
	}
	return pgSettings
}

// badge: licznik przy dzwonku; bez katalogu powiadomień nie ma czego otwierać.
func (is *island) badge() int {
	if !is.tabOn(pgNotif) {
		return 0
	}
	return is.unseen()
}

func (is *island) clock() string {
	if is.cfg.Seconds {
		return is.t.Format("15:04:05")
	}
	return is.t.Format("15:04")
}

func (is *island) seg(c *canvas, x, y, w, h float32, t string, on bool, id string, arg int) {
	ba, al := float32(.07), float32(.6)
	if is.zone(x, y, w, h, id, arg) {
		ba = .12
	}
	if on {
		ba, al = .2, 1
	}
	c.rect(x, y, w, h, h/2, white, ba)
	c.text(x+w/2, y+h/2+4.6, ellipsis(t, 13, semi, w-12), 13, semi, .5, white, al)
}

func (is *island) pageGeneral(c *canvas) {
	y := float32(56)
	c.text(22, y+20, tr("Language"), 13, reg, 0, white, 1)
	is.seg(c, 130, y, 109, 30, "English", is.cfg.Lang != "pl", "lang", 0)
	is.seg(c, 245, y, 109, 30, "Polski", is.cfg.Lang == "pl", "lang", 1)
	y += 37
	for _, o := range []struct {
		arg int
		t   string
		on  bool
		al  float32
	}{
		{6, tr("Show the clock"), !is.cfg.NoClock, 1},
		{5, tr("Show seconds in the clock"), is.cfg.Seconds, map[bool]float32{true: .45, false: 1}[is.cfg.NoClock]},
	} {
		if is.zone(14, y, pageW-28, 30, "opt", o.arg) {
			c.rect(14, y, pageW-28, 30, 12, white, .06)
		}
		c.text(22, y+19.6, o.t, 13, reg, 0, white, o.al)
		is.toggleAt(c, pageW-40, y+15, o.on)
		y += 33
	}
	y += 7
	c.text(22, y+14, tr("Tabs"), 13, semi, 0, white, 1)
	y += 22
	for i, t := range is.cfg.Tabs {
		al := float32(.45)
		if t.On {
			al = 1
		}
		c.rect(14, y, pageW-28, 31, 12, white, .06)
		c.icon(tabIcons[t.ID], 33, y+15.5, 16, white, al)
		c.text(52, y+20, tr(tabNames[t.ID]), 13, reg, 0, white, al)
		for k, b := range []struct {
			id, ic string
			ok     bool
		}{{"tabup", "up", i > 0}, {"tabdn", "down", i < len(is.cfg.Tabs)-1}} {
			cx := float32(pageW - 116 + k*28)
			a := float32(.18)
			if b.ok {
				a = .7
				if is.zone(cx-14, y, 28, 31, b.id, i) {
					c.circle(cx, y+15.5, 12, white, .14)
					a = 1
				}
			}
			c.icon(b.ic, cx, y+15.5, 14, white, a)
		}
		is.zone(pageW-66, y, 52, 31, "tabon", i)
		is.toggleAt(c, pageW-40, y+15.5, t.On)
		y += 34
	}
}

// --- alarmy ---

func (is *island) editAlarm(i int) {
	is.aed = i + 1
	is.lbl.txt, is.lbl.cur, is.lbl.from, is.lbl.all = nil, 0, 0, false
	is.lbl.insert(is.cfg.Alarms[i].Label)
}

func (is *island) endLabel() {
	if !is.lblOn {
		return
	}
	is.lblOn = false
	if i := is.aed - 1; i >= 0 && i < len(is.cfg.Alarms) {
		is.cfg.Alarms[i].Label = strings.TrimSpace(is.lbl.String())
		is.p.Save()
	}
	is.leftAt = is.now
	is.setFocus(false)
}

func (a *alarm) when() string {
	switch {
	case a.Snooze > 0:
		return tr("Snoozed")
	case a.Daily:
		return tr("Every day")
	}
	return tr("Once")
}

func (is *island) pageAlarm(c *canvas) {
	if is.aed > 0 {
		is.alarmEditor(c, is.aed-1)
		return
	}
	n := len(is.cfg.Alarms)
	c.text(22, 33, tr("Alarms"), 14, semi, 0, white, 1)
	if n < maxAlarms {
		is.round(c, pageW-32, 29, 14, "plus", 14, orange, onAcc, .94, "anew", 0)
	}
	if n == 0 {
		c.text(pageW/2, 78, tr("No alarms"), 14, semi, .5, white, 1)
		c.text(pageW/2, 98, tr("Add an alarm with the plus button"), 12.5, reg, .5, gray, 1)
		return
	}
	is.ascroll = max(0, min(is.ascroll, n-alarmRows))
	for k := 0; k < alarmRows && k+is.ascroll < n; k++ {
		i := k + is.ascroll
		a := &is.cfg.Alarms[i]
		y := 46 + float32(k)*52
		on := a.On || a.Snooze > 0
		al, ba := float32(.45), float32(.05)
		if on {
			al, ba = 1, .1
		}
		if is.zone(14, y, pageW-28, 48, "aedit", i) {
			ba += .05
		}
		c.rect(14, y, pageW-28, 48, 16, white, ba)
		c.text(26, y+33, fmt.Sprintf("%02d:%02d", a.H, a.M), 26, semi, 0, white, al)
		t := a.Label
		if t == "" {
			t = tr("Alarm")
		}
		c.text(112, y+21, ellipsis(t, 13, semi, pageW-112-70), 13, semi, 0, white, al)
		c.text(112, y+38, a.when(), 12, reg, 0, gray, 1)
		is.zone(pageW-70, y, 56, 48, "aon", i)
		is.toggleAt(c, pageW-42, y+24, on)
	}
	if n > alarmRows {
		h := float32(alarmRows*52 - 4)
		th := h * alarmRows / float32(n)
		c.rect(pageW-9, 46+(h-th)*float32(is.ascroll)/float32(n-alarmRows), 3, th, 1.5, white, .3)
	}
}

func (is *island) alarmEditor(c *canvas, i int) {
	a := &is.cfg.Alarms[i]
	for j, id := range []string{"ah", "am"} {
		cx, v := float32(56+j*80), a.H
		if j == 1 {
			v = a.M
		}
		for _, d := range []int{1, -1} {
			yy, ic, zy := float32(26), "up", float32(12)
			if d < 0 {
				yy, ic, zy = 102, "down", 64
			}
			aa := float32(.45)
			if is.zone(cx-36, zy, 72, 52, id, d*(i+1)) {
				aa = 1
			}
			c.icon(ic, cx, yy, 18, white, aa)
		}
		c.text(cx, 79, fmt.Sprintf("%02d", v), 42, semi, .5, white, 1)
	}
	c.text(96, 76, ":", 38, semi, .5, white, 1)
	is.seg(c, 190, 18, 164, 28, tr("Once"), !a.Daily, "arep", 0)
	is.seg(c, 190, 50, 164, 28, tr("Every day"), a.Daily, "arep", 1)
	is.pill(c, 190, 84, 164, 28, tr("Delete"), red, red, .18, "adel", 0)

	const y, fw = 122, pageW - 36
	ba := float32(.1)
	if is.zone(18, y, fw, 34, "albl", 0) || is.lblOn {
		ba = .16
	}
	c.rect(18, y, fw, 34, 17, white, ba)
	e := &is.lbl
	if len(e.txt) == 0 {
		c.text(34, y+21.8, tr("Label, e.g. Wake up"), 13, reg, 0, gray, 1)
	}
	t, cx := e.visible(13, fw-34)
	if e.all && t != "" {
		c.rect(32, y+7, measure(t, 13, reg)+4, 20, 4, blue, .6)
	}
	c.text(34, y+21.8, t, 13, reg, 0, white, 1)
	if is.lblOn && !e.all && math.Mod(is.anim, 1) < .55 {
		c.rect(34+cx, y+8, 1.6, 18, .8, white, 1)
	}
	is.pill(c, 18, 164, fw, 34, tr("Done"), orange, onAcc, .94, "adone", 0)
}
