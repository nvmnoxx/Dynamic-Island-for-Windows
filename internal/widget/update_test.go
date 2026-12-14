//go:build !windows

package widget

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wyspa/internal/httpx"
	"wyspa/internal/update"
	"wyspa/internal/version"
)

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.1", "1.0", true}, {"v1.1", "1.0", true}, {"1.10", "1.9", true}, {"2", "1.9.9", true}, {"1.0.1", "1.0", true},
		{"1.0", "1.0", false}, {"1.0", "1.0.0", false}, {"1.0", "1.1", false}, {"V1.2-beta", "1.1", true},
		{"latest", "1.0", false}, {"", "1.0", false}, {"1.1", "abc", false},
	} {
		if update.Newer(c.a, c.b) != c.want {
			t.Errorf("newer(%q, %q) != %v", c.a, c.b, c.want)
		}
	}
}

const ghFiles = "https://github.com/" + version.Repo + "/releases/download/"

func TestParseRelease(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	js := `{"tag_name":"v1.2","html_url":"https://github.com/x","body":"## News\r\n\r\n- **One** [link](https://a.b)\r\n* Two\r\n<!-- hidden -->\r\nPlain text.",
		"assets":[{"name":"notes.txt","browser_download_url":"` + ghFiles + `v1.2/notes.txt","size":10},
		{"name":"other.exe","browser_download_url":"` + ghFiles + `v1.2/other.exe","size":5},
		{"name":"Dynamic.Island.exe","browser_download_url":"` + ghFiles + `v1.2/Dynamic.Island.exe","size":7000,"digest":"sha256:` + sum + `","state":"uploaded"},
		{"name":"Dynamic.Island.exe","browser_download_url":"https://evil.example/Dynamic.Island.exe","size":7000}]}`
	r, err := update.ParseRelease([]byte(js), ghFiles)
	if err != nil {
		t.Fatal(err)
	}
	if r.Ver != "1.2" || r.Tag != "v1.2" || r.URL != ghFiles+"v1.2/Dynamic.Island.exe" || r.Size != 7000 || r.Sum != sum {
		t.Fatalf("%+v", r)
	}
	if n := update.ReleaseNotes(r.Notes); fmt.Sprint(n) != "[• One link • Two Plain text.]" {
		t.Fatalf("%q", n)
	}
	r, _ = update.ParseRelease([]byte(`{"tag_name":"v2","assets":[{"name":"a.exe","browser_download_url":"https://evil.example/a.exe","size":5}]}`), ghFiles)
	if r.URL != "" {
		t.Fatal("plik spoza wydań projektu", r.URL)
	}
	r, _ = update.ParseRelease([]byte(`{"tag_name":"v2","assets":[{"name":"a.exe","browser_download_url":"`+ghFiles+`v2/a.exe","size":5,"digest":"sha256:zz"}]}`), ghFiles)
	if r.URL == "" || r.Sum != "" {
		t.Fatal("zły skrót", r)
	}
	for _, bad := range []string{`{"tag_name":"nightly"}`, `nie json`} {
		if _, err := update.ParseRelease([]byte(bad), ghFiles); err == nil || update.Msg(err) != update.MsgNet {
			t.Error(bad, err)
		}
	}
}

// fakeGitHub udaje API GitHuba i pobieranie plików (z przekierowaniem, jak prawdziwy GitHub).
type fakeGitHub struct {
	srv    *httptest.Server
	status int
	exe    []byte
	size   int64
	sum    string
	tag    string
	hits   int
}

func newFakeGitHub(t *testing.T) (*fakeGitHub, *update.Updater) {
	g := &fakeGitHub{status: 200, tag: "v9.9"}
	g.exe = make([]byte, 300<<10)
	rand.New(rand.NewSource(1)).Read(g.exe)
	g.exe[0], g.exe[1] = 'M', 'Z'
	g.setExe(g.exe)
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("GitHub wymaga User-Agent")
		}
		if g.status != 200 {
			w.WriteHeader(g.status)
			return
		}
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"%s/page","body":"- New","assets":[{"name":"Dynamic.Island.exe","browser_download_url":"%s/dl/%s/Dynamic.Island.exe","size":%d,"digest":"sha256:%s"}]}`,
			g.tag, g.srv.URL, g.srv.URL, g.tag, g.size, g.sum)
	})
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/objects/x", http.StatusFound)
	})
	mux.HandleFunc("/objects/", func(w http.ResponseWriter, r *http.Request) {
		g.hits++
		w.Write(g.exe)
	})
	g.srv = httptest.NewTLSServer(mux)
	t.Cleanup(g.srv.Close)
	u := &update.Updater{Api: g.srv.URL + "/latest", Files: g.srv.URL + "/dl/", Web: g.srv.Client()}
	u.Web.CheckRedirect = httpx.HttpsOnly
	return g, u
}

func (g *fakeGitHub) setExe(b []byte) {
	g.exe, g.size = b, int64(len(b))
	h := sha256.Sum256(b)
	g.sum = hex.EncodeToString(h[:])
}

// leftovers: pliki tymczasowe aktualizacji, które zostały w folderach.
func leftovers(dirs ...string) []string {
	var out []string
	for _, d := range dirs {
		m, _ := filepath.Glob(filepath.Join(d, "*.tmp"))
		out = append(out, m...)
	}
	return out
}

func TestUpdaterInstall(t *testing.T) {
	g, u := newFakeGitHub(t)
	dir, tmp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp) // os.TempDir()
	exe := filepath.Join(dir, "Dynamic Island.exe")
	old := []byte("MZ stara wersja")
	os.WriteFile(exe, old, 0o755)
	unchanged := func(why string) {
		t.Helper()
		if b, _ := os.ReadFile(exe); string(b) != string(old) {
			t.Fatal(why, ": program podmieniony")
		}
		if l := leftovers(dir, tmp); len(l) > 0 {
			t.Fatal(why, ": zostały pliki tymczasowe", l)
		}
	}

	r, err := u.Latest()
	if err != nil || r == nil || r.Ver != "9.9" || r.Page != g.srv.URL+"/page" {
		t.Fatal(r, err)
	}
	// uszkodzony plik: zły skrót, za krótki, za długi, nie program
	good := g.exe
	for name, f := range map[string]func(r *update.Release){
		"skrót":     func(r *update.Release) { r.Sum = strings.Repeat("0", 64) },
		"za krótki": func(r *update.Release) { r.Size++ },
		"za długi":  func(r *update.Release) { r.Size-- },
		"nie exe":   func(r *update.Release) { g.setExe(append([]byte("XX"), good[2:]...)); r.Size, r.Sum = g.size, g.sum },
		"za duży":   func(r *update.Release) { r.Size = update.MaxSize + 1 },
		"obcy plik": func(r *update.Release) { r.URL = "https://evil.example/x.exe" },
	} {
		g.setExe(good)
		x := *r
		f(&x)
		err := u.Install(&x, exe, nil)
		if want := map[bool]string{true: update.MsgNoExe, false: update.MsgBad}[name == "obcy plik"]; update.Msg(err) != want {
			t.Errorf("%s: %v", name, err)
		}
		unchanged(name)
	}
	g.setExe(good)

	var ps []float32
	if err := u.Install(r, exe, func(p float32) { ps = append(ps, p) }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(good) {
		t.Fatal("nowa wersja nie na miejscu")
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != string(old) {
		t.Fatal("poprzednia wersja powinna zostać jako .old")
	}
	if len(ps) < 3 || ps[len(ps)-1] != 1 {
		t.Fatal("postęp", ps)
	}
	if l := leftovers(dir, tmp); len(l) > 0 {
		t.Fatal("zostały pliki tymczasowe", l)
	}
	// kolejna aktualizacja zastępuje stary plik .old
	if err := u.Install(r, exe, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != string(good) {
		t.Fatal("drugi .old")
	}
	// program w folderze bez prawa zapisu (albo zniknął): nic nie psujemy
	if err := u.Install(r, filepath.Join(dir, "brak", "x.exe"), nil); update.Msg(err) != update.MsgWrite {
		t.Fatal(err)
	}

	g.status = 404 // jeszcze żadnego wydania
	if r, err := u.Latest(); r != nil || err != nil {
		t.Fatal(r, err)
	}
	for _, s := range []int{403, 429} {
		g.status = s
		if _, err := u.Latest(); update.Msg(err) != update.MsgBusy {
			t.Fatal(s, err)
		}
	}
	g.status = 500
	if _, err := u.Latest(); update.Msg(err) != update.MsgNet {
		t.Fatal(err)
	}
	g.srv.Close()
	if _, err := u.Latest(); update.Msg(err) != update.MsgNet {
		t.Fatal(err)
	}
}

// Podmiana pliku: sprawdza pobrany plik, a gdy zapis się nie uda, przywraca poprzednią wersję.
func TestSwapExe(t *testing.T) {
	waits := update.Waits
	update.Waits = []time.Duration{1, 1}
	t.Cleanup(func() { update.Waits, update.WriteExe = waits, update.WriteFile })
	dir := t.TempDir()
	exe, staged := filepath.Join(dir, "a.exe"), filepath.Join(dir, "x.tmp")
	fresh := []byte("MZ nowa wersja")
	h := sha256.Sum256(fresh)
	sum := hex.EncodeToString(h[:])
	reset := func() {
		os.WriteFile(exe, []byte("stary"), 0o755)
		os.WriteFile(staged, fresh, 0o644)
		os.Remove(exe + ".old")
	}
	same := func(why string) {
		t.Helper()
		if b, _ := os.ReadFile(exe); string(b) != "stary" {
			t.Fatal(why, ": program nie wrócił na miejsce")
		}
		if _, err := os.Stat(exe + ".old"); err == nil {
			t.Fatal(why, ": został plik .old")
		}
	}

	reset()
	os.Remove(staged) // antywirus usunął pobrany plik
	if err := update.SwapExe(exe, staged, sum); update.Msg(err) != update.MsgBlock {
		t.Fatal("brak pliku", err)
	}
	same("brak pliku")
	reset()
	os.WriteFile(staged, []byte("MZ podmieniony"), 0o644)
	if err := update.SwapExe(exe, staged, sum); update.Msg(err) != update.MsgBad {
		t.Fatal("zmieniony plik", err)
	}
	same("zmieniony plik")
	reset()
	if err := update.SwapExe(exe, staged, ""); update.Msg(err) != update.MsgBad {
		t.Fatal("bez skrótu", err)
	}
	same("bez skrótu")

	for why, e := range map[string]error{update.MsgWrite: errors.New("zajęty"), update.MsgBlock: &os.PathError{Op: "write", Err: update.ErrVirus}} {
		reset()
		tries := 0
		update.WriteExe = func(name string, b []byte) error {
			tries++
			os.WriteFile(name, b[:3], 0o755) // przerwany zapis
			return e
		}
		if err := update.SwapExe(exe, staged, sum); update.Msg(err) != why {
			t.Fatal(why, err)
		}
		if want := map[bool]int{true: 3, false: 1}[why == update.MsgWrite]; tries != want {
			t.Fatal("próby", why, tries)
		}
		same(why)
	}

	// zablokowany na chwilę plik: kolejna próba się udaje
	reset()
	tries := 0
	update.WriteExe = func(name string, b []byte) error {
		if tries++; tries < 3 {
			return errors.New("zajęty")
		}
		return update.WriteFile(name, b)
	}
	if err := update.SwapExe(exe, staged, strings.ToUpper(sum)); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(fresh) {
		t.Fatal("nowa wersja nie na miejscu")
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "stary" {
		t.Fatal("poprzednia wersja powinna zostać jako .old")
	}
	if err := update.CanWrite(dir); err != nil || len(leftovers(dir)) != 1 { // został tylko x.tmp
		t.Fatal("folder z prawem zapisu", err, leftovers(dir))
	}
	if update.CanWrite(filepath.Join(dir, "brak")) == nil {
		t.Fatal("brak folderu")
	}
}

// Program uruchomiony jako administrator zwraca kod, z którego wyspa odczyta właściwy tekst.
func TestUpdExit(t *testing.T) {
	if update.ExitCode(nil) != 0 || update.ExitError(0) != nil {
		t.Fatal("sukces")
	}
	for _, m := range []string{update.MsgWrite, update.MsgBad, update.MsgBlock} {
		if c := update.ExitCode(update.Fail(m, nil)); c == 0 || update.Msg(update.ExitError(uint32(c))) != m {
			t.Error(m, c)
		}
	}
	if update.ExitCode(update.Fail(update.MsgNet, nil)) != 1 || update.Msg(update.ExitError(99)) != update.MsgWrite {
		t.Fatal("nieznany błąd")
	}
}

func logCount(p *nop, s string) int {
	n := 0
	for _, l := range p.log {
		if l == s {
			n++
		}
	}
	return n
}

func newRel(v string) *update.Release {
	return &update.Release{Tag: "v" + v, Ver: v, URL: ghFiles + "v" + v + "/Dynamic.Island.exe", Size: 10, Notes: "- One\n- Two"}
}

// Nowa wersja z automatycznego sprawdzenia: baner, „Zaktualizuj”, pobieranie, ponowne uruchomienie.
func TestUpdateBanner(t *testing.T) {
	is, p := mk()
	at := run(is, base, 10)
	if logCount(p, "upd:check") != 0 {
		t.Fatal("za wcześnie po starcie")
	}
	at = run(is, at, 15)
	if logCount(p, "upd:check") != 1 {
		t.Fatal("brak sprawdzenia po starcie", p.log)
	}
	is.UpdateResult(newRel("9.9"), nil)
	at = run(is, at, 1)
	if n := is.banner; n == nil || n.Update != "9.9" || !strings.Contains(strings.Join(is.updBannerBody(n), " "), "9.9") {
		t.Fatal("brak banera", is.banner)
	}
	at = hit(t, is, at, "bupdate", 0)
	if p.log[len(p.log)-1] != "upd:get:9.9" || is.upd.state != "get" {
		t.Fatal(p.log, is.upd.state)
	}
	is.Mouse(3000, 900)
	at = run(is, at, 40)
	if is.banner == nil {
		t.Fatal("baner zniknął w trakcie pobierania")
	}
	is.UpdateProgress(.5)
	frame(is, 1.5)
	if is.upd.pct != .5 {
		t.Fatal(is.upd.pct)
	}
	is.UpdateFailed(update.Fail(update.MsgNet, nil))
	is.Mouse(0, 40)
	at = run(is, at, .5)
	at = hit(t, is, at, "bupdate", 0) // „Spróbuj ponownie” pobiera jeszcze raz
	if logCount(p, "upd:get:9.9") != 2 || is.upd.state != "get" {
		t.Fatal("ponowienie", p.log)
	}
	is.UpdateReady()
	if is.Cfg.UpdDone != "v9.9" || is.upd.state != "restart" {
		t.Fatal(is.Cfg.UpdDone, is.upd.state)
	}
	run(is, at, 1)
	if logCount(p, "restart") != 1 {
		t.Fatal("brak ponownego uruchomienia", p.log)
	}

	// kliknięcie w treść banera otwiera szczegóły w ustawieniach
	is, _ = mk()
	at = run(is, base, 1)
	is.checkUpdate(false)
	is.UpdateResult(newRel("9.9"), nil)
	at = run(is, at, 1)
	at = hit(t, is, at, "bopen", 0)
	if !is.open || is.Cfg.Page != PgSettings || is.setTab != tabUpdates || is.banner != nil {
		t.Fatal("szczegóły", is.open, is.Cfg.Page, is.setTab)
	}
	at = hit(t, is, at, "uget", 0)
	if is.upd.state != "get" {
		t.Fatal(is.upd.state)
	}
}

// „Nie teraz”: ta sama wersja wraca dopiero po kilku dniach, nowsza od razu.
func TestUpdateReminder(t *testing.T) {
	is, _ := mk()
	run(is, base, 1)
	found := func(v string) int {
		is.queue, is.banner = nil, nil
		is.checkUpdate(false)
		is.UpdateResult(newRel(v), nil)
		return len(is.queue)
	}
	if found("9.9") != 1 || found("9.9") != 0 {
		t.Fatal("ta sama wersja drugi raz")
	}
	is.Cfg.UpdAskedAt -= update.Remind + 1
	if found("9.9") != 1 || found("10.0") != 1 {
		t.Fatal("przypomnienie albo nowsza wersja")
	}
	if found(version.App) != 0 || is.upd.state != "none" {
		t.Fatal("ta sama wersja co program")
	}
	is.checkUpdate(false)
	is.UpdateResult(nil, update.Fail(update.MsgNet, nil)) // błąd w tle: bez komunikatu, ponowna próba wcześniej
	if is.upd.state != "none" || is.upd.next != is.Now+update.Retry {
		t.Fatal(is.upd.state, is.upd.next-is.Now)
	}
	r := newRel("11.0")
	r.URL = ""
	is.checkUpdate(false)
	is.UpdateResult(r, nil)
	if is.upd.state == "new" || len(is.queue) != 0 {
		t.Fatal("wydanie bez programu")
	}
}

func TestUpdateSettings(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgSettings)
	at = run(is, at, .6)
	at = hit(t, is, at, "stab", tabUpdates)
	at = hit(t, is, at, "ucheck", 0)
	if is.upd.state != "check" || logCount(p, "upd:check") != 1 {
		t.Fatal(is.upd.state, p.log)
	}
	is.UpdateResult(nil, update.Fail(update.MsgBusy, nil))
	if is.upd.state != "error" || is.upd.err != update.MsgBusy {
		t.Fatal(is.upd)
	}
	at = run(is, at, .3)
	at = hit(t, is, at, "uretry", 0)
	is.UpdateResult(newRel(version.App), nil)
	if is.upd.state != "none" || logCount(p, "upd:check") != 2 {
		t.Fatal("najnowsza", is.upd.state)
	}
	if st, _ := is.updStatus(); !strings.Contains(st[0], "14:05") {
		t.Fatal(st)
	}
	at = hit(t, is, at, "ucheck", 0)
	is.UpdateResult(newRel("9.9"), nil)
	if is.upd.state != "new" || len(is.queue) != 0 {
		t.Fatal("ręczne sprawdzenie: wynik w ustawieniach, bez banera")
	}
	at = run(is, at, .5)
	at = hit(t, is, at, "uget", 0)
	if p.log[len(p.log)-1] != "upd:get:9.9" {
		t.Fatal(p.log)
	}
	is.UpdateFailed(update.Fail(update.MsgWrite, nil))
	at = run(is, at, .5)
	at = hit(t, is, at, "ugit", 0)
	if !strings.HasPrefix(p.log[len(p.log)-1], "uri:https://github.com/"+version.Repo+"/releases") {
		t.Fatal(p.log)
	}
	// przełączniki: instalacja bez sprawdzania nie ma sensu
	at = hit(t, is, at, "uopt", 1)
	if !is.Cfg.AutoUpdate || is.Cfg.NoUpdCheck {
		t.Fatal("auto")
	}
	at = hit(t, is, at, "uopt", 0)
	if is.Cfg.AutoUpdate || !is.Cfg.NoUpdCheck {
		t.Fatal("wyłączone sprawdzanie")
	}
	n := logCount(p, "upd:check")
	is.upd.next = is.Now
	at = run(is, at, 2)
	if logCount(p, "upd:check") != n {
		t.Fatal("sprawdza mimo wyłączenia")
	}
	at = hit(t, is, at, "uopt", 1)
	if !is.Cfg.AutoUpdate || is.Cfg.NoUpdCheck {
		t.Fatal("auto włącza sprawdzanie")
	}
	run(is, at, 2)
	if logCount(p, "upd:check") != n+1 {
		t.Fatal("po włączeniu sprawdza od razu")
	}
	if pl["Updates"] == "" || Tr(update.MsgNet) != update.MsgNet {
		t.Fatal("teksty")
	}
}

// Automatyczna instalacja: bez pytania, ale ponowne uruchomienie dopiero, gdy nikt nie używa wyspy.
func TestAutoUpdate(t *testing.T) {
	is, p := mk()
	is.Cfg.AutoUpdate = true
	at := run(is, base, 1)
	is.checkUpdate(false)
	is.UpdateResult(newRel("9.9"), nil)
	if len(is.queue) != 0 || p.log[len(p.log)-1] != "upd:get:9.9" {
		t.Fatal("powinna sama pobrać", p.log)
	}
	is.UpdateReady()
	is.Mouse(0, 20)
	at = run(is, at, 3)
	if logCount(p, "restart") != 0 {
		t.Fatal("restart pod kursorem")
	}
	is.Mouse(3000, 900)
	at = run(is, at, 1.5)
	if logCount(p, "restart") != 1 {
		t.Fatal("brak restartu", p.log)
	}

	// włączenie automatycznej instalacji w otwartych ustawieniach: pobiera, a uruchamia ponownie
	// dopiero po zamknięciu albo po kliknięciu „Uruchom ponownie”
	is, p = mk()
	at = run(is, base, .5)
	is.Mouse(0, 20)
	is.setTab = tabUpdates
	is.openPage(PgSettings)
	is.upd.state, is.upd.rel, is.upd.next = "new", newRel("9.9"), is.Now+update.Every
	at = run(is, at, .6)
	at = hit(t, is, at, "uopt", 1)
	if p.log[len(p.log)-1] != "upd:get:9.9" {
		t.Fatal("brak pobierania", p.log)
	}
	is.UpdateReady()
	at = run(is, at, 2)
	if st, _ := is.updStatus(); logCount(p, "restart") != 0 || !strings.Contains(st[0], "9.9") {
		t.Fatal("restart w trakcie oglądania ustawień", st)
	}
	hit(t, is, at, "urestart", 0)
	if logCount(p, "restart") != 1 {
		t.Fatal("„Uruchom ponownie”", p.log)
	}

	// baner był na ekranie, gdy włączono automatyczną instalację: nie może blokować restartu
	is, p = mk()
	at = run(is, base, 1)
	is.checkUpdate(false)
	is.UpdateResult(newRel("9.9"), nil)
	at = run(is, at, .5)
	is.installUpdate(false)
	is.UpdateReady()
	run(is, at, 1)
	if logCount(p, "restart") != 1 {
		t.Fatal("baner zablokował restart", p.log)
	}

	// folder programu wymaga administratora: instalacja w tle nie prosi o zgodę, tylko pokazuje baner
	is, p = mk()
	is.Cfg.AutoUpdate = true
	at = run(is, base, 1)
	is.checkUpdate(false)
	is.UpdateResult(newRel("9.9"), nil)
	is.UpdateFailed(update.Fail(update.MsgAdmin, nil))
	at = run(is, at, 1)
	if is.upd.state != "new" || is.banner == nil || is.banner.Update != "9.9" {
		t.Fatal("baner zamiast pytania o zgodę", is.upd.state, is.banner)
	}
	at = hit(t, is, at, "bupdate", 0)
	if logCount(p, "upd:get:9.9") != 2 || is.upd.state != "get" || !is.upd.user {
		t.Fatal("kliknięcie instaluje jako użytkownik", p.log, is.upd)
	}
	is.UpdateFailed(update.Fail(update.MsgAdmin, nil)) // użytkownik nie zgodził się
	if is.upd.state != "error" || is.upd.err != update.MsgAdmin || is.upd.failed != "get" {
		t.Fatal("odmowa zgody", is.upd)
	}
	run(is, at, 1)
	if is.banner == nil || !strings.Contains(strings.Join(is.updBannerBody(is.banner), " "), "administrator") {
		t.Fatal("tekst odmowy na banerze", is.banner)
	}

	// zainstalowana wersja dalej zgłasza się jako nowa (zły numer w programie): pytamy zamiast instalować w kółko
	cfg := DefaultConfig()
	cfg.AutoUpdate, cfg.UpdDone = true, "v9.9"
	p = &nop{}
	is = NewIsland(p, cfg)
	is.Tick(base, .001)
	is.checkUpdate(false)
	is.UpdateResult(newRel("9.9"), nil)
	if logCount(p, "upd:get:9.9") != 0 || len(is.queue) != 1 {
		t.Fatal("pętla aktualizacji", p.log)
	}
}

func TestNoteVersion(t *testing.T) {
	for _, c := range []struct {
		last    string
		welcome bool
	}{{"1.0", true}, {"", true}, {version.App, false}, {"99.0", false}} {
		is, p := mk()
		is.Cfg.LastVer = c.last
		is.NoteVersion()
		if (logCount(p, "win:welcome") == 1) != c.welcome || is.Cfg.LastVer != version.App || len(is.queue) != 0 {
			t.Errorf("%q: %v", c.last, p.log)
		}
		if c.welcome && is.prevVer != c.last {
			t.Error(is.prevVer)
		}
	}
	if update.Newer("1.0", version.App) || !update.Newer(version.App, "1.0") {
		t.Fatal("wersja programu", version.App)
	}
}

// Wszystkie stany zakładki i banera rysują się w granicach wyspy.
func TestUpdateViews(t *testing.T) {
	long := newRel("9.9")
	long.Notes = strings.Repeat("- A very long line of release notes that has to wrap on the island\n", 9)
	for _, pol := range []bool{false, true} {
		Polish.Store(pol)
		for _, st := range []string{"", "check", "none", "new", "get", "restart", "bye", "error"} {
			for i, failed := range []string{"check", "get", "restart"} {
				pct := []float32{.3, 1, .6}[i]
				is, _ := mk()
				at := run(is, base, .5)
				is.Mouse(0, 20)
				is.setTab = tabUpdates
				is.openPage(PgSettings)
				is.upd = updState{state: st, rel: long, err: update.MsgAdmin, failed: failed, at: is.Now, pct: pct, next: is.Now + update.Every, restartAt: is.Now + 1e9}
				run(is, at, .8)
				if is.Key != (ViewKey{VPage, PgSettings}) {
					t.Fatal("ustawienia zamknięte", is.Key)
				}
				if h := is.fullH(PgSettings); h > maxFullH {
					t.Errorf("%s: wysokość %v", st, h)
				}
				frame(is, 1.5)
				for _, z := range is.zones {
					if z.x < -pageW/2 || z.x+z.w > pageW/2 || z.y+z.h > is.Y.v+is.fullH(PgSettings) {
						t.Errorf("%s/%s: strefa %s poza wyspą", st, failed, z.id)
					}
				}
			}
		}
	}
	Polish.Store(false)
	if time.Duration(update.Every)*time.Millisecond != 6*time.Hour {
		t.Fatal("co 6 godzin")
	}
}
