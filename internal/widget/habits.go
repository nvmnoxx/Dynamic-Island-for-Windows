package widget

// Strona „Śledzenie nawyków”: nawyki odhaczane ręcznie albo przypięte do programu (np. Blender, FL Studio):
// gdy program jest na pierwszym planie co najmniej ustaloną liczbę minut dziennie, dzień zalicza się sam.
// Platforma podaje tylko nazwę pliku programu na pierwszym planie i tylko wtedy, gdy jakiś nawyk ma
// przypięty program; nic nie wychodzi z komputera. Przypomnienie o wybranej godzinie, jeśli nawyk
// nie jest jeszcze zaliczony.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"wyspa/internal/gfx"
)

type habit struct {
	Name     string `json:"nazwa"`
	Done     []int  `json:"dni"`           // zaliczone dni (rrrrmmdd), najnowsze na końcu
	App      string `json:"program"`       // plik programu, np. blender.exe; "" = tylko ręcznie
	AppMin   int    `json:"minuty"`        // tyle minut w programie zalicza dzień
	Remind   int    `json:"przypomnienie"` // minuta dnia + 1 (0 = bez przypomnienia)
	Used     int    `json:"sekundy_dzis"`  // sekundy w programie dziś
	UsedDay  int    `json:"dzien_sekund"`  // dzień, którego dotyczy Used
	Reminded int    `json:"przypomniano"`  // dzień ostatniego przypomnienia
	Color    int    `json:"kolor"`         // numer koloru z habitColors + 1 (0 = kolejny po numerze nawyku)
	Icon     string `json:"ikona"`         // ikona z habitIcons
	Goal     int    `json:"razy"`          // ile odhaczeń dziennie zalicza dzień (1 = jedno kliknięcie)
	Count    int    `json:"dzis_razy"`     // odhaczenia dziś
	CountDay int    `json:"dzien_razy"`    // dzień, którego dotyczy Count
}

const (
	habitW      = 600
	habitM      = 16  // margines strony
	habitGap    = 10  // odstęp między kartami
	habitCards  = 3   // tyle kart widać naraz
	habitCardH  = 206 // wysokość karty
	habitTop    = 44  // karty zaczynają się pod tytułem
	habitWeeks  = 10  // kolumny siatki: ostatnie tygodnie
	maxGoal     = 10
	maxHabits   = 12
	habitKeep   = 400 // tyle zaliczonych dni pamiętamy
	habitNotif  = -40 // numery banerów przypomnień: habitNotif - numer nawyku (do -51)
	defAppMin   = 15
	remindStep  = 30 // minuty: krok godziny przypomnienia
	defRemindAt = 20 * 60
)

// habitColors: kolory nawyków (przy innym akcencie wszystkie są w kolorze akcentu, habitPalette).
var habitColors = []string{"8E8CF2", "7ED957", "FFD12E", "FF8A3D", "4FC3D9", "FF4F7B", "0A84FF", "BF5AF2"}

// habitIcons: ikony do wyboru w ustawieniach nawyku.
var habitIcons = []string{"habit", "drop", "book", "run", "dumbbell", "paw", "heart", "leaf", "moon", "note", "brush", "code"}

// Done jest posortowane (setDone), więc wystarczy wyszukiwanie binarne.
func (h *habit) doneOn(day int) bool { _, ok := slices.BinarySearch(h.Done, day); return ok }

// color: kolor nawyku i (kolejny z palety, jeśli nie wybrano).
func (h *habit) color(i int) gfx.RGB {
	k := h.Color - 1
	if k < 0 || k >= len(habitPalette) {
		k = i % len(habitPalette)
	}
	return habitPalette[k]
}

func (h *habit) icon() string {
	if slices.Contains(habitIcons, h.Icon) {
		return h.Icon
	}
	return "habit"
}

// countToday: odhaczenia dziś; zaliczony dzień liczy się jako pełny cel.
func (h *habit) countToday(today int) int {
	if h.doneOn(today) {
		return max(h.Goal, 1)
	}
	if h.CountDay != today {
		return 0
	}
	return h.Count
}

// checkIn: jedno kliknięcie przycisku na karcie; przy zaliczonym dniu cofa odhaczenie.
func (h *habit) checkIn(today int) {
	if h.doneOn(today) {
		h.setDone(today, false)
		h.Count, h.CountDay = 0, today
		return
	}
	n := h.countToday(today) + 1
	h.Count, h.CountDay = n, today
	if n >= max(h.Goal, 1) {
		h.setDone(today, true)
	}
}

func (h *habit) setDone(day int, on bool) {
	h.Done = slices.DeleteFunc(h.Done, func(d int) bool { return d == day })
	if on {
		h.Done = append(h.Done, day)
		slices.Sort(h.Done)
		if len(h.Done) > habitKeep {
			h.Done = h.Done[len(h.Done)-habitKeep:]
		}
	}
}

// streak: ile dni z rzędu (do dziś albo do wczoraj, gdy dziś jeszcze nie zaliczony).
func (h *habit) streak(today time.Time) int {
	n := 0
	d := today
	if !h.doneOn(dayKey(d)) {
		d = d.AddDate(0, 0, -1)
	}
	for h.doneOn(dayKey(d)) {
		n++
		d = d.AddDate(0, 0, -1)
	}
	return n
}

func (is *Island) addHabit(name string) {
	if name = cleanName(name); name == "" || len(is.Cfg.Habits) >= maxHabits {
		return
	}
	is.Cfg.Habits = append(is.Cfg.Habits, habit{Name: name, AppMin: defAppMin, Goal: 1})
	is.setTabOn(pgHabit, true)
	is.p.Save()
}

// WantForeground: czy platforma ma podawać program na pierwszym planie (tylko gdy jakiś nawyk ma program).
func (is *Island) WantForeground() bool {
	for _, h := range is.Cfg.Habits {
		if h.App != "" {
			return true
		}
	}
	return false
}

// SetForeground: plik programu na pierwszym planie (małymi literami, bez ścieżki); "" gdy nieznany.
func (is *Island) SetForeground(exe string) { is.fgApp = strings.ToLower(exe) }

// tickHabits: liczy czas w przypiętych programach i przypomina o niezaliczonych nawykach.
func (is *Island) tickHabits(dt float32) {
	if len(is.Cfg.Habits) == 0 {
		return
	}
	today := dayKey(is.t)
	mins := is.t.Hour()*60 + is.t.Minute()
	is.habitAcc += dt
	whole := int(is.habitAcc)
	is.habitAcc -= float32(whole)
	for i := range is.Cfg.Habits {
		h := &is.Cfg.Habits[i]
		if h.UsedDay != today {
			h.Used, h.UsedDay = 0, today
		}
		if h.App != "" && whole > 0 && is.fgApp == strings.ToLower(h.App) {
			h.Used += whole
			if h.Used%60 == 0 {
				is.p.Save()
			}
			if !h.doneOn(today) && h.Used >= max(h.AppMin, 1)*60 {
				h.setDone(today, true)
				is.p.Save()
				is.AddNotif(&Notif{ID: is.freshID(), Own: true, Glyph: "habit", AppName: Tr("Habits"), At: is.Now,
					Title: h.Name, Body: fmt.Sprintf(Tr("Done for today: %d min in %s."), h.Used/60, h.App)}, true)
			}
		}
		if h.Remind > 0 && mins >= h.Remind-1 && h.Reminded != today && !h.doneOn(today) {
			h.Reminded = today
			is.p.Save()
			is.AddNotif(&Notif{ID: habitNotif - int64(i), Own: true, Kind: "habit", Glyph: "habit", AppName: Tr("Habits"), At: is.Now,
				Title: h.Name, Body: Tr("Don't forget your habit today.")}, true)
		}
	}
}

func (is *Island) clickHabit(id string, arg int) {
	today := dayKey(is.t)
	switch id {
	case "habitdo":
		if arg >= 0 && arg < len(is.Cfg.Habits) {
			is.Cfg.Habits[arg].checkIn(today)
			is.p.Save()
		}
	case "habitprev", "habitnext":
		d := map[string]int{"habitprev": -1, "habitnext": 1}[id]
		is.hscroll = max(0, min(is.hscroll+d, len(is.Cfg.Habits)-habitCards))
	case "habitsettings":
		is.swOpen = secHabit
		is.p.Window("settings")
	case "habitdone": // z banera przypomnienia
		if n := is.banner; n != nil && n.Kind == "habit" {
			if i := int(habitNotif - n.ID); i >= 0 && i < len(is.Cfg.Habits) {
				is.Cfg.Habits[i].setDone(today, true)
				is.p.Save()
			}
			is.closeBanner()
		}
	}
}

func (is *Island) habitPageH() float32 {
	if len(is.Cfg.Habits) == 0 {
		return 150 + 50
	}
	return habitTop + habitCardH + 16 + 50
}

// habitCardW: szerokość karty nawyku (trzy obok siebie).
func habitCardW() float32 {
	return (habitW - 2*habitM - (habitCards-1)*habitGap) / habitCards
}

func (is *Island) pageHabits(c *gfx.Canvas) {
	W := float32(habitW)
	l := is.Cfg.Habits
	if len(l) == 0 {
		c.Icon("habit", W/2, 46, 30, White, .55)
		c.Text(W/2, 92, Tr("Add habits in Settings and keep track of them every day"), 13, gfx.Reg, .5, gray, 1)
		a := float32(.9)
		if is.zone(W/2-70, 108, 140, 32, "habitsettings", 0) {
			a = 1
		}
		c.Rect(W/2-70, 108, 140, 32, 16, blue, a)
		c.Text(W/2, 128.6, Tr("Open Settings"), 13, gfx.Semi, .5, onBlue, 1)
		return
	}
	today := dayStart(is.t)
	tk := dayKey(today)
	done := 0
	for i := range l {
		if l[i].doneOn(tk) {
			done++
		}
	}
	// tytuł, ile dziś zrobione, strzałki i przycisk dodawania (otwiera ustawienia)
	tx := habitM + 4 + c.Text(habitM+4, 30, Tr("Habits"), 14, gfx.Semi, 0, White, 1)
	c.Text(tx+10, 30, fmt.Sprintf(Tr("%d of %d done today"), done, len(l)), 12, gfx.Reg, 0, gray, 1)
	bx := W - habitM - 14
	btn := func(id, ic string, ok bool, arg int) {
		al := float32(.3)
		if ok {
			al = .85
			if is.zone(bx-14, 10, 28, 28, id, arg) {
				c.Circle(bx, 24, 13, White, .18)
				al = 1
			} else {
				c.Circle(bx, 24, 13, White, .09)
			}
		}
		c.Icon(ic, bx, 24, 12, White, al)
		bx -= 32
	}
	btn("habitsettings", "plus", true, 0)
	is.hscroll = max(0, min(is.hscroll, len(l)-habitCards))
	if len(l) > habitCards {
		btn("habitnext", "fwd", is.hscroll < len(l)-habitCards, 0)
		btn("habitprev", "back", is.hscroll > 0, 0)
	}
	cw := habitCardW()
	is.habitPos.To = float32(is.hscroll) * 100
	pos := is.habitPos.v / 100
	c.FadeEdges(habitTop-4, habitCardH+8, habitM-2, W-habitM+2, 10, func() {
		for i := range l {
			off := float32(i) - pos
			if off <= -1 || off >= habitCards {
				continue
			}
			is.habitCard(c, i, habitM+off*(cw+habitGap), habitTop, cw, today)
		}
	})
}

// habitCard: karta nawyku jak widżet: ikona i nazwa, siatka ostatnich tygodni (wiersze to dni tygodnia,
// ostatnia kolumna to bieżący tydzień), na dole przycisk odhaczenia.
func (is *Island) habitCard(c *gfx.Canvas, i int, x, y, w float32, today time.Time) {
	h := &is.Cfg.Habits[i]
	col := h.color(i)
	tk := dayKey(today)
	cardBg := blend(col, bgCol, .82)
	is.zone(x, y, w, habitCardH, "habitcard", i) // kółko nad kartą przewija nawyki
	c.Rect(x, y, w, habitCardH, 20, cardBg, 1)
	c.Icon(h.icon(), x+22, y+22, 16, col, 1)
	sub := ""
	if h.App != "" && !h.doneOn(tk) {
		used := 0
		if h.UsedDay == tk {
			used = h.Used / 60
		}
		sub = fmt.Sprintf("%d/%d min", min(used, h.AppMin), h.AppMin)
	}
	nw := w - 50
	if sub != "" {
		nw -= gfx.Measure(sub, 10.5, gfx.Reg) + 8
		c.Text(x+w-14, y+26, sub, 10.5, gfx.Reg, 1, gray, 1)
	}
	c.Text(x+36, y+27, gfx.Ellipsis(h.Name, 13.5, gfx.Semi, nw), 13.5, gfx.Semi, 0, White, 1)
	// siatka dni
	const gap = 3
	gw := w - 28
	cell := (gw - (habitWeeks-1)*gap) / habitWeeks
	gy := y + 44
	wd := (int(today.Weekday()) + 6) % 7 // poniedziałek = 0
	for k := 0; k < habitWeeks; k++ {
		for r := 0; r < 7; r++ {
			back := (habitWeeks-1-k)*7 + wd - r
			if back < 0 {
				continue // dni po dzisiejszym
			}
			d := dayKey(today.AddDate(0, 0, -back))
			cx, cy := x+14+float32(k)*(cell+gap), gy+float32(r)*(cell+gap)
			switch {
			case h.doneOn(d):
				c.Rect(cx, cy, cell, cell, 3, col, 1)
			case back == 0 && h.countToday(tk) > 0:
				c.Rect(cx, cy, cell, cell, 3, col, .55)
			case back == 0: // dziś, jeszcze nie zrobione: obrys
				c.Rect(cx, cy, cell, cell, 3, col, .9)
				c.Rect(cx+1.6, cy+1.6, cell-3.2, cell-3.2, 2, cardBg, 1)
				c.Rect(cx+1.6, cy+1.6, cell-3.2, cell-3.2, 2, col, .16)
			default:
				c.Rect(cx, cy, cell, cell, 3, col, .16)
			}
		}
	}
	// przycisk: „Odhacz” albo ✓ (× ile razy, gdy cel jest większy niż 1)
	by := y + habitCardH - 46
	bw := w - 24
	hot := is.zone(x+12, by, bw, 34, "habitdo", i)
	goal, n := max(h.Goal, 1), h.countToday(tk)
	if n >= goal {
		c.Rect(x+12, by, bw, 34, 17, col, map[bool]float32{true: .32, false: .22}[hot])
		label := ""
		if goal > 1 {
			label = fmt.Sprintf("× %d", goal)
		}
		lw := gfx.Measure(label, 13, gfx.Semi)
		ix := x + 12 + bw/2 - lw/2
		if label != "" {
			ix -= 10
			c.Text(ix+12, by+21.6, label, 13, gfx.Semi, 0, White, 1)
		}
		c.Icon("check", ix, by+17, 15, White, 1)
		return
	}
	c.Rect(x+12, by, bw, 34, 17, White, map[bool]float32{true: 1, false: .86}[hot])
	label := Tr("Check in")
	if goal > 1 {
		label = fmt.Sprintf("%s · %d/%d", label, n, goal)
	}
	c.Text(x+12+bw/2, by+21.6, label, 13, gfx.Semi, .5, bgCol, 1)
}

// remindLabel: godzina przypomnienia albo „Wyłączone”.
func remindLabel(v int) string {
	if v <= 0 {
		return Tr("Off")
	}
	m := v - 1
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// stepRemind: −/+ pół godziny; z „Wyłączone” w górę na 20:00, poniżej 00:00 znów „Wyłączone”.
func stepRemind(v, d int) int {
	if v <= 0 {
		if d > 0 {
			return defRemindAt + 1
		}
		return 0
	}
	m := v - 1 + d*remindStep
	if m < 0 {
		return 0
	}
	return min(m, 24*60-remindStep) + 1
}

// habitSection: nawyki w oknie ustawień: dodawanie, przypomnienie, program, minuty, usuwanie.
func (is *Island) habitSection(sw *setWin) ssec {
	sec := ssec{name: Tr("Habits"), icon: "habit"}
	add := sgroup{rows: []srow{{kind: rField, icon: "plus", val: Tr("New habit, then Enter"), ed: &sw.habit, act: func(int) { sw.focus = &sw.habit }}},
		note: Tr("Tick a habit on the island, or pin a program: after the set minutes with that program in front, the day counts by itself. Program names are checked only on your PC.")}
	if len(is.Cfg.Habits) >= maxHabits {
		add.rows = nil
	}
	sec.groups = append(sec.groups, add)
	for i := range is.Cfg.Habits {
		h := &is.Cfg.Habits[i]
		g := sgroup{title: h.Name}
		g.rows = append(g.rows, srow{kind: rIcons, title: Tr("Icon"), opts: habitIcons, sel: slices.Index(habitIcons, h.icon()), act: func(k int) {
			is.Cfg.Habits[i].Icon = habitIcons[k]
			is.p.Save()
		}})
		if !themed { // przy innym akcencie wszystkie nawyki są w jego kolorze
			cur := habitColors[(max(h.Color, 1)-1)%len(habitColors)]
			if h.Color == 0 {
				cur = habitColors[i%len(habitColors)]
			}
			g.rows = append(g.rows, srow{kind: rColors, title: Tr("Color"), colors: habitColors, val: cur, act: func(k int) {
				is.Cfg.Habits[i].Color = k + 1
				is.p.Save()
			}})
		}
		g.rows = append(g.rows, srow{kind: rStep, title: Tr("Times a day"), desc: Tr("How many check-ins complete the day"), val: fmt.Sprint(max(h.Goal, 1)), act: func(s int) {
			is.Cfg.Habits[i].Goal = min(max(max(is.Cfg.Habits[i].Goal, 1)+s*2-3, 1), maxGoal)
			is.p.Save()
		}})
		g.rows = append(g.rows, srow{kind: rStep, title: Tr("Reminder"), val: remindLabel(h.Remind), act: func(s int) {
			is.Cfg.Habits[i].Remind = stepRemind(is.Cfg.Habits[i].Remind, s*2-3)
			is.p.Save()
		}})
		prog := srow{kind: rButton, title: Tr("Program"), desc: Tr("None: only by hand"), val: Tr("Choose"), act: func(int) { sw.pickApp(i) }}
		if h.App != "" {
			prog.desc, prog.val = h.App, Tr("Change")
		}
		g.rows = append(g.rows, prog)
		if sw.appFor == i {
			for _, a := range sw.apps {
				g.rows = append(g.rows, srow{kind: rPick, icon: "window", title: a, on: strings.EqualFold(a, h.App), act: func(int) {
					is.Cfg.Habits[i].App = a
					sw.appFor = -1
					is.p.Save()
				}})
			}
			if len(sw.apps) == 0 {
				g.rows = append(g.rows, srow{kind: rInfo, title: Tr("Open the program first, then choose it here")})
			}
		}
		if h.App != "" {
			g.rows = append(g.rows,
				srow{kind: rStep, title: Tr("Minutes in the program"), val: fmt.Sprintf(Tr("%d min"), h.AppMin), act: func(s int) {
					is.Cfg.Habits[i].AppMin = min(max(is.Cfg.Habits[i].AppMin+(s*2-3)*5, 5), 240)
					is.p.Save()
				}},
				srow{kind: rButton, title: Tr("Unpin the program"), val: Tr("Unpin"), act: func(int) { is.Cfg.Habits[i].App = ""; is.p.Save() }})
		}
		g.rows = append(g.rows, srow{kind: rButton, title: Tr("Delete habit"), val: Tr("Delete"), act: func(int) {
			is.Cfg.Habits = append(is.Cfg.Habits[:i:i], is.Cfg.Habits[i+1:]...)
			sw.appFor = -1
			is.p.Save()
		}})
		sec.groups = append(sec.groups, g)
	}
	return sec
}

// pickApp: lista uruchomionych programów do przypięcia (pobierana raz, po kliknięciu).
func (sw *setWin) pickApp(i int) {
	if sw.appFor == i {
		sw.appFor = -1
		return
	}
	sw.appFor, sw.apps = i, sw.is.p.Apps()
}
