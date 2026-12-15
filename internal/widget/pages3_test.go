//go:build !windows

package widget

import (
	"strings"
	"testing"
	"time"

	"wyspa/internal/weather"
)

// TestWorldClock: dodawanie miast z wyszukiwarki, godzina w strefie, styl tarczy, usuwanie.
func TestWorldClock(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.addClock(weather.City{Name: "Tokio", Region: "Japonia", TZ: "Asia/Tokyo"})
	is.addClock(weather.City{Name: "Tokio", Region: "Japonia", TZ: "Asia/Tokyo"}) // bez powtórzeń
	is.addClock(weather.City{Name: "Bez strefy"})                                 // bez strefy nie ma zegara
	if len(is.Cfg.Clocks) != 1 || !is.tabOn(pgWorld) {
		t.Fatal("dodawanie", is.Cfg.Clocks)
	}
	tk, ok := is.clockTime(is.Cfg.Clocks[0])
	if !ok || !tk.Equal(is.t) {
		t.Fatal("ten sam moment w innej strefie", tk)
	}
	if _, off := tk.Zone(); off != 9*3600 {
		t.Fatal("Tokio to UTC+9", off)
	}
	if n := is.clockNote(tk); !strings.Contains(n, "h") && is.t.Location() != tk.Location() {
		t.Fatal("różnica godzin", n)
	}
	for i := 0; i < 12; i++ {
		is.addClock(weather.City{Name: "Miasto" + string(rune('A'+i)), TZ: "Europe/Warsaw"})
	}
	if len(is.Cfg.Clocks) != maxClocks {
		t.Fatal("limit zegarów", len(is.Cfg.Clocks))
	}
	is.Cfg.Clocks = append(is.Cfg.Clocks[:1], worldClock{Name: "Atlantyda", TZ: "Atlantis/Nowhere"})
	is.Mouse(0, 20)
	is.openPage(pgWorld)
	at = run(is, at, 1)
	frame(is, 1.5)
	if is.Key != (ViewKey{VPage, pgWorld}) {
		t.Fatal(is.Key)
	}
	h := is.pageH(pgWorld)
	is.Click("wcstyle", clockDial)
	if is.Cfg.ClockStyle != clockDial || is.pageH(pgWorld) <= h {
		t.Fatal("tarcza jest wyższa", is.pageH(pgWorld), h)
	}
	frame(is, 1.5)
	is.Click("wcdel", 1)
	if len(is.Cfg.Clocks) != 1 || is.Cfg.Clocks[0].Name != "Tokio" {
		t.Fatal("usuwanie", is.Cfg.Clocks)
	}
	is.Cfg.Clocks = nil
	at = hit(t, is, at, "worldsettings", 0)
	if sw := NewSetWin(is); sw.sec != secWorld {
		t.Fatal("pusta strona otwiera ustawienia stref", sw.sec)
	}
	_ = at
}

// TestHabits: odhaczanie, seria, czas w przypiętym programie, przypomnienie z przyciskiem „Gotowe”.
func TestHabits(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.addHabit("  Blender  ")
	is.addHabit("Czytanie")
	if len(is.Cfg.Habits) != 2 || is.Cfg.Habits[0].Name != "Blender" || !is.tabOn(pgHabit) {
		t.Fatal("dodawanie", is.Cfg.Habits)
	}
	if is.WantForeground() {
		t.Fatal("bez przypiętego programu nie patrzymy na okna")
	}
	is.Mouse(0, 20)
	is.openPage(pgHabit)
	at = run(is, at, 1)
	at = hit(t, is, at, "habitdo", 1)
	today := dayKey(is.t)
	if !is.Cfg.Habits[1].doneOn(today) {
		t.Fatal("odhaczenie")
	}
	is.Cfg.Habits[1].setDone(dayKey(is.t.AddDate(0, 0, -1)), true)
	is.Cfg.Habits[1].setDone(dayKey(is.t.AddDate(0, 0, -2)), true)
	if s := is.Cfg.Habits[1].streak(is.t); s != 3 {
		t.Fatal("seria", s)
	}
	at = hit(t, is, at, "habitdo", 1)
	if is.Cfg.Habits[1].doneOn(today) || is.Cfg.Habits[1].streak(is.t) != 2 {
		t.Fatal("cofnięcie odhaczenia liczy serię do wczoraj")
	}
	// program na pierwszym planie przez 15 minut zalicza dzień
	is.Cfg.Habits[0].App, is.Cfg.Habits[0].AppMin = "blender.exe", 15
	if !is.WantForeground() {
		t.Fatal("przypięty program")
	}
	is.SetForeground("Blender.EXE")
	for i := 0; i < 14*60; i++ {
		is.tickHabits(1)
	}
	if is.Cfg.Habits[0].doneOn(today) {
		t.Fatal("za wcześnie")
	}
	is.SetForeground("chrome.exe")
	for i := 0; i < 5*60; i++ {
		is.tickHabits(1)
	}
	if is.Cfg.Habits[0].doneOn(today) {
		t.Fatal("inny program się nie liczy")
	}
	is.SetForeground("blender.exe")
	for i := 0; i < 61; i++ {
		is.tickHabits(1)
	}
	if !is.Cfg.Habits[0].doneOn(today) {
		t.Fatal("15 minut w programie", is.Cfg.Habits[0].Used)
	}
	// przypomnienie o niezaliczonym nawyku, „Gotowe” na banerze
	is.Cfg.Habits[1].Remind = is.t.Hour()*60 + is.t.Minute() + 1
	is.closeBanner()
	is.queue = nil
	is.open = false
	at = run(is, at, 1)
	if n := is.banner; n == nil || n.Kind != "habit" || n.Title != "Czytanie" {
		t.Fatal("przypomnienie", n)
	}
	at = hit(t, is, at, "habitdone", 0)
	if !is.Cfg.Habits[1].doneOn(today) || is.banner != nil {
		t.Fatal("Gotowe z banera")
	}
	at = run(is, at, 2)
	if is.banner != nil {
		t.Fatal("przypomnienie raz dziennie")
	}
	// lista programów w ustawieniach
	sw := NewSetWin(is)
	sw.sec = secHabit
	sw.pickApp(0)
	if len(sw.apps) == 0 || sw.appFor != 0 {
		t.Fatal("lista programów", sw.apps)
	}
	_ = at
}

// TestFood: posiłki, wpisywanie dania i kalorii na wyspie, suma dnia, przypomnienie.
func TestFood(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.setTabOn(pgFood, true)
	is.Mouse(0, 20)
	is.openPage(pgFood)
	at = run(is, at, 1)
	frame(is, 1.5)
	if len(is.Cfg.Food.Meals) != 3 || is.Cfg.Food.Goal != defGoal {
		t.Fatal("domyślnie trzy posiłki", is.Cfg.Food)
	}
	at = hit(t, is, at, "fooddish", 1)
	if is.foodEdit != 3 || is.editor() != &is.foodEd {
		t.Fatal("pole dania", is.foodEdit)
	}
	is.Typed("Zupa pomidorowa")
	is.Keydown(0x0D, false)
	if is.Cfg.Food.Meals[1].Dish != "Zupa pomidorowa" || is.foodEdit != 0 {
		t.Fatal("zapis dania", is.Cfg.Food.Meals[1])
	}
	at = hit(t, is, at, "foodkcal", 1)
	is.Typed("650 kcal")
	is.Keydown(0x0D, false)
	if is.Cfg.Food.Meals[1].Kcal != 650 {
		t.Fatal("kalorie", is.Cfg.Food.Meals[1].Kcal)
	}
	at = hit(t, is, at, "foodkcal", 1)
	is.Typed("dużo")
	is.Keydown(0x0D, false)
	if is.Cfg.Food.Meals[1].Kcal != 650 {
		t.Fatal("zły tekst nie zmienia kalorii")
	}
	at = hit(t, is, at, "fooddish", 0)
	is.Typed("Coś")
	is.Keydown(0x1B, false)
	if is.Cfg.Food.Meals[0].Dish != "" || is.foodEdit != 0 {
		t.Fatal("Esc nie zapisuje")
	}
	if is.eatenKcal() != 0 {
		t.Fatal("nic nie zjedzone")
	}
	at = hit(t, is, at, "foodeat", 1)
	if is.eatenKcal() != 650 {
		t.Fatal("zjedzone", is.eatenKcal())
	}
	// pole zamyka się przy zmianie strony i nie trzyma wyspy otwartej
	at = hit(t, is, at, "fooddish", 2)
	is.openPage(pgTodo)
	at = run(is, at, .5)
	if is.foodEdit != 0 {
		t.Fatal("pole po zmianie strony")
	}
	// przypomnienie o godzinie posiłku, „Zjedzone” na banerze
	is.Cfg.Food.Remind = true
	is.Cfg.Food.Meals[2].At = is.t.Hour()*60 + is.t.Minute()
	is.Cfg.Food.Meals[2].Dish = "Kanapki"
	is.closeBanner()
	is.queue = nil
	is.open = false
	at = run(is, at, 1)
	n := is.banner
	if n == nil || n.Kind != "food" || !strings.Contains(n.Body, "Kanapki") {
		t.Fatal("przypomnienie", n)
	}
	at = hit(t, is, at, "foodeaten", 0)
	if is.Cfg.Food.Meals[2].Eaten != dayKey(is.t) || is.banner != nil {
		t.Fatal("Zjedzone z banera")
	}
	// liczba posiłków i kolejność po godzinie
	is.setMeals(5)
	if len(is.Cfg.Food.Meals) != 5 {
		t.Fatal("pięć posiłków")
	}
	is.Cfg.Food.Meals[0].At = 22 * 60
	is.Cfg.Food.fix()
	if is.Cfg.Food.Meals[len(is.Cfg.Food.Meals)-1].At != 22*60 {
		t.Fatal("kolejność po godzinie")
	}
	if mealName(8*60) != Tr("Breakfast") || mealName(13*60) != Tr("Lunch") || mealName(20*60) != Tr("Dinner") {
		t.Fatal("nazwy posiłków")
	}
	_ = at
}

// TestPerf: pomiar tylko na otwartej stronie, historia z limitem, jednostki.
func TestPerf(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	if is.WantPerf() {
		t.Fatal("bez strony nie mierzymy")
	}
	is.setTabOn(pgPerf, true)
	is.Mouse(0, 20)
	is.openPage(pgPerf)
	at = run(is, at, 1)
	if !is.WantPerf() || is.PerfEvery() != time.Second {
		t.Fatal("strona otwarta", is.PerfEvery())
	}
	frame(is, 1.5) // przed pierwszym odczytem
	for i := 0; i < perfKeep+20; i++ {
		is.SetPerf(PerfSample{CPU: float32(i), GPU: -1, RAMUsed: 4 << 30, RAMTotal: 16 << 30, NetRx: 1e6})
	}
	if len(is.perf.hist[hCPU]) != perfKeep || is.perf.hist[hCPU][perfKeep-1] != float32(perfKeep+19)/100 {
		t.Fatal("historia", len(is.perf.hist[hCPU]))
	}
	if is.perf.hist[hRAM][0] != .25 {
		t.Fatal("pamięć", is.perf.hist[hRAM][0])
	}
	frame(is, 1.5)
	is.Now += 60000
	is.SetPerf(PerfSample{})
	if len(is.perf.hist[hCPU]) != 1 {
		t.Fatal("po przerwie wykres od nowa")
	}
	is.open = false
	is.Mouse(0, 400)
	at = run(is, at, 1)
	if is.WantPerf() {
		t.Fatal("zwinięta wyspa nie mierzy")
	}
	if n, u := fmtRate(1.25e6, true); n+" "+u != "10.0 Mb/s" {
		t.Fatal(n, u)
	}
	if n, u := fmtRate(512, false); n+" "+u != "512 B/s" {
		t.Fatal(n, u)
	}
	if gbSize(512<<30) != "512 GB" || gbSize(2<<40) != "2.0 TB" || gbSize(3<<29) != "1.5 GB" {
		t.Fatal(gbSize(512<<30), gbSize(2<<40), gbSize(3<<29))
	}
	is.Cfg.Perf.Every = 9
	if is.PerfEvery() != 5*time.Second {
		t.Fatal("najwyżej 5 s")
	}
	_ = at
}

// TestSideScroll: otwarta kategoria na dole paska bocznego jest przewinięta do widoku.
func TestSideScroll(t *testing.T) {
	is, _ := mk()
	is.swOpen = secPerf
	sw := NewSetWin(is)
	panelImage(sw, 1)
	if sw.sec != secPerf || sw.sideMax > 0 && sw.sideScr == 0 {
		t.Fatal("pasek boczny", sw.sec, sw.sideScr, sw.sideMax)
	}
	found := false
	for _, z := range sw.ui.zones {
		if z.id == "swsec" && z.arg == secPerf && z.h > swItemH-1 {
			found = true
		}
	}
	if !found {
		t.Fatal("Wydajność niewidoczna na pasku bocznym")
	}
}
