package widget

// Strona „Licznik kalorii”: posiłki dnia o ustalonych godzinach. Przy każdym można wpisać, co to za danie
// i ile ma kalorii, a po zjedzeniu odhaczyć; suma dnia rośnie do celu. O godzinie posiłku wyspa przypomina,
// że pora jeść (Ustawienia → Licznik kalorii). Odhaczenia dotyczą bieżącego dnia, opisy dań zostają.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"wyspa/internal/gfx"
)

type meal struct {
	At       int    `json:"godzina"` // minuta dnia
	Dish     string `json:"danie"`
	Kcal     int    `json:"kcal"`
	Eaten    int    `json:"zjedzone"`     // dzień (rrrrmmdd), w którym zjedzony
	Reminded int    `json:"przypomniano"` // dzień ostatniego przypomnienia
}

type food struct {
	Meals  []meal `json:"posilki"`
	Goal   int    `json:"cel"` // kcal dziennie
	Remind bool   `json:"przypomnienia"`
}

const (
	foodW      = 600
	foodX      = 196
	foodRowH   = 46
	foodRows   = 4
	maxMeals   = 8
	foodNotif  = -60 // numery banerów przypomnień: foodNotif - numer posiłku (do -67)
	defGoal    = 2000
	mealStep   = 15 // minuty: krok godziny posiłku
	maxDishLen = 60
)

// fix: domyślnie trzy posiłki i cel 2000 kcal; godziny po kolei.
func (f *food) fix() {
	if len(f.Meals) == 0 {
		f.Meals = []meal{{At: 8 * 60}, {At: 13 * 60}, {At: 19 * 60}}
	}
	if len(f.Meals) > maxMeals {
		f.Meals = f.Meals[:maxMeals]
	}
	if f.Goal < 500 || f.Goal > 10000 {
		f.Goal = defGoal
	}
	for i := range f.Meals {
		f.Meals[i].At = min(max(f.Meals[i].At, 0), 24*60-mealStep)
		f.Meals[i].Kcal = min(max(f.Meals[i].Kcal, 0), 9999)
	}
	slices.SortStableFunc(f.Meals, func(a, b meal) int { return a.At - b.At })
}

// mealName: nazwa posiłku według godziny.
func mealName(at int) string {
	switch h := at / 60; {
	case at < 10*60+30:
		return Tr("Breakfast")
	case h < 12:
		return Tr("Brunch")
	case h < 16:
		return Tr("Lunch")
	case h < 18:
		return Tr("Snack")
	}
	return Tr("Dinner")
}

func fmtMin(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// eatenKcal: kalorie zjedzone dziś.
func (is *Island) eatenKcal() int {
	n, today := 0, dayKey(is.t)
	for _, m := range is.Cfg.Food.Meals {
		if m.Eaten == today {
			n += m.Kcal
		}
	}
	return n
}

// tickFood: przypomnienie o posiłku o jego godzinie (raz dziennie, jeśli jeszcze nie zjedzony).
func (is *Island) tickFood() {
	f := &is.Cfg.Food
	if !f.Remind || !is.tabOn(pgFood) {
		return
	}
	today := dayKey(is.t)
	mins := is.t.Hour()*60 + is.t.Minute()
	for i := range f.Meals {
		m := &f.Meals[i]
		if mins >= m.At && mins < m.At+60 && m.Reminded != today && m.Eaten != today {
			m.Reminded = today
			is.p.Save()
			body := Tr("Time to eat.")
			if m.Dish != "" {
				body = m.Dish
				if m.Kcal > 0 {
					body += fmt.Sprintf(" · %d kcal", m.Kcal)
				}
			}
			is.AddNotif(&Notif{ID: foodNotif - int64(i), Own: true, Kind: "food", Glyph: "food", AppName: Tr("Calories"), At: is.Now,
				Title: mealName(m.At) + " · " + fmtMin(m.At), Body: body}, true)
		}
	}
}

// startFood: wpisywanie opisu dania (field 0) albo kalorii (field 1) posiłku i.
func (is *Island) startFood(i, field int) {
	if i < 0 || i >= len(is.Cfg.Food.Meals) {
		return
	}
	is.endFood(true)
	m := is.Cfg.Food.Meals[i]
	is.foodEdit = i*2 + field + 1
	is.foodEd = editor{kind: "food"}
	if field == 0 {
		is.foodEd.insert(m.Dish)
	} else if m.Kcal > 0 {
		is.foodEd.insert(strconv.Itoa(m.Kcal))
	}
	is.foodEd.all = len(is.foodEd.txt) > 0
	is.setFocus(true)
}

// endFood kończy wpisywanie; keep = zapisz.
func (is *Island) endFood(keep bool) {
	if is.foodEdit == 0 {
		return
	}
	i, field := (is.foodEdit-1)/2, (is.foodEdit-1)%2
	is.foodEdit = 0
	if keep && i < len(is.Cfg.Food.Meals) {
		m := &is.Cfg.Food.Meals[i]
		t := strings.TrimSpace(is.foodEd.String())
		if field == 0 {
			if r := []rune(t); len(r) > maxDishLen {
				t = string(r[:maxDishLen])
			}
			m.Dish = t
		} else if n, err := strconv.Atoi(strings.TrimSuffix(strings.ReplaceAll(t, " ", ""), "kcal")); err == nil && n >= 0 {
			m.Kcal = min(n, 9999)
		} else if t == "" {
			m.Kcal = 0
		}
		is.p.Save()
	}
	is.LeftAt = is.Now
	is.setFocus(false)
}

func (is *Island) clickFood(id string, arg int) {
	f := &is.Cfg.Food
	today := dayKey(is.t)
	switch id {
	case "foodeat":
		if arg >= 0 && arg < len(f.Meals) {
			if f.Meals[arg].Eaten == today {
				f.Meals[arg].Eaten = 0
			} else {
				f.Meals[arg].Eaten = today
			}
			is.p.Save()
		}
	case "fooddish":
		is.startFood(arg, 0)
	case "foodkcal":
		is.startFood(arg, 1)
	case "foodsettings":
		is.swOpen = secFood
		is.p.Window("settings")
	case "foodeaten": // z banera przypomnienia
		if n := is.banner; n != nil && n.Kind == "food" {
			if i := int(foodNotif - n.ID); i >= 0 && i < len(f.Meals) {
				f.Meals[i].Eaten = today
				is.p.Save()
			}
			is.closeBanner()
		}
	}
}

func (is *Island) foodPageH() float32 { return 18 + 22 + foodRows*foodRowH + 16 + 50 }

func (is *Island) pageFood(c *gfx.Canvas) {
	f := &is.Cfg.Food
	f.fix()
	W := float32(foodW)
	today := dayKey(is.t)
	eaten := is.eatenKcal()
	c.Text(22, 34, Tr("Calories"), 14, gfx.Semi, 0, White, 1)
	x := 22 + c.Text(22, 96, strconv.Itoa(eaten), 44, gfx.Semi, 0, White, 1)
	c.Text(x+6, 96, fmt.Sprintf("/ %d kcal", f.Goal), 13, gfx.Reg, 0, gray, 1)
	c.Text(22, 120, Tr("Eaten today"), 12.5, gfx.Reg, 0, gray, 1)
	col := green
	if eaten > f.Goal {
		col = orange
	}
	progress(c, 22, 140, 150, 5, float32(eaten)/float32(f.Goal), col)
	// przycisk do godzin posiłków w ustawieniach
	bw := gfx.Measure(Tr("Meal times"), 12, gfx.Semi) + 28
	a := float32(.08)
	if is.zone(22, 160, bw, 28, "foodsettings", 0) {
		a = .14
	}
	c.Rect(22, 160, bw, 28, 14, White, a)
	c.Text(22+bw/2, 178.4, Tr("Meal times"), 12, gfx.Semi, .5, White, .9)
	w := W - foodX - 18
	c.Text(foodX+4, 30, Tr("Meals today"), 12, gfx.Semi, 0, gray, 1)
	is.fscroll = max(0, min(is.fscroll, len(f.Meals)-foodRows))
	y := float32(40)
	for i := is.fscroll; i < len(f.Meals) && i < is.fscroll+foodRows; i++ {
		m := &f.Meals[i]
		done := m.Eaten == today
		c.Rect(foodX, y, w, foodRowH-6, 14, White, map[bool]float32{true: .1, false: .06}[done])
		cy := y + (foodRowH-6)/2
		c.Text(foodX+14, cy-1, fmtMin(m.At), 12.5, gfx.Semi, 0, White, 1)
		c.Text(foodX+14, cy+14, gfx.Ellipsis(mealName(m.At), 10.5, gfx.Reg, 76), 10.5, gfx.Reg, 0, gray, 1)
		// opis dania i kalorie: kliknięcie otwiera pole
		dx, dw := float32(foodX+96), w-96-120
		kx := foodX + w - 112
		if e := is.foodEdit; e != 0 && (e-1)/2 == i {
			fx, fw := dx, dw
			if (e-1)%2 == 1 {
				fx, fw = kx, 70
			}
			c.Rect(fx-6, cy-13, fw+12, 26, 10, White, .14)
			t, curX := is.foodEd.visible(13, fw-4)
			if is.foodEd.all && t != "" {
				c.Rect(fx-2, cy-9, gfx.Measure(t, 13, gfx.Reg)+4, 18, 4, blue, .6)
			}
			c.Text(fx, cy+4.6, t, 13, gfx.Reg, 0, White, 1)
			if !is.foodEd.all && int(is.anim*2)%2 == 0 {
				c.Rect(fx+curX, cy-8, 1.6, 16, .8, White, 1)
			}
		}
		if e := is.foodEdit; e != i*2+1 {
			hot := is.zone(dx-6, y, dw+12, foodRowH-6, "fooddish", i)
			dish, da := m.Dish, float32(1)
			if dish == "" {
				dish, da = Tr("Add a dish"), .45
			}
			if hot {
				da = min(1, da+.3)
			}
			c.Text(dx, cy+4.6, gfx.Ellipsis(dish, 13, gfx.Reg, dw), 13, gfx.Reg, 0, White, da)
		}
		if e := is.foodEdit; e != i*2+2 {
			hot := is.zone(kx-6, y, 76, foodRowH-6, "foodkcal", i)
			k, ka := fmt.Sprintf("%d kcal", m.Kcal), float32(.9)
			if m.Kcal == 0 {
				k, ka = "– kcal", .45
			}
			if hot {
				ka = 1
			}
			c.Text(kx+64, cy+4.6, k, 12.5, gfx.Semi, 1, White, ka)
		}
		bx := foodX + w - 22
		hot := is.zone(bx-17, y, 34, foodRowH-6, "foodeat", i)
		if done {
			c.Circle(bx, cy, 12, green, 1)
			c.Icon("check", bx, cy, 13, onGreen, 1)
		} else {
			c.Ring(bx, cy, 11, 2, 1, White, map[bool]float32{true: .9, false: .45}[hot])
		}
		y += foodRowH
	}
	if n := len(f.Meals); n > foodRows {
		h := float32(foodRows*foodRowH) - 6
		c.Rect(W-10, 40, 3, h, 1.5, White, .1)
		c.Rect(W-10, 40+h*float32(is.fscroll)/float32(n), 3, h*foodRows/float32(n), 1.5, White, .4)
	}
}

// setMeals zmienia liczbę posiłków (nowy dostaje godzinę po ostatnim).
func (is *Island) setMeals(n int) {
	f := &is.Cfg.Food
	f.fix()
	n = min(max(n, 1), maxMeals)
	for len(f.Meals) < n {
		last := f.Meals[len(f.Meals)-1].At
		f.Meals = append(f.Meals, meal{At: min(last+3*60, 23*60)})
	}
	f.Meals = f.Meals[:n]
	is.p.Save()
}

// foodSection: licznik kalorii w oknie ustawień.
func (is *Island) foodSection(sw *setWin) ssec {
	f := &is.Cfg.Food
	f.fix()
	g := sgroup{title: Tr("Meals"), rows: []srow{
		{kind: rStep, title: Tr("Meals a day"), val: strconv.Itoa(len(f.Meals)), act: func(s int) { is.setMeals(len(is.Cfg.Food.Meals) + s*2 - 3) }},
	}, note: Tr("Write the dish and its calories on the island: click the dish or the calories next to a meal.")}
	for i := range f.Meals {
		g.rows = append(g.rows, srow{kind: rStep, icon: "food", title: mealName(f.Meals[i].At), val: fmtMin(f.Meals[i].At), act: func(s int) {
			m := &is.Cfg.Food.Meals[i]
			m.At = min(max(m.At+(s*2-3)*mealStep, 0), 24*60-mealStep)
			is.p.Save()
		}})
	}
	return ssec{name: Tr("Calories"), icon: "food", groups: []sgroup{
		{rows: []srow{
			is.showPage(pgFood),
			{kind: rToggle, title: Tr("Meal reminders"), desc: Tr("A notification when it's time for the next meal"), on: f.Remind, act: func(int) {
				if is.Cfg.Food.Remind = !is.Cfg.Food.Remind; is.Cfg.Food.Remind {
					is.setTabOn(pgFood, true) // przypomnienia działają tylko z widoczną stroną
				}
				is.p.Save()
			}},
			{kind: rStep, title: Tr("Daily goal"), val: fmt.Sprintf("%d kcal", f.Goal), act: func(s int) {
				is.Cfg.Food.Goal = min(max(is.Cfg.Food.Goal+(s*2-3)*100, 500), 10000)
				is.p.Save()
			}},
		}},
		g,
	}}
}
