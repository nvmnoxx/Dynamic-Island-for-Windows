//go:build !windows

package widget

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"wyspa/internal/audio"
	"wyspa/internal/update"
)

func mk() (*Island, *nop) {
	previewFonts()
	p := &nop{}
	is := NewIsland(p, DefaultConfig())
	is.Tick(base, .001)
	return is, p
}

// over stawia kursor nad strefą (np. przed kręceniem kółkiem).
func over(t *testing.T, is *Island, id string, arg int) {
	t.Helper()
	frame(is, 1.5)
	for i := len(is.zones) - 1; i >= 0; i-- {
		if z := is.zones[i]; z.id == id && z.arg == arg {
			is.Mouse(z.x+z.w/2, z.y+z.h/2)
			frame(is, 1.5)
			return
		}
	}
	t.Fatalf("brak strefy %s/%d", id, arg)
}

// hit klika strefę po jej prawdziwych współrzędnych, jak użytkownik.
func hit(t *testing.T, is *Island, at time.Time, id string, arg int) time.Time {
	t.Helper()
	frame(is, 1.5)
	for i := len(is.zones) - 1; i >= 0; i-- {
		z := is.zones[i]
		if z.id == id && z.arg == arg {
			is.Mouse(z.x+z.w/2, z.y+z.h/2)
			if !is.Hover {
				t.Fatalf("%s: kursor poza wyspą", id)
			}
			frame(is, 1.5)
			if g := is.zoneAt(); g == nil || g.id != id || g.arg != arg {
				t.Fatalf("%s/%d zasłonięte przez %+v", id, arg, g)
			}
			is.Press()
			is.Release()
			return run(is, at, .8)
		}
	}
	t.Fatalf("brak strefy %s/%d (widok %v)", id, arg, is.Key)
	return at
}

func TestTimerFlow(t *testing.T) {
	is, p := mk()
	at := run(is, base, 1)
	at = hit(t, is, at, "expand", 0)
	if is.Key != (ViewKey{VPage, PgTimer}) {
		t.Fatal(is.Key)
	}
	over(t, is, "truler", 0)
	is.Wheel(-4)
	if is.Cfg.Timer.Set != 60 {
		t.Fatal(is.Cfg.Timer.Set)
	}
	at = hit(t, is, at, "tstart", 0)
	if !is.Cfg.Timer.running() {
		t.Fatal("nie odlicza")
	}
	at = hit(t, is, at, "ttoggle", 0)
	l := is.Cfg.Timer.left(is.Now)
	at = run(is, at, 5)
	if is.Cfg.Timer.left(is.Now) != l || l > 59900 || l < 57000 {
		t.Fatal("pauza", l)
	}
	at = hit(t, is, at, "ttoggle", 0)
	at = hit(t, is, at, "tadd", 60)
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	if is.Key.Kind != vCompact {
		t.Fatal("nie zwinęła się", is.Key)
	}
	at = run(is, at, 120)
	if is.ring != "timer" || !strings.Contains(strings.Join(p.log, " "), "ring") {
		t.Fatal("nie dzwoni")
	}
	at = hit(t, is, at, "ringagain", 0)
	if is.ring != "" || !is.Cfg.Timer.running() {
		t.Fatal("powtórz")
	}
	run(is, at, 61)
	if is.ring != "timer" {
		t.Fatal("druga tura")
	}
}

func TestAlarm(t *testing.T) {
	is, _ := mk()
	is.Hover = true
	is.openPage(pgAlarm)
	at := run(is, base, .5)
	is.Mouse(0, 60)
	is.Cfg.Alarms = []alarm{{H: 22}}
	at = run(is, at, .5)
	at = hit(t, is, at, "anew", 0) // nowy alarm od razu w edycji
	if len(is.Cfg.Alarms) != 2 || is.aed != 2 || !is.Cfg.Alarms[1].On || is.Cfg.Alarms[1].H != 15 {
		t.Fatal(is.Cfg.Alarms, is.aed)
	}
	at = hit(t, is, at, "ah", -2)
	for i := 0; i < 6; i++ {
		at = hit(t, is, at, "am", 2)
	}
	at = hit(t, is, at, "arep", 1)
	at = hit(t, is, at, "albl", 0)
	is.Typed("Pobudka żółć")
	is.Mouse(3000, 900) // pisanie trzyma wyspę otwartą
	at = run(is, at, 2)
	if is.Key.Kind != VPage || is.aed == 0 {
		t.Fatal("zamknęła się w trakcie opisu")
	}
	is.Keydown(0x0D, false)
	is.Mouse(0, 60)
	at = run(is, at, .3)
	at = hit(t, is, at, "adone", 0)
	a := &is.Cfg.Alarms[0] // po zapisaniu lista jest ułożona według godzin
	if a.Label != "Pobudka żółć" || a.H != 14 || a.M != 6 || !a.Daily || !a.On || is.aed != 0 || is.Focused {
		t.Fatalf("%+v", is.Cfg.Alarms)
	}
	is.Mouse(3000, 900)
	at = run(is, at, 60)
	if is.ring != "alarm" || is.ringAlarm != 0 {
		t.Fatal("alarm nie dzwoni")
	}
	at = hit(t, is, at, "ringagain", 0)
	is.Mouse(3000, 900)
	at = run(is, at, 601)
	if is.ring != "alarm" {
		t.Fatal("drzemka")
	}
	at = hit(t, is, at, "ringstop", 0)
	if is.ring != "" || !a.On || time.UnixMilli(a.NextAt).Day() != 9 {
		t.Fatalf("po wyłączeniu %+v", a)
	}
	is.Mouse(0, 20)
	is.openPage(pgAlarm)
	at = run(is, at, .6)
	at = hit(t, is, at, "aon", 0)
	if is.Cfg.Alarms[0].On {
		t.Fatal("wyłączanie z listy")
	}
	for len(is.Cfg.Alarms) > 0 {
		at = hit(t, is, at, "aedit", 0)
		at = hit(t, is, at, "adel", 0)
	}
	for i := 0; i < MaxAlarms; i++ {
		at = hit(t, is, at, "anew", 0)
		at = hit(t, is, at, "adone", 0)
	}
	over(t, is, "aedit", 0)
	is.Wheel(-99)
	at = run(is, at, .1)
	hit(t, is, at, "aedit", MaxAlarms-1)
	if is.aed != MaxAlarms {
		t.Fatal("przewijanie listy")
	}
	// komputer spał godzinę: spóźniony jednorazowy alarm nie dzwoni
	b := alarm{H: 15, M: 0, On: true}
	b.schedule(base)
	if b.due(base.Add(2*time.Hour)) || b.On {
		t.Fatal("spóźniony alarm")
	}
}

func TestNotifs(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	for i := int64(1); i <= 5; i++ {
		is.AddNotif(&Notif{ID: i, AppName: "App", Title: "T", Body: strings.Repeat("słowo ", int(i*9)), At: is.Now}, i == 5)
	}
	at = run(is, at, 1)
	if is.Key != (ViewKey{vBanner, 5}) {
		t.Fatal(is.Key)
	}
	at = hit(t, is, at, "bopen", 0)
	is.AddNotif(&Notif{ID: 6, AppName: "App", Title: "T", Body: strings.Repeat("słowo ", 54), At: is.Now}, true)
	at = run(is, at, 1)
	if is.Key != (ViewKey{vBanner, 6}) {
		t.Fatal(is.Key)
	}
	is.SetActions(6, []string{"Uśpij", "Odrzuć"})
	at = run(is, at, .1)
	at = hit(t, is, at, "bact", 1)
	if p.log[len(p.log)-1] != "action" {
		t.Fatal(p.log)
	}
	at = hit(t, is, at, "expand", 0)
	if is.Key != (ViewKey{VPage, pgNotif}) || is.unseen() != 0 {
		t.Fatal(is.Key, is.unseen())
	}
	over(t, is, "nopen", 0)
	is.Wheel(-2)
	at = hit(t, is, at, "ndel", 3)
	if len(is.Notifs) != 5 {
		t.Fatal(len(is.Notifs))
	}
	at = hit(t, is, at, "nclear", 0)
	if len(is.Notifs) != 0 {
		t.Fatal()
	}
	is.Mouse(3000, 900)
	is.Fullscreen = true
	run(is, at, 2)
	if is.Key.Kind != VHidden {
		t.Fatal(is.Key)
	}
}

// TestBannerReplace: nowe powiadomienie zaraz po poprzednim od razu zajmuje baner, a poprzednie zostaje w historii.
func TestBannerReplace(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.AddNotif(&Notif{ID: 1, AppName: "App", Title: "Ola", Body: "pierwsza", At: is.Now}, true)
	at = run(is, at, .4)
	is.AddNotif(&Notif{ID: 2, AppName: "App", Title: "Kuba", Body: "druga", At: is.Now}, true)
	is.AddNotif(&Notif{ID: 3, AppName: "App", Title: "Ola", Body: "trzecia", At: is.Now}, true)
	at = run(is, at, .4)
	if is.Key != (ViewKey{vBanner, 3}) || len(is.queue) != 0 {
		t.Fatal("najnowsze powinno zastąpić baner", is.Key, len(is.queue))
	}
	if len(is.Notifs) != 3 || is.Notifs[1].ID != 2 || is.Notifs[2].ID != 1 {
		t.Fatal("poprzednie mają zostać w historii", len(is.Notifs))
	}
	if n := strings.Count(strings.Join(p.log, " "), "ding"); n != 3 {
		t.Fatal("każde powiadomienie z dźwiękiem", n, p.log)
	}
	// alarmów i komunikatów wyspy nie podmieniamy: nowa wiadomość czeka w kolejce
	is.closeBanner()
	is.AddNotif(&Notif{ID: 4, Own: true, Sticky: true, AppName: "App", Title: "Alarm", At: is.Now}, true)
	at = run(is, at, .4)
	is.AddNotif(&Notif{ID: 5, AppName: "App", Title: "Kuba", Body: "piąta", At: is.Now}, true)
	run(is, at, .4)
	if is.Key != (ViewKey{vBanner, 4}) || len(is.queue) != 1 {
		t.Fatal("alarm zostaje", is.Key, len(is.queue))
	}
}

func TestMedia(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	m := sampleMedia()
	m.PosAt = is.Now
	is.SetMedia(m)
	at = run(is, at, 5)
	is.Cfg.Timer.start(is.Now)
	at = run(is, at, 2)
	at = hit(t, is, at, "bubble", actTimer)
	if is.Key != (ViewKey{VPage, PgTimer}) {
		t.Fatal(is.Key)
	}
	at = hit(t, is, at, "nav", PgMedia)
	at = hit(t, is, at, "next", 0)
	at = hit(t, is, at, "toggle", 0)
	if is.media.Playing {
		t.Fatal("pauza")
	}
	at = hit(t, is, at, "seek", 0)
	if f := float64(is.media.Pos) / float64(is.media.Dur); f < .49 || f > .51 {
		t.Fatal("przewijanie", f)
	}
	is.Cfg.Timer.stop()
	is.Mouse(3000, 900)
	run(is, at, 25)
	if is.Key.Kind != vIdle {
		t.Fatal("po pauzie powinna się schować", is.Key)
	}
	if s := strings.Join(p.log, " "); !strings.Contains(s, "media:next media:toggle media:seek") {
		t.Fatal(s)
	}
}

// Tuck: najechanie na pasek u góry nie może powodować migotania.
func TestTuckHover(t *testing.T) {
	is, _ := mk()
	is.Maximized = true
	at := run(is, base, 1)
	is.Mouse(0, 2)
	for i := 0; i < 120; i++ {
		at = at.Add(time.Second / 60)
		is.Mouse(0, 2)
		is.Tick(at, 1.0/60)
		if !is.Hover || is.Key.Kind != vIdle {
			t.Fatal("miga", i, is.Key)
		}
	}
}

func TestChaos(t *testing.T) {
	is, _ := mk()
	r := rand.New(rand.NewSource(7))
	at := base
	for i := 0; i < 12000; i++ {
		at = at.Add(time.Duration(r.Intn(900)) * time.Millisecond)
		switch r.Intn(14) {
		case 0:
			is.AddNotif(&Notif{ID: int64(i), AppName: []string{"", "Ż", "Discord"}[r.Intn(3)], Title: strings.Repeat("ąę😀漢", r.Intn(20)), Body: strings.Repeat("x", r.Intn(300)) + " ok", At: at.UnixMilli(), Sticky: r.Intn(9) == 0, Chat: r.Intn(2) == 0}, r.Intn(2) == 0)
		case 1:
			if n := len(is.Notifs); n > 0 {
				is.removeNotif(is.Notifs[r.Intn(n)].ID)
			}
		case 2:
			m := sampleMedia()
			m.Playing, m.PosAt, m.Dur = r.Intn(2) == 0, at.UnixMilli(), int64(r.Intn(3)*100000)
			is.SetMedia(m)
		case 3:
			is.SetMedia(nil)
		case 4:
			is.Fullscreen, is.Maximized, is.Cfg.Vis = r.Intn(8) == 0, r.Intn(2) == 0, r.Intn(4)
		case 5:
			is.Wheel(r.Intn(7) - 3)
		case 6:
			is.Mouse(2000, 800)
			is.Typed([]string{"12", "ż a", "9999999", "漢"}[r.Intn(4)])
			is.Keydown([]int{0x08, 0x2E, 0x25, 0x27, 0x24, 0x23, 'A', 'V', 0x0D, 0x1B}[r.Intn(10)], r.Intn(2) == 0)
			if is.rep != nil && r.Intn(2) == 0 {
				is.ReplyReady(is.rep.n.ID)
				if r.Intn(3) == 0 {
					is.ReplyDone(is.rep.n.ID, r.Intn(2) == 0, "Powód")
				}
			}
			if r.Intn(4) == 0 {
				is.FocusLost()
			}
		default:
			if n := len(is.zones); n > 0 {
				z := is.zones[r.Intn(n)]
				is.Mouse(z.x+z.w*r.Float32(), z.y+z.h*r.Float32())
				is.Press()
				if r.Intn(5) > 0 {
					is.Release()
				}
			}
		}
		is.Tick(at, float32(r.Intn(50))/1000)
		if i%4 == 0 {
			frame(is, []float32{1, 1.25, 1.5, 2}[r.Intn(4)])
		}
	}
}

func BenchmarkPage(b *testing.B) {
	is, _ := mk()
	is.Hover = true
	m := sampleMedia()
	is.SetMedia(m)
	is.openPage(PgMedia)
	run(is, base, 1)
	for i := 0; i < b.N; i++ {
		frame(is, 1.5)
	}
}

func BenchmarkCompact(b *testing.B) {
	is, _ := mk()
	is.SetMedia(sampleMedia())
	run(is, base, 5)
	for i := 0; i < b.N; i++ {
		frame(is, 1.5)
	}
}

func TestTimerTyping(t *testing.T) {
	is, p := mk()
	at := run(is, base, 1)
	at = hit(t, is, at, "expand", 0)
	at = hit(t, is, at, "tedit", 0)
	if !is.Focused {
		t.Fatal("brak klawiatury")
	}
	is.Typed("1")
	is.Typed("2:")
	is.Typed("3x0")
	if typedClock(is.tedit.txt) != "12:30" {
		t.Fatal(typedClock(is.tedit.txt))
	}
	is.Mouse(3000, 900) // kursor poza wyspą: pisanie trwa dalej
	at = run(is, at, 3)
	if is.tedit == nil || is.Key.Kind != VPage {
		t.Fatal("zamknęła się w trakcie pisania")
	}
	is.Keydown(0x08, false)
	is.Keydown(0x0D, false)
	if is.Cfg.Timer.Set != 123%100+60 || !is.Cfg.Timer.running() || is.Focused {
		t.Fatal(is.Cfg.Timer, is.Focused)
	}
	if l := p.log; l[len(l)-1] != "blur" {
		t.Fatal(l)
	}
	is.Click("tadd", -60)
	is.Click("tadd", -60)
	if l := is.Cfg.Timer.left(is.Now); l != 1000 {
		t.Fatal("poniżej zera", l)
	}
	run(is, at, 2)
	if is.ring != "timer" {
		t.Fatal()
	}
	for in, want := range map[string]int{"5": 5, "90": 90, "130": 90, "500": 300, "10000": 3600, "999999": 86399} {
		if g := typedSeconds([]rune(in)); g != want {
			t.Error(in, g)
		}
	}
}

func TestReply(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	n := &Notif{ID: 7, AppName: "Discord", App: "d", Title: "Kuba", Body: "hej", At: is.Now, Chat: true}
	is.AddNotif(n, true)
	at = run(is, at, 1)
	at = hit(t, is, at, "breply", 0)
	is.removeNotif(7) // kliknięty dymek znika z Windows
	at = run(is, at, .5)
	is.ReplyReady(7)
	if !is.Focused || is.rep.state != "type" {
		t.Fatal(is.rep)
	}
	is.Keydown(0x0D, false) // puste nie wychodzi
	is.Typed("Cześć")
	is.Keydown('V', true)
	is.Mouse(3000, 900)
	at = run(is, at, 10)
	if is.banner == nil {
		t.Fatal("baner zniknął w trakcie pisania")
	}
	is.Keydown(0x0D, false)
	if p.log[len(p.log)-1] != "rsend:Cześćwklejone żółć" {
		t.Fatal(p.log)
	}
	is.ReplyDone(7, true, "")
	at = run(is, at, 3)
	if is.banner != nil || is.rep != nil {
		t.Fatal("nie zamknął się")
	}
	is.AddNotif(&Notif{ID: 8, Title: "Ola", At: is.Now, Chat: true}, true)
	at = run(is, at, 1)
	at = hit(t, is, at, "bignore", 0)
	if is.banner != nil || len(is.Notifs) != 1 || is.unseen() != 0 {
		t.Fatal("ignoruj")
	}
	is.Mouse(3000, 900)
	at = run(is, at, 1)
	is.Hover = true
	is.openPage(pgNotif)
	at = run(is, at, .6)
	hit(t, is, at, "nreply", 0)
	if is.rep == nil || is.rep.n.ID != 8 {
		t.Fatal("odpisz z listy")
	}
}

func TestVisibility(t *testing.T) {
	is, _ := mk()
	out := func(at time.Time, sec float64) time.Time { is.Mouse(3000, 900); return run(is, at, sec) }
	is.Cfg.Vis = visHidden
	is.SetMedia(sampleMedia())
	at := out(base, 5)
	if is.Key.Kind != VHidden {
		t.Fatal("schowana mimo muzyki", is.Key)
	}
	if c, _, _ := frame(is, 1.5); c.H > 2 {
		t.Fatal("coś wystaje", c.H)
	}
	for _, x := range []float32{0, 95, -95} {
		seen := 0
		for i := 0; i < 90; i++ {
			at = at.Add(time.Second / 60)
			is.Mouse(x, 0)
			is.Tick(at, 1.0/60)
			if is.Key.Kind == vCompact {
				seen++
			}
		}
		if seen < 80 {
			t.Fatal("miga albo nie wysuwa się", x, seen)
		}
		at = out(at, 1.5)
		if is.Key.Kind != VHidden {
			t.Fatal("nie schowała się")
		}
	}
	// zmiana utworu wysuwa wyspę na chwilę
	m := sampleMedia()
	m.Title = "Następny"
	is.SetMedia(m)
	at = out(at, 1)
	if is.Key.Kind != vCompact || is.peek.v < 90 {
		t.Fatal("brak podglądu nowego utworu", is.Key)
	}
	is.SetMedia(m) // to samo odświeżenie nie przedłuża podglądu
	at = out(at, 3.5)
	if is.Key.Kind != VHidden {
		t.Fatal("podgląd nie zniknął", is.Key)
	}
	is.Cfg.Vis = visActive
	is.Maximized = true
	at = out(at, 2)
	if is.Key.Kind != vCompact {
		t.Fatal("gra muzyka, ma być widoczna", is.Key)
	}
	is.SetMedia(nil)
	at = out(at, 1)
	if is.Key.Kind != VHidden {
		t.Fatal(is.Key)
	}
	is.Cfg.Stop.toggle(is.Now)
	at = out(at, 1)
	if is.Key.Kind != vCompact {
		t.Fatal("stoper")
	}
	is.Fullscreen = true
	at = out(at, 1)
	if is.Key.Kind != VHidden {
		t.Fatal("pełny ekran")
	}
	is.Cfg.Full = true
	out(at, 1)
	if is.Key.Kind != vCompact {
		t.Fatal("pełny ekran z opcją")
	}
}

func TestVolumeWheel(t *testing.T) {
	is, p := mk()
	is.SetMedia(sampleMedia())
	at := run(is, base, 5)
	is.Volume(.5, 0)
	is.Mouse(0, 20)
	at = run(is, at, .5)
	is.Wheel(-3)
	if is.vol > .381 || is.vol < .379 || p.log[len(p.log)-1] != "vol" {
		t.Fatal(is.vol)
	}
	at = hit(t, is, at, "expand", 0)
	frame(is, 1.5)
	for _, z := range is.zones {
		if z.id == "vol" {
			at = run(is, at, 2)
		}
	}
	over(t, is, "tlarea", 0) // głośność zmienia kółko tylko nad osią czasu
	is.Wheel(2)
	at = run(is, at, .3)
	frame(is, 1.5)
	var ids []string
	for _, z := range is.zones {
		ids = append(ids, z.id)
	}
	if s := strings.Join(ids, " "); !strings.Contains(s, "vol") || strings.Contains(s, "seek") {
		t.Fatal("suwak głośności nie zastąpił osi czasu", s)
	}
	at = hit(t, is, at, "vol", 0)
	if is.vol < .49 || is.vol > .51 || is.media.Pos != 83000 {
		t.Fatal(is.vol, is.media.Pos)
	}
	at = run(is, at, 2)
	hit(t, is, at, "seek", 0)
}

func TestChatRules(t *testing.T) {
	for _, c := range []struct {
		note, win   string
		exact, want bool
	}{
		{"Kuba", "@Kuba - Discord", true, true},
		{"Kuba", "(3) Discord | @Kuba", false, true},
		{"Ola", "@Olaf - Discord", true, false},
		{"Kuba", "#ogólny | Serwer - Discord", true, false},
		{"Kuba (#ogólny, Tekstowe)", "#ogólny | Serwer - Discord", true, true},
		{"Kuba (#ogólny, Tekstowe)", "#ogólny | Serwer - Discord", false, false},
		{"Kuba (#gry, Tekstowe)", "#gry-retro | Serwer", true, false},
		{"Kuba (Ekipa)", "Ekipa - Discord", true, true},
		{"Kuba", "WhatsApp", true, false},
		{"🔥 Kuba 🔥", "(1) Discord | @Kuba", false, true},
		{"Kuba | Dev", "Discord | @Kuba | Dev", false, true},
		{"Kuba", "Discord | #kuba | Kuba", true, false},
		{"Kuba (Ekipa)", "Discord | #ogólny | Ekipa", true, false},
		{"Kuba (Ekipa)", "• Discord | Ekipa", false, true},
		{"Kuba", "Discord | @Kubuś", true, false},
		{"Kuba", "Discord", true, false},
		{"", "Discord", true, false},
	} {
		if g := SameTalk(c.note, c.win, c.exact); g != c.want {
			t.Errorf("%+v: %v", c, g)
		}
	}
	if !SameText("hej 😀 Ola", "hej :grinning: Ola\n") || SameText("hej", "szkic hej") || SameText("hej", "") || !SameText("😀", "😀 ") {
		t.Error("porównanie tekstu")
	}
	if !IsChat("discord", "") || !IsChat("chrome", "www.messenger.com hej") || IsChat("chrome", "promocja") || IsChat("steam", "") {
		t.Error("rozpoznawanie czatów")
	}
	if ms, neg, ok := ParseClock("-1:02:03"); ms != 3723000 || !neg || !ok {
		t.Error("czas")
	}
	if SliderScore("Głośność", 200, 20) != 0 || SliderScore("Seek", 100, 10) < SliderScore("x", 900, 10) {
		t.Error("suwak")
	}
}

func TestMute(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	add := func(id int64, app string, sticky bool) {
		is.AddNotif(&Notif{ID: id, App: app, AppName: app, Title: "T", At: is.Now, Sticky: sticky, Chat: app == "Discord"}, true)
		at = run(is, at, .6)
	}
	add(1, "Discord", false)
	at = hit(t, is, at, "bmute", 0)
	if len(is.Cfg.Muted) != 1 || is.banner == nil || is.banner.Undo == nil {
		t.Fatal("wyciszenie aplikacji")
	}
	at = hit(t, is, at, "bclose", 0)
	add(2, "Discord", false)
	if is.banner != nil || len(is.Notifs) != 2 || is.unseen() != 0 {
		t.Fatal("wyciszona aplikacja wyskoczyła", is.unseen())
	}
	add(3, "Steam", false)
	if is.banner == nil {
		t.Fatal("inna aplikacja powinna się pokazać")
	}
	is.closeBanner()
	is.Mouse(0, 20)
	is.openPage(pgNotif)
	at = run(is, at, .6)
	at = hit(t, is, at, "mopen", 0)
	at = hit(t, is, at, "munapp", 0)
	at = hit(t, is, at, "mute", 0)
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	add(4, "Steam", false)
	if is.banner != nil || is.unseen() == 0 {
		t.Fatal("cisza na godzinę")
	}
	add(5, "Microsoft.WindowsAlarms_x!App", true)
	if is.banner == nil {
		t.Fatal("alarm musi przejść")
	}
	is.closeBanner()
	is.Tick(at.Add(61*time.Minute), .01)
	if is.Quiet() {
		t.Fatal("cisza nie minęła")
	}
	_ = p
}

func TestDiscordDrops(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.AddNotif(&Notif{ID: 1, AppName: "Discord", Title: "Kuba", At: is.Now, Chat: true}, true)
	at = run(is, at, 5)
	is.Dropped(1) // Discord kasuje swój dymek
	if is.banner == nil || len(is.Notifs) != 1 {
		t.Fatal("nie da się już odpisać")
	}
	at = run(is, at, 4)
	is.Mouse(0, 20)
	is.openPage(pgNotif)
	at = run(is, at, .6)
	at = hit(t, is, at, "nreply", 0)
	is.ReplyReady(1)
	is.Typed("ok")
	is.Keydown(0x0D, false)
	is.ReplyDone(1, true, "")
	if len(is.Notifs) != 0 {
		t.Fatal("odpisana wiadomość została na liście")
	}
	if q := TalkQueries("Kuba (#ogólny, Tekstowe)"); q[0] != "#ogólny" {
		t.Fatal(q)
	}
	if q := TalkQueries("Kuba"); q[0] != "@Kuba" {
		t.Fatal(q)
	}
}

func TestReplyBack(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	n := &Notif{ID: 7, AppName: "Discord", App: "d", Title: "Kuba", Body: "hej", At: is.Now, Chat: true}
	is.AddNotif(n, true)
	at = run(is, at, 1)
	at = hit(t, is, at, "breply", 0)
	at = hit(t, is, at, "rback", 0) // jeszcze w trakcie otwierania rozmowy
	is.ReplyReady(7)                // spóźniona gotowość nic nie zmienia
	if is.rep != nil || is.Focused || is.banner != n {
		t.Fatal("cofnięcie przed pisaniem")
	}
	at = hit(t, is, at, "breply", 0)
	is.ReplyReady(7)
	is.Typed("Może")
	at = hit(t, is, at, "rback", 0)
	if is.rep != nil || is.Focused || p.log[len(p.log)-1] != "blur" {
		t.Fatal("cofnięcie w trakcie pisania", p.log)
	}
	at = hit(t, is, at, "breply", 0)
	is.ReplyReady(7)
	if is.rep.ed.String() != "Może" {
		t.Fatal("tekst przepadł")
	}
	is.Keydown(0x1B, false) // Esc też cofa
	at = run(is, at, .3)
	if is.banner != n {
		t.Fatal("Esc zamknął powiadomienie")
	}
	at = hit(t, is, at, "bignore", 0)
	if is.banner != nil || len(is.Notifs) != 1 {
		t.Fatal("ignoruj po cofnięciu")
	}
	is.showBanner(n)
	is.startReply(n)
	is.ReplyReady(7)
	is.Keydown(0x1B, false)
	at = run(is, at, .6)
	at = hit(t, is, at, "bopen", 0)
	if p.log[len(p.log)-1] != "open:Kuba" {
		t.Fatal("otwórz po cofnięciu", p.log)
	}
	is.Mouse(3000, 900)
	is.showBanner(n)
	is.startReply(n)
	is.ReplyReady(7)
	is.replyBack()
	run(is, at, 9)
	if is.banner != nil {
		t.Fatal("po cofnięciu powiadomienie powinno samo zniknąć")
	}
}

func TestBlockedWarning(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.SetBlocked([]string{"Discord"})
	at = run(is, at, 1)
	if is.banner == nil || !strings.Contains(is.banner.Title, "Discord") {
		t.Fatal("brak ostrzeżenia")
	}
	at = hit(t, is, at, "bopen", 0)
	if p.log[len(p.log)-1] != "uri:ms-settings:notifications" {
		t.Fatal(p.log)
	}
	is.SetBlocked([]string{"Discord"}) // ostrzegamy tylko raz
	at = run(is, at, 1)
	if is.banner != nil {
		t.Fatal("drugie ostrzeżenie")
	}
	is.Mouse(0, 20)
	is.openPage(pgNotif)
	at = run(is, at, .6)
	at = hit(t, is, at, "mwin", 0)
	at = hit(t, is, at, "ahide", 0)
	if s, _, _, _ := is.alert(); s != "" {
		t.Fatal("ostrzeżenie nie zniknęło")
	}
	is.SetBlocked(nil) // naprawione: kolejna blokada znów ostrzeże
	if len(is.Cfg.Warned)+len(is.Cfg.SkipWarn) != 0 {
		t.Fatal(is.Cfg.Warned)
	}
	is.Cfg.Muted = []mutedApp{{"d", "Discord"}}
	at = run(is, at, .5)
	at = hit(t, is, at, "munapp", 0)
	is.Cfg.NoNotifs = true
	at = run(is, at, .5)
	hit(t, is, at, "nenable", 0)
	if len(is.Cfg.Muted) != 0 || is.Cfg.NoNotifs {
		t.Fatal("przyciski naprawy")
	}
	if !ToastKnown("Discord\nKuba\nhej", []string{"", "Kuba"}) || ToastKnown("Discord\nOla\nhej", []string{"", "Kuba"}) {
		t.Fatal("rozpoznawanie dymków")
	}
}

func TestDing(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	dings := func() int { return strings.Count(strings.Join(p.log, " "), "ding") }
	id := int64(0)
	send := func(n *Notif) {
		id++
		n.ID, n.At, n.Title = id, is.Now, "T"
		is.AddNotif(n, true)
		at = run(is, at, 1)
		is.closeBanner()
	}
	send(&Notif{AppName: "A"})
	if dings() != 1 {
		t.Fatal("brak dźwięku", dings())
	}
	send(&Notif{AppName: "Zegar", Sticky: true}) // alarm systemowy dzwoni sam
	send(&Notif{AppName: "X", Own: true})
	is.Cfg.Muted = []mutedApp{{"A", "A"}}
	send(&Notif{AppName: "A"})
	is.Cfg.Muted, is.Cfg.MuteUntil = nil, -1
	send(&Notif{AppName: "A"})
	is.Cfg.MuteUntil = 0
	is.Fullscreen = true
	send(&Notif{AppName: "A"})
	is.Fullscreen, is.queue = false, nil
	if dings() != 1 {
		t.Fatal("dźwięk mimo ciszy", dings())
	}
	at = run(is, at, 1)
	is.Mouse(0, 20)
	is.openPage(PgSettings)
	at = run(is, at, .6)
	at = hit(t, is, at, "stab", 0)
	at = hit(t, is, at, "opt", 4)
	is.open = false
	send(&Notif{AppName: "A"})
	if !is.Cfg.NoSound || dings() != 1 || len(is.Notifs) == 0 {
		t.Fatal("wyłączony dźwięk", dings())
	}
	is.startRing("alarm", 0) // wyciszenie powiadomień nie dotyczy alarmów
	if p.log[len(p.log)-1] != "ring" {
		t.Fatal("alarm bez dźwięku")
	}
	is.stopRing()
	is.Click("opt", 4)
	if is.Cfg.NoSound || dings() != 2 {
		t.Fatal("próbka po włączeniu")
	}
	for _, b := range [][]byte{audio.MakeDing(), audio.MakeChime()} {
		if string(b[:4]) != "RIFF" || int(b[40])|int(b[41])<<8|int(b[42])<<16 != len(b)-44 {
			t.Fatal("zły plik WAV")
		}
	}
}

func TestTabsAndClock(t *testing.T) {
	is, _ := mk()
	defer Polish.Store(false)
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgSettings)
	at = run(is, at, .6)
	at = hit(t, is, at, "opt", 5)
	if is.clock() != is.t.Format("15:04:05") {
		t.Fatal(is.clock())
	}
	if v := is.visibleTabs(); fmt.Sprint(v) != fmt.Sprint(firstTabs) {
		t.Fatal("pierwsze uruchomienie", v)
	}
	is.Click("tabup", 5) // powiadomienia w górę
	is.Click("tabdn", 0) // muzyka w dół
	is.Click("tabon", 0) // minutnik ukryty
	at = run(is, at, .8) // strona ustawień przesuwa się na nowe miejsce w kolejności
	at = hit(t, is, at, "swtabs", 0)
	if is.swOpen != secPages {
		t.Fatal("katalogi w oknie ustawień")
	}
	if v := is.visibleTabs(); fmt.Sprint(v) != fmt.Sprint([]int{PgMedia, PgStop, pgAlarm, pgNotif, pgTodo}) {
		t.Fatal(v)
	}
	at = hit(t, is, at, "lang", 1)
	if Tr("Alarms") != "Alarmy" || longDate(base) != "wt. 8 gru 2026" || fmtStop(95230) != "01:35,23" {
		t.Fatal(Tr("Alarms"), longDate(base), fmtStop(95230))
	}
	at = hit(t, is, at, "nav", pgAlarm)
	for _, z := range is.zones {
		if z.id == "nav" && z.arg == PgTimer {
			t.Fatal("ukryty katalog w menu")
		}
	}
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	is.Cfg.Page = PgTimer
	is.Mouse(0, 20)
	at = run(is, at, .4)
	at = hit(t, is, at, "expand", 0)
	if is.Cfg.Page != PgStop {
		t.Fatal("otworzył ukryty katalog", is.Cfg.Page)
	}
	for i := range is.Cfg.Tabs {
		is.Cfg.Tabs[i].On = false
	}
	if is.homeTab() != PgSettings {
		t.Fatal("bez katalogów zostają ustawienia")
	}
	// uszkodzona albo stara konfiguracja
	x := NewIsland(&nop{}, config{Tabs: []tabItem{{pgAlarm, false}, {pgAlarm, true}, {99, true}}})
	if len(x.Cfg.Tabs) != len(TabPages) || x.Cfg.Tabs[0] != (tabItem{pgAlarm, false}) || !x.tabOn(PgMedia) || !x.tabOn(pgTodo) {
		t.Fatal(x.Cfg.Tabs)
	}
}

// Każdy tekst programu musi mieć polski odpowiednik, a tłumaczenie te same pola %d.
func TestTranslations(t *testing.T) {
	re := regexp.MustCompile(`\bTr\("((?:[^"\\]|\\.)*)"\)`)
	files, _ := filepath.Glob("*.go")
	cmdFiles, _ := filepath.Glob("../../cmd/dynamic-island/*.go")
	files = append(files, cmdFiles...)
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			n++
			if pl[m[1]] == "" {
				t.Errorf("%s: brak tłumaczenia %q", f, m[1])
			}
		}
	}
	for _, l := range [][]string{tabNames, {"General", "Display", "Appearance", "Updates"}, update.Msgs} {
		for _, s := range l {
			if pl[s] == "" {
				t.Error("brak", s)
			}
		}
	}
	for _, s := range sliders {
		if pl[s.name] == "" {
			t.Error("brak", s.name)
		}
	}
	for _, f := range append(append([]feature{}, whatsNew...), tips...) { // ekran powitalny
		if pl[f.title] == "" || pl[f.desc] == "" {
			t.Error("brak", f.title, f.desc)
		}
	}
	for e, p := range pl {
		if strings.Count(e, "%") != strings.Count(p, "%") {
			t.Error("pola", e)
		}
	}
	if n < 120 {
		t.Fatal("za mało tekstów", n)
	}
}

func TestTimerRuler(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgTimer)
	at = run(is, at, .6)
	frame(is, 1.5)
	is.Mouse(0, is.Y.v+60)
	is.Wheel(10)
	at = run(is, at, 1.5)
	if is.Cfg.Timer.Set != 900 || is.rul.v != 150 {
		t.Fatal("kółko", is.Cfg.Timer.Set, is.rul.v)
	}
	is.Press() // pasek w lewo o 5 kresek = +5 minut
	is.Mouse(-20, is.Y.v+60)
	is.Mouse(-50, is.Y.v+200)
	at = run(is, at, .1)
	is.Release()
	if is.Cfg.Timer.Set != 1200 {
		t.Fatal("przeciąganie", is.Cfg.Timer.Set)
	}
	at = run(is, at, 1)
	frame(is, 1.5)
	is.Mouse(70, is.Y.v+60) // kliknięcie 7 kresek dalej
	frame(is, 1.5)
	is.Press()
	is.Release()
	if is.Cfg.Timer.Set != 1620 {
		t.Fatal("kliknięcie kreski", is.Cfg.Timer.Set)
	}
	is.Wheel(500)
	if is.Cfg.Timer.Set != 7200 || fmtClock(int64(is.Cfg.Timer.Set)) != "2:00:00" {
		t.Fatal("limit", is.Cfg.Timer.Set)
	}
	is.Wheel(-500)
	if is.Cfg.Timer.Set != 60 {
		t.Fatal("dolna granica", is.Cfg.Timer.Set)
	}
	is.setTimer(90)
	is.rollTimer(1)
	if is.Cfg.Timer.Set != 120 {
		t.Fatal("do pełnej minuty", is.Cfg.Timer.Set)
	}
	is.setTimer(90)
	is.rollTimer(-1)
	if is.Cfg.Timer.Set != 60 {
		t.Fatal("w dół do pełnej minuty", is.Cfg.Timer.Set)
	}
	at = run(is, at, 1)
	frame(is, 1.5)
	for _, z := range is.zones { // kółko nad sekundami
		if z.id == "tedit" {
			is.Mouse(z.x+z.w*.8, z.y+z.h/2)
		}
	}
	is.Wheel(3)
	if is.Cfg.Timer.Set != 90 {
		t.Fatal("co 10 sekund", is.Cfg.Timer.Set)
	}
	at = hit(t, is, at, "tedit", 0)
	is.Typed("99999")
	is.Keydown(0x0D, false)
	if is.Cfg.Timer.Set != 7200 || !is.Cfg.Timer.running() {
		t.Fatal("wpisany limit", is.Cfg.Timer.Set)
	}
	is.Click("tadd", 60)
	if l := is.Cfg.Timer.left(is.Now); l > 7200000 {
		t.Fatal("limit w trakcie", l)
	}
	x := NewIsland(&nop{}, config{Timer: timerState{Set: 50000}})
	if x.Cfg.Timer.Set != 7200 {
		t.Fatal("stare ustawienie")
	}
}

func TestLapsScroll(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgStop)
	at = run(is, at, .6)
	at = hit(t, is, at, "stoggle", 0)
	for i := 0; i < 3; i++ {
		at = hit(t, is, at, "slap", 0)
		at = run(is, at, 1)
	}
	over(t, is, "laps", 0)
	is.Wheel(-1)
	if is.lapAt != 0 || is.Cfg.Page != PgStop {
		t.Fatal("trzy flagi się mieszczą: nie ma czego przesuwać, strona zostaje", is.lapAt, is.Cfg.Page)
	}
	for i := 0; i < 9; i++ {
		at = hit(t, is, at, "slap", 0)
		at = run(is, at, .4)
	}
	at = run(is, at, 1)
	if len(is.Cfg.Stop.Laps) != 12 || is.laps.v != 0 {
		t.Fatal(len(is.Cfg.Stop.Laps), is.laps.v)
	}
	over(t, is, "laps", 0)
	is.Wheel(-2)
	at = run(is, at, 1)
	if is.lapAt != 2 || abs(is.laps.v-2*is.lapStep()) > .1 {
		t.Fatal("przesunięcie", is.lapAt, is.laps.v)
	}
	is.Wheel(-99)
	at = run(is, at, 1)
	if is.lapAt != 9 || abs(is.laps.v-is.lapEnd(is.lapStep())) > .1 {
		t.Fatal("koniec paska", is.lapAt, is.laps.v)
	}
	is.Wheel(1)
	if is.lapAt != 8 {
		t.Fatal("powrót", is.lapAt)
	}
	at = hit(t, is, at, "slap", 0) // nowa flaga wraca na początek
	at = run(is, at, 1.5)
	if is.lapAt != 0 || is.laps.v != 0 {
		t.Fatal("nowa flaga", is.lapAt, is.laps.v)
	}
	over(t, is, "laps", 0)
	is.Wheel(-3)
	at = hit(t, is, at, "stoggle", 0)
	hit(t, is, at, "sreset", 0)
	if is.lapAt != 0 || len(is.Cfg.Stop.Laps) != 0 {
		t.Fatal("reset")
	}
}

func TestLongTitle(t *testing.T) {
	is, _ := mk()
	m := sampleMedia()
	is.SetMedia(m)
	at := run(is, base, 6)
	if is.titleMove || is.titleOff != 0 {
		t.Fatal("zwinięta wyspa nie przewija tytułu")
	}
	is.Mouse(0, 20)
	is.openPage(PgMedia)
	at = run(is, at, 4)
	if is.titleMove || is.titleOff != 0 {
		t.Fatal("krótki tytuł stoi w miejscu")
	}
	x := *m
	x.Title = longTitle
	is.SetMedia(&x)
	at = run(is, at, 1)
	if is.titleOff != 0 {
		t.Fatal("najpierw przerwa")
	}
	var top, last float32
	var ends, starts int
	for i := 0; i < 60*80; i++ {
		at = at.Add(time.Second / 60)
		is.Tick(at, 1./60)
		if abs(is.titleOff-last) > 2 {
			t.Fatal("skok", last, is.titleOff)
		}
		if d := is.titleLen - titleRoll; is.titleOff == d && last < d {
			ends++
		}
		if is.titleOff == 0 && last > 0 {
			starts++
		}
		last, top = is.titleOff, max(top, is.titleOff)
	}
	if top != is.titleLen-titleRoll || ends < 2 || starts < 2 {
		t.Fatal("przewijanie", top, is.titleLen, ends, starts)
	}
	is.Mouse(3000, 900)
	run(is, at, 3)
	if is.Key.Kind != vCompact || is.titleMove || is.titleOff != 0 {
		t.Fatal("po zwinięciu stoi", is.Key, is.titleOff)
	}
}

// Głośność zmieniona w mikserze Windows: wyspa ścisza od niej, a nie od starej wartości.
func TestVolumeFromWindows(t *testing.T) {
	is, _ := mk()
	is.SetMedia(sampleMedia())
	at := run(is, base, 5)
	is.Volume(1, 0)
	is.Mouse(0, 20)
	at = run(is, at, .5)
	is.Volume(.8, 0) // ktoś ściszył aplikację w Windows
	is.Wheel(-1)
	if abs(is.vol-.76) > .001 {
		t.Fatal("od głośności z Windows", is.vol)
	}
	is.Volume(.76, is.volSeq)
	at = run(is, at, 3) // dłuższa przerwa, w tym czasie zmiana w Windows bez odczytu
	is.Wheel(-1)        // wyspa zgaduje od starej wartości...
	is.Wheel(-1)
	is.Volume(.46, is.volSeq-1) // ...ale system wykonał pierwsze polecenie przy 50%
	if abs(is.vol-.42) > .001 {
		t.Fatal("drugi ruch na wierzch odczytu", is.vol)
	}
	is.Volume(.42, is.volSeq)
	if abs(is.vol-.42) > .001 || len(is.volPend) != 0 {
		t.Fatal("potwierdzone", is.vol, is.volPend)
	}
	at = run(is, at, .2)
	is.Volume(.3, is.volSeq) // zmiana w Windows tuż po kręceniu kółkiem też się liczy
	if abs(is.vol-.3) > .001 {
		t.Fatal("świeży odczyt", is.vol)
	}
	is.SendVol(0, .9) // przeciąganie suwaka
	is.Volume(.3, is.volSeq-1)
	if is.vol != .9 {
		t.Fatal("suwak nie skacze", is.vol)
	}
	is.Wheel(1)
	at = run(is, at, 4) // polecenie zginęło: po chwili wraca odczyt z systemu
	is.Volume(.5, is.volSeq-2)
	if is.vol != .5 {
		t.Fatal("zgubione polecenie", is.vol)
	}
}

// TestSlideNoOverlap: przy przesuwaniu stron o różnej szerokości (pogoda → ustawienia) treści
// nie nachodzą na siebie, a strona, która odjeżdża, na końcu cała chowa się za krawędzią wyspy.
func TestSlideNoOverlap(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.setTabOn(pgWeather, true)
	is.openPage(pgWeather)
	at = run(is, at, 1)
	if is.Key != (ViewKey{VPage, pgWeather}) {
		t.Fatal("pogoda", is.Key)
	}
	is.navStep(1) // z pogody na ustawienia
	nav := is.navPages()
	seen := 0
	for i := 0; i < 90; i++ {
		at = at.Add(time.Second / 60)
		is.Tick(at, 1.0/60)
		l := is.slideBodies(nav, is.slide.v/100)
		if len(l) == 2 {
			seen++
			a, b := l[0], l[1]
			wa, wb := is.pageSpan(nav[a.k]), is.pageSpan(nav[b.k])
			if b.off-a.off < (wa+wb)/2 {
				t.Fatalf("klatka %d: strony nachodzą (%.0f < %.0f)", i, b.off-a.off, (wa+wb)/2)
			}
		}
	}
	if seen == 0 || is.Cfg.Page != PgSettings {
		t.Fatal("brak przejścia", seen, is.Cfg.Page)
	}
	// tuż przed końcem pogoda jest już poza wyspą (wyspa ma szerokość ustawień)
	l := is.slideBodies(nav, float32(len(nav)-1)-.001)
	if a := l[0]; a.off+is.pageSpan(nav[a.k])/2 > -is.W.v/2+1 {
		t.Fatal("pogoda widoczna na końcu", a.off)
	}
}
