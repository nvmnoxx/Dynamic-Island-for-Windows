package main

// Okno ustawień: osobne okno w stylu ustawień systemu, z paskiem bocznym kategorii, wyszukiwarką i kartami.
// Rysuje je ten sam renderer co wyspę. Zmienia te same ustawienia co zakładki na wyspie (te zostają bez zmian):
// wiersze wywołują is.click z tymi samymi poleceniami, więc zachowanie jest identyczne.

import (
	"fmt"
	"strings"
	"time"
)

// panel: zawartość osobnego okna (ustawienia, powitanie); okno systemowe tylko przekazuje mu zdarzenia.
type panel interface {
	draw(c *canvas)
	mouse(x, y float32, in bool)
	down()
	up()
	wheel(d int)
	key(vk int, ctrl bool) bool // true: zamknij okno
	typed(s string)
	clickable() bool
	size() (w, h, minW, minH float32) // minW == 0: stały rozmiar
	done() bool                       // true: okno ma się zamknąć (np. „Zaczynamy”)
}

// ui: strefy i mysz okna z panelem (jak is.zone na wyspie).
type ui struct {
	zones   []zone
	mx, my  float32
	hover   bool
	dy      float32 // przesunięcie przewijanej treści
	press   zone
	pressed bool
}

func (u *ui) zone(x, y, w, h float32, id string, arg int) bool {
	z := zone{x, y + u.dy, w, h, id, arg}
	u.zones = append(u.zones, z)
	return u.hover && u.in(z)
}

func (u *ui) in(z zone) bool {
	return u.mx >= z.x && u.mx < z.x+z.w && u.my >= z.y && u.my < z.y+z.h
}

// at: strefa pod kursorem; później dodane leżą wyżej.
func (u *ui) at() (zone, bool) {
	if !u.hover {
		return zone{}, false
	}
	for i := len(u.zones) - 1; i >= 0; i-- {
		if u.in(u.zones[i]) {
			return u.zones[i], true
		}
	}
	return zone{}, false
}

func (u *ui) clickable() bool { _, ok := u.at(); return ok }

func (u *ui) mouse(x, y float32, in bool) { u.mx, u.my, u.hover = x, y, in }

// pressDown/pressUp: kliknięcie liczy się, gdy przycisk puszczono nad tą samą strefą.
func (u *ui) pressDown() (zone, bool) {
	z, ok := u.at()
	u.press, u.pressed = z, ok
	return z, ok
}

func (u *ui) pressUp() (zone, bool) {
	z, ok := u.at()
	was := u.pressed
	u.pressed = false
	return z, ok && was && z.id == u.press.id && z.arg == u.press.arg
}

const (
	swW, swH       = 880, 620 // domyślny rozmiar okna (piksele logiczne)
	swMinW, swMinH = 720, 500
	swSide         = 236 // szerokość paska bocznego
	swCardMax      = 600 // najszersza karta
)

// rodzaje wierszy
const (
	rToggle = iota
	rChoice // kilka przycisków obok siebie
	rRadio  // jeden wybrany wiersz w grupie
	rSlider
	rStep // − wartość +
	rButton
	rColors
	rInfo
	rTab   // strona wyspy: w górę, w dół, przełącznik
	rField // pole tekstowe
	rPick  // klikany wiersz, np. wynik wyszukiwania
)

type srow struct {
	kind        int
	title, desc string
	icon        string
	on, dim     bool
	val         string   // wartość, napis na przycisku
	opts        []string // rChoice
	sel         int
	f           float32 // rSlider: położenie 0..1
	mid         bool    // rSlider: od środka
	colors      []string
	up, dn      bool // rTab: można przesunąć
	accent      bool // rButton: wyróżniony
	ed          *editor
	act         func(sub int)
	set         func(f float32) // rSlider
	tx, tw      float32         // rSlider: tor (ustawiane przy rysowaniu)
}

type sgroup struct {
	title string
	rows  []srow
	note  string
}

type ssec struct {
	name, icon string
	col        rgb
	groups     []sgroup
}

type setWin struct {
	ui
	is     *island
	sec    int
	q      editor // wyszukiwarka
	city   editor
	focus  *editor // pole, do którego trafia pisanie
	scroll float32
	maxScr float32
	h      float32
	rows   []srow // wiersze z ostatniej klatki; strefa „swrow” wskazuje numer wiersza
	drag   int    // przeciągany suwak: numer wiersza + 1
}

func newSetWin(is *island) *setWin {
	is.autoOn = is.p.Autostart(false, false)
	return &setWin{is: is, q: editor{kind: "search"}, city: editor{kind: "city"}}
}

func (sw *setWin) size() (w, h, minW, minH float32) { return swW, swH, swMinW, swMinH }
func (sw *setWin) done() bool                       { return false }

// numery kategorii
const (
	secGeneral = iota
	secLook
	secPages
	secMusic
	secNotif
	secWater
	secWeather
	secDiscord
	secUpdates
	secAbout // pod kartą programu na górze paska, nie na liście
)

func onOff(on bool) int {
	if on {
		return 1
	}
	return 0
}

// sections: wszystkie kategorie z wierszami; budowane od nowa w każdej klatce.
func (sw *setWin) sections() []ssec {
	is := sw.is
	cfg := &is.cfg
	l := &cfg.Look
	click := func(id string, arg int) func(int) { return func(int) { is.click(id, arg) } }
	tog := func(t, d string, on bool, act func(int)) srow {
		return srow{kind: rToggle, title: t, desc: d, on: on, act: act}
	}
	out := make([]ssec, secAbout+1)

	// ogólne
	vis := sgroup{title: tr("When to show the island")}
	for _, o := range []struct {
		v    int
		t, d string
	}{
		{visAuto, "Automatic", "Hides when a window is maximized"},
		{visAlways, "Always visible", "Even when nothing is happening"},
		{visActive, "When active", "Stays on during music, timer or stopwatch"},
		{visHidden, "Fully hidden", "Slides out when you point at the top edge"},
	} {
		vis.rows = append(vis.rows, srow{kind: rRadio, title: tr(o.t), desc: tr(o.d), on: cfg.Vis == o.v, act: click("vis", o.v)})
	}
	out[secGeneral] = ssec{name: tr("General"), icon: "gear", col: rgb{142, 142, 147}, groups: []sgroup{
		{rows: []srow{
			{kind: rChoice, title: tr("Language"), opts: []string{"English", "Polski"}, sel: onOff(cfg.Lang == "pl"), act: func(i int) { is.click("lang", i) }},
			tog(tr("Start with Windows"), "", is.autoOn, click("opt", 3)),
		}},
		{title: tr("Clock"), rows: []srow{
			tog(tr("Show the clock"), tr("Date, time and battery at the top of the expanded island"), !cfg.NoClock, click("opt", 6)),
			{kind: rToggle, title: tr("Show seconds in the clock"), on: cfg.Seconds, dim: cfg.NoClock, act: click("opt", 5)},
		}},
		{title: tr("Island"), rows: []srow{
			tog(tr("Expand on hover"), "", cfg.HoverOpen, click("opt", 0)),
			tog(tr("Show in full screen too"), "", cfg.Full, click("opt", 1)),
		}},
		vis,
	}}

	// wygląd
	look := ssec{name: tr("Appearance"), icon: "brush", col: rgb{191, 90, 242}}
	look.groups = append(look.groups, sgroup{rows: []srow{
		{kind: rChoice, title: tr("Style"), opts: []string{tr("Island"), tr("Notch")}, sel: onOff(l.Notch), act: func(i int) { is.click("style", i) }},
		{kind: rColors, title: tr("Background"), colors: bgColors, val: l.Bg, act: func(i int) { is.click("color", i) }},
		{kind: rColors, title: tr("Accent"), colors: accentColors, val: l.Accent, act: func(i int) { is.click("color", 10+i) }},
		{kind: rChoice, title: tr("Navigation"), desc: tr("Ctrl + scroll wheel switches pages anywhere on the island"), opts: []string{tr("Icons"), tr("Dots"), tr("None")}, sel: l.Nav, act: func(i int) { is.click("navstyle", i) }},
	}, note: tr("Pages at the bottom of the island: icons, dots or nothing. With Ctrl held, the scroll wheel moves to the next or previous page wherever the pointer is on the expanded island.")})
	var sl []srow
	for i := range sliders {
		s := &sliders[i]
		v := *s.at(l)
		r := srow{kind: rSlider, title: tr(s.name), val: s.show(v), f: (v - s.lo) / (s.hi - s.lo), mid: s.lo < 0,
			set: func(f float32) { is.setSlider(i, s.lo+f*(s.hi-s.lo)) }}
		if i == blurSl {
			if is.noBlur {
				sl = append(sl, srow{kind: rInfo, title: tr("Blur"), val: tr("Not available on this PC")})
				continue
			}
			sl = append(sl, tog(tr("Blur the background"), tr("With blur on, screenshots and recordings don't show the island"), l.BlurOn, click("blur", 0)))
			r.dim = !l.BlurOn
		}
		sl = append(sl, r)
	}
	look.groups = append(look.groups, sgroup{title: tr("Island"), rows: sl},
		sgroup{rows: []srow{{kind: rButton, title: tr("Reset to default"), desc: tr("Colors, size and position"), val: tr("Reset"), act: click("lookreset", 0)}}})
	out[secLook] = look

	// strony wyspy
	pages := sgroup{note: tr("Ctrl + scroll wheel switches pages. Settings are always last.")}
	for i, t := range cfg.Tabs {
		pages.rows = append(pages.rows, srow{kind: rTab, icon: tabIcons[t.ID], title: tr(tabNames[t.ID]), on: t.On, up: i > 0, dn: i < len(cfg.Tabs)-1,
			act: func(sub int) { is.click([]string{"tabon", "tabup", "tabdn", "tabon"}[sub&3], i) }})
	}
	out[secPages] = ssec{name: tr("Tabs"), icon: "pages", col: rgb{255, 159, 10}, groups: []sgroup{pages}}

	// muzyka
	out[secMusic] = ssec{name: tr("Music"), icon: "note", col: rgb{255, 55, 95}, groups: []sgroup{
		{rows: []srow{
			tog(tr("Lyrics"), tr("Synced lyrics from LRCLIB next to the music"), cfg.Lyrics, click("lyrics", 0)),
			{kind: rChoice, title: tr("Cover art"), opts: []string{tr("Square"), tr("Round")}, sel: onOff(l.Round), act: func(i int) { is.click("cover", i) }},
			tog(tr("Scroll wheel changes system volume"), tr("Otherwise it changes the volume of the music app"), cfg.SysVol, click("opt", 2)),
		}, note: tr("For lyrics, the song title, artist and length are sent to LRCLIB.")},
	}}

	// powiadomienia
	mute := srow{kind: rChoice, title: tr("Mute"), opts: []string{tr("Off"), tr("For 1 hour"), tr("Till tomorrow"), tr("Always")}, sel: 0,
		act: func(i int) { is.click("mute", []int{3, 0, 1, 2}[i]) }}
	if u := cfg.MuteUntil; u < 0 {
		mute.sel = 3
	} else if is.quiet() {
		mute.sel = -1
		mute.desc = tr("Muted until ") + time.UnixMilli(u).Format("15:04")
		if time.UnixMilli(u).Day() != is.t.Day() {
			mute.desc = tr("Muted until tomorrow, ") + time.UnixMilli(u).Format("15:04")
		}
	}
	muted := sgroup{title: tr("Muted apps"), note: tr("Apps you mute from a notification appear here.")}
	for i, m := range cfg.Muted {
		muted.rows = append(muted.rows, srow{kind: rButton, title: m.Name, val: tr("Unmute"), act: click("munapp", i)})
	}
	if len(muted.rows) > 0 {
		muted.note = ""
	}
	out[secNotif] = ssec{name: tr("Notifications"), icon: "bell", col: rgb{255, 69, 58}, groups: []sgroup{
		{rows: []srow{
			tog(tr("Receive notifications"), "", !cfg.NoNotifs, func(int) { cfg.NoNotifs = !cfg.NoNotifs; is.p.Save() }),
			tog(tr("Notification sound"), "", !cfg.NoSound, click("opt", 4)),
			{kind: rButton, title: tr("Notification access"), desc: tr("Windows must let the island read notifications"), val: tr("Open"),
				act: func(int) { is.p.OpenURI("ms-settings:privacy-notifications") }},
		}},
		{title: tr("Do not disturb"), rows: []srow{mute}},
		muted,
	}}

	// woda
	w := is.waterToday()
	out[secWater] = ssec{name: tr("Water"), icon: "drop", col: rgb{48, 176, 199}, groups: []sgroup{
		{rows: []srow{
			tog(tr("Reminders"), tr("Between 8:00 and 22:00, until you reach your goal"), w.On, click("won", 0)),
			{kind: rStep, title: tr("Daily goal"), val: fmtLiters(w.Goal) + " L", act: func(s int) { is.click("wgoal", s*2-3) }},
			{kind: rStep, title: tr("Glass"), val: fmt.Sprintf("%d ml", w.Glass), act: func(s int) { is.click("wglass", s*2-3) }},
			{kind: rStep, title: tr("Remind every"), val: fmt.Sprintf(tr("%d min"), w.Every), dim: !w.On, act: func(s int) { is.click("wevery", s*2-3) }},
		}},
	}}

	// pogoda
	wc := &cfg.Weather
	place := tr("Not set")
	if wc.City != "" {
		place = wc.City
	}
	find := sgroup{rows: []srow{
		{kind: rChoice, title: tr("Forecast"), opts: []string{tr("Hours"), tr("Days")}, sel: onOff(wc.Days), act: func(i int) { is.click("wxview", i) }},
		{kind: rInfo, title: tr("City"), val: place},
		{kind: rField, val: tr("Search for a city and press Enter"), ed: &sw.city, act: func(int) { sw.focus = &sw.city }},
	}, note: tr("Weather comes from Open-Meteo. Only the city name and its coordinates are sent.")}
	switch {
	case is.cityBusy:
		find.rows = append(find.rows, srow{kind: rInfo, title: tr("Searching…")})
	case is.cityErr:
		find.rows = append(find.rows, srow{kind: rInfo, title: tr("Couldn't connect. Try again.")})
	case is.cityNone:
		find.rows = append(find.rows, srow{kind: rInfo, title: tr("No city found")})
	}
	for i, c := range is.cities {
		find.rows = append(find.rows, srow{kind: rPick, icon: "nav", title: c.Name, desc: c.Region, on: c.Name == wc.City && c.Region == wc.Region,
			act: func(int) { is.click("wxpick", i); sw.city.txt, sw.city.cur = nil, 0 }})
	}
	out[secWeather] = ssec{name: tr("Weather"), icon: "cloud", col: rgb{90, 200, 250}, groups: []sgroup{find}}

	// Discord
	st, set := tr("Not set up"), tr("Set up")
	if is.discordLinked() {
		st, set = tr("Waiting for Discord to start…"), tr("Change")
		if is.dc.state == "on" {
			st = tr("Connected")
			if is.dc.info != "" {
				st += tr(" as ") + is.dc.info
			}
		}
	}
	link := sgroup{title: tr("Exact replies"), rows: []srow{
		{kind: rInfo, title: tr("Status"), val: st},
		{kind: rButton, title: tr("Connection"), desc: tr("Set up on the island, in Settings → Discord"), val: set, act: func(int) {
			is.setTab = 2
			is.openPage(pgSettings)
			is.leftAt = is.now + 4000
		}},
	}, note: tr("Replies go exactly to the channel the message came from.")}
	if is.discordLinked() {
		link.rows = append(link.rows, srow{kind: rButton, title: tr("Disconnect"), val: tr("Disconnect"), act: click("doff", 0)})
	}
	out[secDiscord] = ssec{name: "Discord", icon: "chat", col: rgb{88, 101, 242}, groups: []sgroup{link,
		{title: tr("Calls"), rows: []srow{{kind: rInfo, icon: "phone", title: tr("Incoming calls"), desc: tr("Accept, decline or ignore on the island")}}},
	}}

	// aktualizacje
	u := &is.upd
	stl, _ := is.updStatus()
	upd := srow{kind: rButton, title: tr("Status"), desc: strings.Join(stl, " "), val: tr("Check for updates"), act: click("ucheck", 0)}
	switch u.state {
	case "check":
		upd.kind, upd.val = rInfo, ""
	case "new":
		upd.val, upd.accent, upd.act = fmt.Sprintf(tr("Update to %s"), u.rel.Ver), true, click("uget", 0)
	case "get":
		upd.kind, upd.val = rInfo, fmt.Sprintf("%d%%", int(u.pct*100))
	case "restart", "bye":
		upd.kind = rInfo
		if u.state == "restart" && !u.user {
			upd.kind, upd.val, upd.accent, upd.act = rButton, tr("Restart now"), true, click("urestart", 0)
		}
	case "error":
		upd.val, upd.act = tr("Try again"), click("uretry", 0)
	}
	out[secUpdates] = ssec{name: tr("Updates"), icon: "update", col: rgb{48, 209, 88}, groups: []sgroup{
		{rows: []srow{{kind: rInfo, title: tr("Version"), val: appVersion}, upd}},
		{rows: []srow{
			tog(tr("Check for updates automatically"), "", !cfg.NoUpdCheck, click("uopt", 0)),
			tog(tr("Install updates automatically"), "", cfg.AutoUpdate, click("uopt", 1)),
		}, note: tr("Updates come from GitHub. Your settings stay.")},
	}}

	// o programie
	out[secAbout] = ssec{name: tr("About"), icon: "info", col: rgb{142, 142, 147}, groups: []sgroup{
		{rows: []srow{
			{kind: rButton, title: tr("Welcome screen"), desc: tr("What's new in this version"), val: tr("Show"), act: func(int) { is.p.Window("welcome") }},
			{kind: rButton, title: "GitHub", desc: tr("Source code and downloads"), val: tr("Open"), act: func(int) { is.p.OpenURI("https://github.com/" + updRepo) }},
			{kind: rButton, title: tr("Log folder"), desc: tr("Send log.txt when reporting a problem"), val: tr("Open"), act: func(int) { is.p.OpenURI(uriLogs) }},
		}, note: tr("Not affiliated with Apple.")},
	}}
	return out
}

// uriLogs: OpenURI otwiera folder z ustawieniami i logami.
const uriLogs = "logs:"

// findKey: małe litery bez polskich znaków, żeby „jezyk” znalazło „Język”.
func findKey(s string) string {
	return strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z").Replace(strings.ToLower(s))
}

// search: wiersze pasujące do zapytania, pogrupowane według kategorii.
func (sw *setWin) search(secs []ssec, q string) []sgroup {
	var out []sgroup
	for _, s := range secs {
		var rows []srow
		all := strings.Contains(findKey(s.name), q)
		for _, g := range s.groups {
			gm := all || strings.Contains(findKey(g.title), q)
			for _, r := range g.rows {
				if r.kind == rField || r.kind == rPick || r.kind == rInfo && r.title != tr("City") && !gm && r.val == "" {
					continue
				}
				if gm || strings.Contains(findKey(r.title), q) || strings.Contains(findKey(r.desc), q) || r.kind == rChoice && strings.Contains(findKey(strings.Join(r.opts, " ")), q) {
					rows = append(rows, r)
				}
			}
		}
		if len(rows) > 0 {
			out = append(out, sgroup{title: s.name, rows: rows})
		}
	}
	return out
}

// --- rysowanie ---

func swLight() bool { return lum(bgCol) > .55 }

func swBg() rgb {
	if swLight() {
		return blend(bgCol, white, .03)
	}
	return blend(bgCol, pure, .1)
}

func swSideCol() rgb {
	if swLight() {
		return blend(bgCol, white, .075)
	}
	return blend(bgCol, pure, .145)
}

func (sw *setWin) card(c *canvas, x, y, w, h float32) {
	if swLight() {
		c.rect(x, y, w, h, 10, pure, 1)
		return
	}
	c.rect(x, y, w, h, 10, pure, .06)
}

func (sw *setWin) draw(c *canvas) {
	is := sw.is
	is.cfg.Look.apply()
	W, H := float32(c.w)/c.s, float32(c.h)/c.s
	sw.h = H
	sw.zones, sw.rows = sw.zones[:0], sw.rows[:0]
	secs := sw.sections()
	sw.sec = min(max(sw.sec, 0), secAbout)
	c.fill(swBg())
	sw.content(c, secs, W, H)
	sw.side(c, secs, H)
}

func (sw *setWin) query() string { return findKey(strings.TrimSpace(sw.q.String())) }

func (sw *setWin) content(c *canvas, secs []ssec, W, H float32) {
	cw := min(W-swSide-56, swCardMax)
	x0 := swSide + (W-swSide-cw)/2
	sw.dy, c.oy = -sw.scroll, -sw.scroll*c.s
	defer func() { sw.dy, c.oy = 0, 0 }()
	s := secs[sw.sec]
	title, groups := s.name, s.groups
	q := sw.query()
	if q != "" {
		title, groups = tr("Search"), sw.search(secs, q)
	}
	y := float32(22)
	if q == "" && sw.sec == secAbout {
		y = sw.aboutHead(c, x0, y, cw)
	} else {
		c.text(x0+2, y+26, title, 24, bold, 0, white, 1)
		y += 50
	}
	if q != "" && len(groups) == 0 {
		c.text(x0+cw/2, y+60, ellipsis(fmt.Sprintf(tr("No results for “%s”"), strings.TrimSpace(sw.q.String())), 14, semi, cw), 14, semi, .5, gray, 1)
	}
	for _, g := range groups {
		y = sw.group(c, g, x0, y, cw)
	}
	sw.maxScr = max(0, y+8-H)
	sw.scroll = min(sw.scroll, sw.maxScr)
}

// aboutHead: duża ikona, nazwa, wersja i autor na górze strony „O programie”.
func (sw *setWin) aboutHead(c *canvas, x, y, w float32) float32 {
	appIcon(c, x+w/2-40, y+16, 80)
	c.text(x+w/2, y+128, appName, 22, bold, .5, white, 1)
	c.text(x+w/2, y+150, fmt.Sprintf(tr("Version %s"), appVersion), 13, reg, .5, gray, 1)
	c.text(x+w/2, y+170, "Created by "+appAuthor, 13, reg, .5, gray, 1)
	return y + 196
}

// appIcon: ikona programu (czarna pigułka i kółko na jasnym kafelku), jak w pliku .ico.
func appIcon(c *canvas, x, y, sz float32) {
	if swLight() {
		c.rect(x-1, y-1, sz+2, sz+2, sz*.23+1, rgb{}, .1)
	}
	c.rect(x, y, sz, sz, sz*.23, pure, 1)
	k := sz / 256
	c.rect(x+38*k, y+97*k, 122*k, 62*k, 31*k, rgb{}, 1)
	c.circle(x+194*k, y+128*k, 31*k, rgb{}, 1)
}

func rowH(r *srow) float32 {
	switch {
	case r.kind == rField:
		return 50
	case r.desc != "":
		return 56
	}
	return 44
}

func (sw *setWin) group(c *canvas, g sgroup, x, y, w float32) float32 {
	if g.title != "" {
		c.text(x+6, y+13, g.title, 12.5, semi, 0, gray, 1)
		y += 22
	}
	if len(g.rows) > 0 {
		h := float32(0)
		for i := range g.rows {
			h += rowH(&g.rows[i])
		}
		sw.card(c, x, y, w, h)
		for i := range g.rows {
			r := &g.rows[i]
			if i > 0 {
				sx := x + 14
				if r.icon != "" {
					sx = x + 46
				}
				c.rect(sx, y, x+w-14-sx, 1, 0, white, .08)
			}
			sw.row(c, r, x, y, w, rowH(r))
			y += rowH(r)
		}
	}
	if g.note != "" {
		lines := wrap(g.note, 11.5, reg, w-12, 3)
		for i, l := range lines {
			c.text(x+6, y+20+float32(i)*15, l, 11.5, reg, 0, gray, 1)
		}
		y += 8 + 15*float32(len(lines))
	}
	return y + 22
}

// ctrlW: szerokość kontrolki po prawej stronie wiersza.
func ctrlW(r *srow, w float32) float32 {
	switch r.kind {
	case rToggle:
		return 40
	case rChoice:
		t := float32(0)
		for _, o := range r.opts {
			t += segW(o)
		}
		return t
	case rRadio, rPick:
		return 22
	case rSlider:
		return 264
	case rStep:
		return 132
	case rButton:
		return btnW(r.val)
	case rColors:
		return float32(len(r.colors)) * 28
	case rInfo:
		return min(measure(r.val, 13, reg), w*.55)
	case rTab:
		return 120
	}
	return 0
}

func segW(t string) float32 { return measure(t, 12.5, semi) + 24 }
func btnW(t string) float32 { return measure(t, 12.5, semi) + 30 }

func (sw *setWin) row(c *canvas, r *srow, x, y, w, h float32) {
	idx := len(sw.rows)
	sw.rows = append(sw.rows, *r)
	arg := idx << 4
	R, cy := x+w-14, y+h/2
	al := float32(1)
	if r.dim {
		al = .45
	}
	switch r.kind {
	case rToggle, rRadio, rPick:
		if sw.zone(x, y, w, h, "swrow", arg) {
			c.rect(x+3, y+3, w-6, h-6, 8, white, .05)
		}
	}
	if r.kind == rField {
		f := sw.focus == r.ed
		hot := sw.zone(x+12, cy-16, w-24, 32, "swrow", arg)
		if f {
			c.rect(x+11, cy-17, w-22, 34, 9, blue, .8)
			c.rect(x+12.5, cy-15.5, w-25, 31, 8, swBg(), 1)
		}
		c.rect(x+12, cy-16, w-24, 32, 8, white, map[bool]float32{true: .1, false: .07}[hot || f])
		c.icon("search", x+30, cy, 15, gray, 1)
		sw.textField(c, r.ed, x+46, cy, w-70, r.val, f)
		return
	}
	tx := x + 14
	if r.icon != "" {
		c.icon(r.icon, x+27, cy, 18, white, al*.85)
		tx = x + 46
	}
	tw := R - ctrlW(r, w) - 14 - tx
	if r.title != "" {
		if r.desc != "" {
			c.text(tx, y+23.5, ellipsis(r.title, 13.5, reg, tw), 13.5, reg, 0, white, al)
			c.text(tx, y+41, ellipsis(r.desc, 11.5, reg, tw), 11.5, reg, 0, gray, al)
		} else {
			c.text(tx, cy+4.8, ellipsis(r.title, 13.5, reg, tw), 13.5, reg, 0, white, al)
		}
	}
	switch r.kind {
	case rToggle:
		ca := c.alpha
		c.alpha *= al
		sw.is.toggleAt(c, R-18, cy, r.on)
		c.alpha = ca
	case rRadio, rPick:
		if r.on {
			c.icon("check", R-9, cy, 17, blue, 1)
		} else if r.kind == rPick {
			c.icon("fwd", R-8, cy, 13, gray, 1)
		}
	case rChoice:
		tot := ctrlW(r, w)
		sx := R - tot
		c.rect(sx, cy-14, tot, 28, 8, white, .08)
		for i, o := range r.opts {
			ow := segW(o)
			hot := sw.zone(sx, cy-14, ow, 28, "swrow", arg|i)
			if i == r.sel {
				if swLight() {
					c.rect(sx+2, cy-12, ow-4, 24, 6.5, pure, 1)
				} else {
					c.rect(sx+2, cy-12, ow-4, 24, 6.5, white, .22)
				}
			} else if hot {
				c.rect(sx+2, cy-12, ow-4, 24, 6.5, white, .07)
			}
			c.text(sx+ow/2, cy+4.4, o, 12.5, semi, .5, white, map[bool]float32{true: 1, false: .7}[i == r.sel])
			sx += ow
		}
	case rSlider:
		X, W := R-64-200, float32(200)
		sw.rows[idx].tx, sw.rows[idx].tw = X, W
		th := float32(4)
		if sw.zone(X-10, y, W+20, h, "swrow", arg) || sw.drag == idx+1 {
			th = 6
		}
		ca := c.alpha
		c.alpha *= al
		f := clamp01(r.f)
		c.rect(X, cy-th/2, W, th, th/2, white, .2)
		if r.mid {
			a, b := min(f, .5), max(f, .5)
			c.rect(X+W*a, cy-th/2, W*(b-a), th, th/2, blue, 1)
		} else if f > 0 {
			c.rect(X, cy-th/2, max(th, W*f), th, th/2, blue, 1)
		}
		c.circle(X+W*f, cy, 8.5, rgb{}, .25)
		c.circle(X+W*f, cy, 7.5, knob, 1)
		c.alpha = ca
		c.text(R, cy+4.6, r.val, 12.5, reg, 1, gray, al)
	case rStep:
		for k, ic := range []string{"minus", "plus"} {
			bx := R - 132 + float32(k)*104
			a := float32(.1)
			if sw.zone(bx, cy-14, 28, 28, "swrow", arg|(k+1)) {
				a = .18
			}
			c.circle(bx+14, cy, 14, white, a)
			c.icon(ic, bx+14, cy, 14, white, al)
		}
		c.text(R-66, cy+4.8, r.val, 13.5, semi, .5, white, al)
	case rButton:
		bw := btnW(r.val)
		hot := sw.zone(R-bw, cy-14, bw, 28, "swrow", arg)
		if r.accent {
			c.rect(R-bw, cy-14, bw, 28, 14, orange, map[bool]float32{true: 1, false: .92}[hot])
			c.text(R-bw/2, cy+4.4, r.val, 12.5, semi, .5, onAcc, 1)
			break
		}
		c.rect(R-bw, cy-14, bw, 28, 14, white, map[bool]float32{true: .17, false: .1}[hot])
		c.text(R-bw/2, cy+4.4, r.val, 12.5, semi, .5, white, 1)
	case rColors:
		for i, hx := range r.colors {
			cx := R - float32(len(r.colors)-i)*28 + 14
			hot := sw.zone(cx-14, cy-14, 28, 28, "swrow", arg|i)
			if strings.EqualFold(hx, r.val) {
				c.ring(cx, cy, 12, 2, 1, white, .95)
			} else if hot {
				c.ring(cx, cy, 12, 1.6, 1, white, .4)
			}
			c.circle(cx, cy, 9, white, .28)
			if r.colors[0] == accentColors[0] && i == 0 { // domyślny akcent: kilka kolorów naraz
				for j, q := range []rgb{{48, 209, 88}, {10, 132, 255}, {255, 69, 58}, {255, 159, 10}} {
					if themed {
						q = orange
					}
					c.pie(cx, cy, 8.4, float32(j)/4, float32(j+1)/4, q)
				}
				continue
			}
			col, _ := parseHex(hx)
			c.circle(cx, cy, 8.4, col, 1)
		}
	case rInfo:
		c.text(R, cy+4.6, ellipsis(r.val, 13, reg, w*.55), 13, reg, 1, gray, 1)
	case rTab:
		for k, b := range []struct {
			ic string
			ok bool
		}{{"up", r.up}, {"down", r.dn}} {
			bx := R - 106 + float32(k)*30
			a := float32(.2)
			if b.ok {
				a = .75
				if sw.zone(bx-14, cy-14, 28, 28, "swrow", arg|(k+1)) {
					c.circle(bx, cy, 14, white, .12)
					a = 1
				}
			}
			c.icon(b.ic, bx, cy, 14, white, a)
		}
		sw.zone(R-44, y, 44, h, "swrow", arg|3)
		sw.is.toggleAt(c, R-18, cy, r.on)
	}
}

// textField: tekst pola z kursorem albo podpowiedź, gdy puste.
func (sw *setWin) textField(c *canvas, e *editor, x, cy, w float32, hint string, focus bool) {
	if len(e.txt) == 0 {
		c.text(x, cy+4.6, ellipsis(hint, 13, reg, w), 13, reg, 0, gray, 1)
		if focus {
			c.rect(x, cy-8, 1.5, 16, .7, blue, 1)
		}
		return
	}
	// przewijamy tak, żeby kursor był widoczny
	e.from = min(e.from, e.cur)
	for e.from < e.cur && measure(string(e.txt[e.from:e.cur]), 13, reg) > w-4 {
		e.from++
	}
	vis := string(e.txt[e.from:])
	if e.all && focus {
		c.rect(x-2, cy-10, min(measure(vis, 13, reg), w)+4, 20, 4, blue, .35)
	}
	c.text(x, cy+4.6, ellipsis(vis, 13, reg, w), 13, reg, 0, white, 1)
	if focus && !e.all {
		c.rect(x+measure(string(e.txt[e.from:e.cur]), 13, reg), cy-8, 1.5, 16, .7, blue, 1)
	}
}

func (sw *setWin) side(c *canvas, secs []ssec, H float32) {
	c.rect(0, 0, swSide, H, 0, swSideCol(), 1)
	c.rect(swSide-1, 0, 1, H, 0, white, .07)
	q := sw.query()
	// wyszukiwarka
	f := sw.focus == &sw.q
	hot := sw.zone(12, 14, swSide-24, 30, "swq", 0)
	if f {
		c.rect(11, 13, swSide-22, 32, 10, blue, .8)
		c.rect(12.5, 14.5, swSide-25, 29, 8.5, swSideCol(), 1)
	}
	c.rect(12, 14, swSide-24, 30, 9, white, map[bool]float32{true: .11, false: .08}[hot || f])
	c.icon("search", 30, 29, 15, gray, 1)
	tw := float32(swSide - 24 - 44)
	if len(sw.q.txt) > 0 {
		tw -= 22
		if sw.zone(swSide-40, 17, 24, 24, "swqx", 0) {
			c.circle(swSide-28, 29, 9, white, .12)
		}
		c.icon("x", swSide-28, 29, 11, gray, 1)
	}
	sw.textField(c, &sw.q, 44, 29, tw, tr("Search"), f)
	// karta programu: otwiera „O programie”
	y := float32(56)
	on := sw.sec == secAbout && q == ""
	if hot := sw.zone(8, y, swSide-16, 58, "swsec", secAbout); on {
		c.rect(8, y, swSide-16, 58, 10, white, .1)
	} else if hot {
		c.rect(8, y, swSide-16, 58, 10, white, .05)
	}
	appIcon(c, 18, y+9, 40)
	c.text(68, y+26, appName, 14, semi, 0, white, 1)
	c.text(68, y+43, fmt.Sprintf(tr("Version %s"), appVersion), 12, reg, 0, gray, 1)
	y += 70
	for i, s := range secs[:secAbout] {
		on := i == sw.sec && q == ""
		tc := white
		if hot := sw.zone(8, y, swSide-16, 30, "swsec", i); on {
			c.rect(8, y, swSide-16, 30, 8, blue, 1)
			tc = onBlue
		} else if hot {
			c.rect(8, y, swSide-16, 30, 8, white, .06)
		}
		col, fg, ca := s.col, pure, float32(1)
		if themed { // wszystko w kolorze akcentu; na zaznaczeniu kafelek jaśniejszy, żeby nie zniknął
			col, fg = orange, onAcc
			if on {
				col, fg, ca = onBlue, onBlue, .22
			}
		}
		c.rect(18, y+4, 22, 22, 6, col, ca)
		c.icon(s.icon, 29, y+15, 15, fg, 1)
		c.text(50, y+19.8, s.name, 13, reg, 0, tc, 1)
		if i == secUpdates && sw.is.upd.state == "new" {
			c.circle(swSide-26, y+15, 4, red, 1)
		}
		y += 32
	}
	// zakończ program
	by := H - 46
	hot = sw.zone(12, by, swSide-24, 32, "swquit", 0)
	c.rect(12, by, swSide-24, 32, 9, white, map[bool]float32{true: .13, false: .08}[hot])
	t := tr("Quit ") + appName
	tw = measure(t, 13, semi)
	c.icon("power", swSide/2-tw/2-4, by+16, 15, red, 1)
	c.text(swSide/2+9, by+20.6, t, 13, semi, .5, white, 1)
}

// --- zdarzenia ---

func (sw *setWin) down() {
	z, ok := sw.pressDown()
	if z.id == "swrow" && z.arg>>4 < len(sw.rows) && sw.rows[z.arg>>4].kind == rSlider {
		sw.drag = z.arg>>4 + 1
		sw.slide()
		return
	}
	if !ok || z.id != "swq" && z.id != "swqx" && !(z.id == "swrow" && z.arg>>4 < len(sw.rows) && sw.rows[z.arg>>4].kind == rField) {
		sw.focus = nil // kliknięcie obok kończy pisanie
	}
}

func (sw *setWin) mouse(x, y float32, in bool) {
	sw.ui.mouse(x, y, in)
	if sw.drag > 0 {
		sw.slide()
	}
}

func (sw *setWin) slide() {
	if i := sw.drag - 1; i < len(sw.rows) && sw.rows[i].set != nil && sw.rows[i].tw > 0 {
		r := &sw.rows[i]
		r.set(clamp01((sw.mx - r.tx) / r.tw))
	}
}

func (sw *setWin) up() {
	if sw.drag > 0 {
		sw.drag, sw.pressed = 0, false
		return
	}
	if z, ok := sw.pressUp(); ok {
		sw.click(z)
	}
}

func (sw *setWin) click(z zone) {
	switch z.id {
	case "swq":
		sw.focus = &sw.q
	case "swqx":
		sw.q = editor{kind: "search"}
		sw.focus, sw.scroll = &sw.q, 0
	case "swsec":
		sw.sec, sw.scroll, sw.focus = z.arg, 0, nil
		sw.q = editor{kind: "search"}
	case "swquit":
		sw.is.p.Quit()
	case "swrow":
		if i := z.arg >> 4; i < len(sw.rows) && sw.rows[i].act != nil {
			sw.rows[i].act(z.arg & 15)
		}
	}
}

func (sw *setWin) wheel(d int) {
	if sw.mx >= swSide {
		sw.scroll = min(max(sw.scroll-float32(d)*56, 0), sw.maxScr)
	}
}

func (sw *setWin) key(vk int, ctrl bool) bool {
	if ctrl && vk == 'F' {
		sw.focus = &sw.q
		sw.q.all, sw.q.cur = len(sw.q.txt) > 0, len(sw.q.txt)
		return false
	}
	e := sw.focus
	if e == nil {
		return vk == 0x1B // Esc zamyka okno
	}
	switch vk {
	case 0x0D: // Enter
		if e == &sw.city {
			sw.is.findCity(sw.city.String())
		}
	case 0x1B:
		if len(e.txt) > 0 {
			*e = editor{kind: e.kind}
			sw.scroll = 0
		} else {
			sw.focus = nil
		}
	default:
		if ctrl && vk == 'V' {
			sw.typed(sw.is.p.Clipboard())
			return false
		}
		e.key(vk, ctrl)
	}
	return false
}

func (sw *setWin) typed(s string) {
	if e := sw.focus; e != nil {
		e.insert(s)
		if e == &sw.q {
			sw.scroll = 0
		}
	}
}
