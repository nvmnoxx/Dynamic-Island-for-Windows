package widget

// Okno ustawień: osobne okno z własnym paskiem tytułu (tytuł, wyszukiwarka, zamknięcie), paskiem bocznym
// kategorii, stopką z wersją i kartami. Rysuje je ten sam renderer co wyspę. Zmienia te same ustawienia co
// zakładki na wyspie (te zostają bez zmian): wiersze wywołują is.Click z tymi samymi poleceniami.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"wyspa/internal/calendar"
	"wyspa/internal/gfx"
	"wyspa/internal/version"
)

// panel: zawartość osobnego okna (ustawienia, powitanie); okno systemowe tylko przekazuje mu zdarzenia.
type Panel interface {
	Draw(c *gfx.Canvas)
	Mouse(x, y float32, in bool)
	Down()
	Up()
	Wheel(d int)
	Key(vk int, ctrl bool) bool // true: zamknij okno
	Typed(s string)
	Clickable() bool
	Size() (w, h, minW, minH float32) // minW == 0: stały rozmiar
	Done() bool                       // true: okno ma się zamknąć (np. „Zaczynamy”)
}

// KeyRecorder: panel, który nagrywa skrót, dostaje każdy klawisz razem z modyfikatorami (ModCtrl…), także z Alt.
type KeyRecorder interface {
	Recording() bool
	RecordKey(vk, mods int)
}

// Frameless: panel rysuje własny pasek tytułu. Caption mówi, za które miejsce można chwycić okno.
type Frameless interface {
	Caption(x, y float32) bool
}

// Closer: panel chce wiedzieć, że jego okno zamknięto (np. żeby przerwać nagrywanie skrótu).
type Closer interface {
	Closed()
}

// ui: strefy i mysz okna z panelem (jak is.zone na wyspie).
type ui struct {
	zones   []zone
	mx, my  float32
	hover   bool
	dy      float32 // przesunięcie przewijanej treści
	top     float32 // strefy przewijanej treści nie wchodzą nad tę linię (pod pasek tytułu)
	press   zone
	pressed bool
}

func (u *ui) zone(x, y, w, h float32, id string, arg int) bool {
	z := zone{x, y + u.dy, w, h, id, arg}
	if u.top > 0 && z.y < u.top { // przewinięte pod pasek tytułu: tej części nie widać
		z.h -= u.top - z.y
		z.y = u.top
		if z.h <= 0 {
			return false
		}
	}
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

func (u *ui) Clickable() bool { _, ok := u.at(); return ok }

func (u *ui) Mouse(x, y float32, in bool) { u.mx, u.my, u.hover = x, y, in }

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
	swW, swH       = 900, 700 // domyślny rozmiar okna (piksele logiczne)
	swMinW, swMinH = 760, 540
	swSide         = 232 // szerokość paska bocznego
	swHead         = 58  // pasek tytułu
	swCardMax      = 680 // najszersza karta
	swItemH        = 32  // kategoria na pasku bocznym
	swFoot         = 66  // stopka z wersją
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
	rKey   // skrót klawiszy: przycisk do nagrania i kasowanie
	rIcons // wybór ikony: opts to nazwy ikon, sel wybrana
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
	accent      bool // rButton: wyróżniony; rKey: trwa nagrywanie
	warn        bool // opis na czerwono (np. zajęty skrót)
	ed          *editor
	act         func(sub int)
	set         func(f float32) // rSlider
	tx, tw      float32         // rSlider: tor (ustawiane przy rysowaniu)
}

type sgroup struct {
	title  string
	rows   []srow
	note   string
	hidden bool                                                     // tylko do wyszukiwania (np. nazwy motywów)
	custom func(sw *setWin, c *gfx.Canvas, x, y, w float32) float32 // własna treść zamiast wierszy
}

// hbtn: przycisk obok tytułu kategorii (np. Importuj…, Eksportuj…).
type hbtn struct {
	label, id string
}

type ssec struct {
	name, icon string
	groups     []sgroup
	head       []hbtn
}

type setWin struct {
	ui
	is      *Island
	sec     int
	q       editor // wyszukiwarka
	city    editor
	cal     editor  // pole na link ICS kalendarza
	wcity   editor  // szukanie miasta dla zegara strefy czasowej
	habit   editor  // nazwa nowego nawyku
	tname   editor  // nazwa zapisywanego motywu
	focus   *editor // pole, do którego trafia pisanie
	scroll  float32
	maxScr  float32
	sideScr float32 // przewinięcie paska bocznego w niskim oknie
	sideMax float32
	sideFor int // kategoria, do której ostatnio przewinięto pasek boczny
	h       float32
	rows    []srow // wiersze z ostatniej klatki; strefa „swrow” wskazuje numer wiersza
	drag    int    // przeciągany suwak: numer wiersza + 1
	tdrag   tabDrag
	tiles   []tileRect
	onArea  tileRect // rząd włączonych zakładek
	offArea tileRect // rząd dostępnych
	cols    int      // kafelków w rzędzie
	rec     int      // nagrywany skrót (-1: żaden)
	recMsg  string
	naming  int      // własny motyw, któremu właśnie nadajemy nazwę (-1: żaden)
	appFor  int      // nawyk, dla którego wybieramy program (-1: żaden)
	apps    []string // uruchomione programy do wyboru
	done    bool
}

func NewSetWin(is *Island) *setWin {
	is.autoOn = is.p.Autostart(false, false)
	sec := is.swOpen // kategoria, którą ktoś prosił otworzyć (np. przycisk na stronie kalendarza)
	is.swOpen = 0
	is.themeMsg = ""
	return &setWin{is: is, sec: sec, q: editor{kind: "search"}, city: editor{kind: "city"}, cal: editor{kind: "cal"},
		tname: editor{kind: "theme"}, wcity: editor{kind: "city"}, habit: editor{kind: "habit"}, rec: -1, naming: -1, appFor: -1, tdrag: tabDrag{id: -1}}
}

func (sw *setWin) Size() (w, h, minW, minH float32) { return swW, swH, swMinW, swMinH }
func (sw *setWin) Done() bool                       { return sw.done }

// numery kategorii (w kolejności na pasku bocznym)
const (
	secThemes = iota
	secGeneral
	secLook
	secPages
	secKeys
	secMusic
	secNotif
	secWater
	secWeather
	secClipboard
	secCalendar
	secShelf
	secWorld
	secHabit
	secFood
	secPerf
	secDiscord
	secUpdates
	secAbout // w stopce paska, nie na liście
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
	cfg := &is.Cfg
	l := &cfg.Look
	click := func(id string, arg int) func(int) { return func(int) { is.Click(id, arg) } }
	tog := func(t, d string, on bool, act func(int)) srow {
		return srow{kind: rToggle, title: t, desc: d, on: on, act: act}
	}
	out := make([]ssec, secAbout+1)

	// motywy
	names := sgroup{hidden: true}
	for i, t := range builtinThemes {
		names.rows = append(names.rows, srow{kind: rPick, icon: "theme", title: themeName(t), on: t.sameLook(l), act: func(int) { is.applyTheme(builtinThemes[i]) }})
	}
	for i, t := range cfg.Themes {
		names.rows = append(names.rows, srow{kind: rPick, icon: "theme", title: t.Name, on: t.sameLook(l), act: func(int) { is.applyTheme(is.Cfg.Themes[i]) }})
	}
	out[secThemes] = ssec{name: Tr("Themes"), icon: "theme", head: []hbtn{{Tr("Import…"), "swimport"}, {Tr("Export…"), "swexport"}}, groups: []sgroup{
		{title: Tr("Built-in"), custom: (*setWin).builtinGrid},
		{title: Tr("Your themes"), custom: (*setWin).customGrid},
		names,
	}}

	// ogólne
	vis := sgroup{title: Tr("When to show the island")}
	for _, o := range []struct {
		v    int
		t, d string
	}{
		{visAuto, "Automatic", "Hides when a window is maximized"},
		{visAlways, "Always visible", "Even when nothing is happening"},
		{visActive, "When active", "Stays on during music, timer or stopwatch"},
		{visHidden, "Fully hidden", "Slides out when you point at the top edge"},
	} {
		vis.rows = append(vis.rows, srow{kind: rRadio, title: Tr(o.t), desc: Tr(o.d), on: cfg.Vis == o.v, act: click("vis", o.v)})
	}
	mode := srow{kind: rChoice, title: Tr("Open on expand"), desc: Tr("What's happening first, e.g. music"), opts: []string{Tr("Active"), Tr("Static")}, sel: cfg.PageMode,
		act: func(i int) { is.Cfg.PageMode = i; is.p.Save() }}
	if cfg.PageMode == pageStatic {
		mode.desc = Tr("Always the page you opened last")
	}
	out[secGeneral] = ssec{name: Tr("General"), icon: "gear", groups: []sgroup{
		{rows: []srow{
			{kind: rChoice, title: Tr("Language"), opts: []string{"English", "Polski"}, sel: onOff(cfg.Lang == "pl"), act: func(i int) { is.Click("lang", i) }},
			tog(Tr("Start with Windows"), "", is.autoOn, click("opt", 3)),
		}},
		{title: Tr("Island"), rows: []srow{
			tog(Tr("Mini island"), fmt.Sprintf(Tr("Tiny island. Expand it with %s + click"), modName(cfg.Keys.MiniMod)), cfg.Mini, func(int) { is.Cfg.Mini = !is.Cfg.Mini; is.p.Save() }),
			{kind: rToggle, title: Tr("Expand on hover"), desc: map[bool]string{true: Tr("Not in the mini island")}[cfg.Mini], on: cfg.HoverOpen, dim: cfg.Mini, act: click("opt", 0)},
			mode,
			tog(Tr("Show in full screen too"), "", cfg.Full, click("opt", 1)),
		}},
		{title: Tr("Clock"), rows: []srow{
			tog(Tr("Show the clock"), Tr("Date, time and battery at the top of the expanded island"), !cfg.NoClock, click("opt", 6)),
			{kind: rToggle, title: Tr("Show seconds in the clock"), on: cfg.Seconds, dim: cfg.NoClock, act: click("opt", 5)},
		}},
		vis,
	}}

	// wygląd
	look := ssec{name: Tr("Appearance"), icon: "brush"}
	look.groups = append(look.groups, sgroup{rows: []srow{
		{kind: rChoice, title: Tr("Style"), opts: []string{Tr("Island"), Tr("Notch")}, sel: onOff(l.Notch), act: func(i int) { is.Click("style", i) }},
		{kind: rChoice, title: Tr("Font"), desc: fontDesc(l.Font), opts: []string{Tr("Standard"), "Nothing", "Space Mono"}, sel: l.Font,
			act: func(i int) { is.Cfg.Look.Font = i; is.p.Save() }},
		{kind: rColors, title: Tr("Background"), colors: bgColors, val: l.Bg, act: func(i int) { is.Click("color", i) }},
		{kind: rChoice, title: Tr("Gradient"), desc: Tr("The background blends into a second color"), opts: []string{Tr("Off"), Tr("Vertical"), Tr("Horizontal"), Tr("Diagonal")}, sel: l.Grad,
			act: func(i int) { is.Click("grad", i) }},
		{kind: rColors, title: Tr("Second color"), colors: bg2Colors, val: l.Bg2, dim: l.Grad == gfx.GradOff, act: func(i int) { is.Click("color", 20+i) }},
		{kind: rColors, title: Tr("Accent"), colors: accentColors, val: l.Accent, act: func(i int) { is.Click("color", 10+i) }},
		{kind: rChoice, title: Tr("Navigation"), desc: Tr("With more than 9 pages, icons become dots"), opts: []string{Tr("Icons"), Tr("Dots"), Tr("None")}, sel: l.Nav, act: func(i int) { is.Click("navstyle", i) }},
	}, note: fmt.Sprintf(Tr("Pages at the bottom of the island: icons, dots or nothing. With %s held, the scroll wheel moves to the next or previous page wherever the pointer is on the expanded island."), is.pageModName())})
	var sl []srow
	for i := range sliders {
		s := &sliders[i]
		v := *s.at(l)
		r := srow{kind: rSlider, title: Tr(s.name), val: s.show(v), f: (v - s.lo) / (s.hi - s.lo), mid: s.lo < 0,
			set: func(f float32) { is.setSlider(i, s.lo+f*(s.hi-s.lo)) }}
		if i == blurSl {
			if is.NoBlur {
				sl = append(sl, srow{kind: rInfo, title: Tr("Blur"), val: Tr("Not available on this PC")})
				continue
			}
			sl = append(sl, tog(Tr("Blur the background"), Tr("With blur on, screenshots and recordings don't show the island"), l.BlurOn, click("blur", 0)))
			r.dim = !l.BlurOn
		}
		sl = append(sl, r)
	}
	look.groups = append(look.groups, sgroup{title: Tr("Island"), rows: sl},
		sgroup{rows: []srow{{kind: rButton, title: Tr("Reset to default"), desc: Tr("Colors, size and position"), val: Tr("Reset"), act: click("lookreset", 0)}}})
	out[secLook] = look

	// strony wyspy: kafelki do przeciągania (wiersze tylko do wyszukiwania)
	pages := sgroup{hidden: true}
	for i, t := range cfg.Tabs {
		pages.rows = append(pages.rows, srow{kind: rToggle, icon: tabIcons[t.ID], title: Tr(tabNames[t.ID]), on: t.On, act: func(int) { is.Click("tabon", i) }})
	}
	out[secPages] = ssec{name: Tr("Tab layout"), icon: "pages", groups: []sgroup{
		{custom: (*setWin).pagesGrid, note: fmt.Sprintf(Tr("Drag a tab to the top row to show it on the island, and move it there to change the order. Settings are always last. %s + scroll wheel switches pages."), is.pageModName())},
		pages,
	}}

	// skróty
	mods := []string{modName(ModCtrl), modName(ModAlt), modName(ModShift)}
	modSel := func(m int) int {
		for i, x := range modOpts {
			if x == m {
				return i
			}
		}
		return 0
	}
	hot := sgroup{title: Tr("Global shortcuts"), note: Tr("They work everywhere in Windows. The program doesn't track your keyboard: Windows reports only the combinations set here. Use Ctrl, Alt or Win with a key, F1–F24 alone, or a mouse button: the middle one with Ctrl, Alt or Win, the side buttons 4 and 5 also alone (then Windows tells the program only about mouse buttons).")}
	for i := range cfg.Keys.Hot {
		h := cfg.Keys.Hot[i]
		r := srow{kind: rKey, icon: hkIcons[i], title: Tr(hkNames[i]), val: HotkeyName(h), on: h.VK != 0, accent: sw.rec == i,
			act: func(sub int) { sw.keyAct(i, sub) }}
		switch {
		case sw.rec == i:
			r.val, r.desc = Tr("Press keys…"), Tr("Keys or a mouse button; Esc cancels, Backspace clears")
			if sw.recMsg != "" {
				r.desc, r.warn = sw.recMsg, true
			}
		case h.VK != 0 && is.HotBusy[i]:
			r.desc, r.warn = Tr("Taken by another program"), true
		}
		hot.rows = append(hot.rows, r)
	}
	if cfg.Keys.Hot[HkToggle].VK != 0 { // tylko z ustawionym skrótem rozwijania, inaczej wyspy nie dałoby się otworzyć
		hot.rows = append(hot.rows, srow{kind: rToggle, title: Tr("Only the shortcut shows the island"),
			desc: Tr("The island ignores the mouse until you press the shortcut; clicks go through it"),
			on:   cfg.Keys.OnlyKey, act: func(int) { is.Cfg.Keys.OnlyKey = !is.Cfg.Keys.OnlyKey; is.p.Save() }})
	}
	out[secKeys] = ssec{name: Tr("Shortcuts"), icon: "keys", groups: []sgroup{
		{title: Tr("Mouse"), rows: []srow{
			{kind: rChoice, title: Tr("Switch pages"), desc: Tr("Hold the key and turn the scroll wheel"), opts: mods, sel: modSel(cfg.Keys.PageMod),
				act: func(i int) { is.Cfg.Keys.PageMod = modOpts[i]; is.p.Save() }},
			{kind: rChoice, title: Tr("Expand the mini island"), desc: Tr("Hold the key and click the mini island"), opts: mods, sel: modSel(cfg.Keys.MiniMod),
				act: func(i int) { is.Cfg.Keys.MiniMod = modOpts[i]; is.p.Save() }},
		}},
		hot,
	}}

	// muzyka
	out[secMusic] = ssec{name: Tr("Music"), icon: "note", groups: []sgroup{
		{rows: []srow{
			tog(Tr("Lyrics"), Tr("Synced lyrics from LRCLIB next to the music"), cfg.Lyrics, click("lyrics", 0)),
			{kind: rChoice, title: Tr("Cover art"), opts: []string{Tr("Square"), Tr("Round")}, sel: onOff(l.Round), act: func(i int) { is.Click("cover", i) }},
			tog(Tr("Scroll wheel changes system volume"), Tr("Otherwise it changes the volume of the music app"), cfg.SysVol, click("opt", 2)),
		}, note: Tr("For lyrics, the song title, artist and length are sent to LRCLIB.")},
	}}

	// powiadomienia
	mute := srow{kind: rChoice, title: Tr("Mute"), opts: []string{Tr("Off"), Tr("For 1 hour"), Tr("Till tomorrow"), Tr("Always")}, sel: 0,
		act: func(i int) { is.Click("mute", []int{3, 0, 1, 2}[i]) }}
	if u := cfg.MuteUntil; u < 0 {
		mute.sel = 3
	} else if is.Quiet() {
		mute.sel = -1
		mute.desc = Tr("Muted until ") + time.UnixMilli(u).Format("15:04")
		if time.UnixMilli(u).Day() != is.t.Day() {
			mute.desc = Tr("Muted until tomorrow, ") + time.UnixMilli(u).Format("15:04")
		}
	}
	muted := sgroup{title: Tr("Muted apps"), note: Tr("Apps you mute from a notification appear here.")}
	for i, m := range cfg.Muted {
		muted.rows = append(muted.rows, srow{kind: rButton, title: m.Name, val: Tr("Unmute"), act: click("munapp", i)})
	}
	if len(muted.rows) > 0 {
		muted.note = ""
	}
	out[secNotif] = ssec{name: Tr("Notifications"), icon: "bell", groups: []sgroup{
		{rows: []srow{
			tog(Tr("Receive notifications"), "", !cfg.NoNotifs, func(int) { cfg.NoNotifs = !cfg.NoNotifs; is.p.Save() }),
			tog(Tr("Notification sound"), "", !cfg.NoSound, click("opt", 4)),
			{kind: rButton, title: Tr("Notification access"), desc: Tr("Windows must let the island read notifications"), val: Tr("Open"),
				act: func(int) { is.p.OpenURI("ms-settings:privacy-notifications") }},
		}, note: Tr("A new notification right after another one takes its place. The previous one stays in the list.")},
		{title: Tr("Do not disturb"), rows: []srow{mute}},
		muted,
	}}

	// woda
	w := is.waterToday()
	out[secWater] = ssec{name: Tr("Water"), icon: "drop", groups: []sgroup{
		{rows: []srow{
			tog(Tr("Reminders"), Tr("Between 8:00 and 22:00, until you reach your goal"), w.On, click("won", 0)),
			{kind: rStep, title: Tr("Daily goal"), val: fmtLiters(w.Goal) + " L", act: func(s int) { is.Click("wgoal", s*2-3) }},
			{kind: rStep, title: Tr("Glass"), val: fmt.Sprintf("%d ml", w.Glass), act: func(s int) { is.Click("wglass", s*2-3) }},
			{kind: rStep, title: Tr("Remind every"), val: fmt.Sprintf(Tr("%d min"), w.Every), dim: !w.On, act: func(s int) { is.Click("wevery", s*2-3) }},
		}},
	}}

	// pogoda
	wc := &cfg.Weather
	place := Tr("Not set")
	if wc.City != "" {
		place = wc.City
	}
	find := sgroup{rows: []srow{
		{kind: rChoice, title: Tr("Layout"), desc: Tr("Full: now, and the next days or hours. Compact: now and the next 4 hours"), opts: []string{Tr("Full"), Tr("Compact")}, sel: cfg.WxView,
			act: func(i int) { is.Cfg.WxView = i; is.p.Save() }},
		{kind: rChoice, title: Tr("Forecast"), opts: []string{Tr("Hours"), Tr("Days")}, sel: onOff(wc.Days), act: func(i int) { is.Click("wxview", i) }},
		{kind: rInfo, title: Tr("City"), val: place},
		{kind: rField, val: Tr("Search for a city and press Enter"), ed: &sw.city, act: func(int) { sw.focus = &sw.city }},
	}, note: Tr("Weather comes from Open-Meteo. Only the city name and its coordinates are sent.")}
	switch {
	case is.cityFor != "":
	case is.cityBusy:
		find.rows = append(find.rows, srow{kind: rInfo, title: Tr("Searching…")})
	case is.cityErr:
		find.rows = append(find.rows, srow{kind: rInfo, title: Tr("Couldn't connect. Try again.")})
	case is.cityNone:
		find.rows = append(find.rows, srow{kind: rInfo, title: Tr("No city found")})
	}
	for i, c := range is.cities {
		if is.cityFor != "" {
			break
		}
		find.rows = append(find.rows, srow{kind: rPick, icon: "nav", title: c.Name, desc: c.Region, on: c.Name == wc.City && c.Region == wc.Region,
			act: func(int) { is.Click("wxpick", i); sw.city.txt, sw.city.cur = nil, 0 }})
	}
	out[secWeather] = ssec{name: Tr("Weather"), icon: "cloud", groups: []sgroup{find}}

	// schowek
	out[secClipboard] = ssec{name: Tr("Clipboard"), icon: "clip", groups: []sgroup{
		{rows: []srow{
			tog(Tr("Remember copied texts"), Tr("The last 20 texts, shown in the Clipboard tab"), cfg.ClipOn, func(int) { is.setClipOn(!is.Cfg.ClipOn) }),
			{kind: rButton, title: Tr("Copied texts"), desc: Tr("Forget everything remembered so far"), val: Tr("Clear all"), dim: len(is.clips) == 0, act: click("clipclear", 0)},
		}, note: Tr("Kept in memory only and never saved to disk. Passwords from password managers are skipped, but turn this off when you copy secrets from other apps.")},
	}}

	// kalendarz
	cc := &cfg.Cal
	host := Tr("Not set")
	if h := calendar.Host(cc.URL); h != "" {
		host = h
	}
	status := Tr("Not loaded yet")
	switch {
	case is.calBusy:
		status = Tr("Loading…")
	case is.calErr:
		status = Tr("Couldn't load the calendar")
	case is.calAt > 0:
		n := 0
		for _, e := range is.calUpcoming() {
			if e.Start.Before(is.t.AddDate(0, 0, calDays)) {
				n++
			}
		}
		status = fmt.Sprintf(Tr("%d events in the next 7 days, updated %s"), n, time.UnixMilli(is.calAt).In(is.t.Location()).Format("15:04"))
	}
	calRows := []srow{
		tog(Tr("Show calendar"), Tr("The next events and a reminder 10 minutes before"), cc.On, func(int) { is.setCalOn(!is.Cfg.Cal.On) }),
		{kind: rChoice, title: Tr("Layout"), desc: Tr("Full: the day and the whole month. Compact: the week and the day's events"), opts: []string{Tr("Full"), Tr("Compact")}, sel: cfg.CalView,
			act: func(i int) { is.Cfg.CalView = i; is.p.Save() }},
		{kind: rInfo, title: Tr("Link"), val: host},
		{kind: rField, val: Tr("Paste the ICS link and press Enter"), ed: &sw.cal, act: func(int) { sw.focus = &sw.cal }},
	}
	if is.calMsg != "" {
		calRows = append(calRows, srow{kind: rInfo, title: Tr(is.calMsg)})
	}
	calRows = append(calRows,
		srow{kind: rInfo, title: Tr("Status"), val: status},
		srow{kind: rButton, title: Tr("Refresh"), desc: Tr("Fetch the calendar again now"), val: Tr("Refresh"), dim: !is.calOn(), act: click("calrefresh", 0)})
	out[secCalendar] = ssec{name: Tr("Calendar"), icon: "calendar", groups: []sgroup{
		{rows: calRows, note: Tr("Use the private ICS link of your calendar. In Google Calendar: Settings, Integrate calendar, Secret address in iCal format. The program only reads it. The link is saved in your settings file, so keep it private.")},
	}}

	// półka na pliki
	sr, sc := is.shelfGrid()
	out[secShelf] = ssec{name: Tr("Files"), icon: "tray", groups: []sgroup{
		{rows: []srow{
			tog(Tr("Accept dropped files"), Tr("Drop files on the island to keep them on the shelf"), !cfg.ShelfOff, func(int) { is.Cfg.ShelfOff = !is.Cfg.ShelfOff; is.p.Save() }),
			{kind: rButton, title: Tr("Files on the shelf"), desc: fmt.Sprintf(Tr("%d files"), len(cfg.Shelf)), val: Tr("Clear all"), dim: len(cfg.Shelf) == 0, act: click("shelfclear", 0)},
		}, note: Tr("Files stay where they are. The shelf remembers only their location, and files that disappear from the disk are removed from the list. Previews are made by Windows, like in File Explorer, and kept in memory only.")},
		{title: Tr("Grid"), rows: []srow{
			{kind: rStep, title: Tr("Rows"), val: strconv.Itoa(sr), act: func(s int) { is.setShelfGrid(sr+s*2-3, sc) }},
			{kind: rStep, title: Tr("Columns"), val: strconv.Itoa(sc), act: func(s int) { is.setShelfGrid(sr, sc+s*2-3) }},
		}, note: Tr("1 × 5 by default, up to 6 × 8. More files than fit: scroll with the wheel or the arrows.")},
	}}

	// strefa czasowa
	wcl := sgroup{title: Tr("Cities"), note: Tr("Find a city to add its clock. The city name you type is sent to Open-Meteo, which gives back its time zone; the time is counted on your PC.")}
	for i, z := range cfg.Clocks {
		wcl.rows = append(wcl.rows, srow{kind: rButton, icon: "globe", title: z.Name, desc: z.Region, val: Tr("Remove"), act: click("wcdel", i)})
	}
	if len(cfg.Clocks) < maxClocks {
		wcl.rows = append(wcl.rows, srow{kind: rField, val: Tr("Search for a city and press Enter"), ed: &sw.wcity, act: func(int) { sw.focus = &sw.wcity }})
	}
	if is.cityFor == "clock" {
		switch {
		case is.cityBusy:
			wcl.rows = append(wcl.rows, srow{kind: rInfo, title: Tr("Searching…")})
		case is.cityErr:
			wcl.rows = append(wcl.rows, srow{kind: rInfo, title: Tr("Couldn't connect. Try again.")})
		case is.cityNone:
			wcl.rows = append(wcl.rows, srow{kind: rInfo, title: Tr("No city found")})
		}
		for i, c := range is.cities {
			wcl.rows = append(wcl.rows, srow{kind: rPick, icon: "plus", title: c.Name, desc: c.Region, act: func(int) { is.Click("wcadd", i); sw.wcity = editor{kind: "city"} }})
		}
	}
	out[secWorld] = ssec{name: Tr("Time zones"), icon: "globe", groups: []sgroup{
		{rows: []srow{is.showPage(pgWorld), {kind: rChoice, title: Tr("Clock style"), opts: []string{Tr("Digital"), Tr("Dial")}, sel: cfg.ClockStyle, act: func(i int) { is.Click("wcstyle", i) }}}},
		wcl,
	}}
	out[secHabit] = is.habitSection(sw)
	out[secHabit].groups[0].rows = append([]srow{is.showPage(pgHabit)}, out[secHabit].groups[0].rows...)
	out[secFood] = is.foodSection(sw)
	out[secPerf] = is.perfSection(sw)

	// Discord
	st, set := Tr("Not set up"), Tr("Set up")
	if is.discordLinked() {
		st, set = Tr("Waiting for Discord to start…"), Tr("Change")
		if is.Dc.state == "on" {
			st = Tr("Connected")
			if is.Dc.info != "" {
				st += Tr(" as ") + is.Dc.info
			}
		}
	}
	link := sgroup{title: Tr("Exact replies"), rows: []srow{
		{kind: rInfo, title: Tr("Status"), val: st},
		{kind: rButton, title: Tr("Connection"), desc: Tr("Set up on the island, in Settings → Discord"), val: set, act: func(int) {
			is.setTab = 2
			is.openPage(PgSettings)
			is.LeftAt = is.Now + 4000
		}},
	}, note: Tr("Replies go exactly to the channel the message came from.")}
	if is.discordLinked() {
		link.rows = append(link.rows, srow{kind: rButton, title: Tr("Disconnect"), val: Tr("Disconnect"), act: click("doff", 0)})
	}
	media := sgroup{title: Tr("Messages"), rows: []srow{
		tog(Tr("Images, GIFs and emoji"), Tr("Show pictures from messages in notifications"), !cfg.NoDcMedia, func(int) { is.Cfg.NoDcMedia = !is.Cfg.NoDcMedia; is.p.Save() }),
	}, note: Tr("With Exact replies connected, pictures, GIFs and server emoji from a message are downloaded from Discord's servers (cdn.discordapp.com) only for messages shown on the island. Nothing is saved to disk.")}
	out[secDiscord] = ssec{name: "Discord", icon: "chat", groups: []sgroup{link, media}}

	// aktualizacje
	u := &is.upd
	stl, _ := is.updStatus()
	upd := srow{kind: rButton, title: Tr("Status"), desc: strings.Join(stl, " "), val: Tr("Check for updates"), act: click("ucheck", 0)}
	switch u.state {
	case "check":
		upd.kind, upd.val = rInfo, ""
	case "new":
		upd.val, upd.accent, upd.act = fmt.Sprintf(Tr("Update to %s"), u.rel.Ver), true, click("uget", 0)
	case "get":
		upd.kind, upd.val = rInfo, fmt.Sprintf("%d%%", int(u.pct*100))
	case "restart", "bye":
		upd.kind = rInfo
		if u.state == "restart" && !u.user {
			upd.kind, upd.val, upd.accent, upd.act = rButton, Tr("Restart now"), true, click("urestart", 0)
		}
	case "error":
		upd.val, upd.act = Tr("Try again"), click("uretry", 0)
	}
	out[secUpdates] = ssec{name: Tr("Updates"), icon: "update", groups: []sgroup{
		{rows: []srow{{kind: rInfo, title: Tr("Version"), val: version.App}, upd}},
		{rows: []srow{
			tog(Tr("Check for updates automatically"), "", !cfg.NoUpdCheck, click("uopt", 0)),
			tog(Tr("Install updates automatically"), "", cfg.AutoUpdate, click("uopt", 1)),
		}, note: Tr("Updates come from GitHub. Your settings stay.")},
	}}

	// o programie
	out[secAbout] = ssec{name: Tr("About"), icon: "info", groups: []sgroup{
		{rows: []srow{
			{kind: rButton, title: Tr("Welcome screen"), desc: Tr("What's new in this version"), val: Tr("Show"), act: func(int) { is.p.Window("welcome") }},
			{kind: rButton, title: "GitHub", desc: Tr("Source code and downloads"), val: Tr("Open"), act: func(int) { is.p.OpenURI("https://github.com/" + version.Repo) }},
			{kind: rButton, title: Tr("Log folder"), desc: Tr("Send log.txt when reporting a problem"), val: Tr("Open"), act: func(int) { is.p.OpenURI(UriLogs) }},
		}, note: Tr("Not affiliated with Apple.")},
		{rows: []srow{
			{kind: rButton, title: Tr("Quit ") + version.Name, desc: Tr("The island closes until you start it again"), val: Tr("Quit"), act: func(int) { is.p.Quit() }},
		}},
	}}
	return out
}

// fontDesc: opis wybranej czcionki wyspy.
func fontDesc(f int) string {
	switch f {
	case gfx.FamNothing:
		return Tr("Dot digits and a dotted progress bar")
	case gfx.FamMono:
		return Tr("Monospaced, everywhere on the island")
	}
	return Tr("Segoe UI, like Windows")
}

// keyAct: przycisk skrótu (0: nagraj nowy, 1: usuń).
func (sw *setWin) keyAct(i, sub int) {
	if sub == 1 {
		sw.is.Cfg.Keys.Hot[i] = Hotkey{}
		sw.is.p.Save()
		sw.stopRec()
		return
	}
	if sw.rec == i {
		sw.stopRec()
		return
	}
	sw.rec, sw.recMsg, sw.focus = i, "", nil
	sw.is.KeyRec = true
}

func (sw *setWin) stopRec() {
	sw.rec, sw.recMsg = -1, ""
	sw.is.KeyRec = false
}

func (sw *setWin) Recording() bool { return sw.rec >= 0 }

// RecordKey: klawisz naciśnięty w trakcie nagrywania skrótu.
func (sw *setWin) RecordKey(vk, mods int) {
	i := sw.rec
	if i < 0 {
		return
	}
	mods &= 15
	switch {
	case vk == 0x1B && mods == 0: // Esc: bez zmian
		sw.stopRec()
		return
	case (vk == 0x08 || vk == 0x2E) && mods == 0: // Backspace, Delete: usuń skrót
		sw.keyAct(i, 1)
		return
	case modKey(vk):
		return // czekamy na właściwy klawisz
	}
	h := Hotkey{mods, vk}
	if !ValidHotkey(h) {
		sw.recMsg = Tr("Use Ctrl, Alt or Win with a key, F1–F24 alone, or mouse button 4 or 5")
		return
	}
	k := &sw.is.Cfg.Keys
	for j := range k.Hot { // ta sama kombinacja przy innej czynności: przenosimy ją tutaj
		if j != i && k.Hot[j] == h {
			k.Hot[j] = Hotkey{}
		}
	}
	k.Hot[i] = h
	sw.is.p.Save()
	sw.stopRec()
}

// Closed: okno zamknięte w trakcie nagrywania nie może zostawić wyłączonych skrótów.
func (sw *setWin) Closed() {
	if sw.rec >= 0 {
		sw.stopRec()
	}
	sw.endNaming(true)
}

// Caption: okno można chwycić za pasek tytułu poza przyciskami i polem wyszukiwania.
func (sw *setWin) Caption(x, y float32) bool {
	if y >= swHead || y < 0 {
		return false
	}
	for _, z := range sw.zones {
		if x >= z.x && x < z.x+z.w && y >= z.y && y < z.y+z.h {
			return false
		}
	}
	return true
}

// uriLogs: OpenURI otwiera folder z ustawieniami i logami.
const UriLogs = "logs:"

// findKey: małe litery bez polskich znaków, żeby „jezyk” znalazło „Język”.
func findKey(s string) string {
	return strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z").Replace(strings.ToLower(s))
}

// search: wiersze pasujące do zapytania, pogrupowane według kategorii (także ukryte wiersze, np. motywy).
func (sw *setWin) search(secs []ssec, q string) []sgroup {
	var out []sgroup
	for _, s := range secs {
		var rows []srow
		all := strings.Contains(findKey(s.name), q)
		for _, g := range s.groups {
			gm := all || strings.Contains(findKey(g.title), q)
			for _, r := range g.rows {
				if r.kind == rField || r.kind == rPick && !g.hidden || r.kind == rInfo && r.title != Tr("City") && !gm && r.val == "" {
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

// --- zdarzenia ---

func (sw *setWin) Down() {
	z, ok := sw.pressDown()
	if z.id == "swrow" && z.arg>>4 < len(sw.rows) && sw.rows[z.arg>>4].kind == rSlider {
		sw.drag = z.arg>>4 + 1
		sw.slide()
		return
	}
	if z.id == "swtile" {
		sw.tdrag = tabDrag{id: z.arg, on: sw.is.tabOn(z.arg), x0: sw.mx, y0: sw.my, insertAt: -2}
		for _, t := range sw.tiles {
			if t.id == z.arg {
				sw.tdrag.dx, sw.tdrag.dy = sw.mx-t.x, sw.my-t.y
			}
		}
	}
	keep := ok && (z.id == "swq" || z.id == "swqx" || z.id == "swtname" || z.id == "swrow" && z.arg>>4 < len(sw.rows) && sw.rows[z.arg>>4].kind == rField)
	if !keep {
		sw.focus = nil // kliknięcie obok kończy pisanie
	}
	if sw.naming >= 0 && !(ok && z.id == "swtname") {
		sw.endNaming(true)
	}
	if sw.rec >= 0 && !(ok && z.id == "swrow" && z.arg>>4 < len(sw.rows) && sw.rows[z.arg>>4].kind == rKey) {
		sw.stopRec()
	}
}

func (sw *setWin) Mouse(x, y float32, in bool) {
	sw.ui.Mouse(x, y, in)
	if sw.drag > 0 {
		sw.slide()
	}
	if d := &sw.tdrag; d.id >= 0 && sw.pressed {
		if !d.active && abs(x-d.x0)+abs(y-d.y0) > 5 {
			d.active = true
		}
		if d.active {
			sw.dragMove()
		}
	}
}

func (sw *setWin) slide() {
	if i := sw.drag - 1; i < len(sw.rows) && sw.rows[i].set != nil && sw.rows[i].tw > 0 {
		r := &sw.rows[i]
		r.set(gfx.Clamp01((sw.mx - r.tx) / r.tw))
	}
}

func (sw *setWin) Up() {
	if sw.drag > 0 {
		sw.drag, sw.pressed = 0, false
		return
	}
	if sw.tdrag.active {
		sw.pressed = false
		sw.dragDrop()
		return
	}
	sw.tdrag = tabDrag{id: -1}
	if z, ok := sw.pressUp(); ok {
		sw.click(z)
	}
}

// numery kart motywów w strefie „swtheme”
const (
	themeOwn  = 100 // własne: 100 + numer
	themeSave = 999 // „Zapisz bieżący”
)

func (sw *setWin) click(z zone) {
	is := sw.is
	switch z.id {
	case "swq":
		sw.focus = &sw.q
	case "swqx":
		sw.q = editor{kind: "search"}
		sw.focus, sw.scroll = &sw.q, 0
	case "swsec":
		sw.sec, sw.scroll, sw.focus = z.arg, 0, nil
		sw.q = editor{kind: "search"}
	case "swclose":
		sw.done = true
	case "swrow":
		if i := z.arg >> 4; i < len(sw.rows) && sw.rows[i].act != nil {
			sw.rows[i].act(z.arg & 15)
		}
	case "swtilebtn":
		if is.tabOn(z.arg) {
			is.moveTab(z.arg, -1)
		} else {
			is.moveTab(z.arg, len(is.visibleTabs()))
		}
	case "swtheme":
		switch {
		case z.arg == themeSave:
			if i := is.saveTheme(); i >= 0 {
				sw.naming = i
				sw.tname = editor{kind: "theme"}
				sw.tname.insert(is.Cfg.Themes[i].Name)
				sw.tname.all = true
				sw.focus = &sw.tname
			} else {
				is.themeMsg = fmt.Sprintf(Tr("You can keep up to %d themes."), maxThemes)
			}
		case z.arg >= themeOwn && z.arg-themeOwn < len(is.Cfg.Themes):
			is.applyTheme(is.Cfg.Themes[z.arg-themeOwn])
		case z.arg < len(builtinThemes):
			is.applyTheme(builtinThemes[z.arg])
		}
	case "swthemedel":
		is.deleteTheme(z.arg)
		sw.naming = -1
	case "swimport":
		is.themeMsg = ""
		is.p.OpenFile()
	case "swexport":
		is.themeMsg = ""
		is.p.SaveFile(version.Name+" themes.json", is.exportThemes())
	case "swtname":
		sw.focus = &sw.tname
	}
}

// endNaming kończy nadawanie nazwy motywowi (keep: zapisz wpisaną nazwę).
func (sw *setWin) endNaming(keep bool) {
	if sw.naming < 0 {
		return
	}
	if keep {
		sw.is.renameTheme(sw.naming, sw.tname.String())
	}
	sw.naming = -1
	if sw.focus == &sw.tname {
		sw.focus = nil
	}
}

func (sw *setWin) Wheel(d int) {
	if sw.mx < swSide {
		sw.sideScr = min(max(sw.sideScr-float32(d)*40, 0), sw.sideMax)
		return
	}
	sw.scroll = min(max(sw.scroll-float32(d)*56, 0), sw.maxScr)
}

func (sw *setWin) Key(vk int, ctrl bool) bool {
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
		switch e {
		case &sw.city:
			sw.is.findCityFor("", sw.city.String())
		case &sw.cal:
			sw.is.setCalURL(sw.cal.String())
			if sw.is.calMsg == "" {
				sw.cal = editor{kind: "cal"}
			}
		case &sw.tname:
			sw.endNaming(true)
		case &sw.wcity:
			sw.is.worldSearch(sw.wcity.String())
		case &sw.habit:
			sw.is.addHabit(sw.habit.String())
			sw.habit = editor{kind: "habit"}
		}
	case 0x1B:
		if e == &sw.tname {
			sw.endNaming(false)
			return false
		}
		if len(e.txt) > 0 {
			*e = editor{kind: e.kind}
			sw.scroll = 0
		} else {
			sw.focus = nil
		}
	default:
		if ctrl && vk == 'V' {
			sw.Typed(sw.is.p.Clipboard())
			return false
		}
		e.key(vk, ctrl)
	}
	return false
}

func (sw *setWin) Typed(s string) {
	if e := sw.focus; e != nil {
		e.insert(s)
		if e == &sw.q {
			sw.scroll = 0
		}
	}
}
