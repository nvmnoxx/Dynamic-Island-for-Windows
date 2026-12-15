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
}

const (
	habitW      = 600
	habitX      = 196 // początek listy
	habitRowH   = 46
	habitRows   = 4
	maxHabits   = 12
	habitKeep   = 400 // tyle zaliczonych dni pamiętamy
	habitNotif  = -40 // numery banerów przypomnień: habitNotif - numer nawyku (do -51)
	defAppMin   = 15
	remindStep  = 30 // minuty: krok godziny przypomnienia
	defRemindAt = 20 * 60
)

func (h *habit) doneOn(day int) bool { return slices.Contains(h.Done, day) }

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
	is.Cfg.Habits = append(is.Cfg.Habits, habit{Name: name, AppMin: defAppMin})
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
			h := &is.Cfg.Habits[arg]
			h.setDone(today, !h.doneOn(today))
			is.p.Save()
		}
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
	return 18 + 22 + habitRows*habitRowH + 16 + 50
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
	done := 0
	for i := range l {
		if l[i].doneOn(dayKey(today)) {
			done++
		}
	}
	// po lewej: ile dziś zaliczonych
	c.Text(22, 34, Tr("Habits"), 14, gfx.Semi, 0, White, 1)
	c.Text(22, 96, fmt.Sprintf("%d/%d", done, len(l)), 44, gfx.Semi, 0, White, 1)
	c.Text(22, 120, Tr("Done today"), 12.5, gfx.Reg, 0, gray, 1)
	progress(c, 22, 140, 150, 5, float32(done)/float32(len(l)), green)
	// po prawej: siedem ostatnich dni i dzisiejsze odhaczenie
	w := W - habitX - 18
	dx := habitX + w - 44 - 7*18
	for k := 0; k < 7; k++ {
		d := today.AddDate(0, 0, k-6)
		c.Text(dx+float32(k)*18+6, 30, dayLetter(d.Weekday(), false), 10.5, gfx.Semi, .5, gray, map[bool]float32{true: 1, false: .7}[k == 6])
	}
	is.hscroll = max(0, min(is.hscroll, len(l)-habitRows))
	y := float32(40)
	for i := is.hscroll; i < len(l) && i < is.hscroll+habitRows; i++ {
		h := &l[i]
		c.Rect(habitX, y, w, habitRowH-6, 14, White, .06)
		cy := y + (habitRowH-6)/2
		c.Text(habitX+14, cy-1, gfx.Ellipsis(h.Name, 13.5, gfx.Semi, dx-habitX-24), 13.5, gfx.Semi, 0, White, 1)
		sub := ""
		if s := h.streak(today); s > 0 {
			sub = fmt.Sprintf(Tr("Streak: %d"), s)
		}
		if h.App != "" {
			used := 0
			if h.UsedDay == dayKey(today) {
				used = h.Used / 60
			}
			if sub != "" {
				sub += " · "
			}
			sub += fmt.Sprintf("%s %d/%d min", strings.TrimSuffix(h.App, ".exe"), min(used, h.AppMin), h.AppMin)
		}
		if sub == "" {
			sub = Tr("Not done yet")
		}
		c.Text(habitX+14, cy+14, gfx.Ellipsis(sub, 11, gfx.Reg, dx-habitX-24), 11, gfx.Reg, 0, gray, 1)
		for k := 0; k < 7; k++ {
			d := today.AddDate(0, 0, k-6)
			on := h.doneOn(dayKey(d))
			x := dx + float32(k)*18 + 6
			if on {
				c.Circle(x, cy, 5.5, green, 1)
			} else {
				c.Circle(x, cy, 5.5, White, .12)
			}
		}
		bx := habitX + w - 22
		hot := is.zone(bx-17, y, 34, habitRowH-6, "habitdo", i)
		if h.doneOn(dayKey(today)) {
			c.Circle(bx, cy, 12, green, 1)
			c.Icon("check", bx, cy, 13, onGreen, 1)
		} else {
			c.Ring(bx, cy, 11, 2, 1, White, map[bool]float32{true: .9, false: .45}[hot])
		}
		y += habitRowH
	}
	if n := len(l); n > habitRows {
		h := float32(habitRows*habitRowH) - 6
		c.Rect(W-10, 40, 3, h, 1.5, White, .1)
		c.Rect(W-10, 40+h*float32(is.hscroll)/float32(n), 3, h*habitRows/float32(n), 1.5, White, .4)
	}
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
