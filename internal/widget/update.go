package widget

// Aktualizacje z GitHuba: sprawdzanie najnowszego wydania, pobieranie i podmiana pliku programu.
// Wyspa decyduje, kiedy sprawdzić i kiedy uruchomić się ponownie; sieć i pliki obsługuje updater.

import (
	"fmt"
	"strings"
	"time"

	"wyspa/internal/gfx"
	"wyspa/internal/update"
	"wyspa/internal/version"
)

// --- stan na wyspie ---

type updState struct {
	state     string // "", check, none, new, get, restart, bye, error
	rel       *update.Release
	pct       float32
	err       string // tekst błędu po angielsku
	failed    string // co się nie udało: check, get albo restart
	busy      bool   // trwa sprawdzanie
	manual    bool   // sprawdzanie zlecił użytkownik
	user      bool   // instalację zlecił użytkownik: uruchom ponownie od razu
	at        int64  // kiedy ostatnio sprawdzono
	next      int64  // następne automatyczne sprawdzenie
	restartAt int64
}

func (u *updState) installing() bool {
	return u.state == "get" || u.state == "restart" || u.state == "bye"
}

// tickUpdate: sprawdzanie co kilka godzin i ponowne uruchomienie po instalacji.
func (is *Island) tickUpdate() {
	u := &is.upd
	if u.next == 0 {
		u.next = is.Now + update.First
	}
	if !is.Cfg.NoUpdCheck && !u.busy && !u.installing() && is.Now >= u.next {
		is.checkUpdate(false)
	}
	shown := is.banner != nil && is.banner.Update != "" // baner mówi „Uruchamiam ponownie…”
	if u.state == "restart" && is.Now >= u.restartAt && (u.user || shown || is.updIdle()) {
		u.state = "bye"
		is.p.Restart()
	}
	if shown && u.installing() {
		is.bannerUntil = max(is.bannerUntil, is.Now+1500)
	}
}

// updIdle: nikt nie korzysta z wyspy, więc można ją niezauważenie uruchomić ponownie.
func (is *Island) updIdle() bool {
	return !is.open && !is.Hover && !is.Focused && !is.dragging && is.banner == nil && len(is.queue) == 0 && is.ring == "" && is.rep == nil
}

// checkUpdate zleca sprawdzenie; manual = kliknięte w ustawieniach.
func (is *Island) checkUpdate(manual bool) {
	u := &is.upd
	if u.installing() {
		return
	}
	u.next = is.Now + update.Every
	if manual {
		u.state, u.manual = "check", true
	}
	if !u.busy {
		u.busy = true
		is.p.CheckUpdate()
	}
}

// updateResult: odpowiedź GitHuba. Nowa wersja z automatycznego sprawdzenia trafia na baner.
func (is *Island) UpdateResult(r *update.Release, err error) {
	u := &is.upd
	manual := u.manual
	u.busy, u.manual = false, false
	if u.installing() {
		return
	}
	if err != nil {
		u.next = is.Now + update.Retry
		if manual {
			u.state, u.err, u.failed = "error", update.Msg(err), "check"
		}
		return
	}
	u.at, u.next = is.Now, is.Now+update.Every
	if r == nil || !update.Newer(r.Ver, version.App) {
		u.state, u.rel, u.err = "none", nil, ""
		return
	}
	if r.URL == "" { // wydanie bez programu: nie ma czego instalować
		if manual {
			u.state, u.err, u.failed = "error", update.MsgNoExe, "check"
		}
		return
	}
	u.state, u.rel, u.err = "new", r, ""
	if manual {
		return // wynik widać w otwartych ustawieniach
	}
	// zainstalowana już raz wersja nadal zgłasza się jako nowa: pytaj, zamiast instalować w kółko
	if is.Cfg.AutoUpdate && r.Tag != is.Cfg.UpdDone {
		is.installUpdate(false)
		return
	}
	is.offerUpdate(r)
}

// offerUpdate pokazuje baner z nową wersją; tę samą wersję po „Nie teraz” dopiero po kilku dniach.
func (is *Island) offerUpdate(r *update.Release) {
	if r.Ver != is.Cfg.UpdAsked || is.Now-is.Cfg.UpdAskedAt > update.Remind {
		is.Cfg.UpdAsked, is.Cfg.UpdAskedAt = r.Ver, is.Now
		is.AddNotif(&Notif{ID: -5, Own: true, Glyph: "update", AppName: version.Name, At: is.Now, Update: r.Ver,
			Title: Tr("Update available"), Body: fmt.Sprintf(Tr("Version %s is ready to install. Your settings will stay."), r.Ver)}, true)
		is.p.Save()
	}
}

// installUpdate pobiera i instaluje znalezioną wersję; user = kliknięte przez użytkownika.
func (is *Island) installUpdate(user bool) {
	u := &is.upd
	if u.rel == nil || u.installing() {
		return
	}
	u.state, u.pct, u.err, u.user = "get", 0, "", user
	is.p.InstallUpdate(u.rel, user)
}

// retryUpdate ponawia to, co się nie udało.
func (is *Island) retryUpdate() {
	u := &is.upd
	switch u.failed {
	case "get":
		is.installUpdate(true)
	case "restart":
		u.state, u.err, u.user, u.restartAt = "restart", "", true, is.Now
	default:
		is.checkUpdate(true)
	}
}

func (is *Island) UpdateProgress(p float32) {
	if is.upd.state == "get" {
		is.upd.pct = gfx.Clamp01(p)
	}
}

func (is *Island) UpdateFailed(err error) {
	u := &is.upd
	if update.Msg(err) == update.MsgAdmin && u.state == "get" && !u.user && u.rel != nil {
		// instalacja w tle nie prosi o zgodę administratora: zrobi to dopiero kliknięcie „Zaktualizuj”
		u.state, u.err = "new", ""
		is.offerUpdate(u.rel)
		return
	}
	failed := "get"
	if u.state == "bye" { // plik podmieniony, ale nowa wersja nie wystartowała
		failed = "restart"
	}
	u.state, u.err, u.failed = "error", update.Msg(err), failed
	if n := is.banner; n != nil && n.Update != "" {
		is.bannerUntil = max(is.bannerUntil, is.Now+15000)
	}
}

// updateReady: nowy plik jest na miejscu, zostało uruchomić go ponownie.
func (is *Island) UpdateReady() {
	u := &is.upd
	if u.state != "get" {
		return
	}
	u.state, u.pct, u.restartAt = "restart", 1, is.Now+700
	is.Cfg.UpdDone = u.rel.Tag
	is.p.Save()
}

// noteVersion: pierwsze uruchomienie nowej wersji (albo nowa instalacja) pokazuje ekran powitalny z nowościami.
func (is *Island) NoteVersion() {
	v := is.Cfg.LastVer
	if v == version.App {
		return
	}
	if v == "" || update.Newer(version.App, v) {
		is.prevVer = v
		is.p.Window("welcome")
	}
	is.Cfg.LastVer = version.App
	is.p.Save()
}

// updPage: strona wydania na GitHubie.
func (is *Island) updPage() string {
	if r := is.upd.rel; r != nil && strings.HasPrefix(r.Page, "https://github.com/"+version.Repo+"/") {
		return r.Page
	}
	return "https://github.com/" + version.Repo + "/releases/latest"
}

func (is *Island) clickUpdate(id string, arg int) {
	switch id {
	case "ucheck":
		is.checkUpdate(true)
	case "uget":
		is.installUpdate(true)
	case "uretry":
		is.retryUpdate()
	case "urestart":
		if u := &is.upd; u.state == "restart" {
			u.user, u.restartAt = true, is.Now
		}
	case "ugit":
		is.p.OpenURI(is.updPage())
	case "uopt":
		if arg == 0 {
			is.Cfg.NoUpdCheck = !is.Cfg.NoUpdCheck
			if is.Cfg.NoUpdCheck {
				is.Cfg.AutoUpdate = false
			} else {
				is.upd.next = is.Now + 1500 // włączone: sprawdź od razu
			}
		} else {
			is.Cfg.AutoUpdate = !is.Cfg.AutoUpdate
			if is.Cfg.AutoUpdate && is.Cfg.NoUpdCheck {
				is.Cfg.NoUpdCheck = false
				is.upd.next = is.Now + 1500
			}
			if is.Cfg.AutoUpdate && is.upd.state == "new" {
				is.installUpdate(false) // uruchomi się ponownie, gdy ustawienia się zamkną
			}
		}
		is.p.Save()
	case "bupdate":
		if is.upd.state == "error" {
			is.retryUpdate()
		} else {
			is.installUpdate(true)
		}
	}
}

// --- zakładka Updates ---

func (is *Island) updStatus() ([]string, gfx.RGB) {
	u := &is.upd
	s, col := Tr("Not checked yet"), gray
	switch u.state {
	case "check":
		s = Tr("Checking for updates…")
	case "none":
		s = fmt.Sprintf(Tr("You're up to date, checked at %s"), time.UnixMilli(u.at).Format("15:04"))
	case "new":
		s, col = fmt.Sprintf(Tr("Version %s is available"), u.rel.Ver), orange
	case "get":
		s = fmt.Sprintf(Tr("Downloading version %s…"), u.rel.Ver)
		if u.pct >= 1 {
			s = fmt.Sprintf(Tr("Installing version %s…"), u.rel.Ver)
		}
	case "restart", "bye":
		s = Tr("Restarting…")
		if u.state == "restart" && !u.user { // instalacja w tle czeka, aż wyspa będzie wolna
			s, col = fmt.Sprintf(Tr("Version %s is installed"), u.rel.Ver), green
		}
	case "error":
		s, col = Tr(u.err), orange
	}
	return gfx.Wrap(s, 12.5, gfx.Reg, pageW-70-18, 2), col
}

// updNotes: początek opisu nowej wersji.
func (is *Island) updNotes() []string {
	u := &is.upd
	if u.rel == nil || !(u.state == "new" || u.state == "get" || u.state == "error" && u.failed == "get") {
		return nil
	}
	var out []string
	for _, p := range update.ReleaseNotes(u.rel.Notes) {
		if len(out) >= 4 {
			break
		}
		out = append(out, gfx.Wrap(p, 12, gfx.Reg, pageW-44, 4-len(out))...)
	}
	return out
}

func (is *Island) updTop() float32 {
	if st, _ := is.updStatus(); len(st) > 1 {
		return 128
	}
	return 112
}

func (is *Island) updPageH() float32 {
	y := is.updTop()
	if n := len(is.updNotes()); n > 0 {
		y += 34 + 16*float32(n)
	}
	return y + 46 + 2*29 + 26 + 50
}

func (is *Island) pageUpdates(c *gfx.Canvas) {
	u := &is.upd
	c.Rect(18, 58, 40, 40, 12, White, .12)
	c.Icon("update", 38, 78, 22, White, 1)
	c.Text(70, 75, version.Name+" "+version.App, 14.5, gfx.Semi, 0, White, 1)
	st, col := is.updStatus()
	for i, l := range st {
		c.Text(70, 93+float32(i)*16, l, 12.5, gfx.Reg, 0, col, 1)
	}
	y := is.updTop()
	if notes := is.updNotes(); len(notes) > 0 {
		c.Text(22, y+12, fmt.Sprintf(Tr("What's new in %s"), u.rel.Ver), 12.5, gfx.Semi, 0, White, 1)
		for i, l := range notes {
			c.Text(22, y+30+float32(i)*16, l, 12, gfx.Reg, 0, soft, 1)
		}
		y += 34 + 16*float32(len(notes))
	}
	const gw = 96 // przycisk GitHub
	switch u.state {
	case "check":
		c.Rect(18, y, pageW-36, 32, 16, White, .07)
		c.Text(pageW/2, y+20.6, Tr("Checking…"), 13, gfx.Semi, .5, White, .6)
	case "new":
		w := float32(pageW - 36 - gw - 8)
		is.pill(c, 18, y, w, 32, fmt.Sprintf(Tr("Update to %s"), u.rel.Ver), orange, onAcc, .94, "uget", 0)
		is.pill(c, 18+w+8, y, gw, 32, "GitHub", White, White, .12, "ugit", 0)
	case "get":
		if u.pct >= 1 { // pobrane: trwa podmiana pliku (albo Windows pyta o zgodę administratora)
			c.Text(pageW/2, y+20.6, Tr("Installing…"), 13, gfx.Semi, .5, White, .8)
			break
		}
		is.updBar(c, 18, y+12, pageW-36-56)
		c.Text(pageW-18, y+20.6, fmt.Sprintf("%d%%", int(u.pct*100)), 13, gfx.Semi, 1, White, 1)
	case "restart", "bye":
		if u.state == "restart" && !u.user {
			is.pill(c, 18, y, pageW-36, 32, Tr("Restart now"), orange, onAcc, .94, "urestart", 0)
			break
		}
		c.Text(pageW/2, y+20.6, Tr("Restarting…"), 13, gfx.Semi, .5, White, .8)
	case "error":
		w := float32(pageW - 36)
		if u.failed == "get" {
			w -= gw + 8
			is.pill(c, 18+w+8, y, gw, 32, "GitHub", White, White, .12, "ugit", 0)
		}
		is.pill(c, 18, y, w, 32, Tr("Try again"), White, White, .12, "uretry", 0)
	default:
		is.pill(c, 18, y, pageW-36, 32, Tr("Check for updates"), White, White, .12, "ucheck", 0)
	}
	y += 46
	for _, o := range []struct {
		arg int
		t   string
		on  bool
	}{
		{0, Tr("Check for updates automatically"), !is.Cfg.NoUpdCheck},
		{1, Tr("Install updates automatically"), is.Cfg.AutoUpdate},
	} {
		if is.zone(14, y, pageW-28, 29, "uopt", o.arg) {
			c.Rect(14, y, pageW-28, 29, 12, White, .06)
		}
		c.Text(26, y+19, gfx.Ellipsis(o.t, 13, gfx.Reg, pageW-26-64), 13, gfx.Reg, 0, White, 1)
		is.toggleAt(c, pageW-40, y+14.5, o.on)
		y += 29
	}
	c.Text(pageW/2, y+20, gfx.Ellipsis(Tr("Updates come from GitHub. Your settings stay."), 11.5, gfx.Reg, pageW-36), 11.5, gfx.Reg, .5, gray, 1)
}

// updBar: pasek postępu pobierania.
func (is *Island) updBar(c *gfx.Canvas, x, y, w float32) {
	c.Rect(x, y, w, 8, 4, White, .16)
	if p := is.upd.pct; p > 0 {
		c.Rect(x, y, max(8, w*p), 8, 4, orange, 1)
	}
}

// --- baner z nową wersją ---

func (is *Island) updBannerBody(n *Notif) []string {
	u := &is.upd
	s := n.Body
	switch {
	case u.state == "get" && u.rel != nil && u.pct >= 1:
		s = fmt.Sprintf(Tr("Installing version %s…"), u.rel.Ver)
	case u.state == "get" && u.rel != nil:
		s = fmt.Sprintf(Tr("Downloading version %s…"), u.rel.Ver)
	case u.state == "restart" || u.state == "bye":
		s = Tr("Restarting…")
	case u.state == "error":
		s = Tr(u.err)
	}
	return gfx.Wrap(s, 13, gfx.Reg, pageW-72-22, 3)
}

func (is *Island) updBanner(c *gfx.Canvas, y float32) {
	u := &is.upd
	w := float32(pageW-36-8) / 2
	switch u.state {
	case "get":
		if u.pct >= 1 {
			c.Text(pageW/2, y+21.6, Tr("Installing…"), 13.5, gfx.Semi, .5, White, .8)
			break
		}
		is.updBar(c, 18, y+13, pageW-36-56)
		c.Text(pageW-18, y+21.6, fmt.Sprintf("%d%%", int(u.pct*100)), 13, gfx.Semi, 1, White, 1)
	case "restart", "bye":
		c.Text(pageW/2, y+21.6, Tr("Restarting…"), 13.5, gfx.Semi, .5, White, .8)
	case "error":
		is.pill(c, 18, y, w, 34, Tr("Try again"), White, White, .14, "bupdate", 0)
		is.pill(c, 18+w+8, y, w, 34, Tr("Close"), White, White, .14, "bclose", 0)
	default:
		is.pill(c, 18, y, w, 34, Tr("Update"), orange, onAcc, .94, "bupdate", 0)
		is.pill(c, 18+w+8, y, w, 34, Tr("Not now"), White, White, .14, "bclose", 0)
	}
}

const tabUpdates = 4 // zakładka ustawień
