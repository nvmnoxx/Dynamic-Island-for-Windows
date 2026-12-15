package widget

// Katalogi (zakładki) wyspy, zakładka ustawień General oraz lista i edycja alarmów.

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"wyspa/internal/gfx"
)

const (
	tabGeneral = 3
	alarmRows  = 4
	MaxAlarms  = 20
)

type tabItem struct {
	ID int  `json:"id"`
	On bool `json:"widoczny"`
}

// tabIcons i tabNames według numeru strony (pgMedia…pgWeather; 5 to ustawienia).
var tabIcons = []string{"note", "timer", "stoper", "alarm", "bell", "gear", "drop", "todo", "cloud", "clip", "calendar", "tray"}
var tabNames = []string{"Music", "Timer", "Stopwatch", "Alarm", "Notifications", "Settings", "Water", "To-Do", "Weather", "Clipboard", "Calendar", "Files"}

// defaultHidden: strony, które trzeba najpierw włączyć (zbierają dane albo wymagają ustawienia), więc nowa strona nie jest widoczna od razu.
func defaultHidden(p int) bool { return p == pgClip || p == pgCal || p == pgShelf }

// firstTabs: strony włączone przy pierwszym uruchomieniu, w tej kolejności; resztę użytkownik dodaje sam.
var firstTabs = []int{PgMedia, PgTimer, PgStop, pgAlarm, pgTodo, pgNotif}

// fixTabs pilnuje, żeby każdy katalog był na liście dokładnie raz.
func (is *Island) fixTabs() {
	if len(is.Cfg.Tabs) == 0 { // pierwsze uruchomienie
		for _, p := range firstTabs {
			is.Cfg.Tabs = append(is.Cfg.Tabs, tabItem{p, true})
		}
		for _, p := range TabPages {
			if !slices.Contains(firstTabs, p) {
				is.Cfg.Tabs = append(is.Cfg.Tabs, tabItem{p, false})
			}
		}
	}
	var out []tabItem
	seen := map[int]bool{}
	for _, t := range is.Cfg.Tabs {
		if slices.Contains(TabPages, t.ID) && !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	for _, i := range TabPages { // nowe strony dochodzą na koniec listy, widoczne
		if !seen[i] {
			out = append(out, tabItem{i, !defaultHidden(i)})
		}
	}
	is.Cfg.Tabs = out
}

func (is *Island) visibleTabs() []int {
	var out []int
	for _, t := range is.Cfg.Tabs {
		if t.On {
			out = append(out, t.ID)
		}
	}
	return out
}

func (is *Island) tabOn(p int) bool {
	for _, t := range is.Cfg.Tabs {
		if t.ID == p {
			return t.On
		}
	}
	return false
}

// setTabOn pokazuje albo ukrywa stronę na pasku.
func (is *Island) setTabOn(p int, on bool) {
	for i := range is.Cfg.Tabs {
		if is.Cfg.Tabs[i].ID == p {
			is.Cfg.Tabs[i].On = on
		}
	}
}

// homeTab: co otworzyć, gdy nic się nie dzieje.
func (is *Island) homeTab() int {
	v := is.visibleTabs()
	for _, p := range v {
		if p != PgMedia || is.media != nil {
			return p
		}
	}
	if len(v) > 0 {
		return v[0]
	}
	return PgSettings
}

// badge: licznik przy dzwonku; bez katalogu powiadomień nie ma czego otwierać.
func (is *Island) badge() int {
	if !is.tabOn(pgNotif) {
		return 0
	}
	return is.unseen()
}

func (is *Island) clock() string {
	if is.Cfg.Seconds {
		return is.t.Format("15:04:05")
	}
	return is.t.Format("15:04")
}

func (is *Island) seg(c *gfx.Canvas, x, y, w, h float32, t string, on bool, id string, arg int) {
	ba, al := float32(.07), float32(.6)
	if is.zone(x, y, w, h, id, arg) {
		ba = .12
	}
	if on {
		ba, al = .2, 1
	}
	c.Rect(x, y, w, h, h/2, White, ba)
	c.Text(x+w/2, y+h/2+4.6, gfx.Ellipsis(t, 13, gfx.Semi, w-12), 13, gfx.Semi, .5, White, al)
}

func (is *Island) pageGeneral(c *gfx.Canvas) {
	y := float32(56)
	c.Text(22, y+20, Tr("Language"), 13, gfx.Reg, 0, White, 1)
	is.seg(c, 130, y, 109, 30, "English", is.Cfg.Lang != "pl", "lang", 0)
	is.seg(c, 245, y, 109, 30, "Polski", is.Cfg.Lang == "pl", "lang", 1)
	y += 37
	for _, o := range []struct {
		arg int
		t   string
		on  bool
		al  float32
	}{
		{6, Tr("Show the clock"), !is.Cfg.NoClock, 1},
		{5, Tr("Show seconds in the clock"), is.Cfg.Seconds, map[bool]float32{true: .45, false: 1}[is.Cfg.NoClock]},
	} {
		if is.zone(14, y, pageW-28, 30, "opt", o.arg) {
			c.Rect(14, y, pageW-28, 30, 12, White, .06)
		}
		c.Text(22, y+19.6, o.t, 13, gfx.Reg, 0, White, o.al)
		is.toggleAt(c, pageW-40, y+15, o.on)
		y += 33
	}
	y += 7
	c.Text(22, y+14, Tr("Tabs"), 13, gfx.Semi, 0, White, 1)
	y += 22
	for i, t := range is.Cfg.Tabs {
		al := float32(.45)
		if t.On {
			al = 1
		}
		c.Rect(14, y, pageW-28, 31, 12, White, .06)
		c.Icon(tabIcons[t.ID], 33, y+15.5, 16, White, al)
		c.Text(52, y+20, Tr(tabNames[t.ID]), 13, gfx.Reg, 0, White, al)
		for k, b := range []struct {
			id, ic string
			ok     bool
		}{{"tabup", "up", i > 0}, {"tabdn", "down", i < len(is.Cfg.Tabs)-1}} {
			cx := float32(pageW - 116 + k*28)
			a := float32(.18)
			if b.ok {
				a = .7
				if is.zone(cx-14, y, 28, 31, b.id, i) {
					c.Circle(cx, y+15.5, 12, White, .14)
					a = 1
				}
			}
			c.Icon(b.ic, cx, y+15.5, 14, White, a)
		}
		is.zone(pageW-66, y, 52, 31, "tabon", i)
		is.toggleAt(c, pageW-40, y+15.5, t.On)
		y += 34
	}
}

// --- alarmy ---

func (is *Island) editAlarm(i int) {
	is.aed = i + 1
	is.lbl.txt, is.lbl.cur, is.lbl.from, is.lbl.all = nil, 0, 0, false
	is.lbl.insert(is.Cfg.Alarms[i].Label)
}

func (is *Island) endLabel() {
	if !is.lblOn {
		return
	}
	is.lblOn = false
	if i := is.aed - 1; i >= 0 && i < len(is.Cfg.Alarms) {
		is.Cfg.Alarms[i].Label = strings.TrimSpace(is.lbl.String())
		is.p.Save()
	}
	is.LeftAt = is.Now
	is.setFocus(false)
}

func (a *alarm) when() string {
	switch {
	case a.Snooze > 0:
		return Tr("Snoozed")
	case a.Daily:
		return Tr("Every day")
	}
	return Tr("Once")
}

func (is *Island) pageAlarm(c *gfx.Canvas) {
	if is.aed > 0 {
		is.alarmEditor(c, is.aed-1)
		return
	}
	n := len(is.Cfg.Alarms)
	c.Text(22, 33, Tr("Alarms"), 14, gfx.Semi, 0, White, 1)
	if n < MaxAlarms {
		is.round(c, pageW-32, 29, 14, "plus", 14, orange, onAcc, .94, "anew", 0)
	}
	if n == 0 {
		c.Text(pageW/2, 78, Tr("No alarms"), 14, gfx.Semi, .5, White, 1)
		c.Text(pageW/2, 98, Tr("Add an alarm with the plus button"), 12.5, gfx.Reg, .5, gray, 1)
		return
	}
	is.ascroll = max(0, min(is.ascroll, n-alarmRows))
	for k := 0; k < alarmRows && k+is.ascroll < n; k++ {
		i := k + is.ascroll
		a := &is.Cfg.Alarms[i]
		y := 46 + float32(k)*52
		on := a.On || a.Snooze > 0
		al, ba := float32(.45), float32(.05)
		if on {
			al, ba = 1, .1
		}
		if is.zone(14, y, pageW-28, 48, "aedit", i) {
			ba += .05
		}
		c.Rect(14, y, pageW-28, 48, 16, White, ba)
		c.Text(26, y+33, fmt.Sprintf("%02d:%02d", a.H, a.M), 26, gfx.Semi, 0, White, al)
		t := a.Label
		if t == "" {
			t = Tr("Alarm")
		}
		c.Text(112, y+21, gfx.Ellipsis(t, 13, gfx.Semi, pageW-112-70), 13, gfx.Semi, 0, White, al)
		c.Text(112, y+38, a.when(), 12, gfx.Reg, 0, gray, 1)
		is.zone(pageW-70, y, 56, 48, "aon", i)
		is.toggleAt(c, pageW-42, y+24, on)
	}
	if n > alarmRows {
		h := float32(alarmRows*52 - 4)
		th := h * alarmRows / float32(n)
		c.Rect(pageW-9, 46+(h-th)*float32(is.ascroll)/float32(n-alarmRows), 3, th, 1.5, White, .3)
	}
}

func (is *Island) alarmEditor(c *gfx.Canvas, i int) {
	a := &is.Cfg.Alarms[i]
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
			c.Icon(ic, cx, yy, 18, White, aa)
		}
		c.Text(cx, 79, fmt.Sprintf("%02d", v), 42, gfx.Semi, .5, White, 1)
	}
	c.Text(96, 76, ":", 38, gfx.Semi, .5, White, 1)
	is.seg(c, 190, 18, 164, 28, Tr("Once"), !a.Daily, "arep", 0)
	is.seg(c, 190, 50, 164, 28, Tr("Every day"), a.Daily, "arep", 1)
	is.pill(c, 190, 84, 164, 28, Tr("Delete"), red, red, .18, "adel", 0)

	const y, fw = 122, pageW - 36
	ba := float32(.1)
	if is.zone(18, y, fw, 34, "albl", 0) || is.lblOn {
		ba = .16
	}
	c.Rect(18, y, fw, 34, 17, White, ba)
	e := &is.lbl
	if len(e.txt) == 0 {
		c.Text(34, y+21.8, Tr("Label, e.g. Wake up"), 13, gfx.Reg, 0, gray, 1)
	}
	t, cx := e.visible(13, fw-34)
	if e.all && t != "" {
		c.Rect(32, y+7, gfx.Measure(t, 13, gfx.Reg)+4, 20, 4, blue, .6)
	}
	c.Text(34, y+21.8, t, 13, gfx.Reg, 0, White, 1)
	if is.lblOn && !e.all && math.Mod(is.anim, 1) < .55 {
		c.Rect(34+cx, y+8, 1.6, 18, .8, White, 1)
	}
	is.pill(c, 18, 164, fw, 34, Tr("Done"), orange, onAcc, .94, "adone", 0)
}
