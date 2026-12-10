//go:build !windows

package main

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
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%q, %q) != %v", c.a, c.b, c.want)
		}
	}
}

const ghFiles = "https://github.com/" + updRepo + "/releases/download/"

func TestParseRelease(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	js := `{"tag_name":"v1.2","html_url":"https://github.com/x","body":"## News\r\n\r\n- **One** [link](https://a.b)\r\n* Two\r\n<!-- hidden -->\r\nPlain text.",
		"assets":[{"name":"notes.txt","browser_download_url":"` + ghFiles + `v1.2/notes.txt","size":10},
		{"name":"other.exe","browser_download_url":"` + ghFiles + `v1.2/other.exe","size":5},
		{"name":"Dynamic.Island.exe","browser_download_url":"` + ghFiles + `v1.2/Dynamic.Island.exe","size":7000,"digest":"sha256:` + sum + `","state":"uploaded"},
		{"name":"Dynamic.Island.exe","browser_download_url":"https://evil.example/Dynamic.Island.exe","size":7000}]}`
	r, err := parseRelease([]byte(js), ghFiles)
	if err != nil {
		t.Fatal(err)
	}
	if r.Ver != "1.2" || r.Tag != "v1.2" || r.URL != ghFiles+"v1.2/Dynamic.Island.exe" || r.Size != 7000 || r.Sum != sum {
		t.Fatalf("%+v", r)
	}
	if n := releaseNotes(r.Notes); fmt.Sprint(n) != "[• One link • Two Plain text.]" {
		t.Fatalf("%q", n)
	}
	r, _ = parseRelease([]byte(`{"tag_name":"v2","assets":[{"name":"a.exe","browser_download_url":"https://evil.example/a.exe","size":5}]}`), ghFiles)
	if r.URL != "" {
		t.Fatal("plik spoza wydań projektu", r.URL)
	}
	r, _ = parseRelease([]byte(`{"tag_name":"v2","assets":[{"name":"a.exe","browser_download_url":"`+ghFiles+`v2/a.exe","size":5,"digest":"sha256:zz"}]}`), ghFiles)
	if r.URL == "" || r.Sum != "" {
		t.Fatal("zły skrót", r)
	}
	for _, bad := range []string{`{"tag_name":"nightly"}`, `nie json`} {
		if _, err := parseRelease([]byte(bad), ghFiles); err == nil || updMsg(err) != msgNet {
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

func newFakeGitHub(t *testing.T) (*fakeGitHub, *updater) {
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
	u := &updater{api: g.srv.URL + "/latest", files: g.srv.URL + "/dl/", web: g.srv.Client()}
	u.web.CheckRedirect = httpsOnly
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

	r, err := u.latest()
	if err != nil || r == nil || r.Ver != "9.9" || r.Page != g.srv.URL+"/page" {
		t.Fatal(r, err)
	}
	// uszkodzony plik: zły skrót, za krótki, za długi, nie program
	good := g.exe
	for name, f := range map[string]func(r *ghRelease){
		"skrót":     func(r *ghRelease) { r.Sum = strings.Repeat("0", 64) },
		"za krótki": func(r *ghRelease) { r.Size++ },
		"za długi":  func(r *ghRelease) { r.Size-- },
		"nie exe":   func(r *ghRelease) { g.setExe(append([]byte("XX"), good[2:]...)); r.Size, r.Sum = g.size, g.sum },
		"za duży":   func(r *ghRelease) { r.Size = updMaxSize + 1 },
		"obcy plik": func(r *ghRelease) { r.URL = "https://evil.example/x.exe" },
	} {
		g.setExe(good)
		x := *r
		f(&x)
		err := u.install(&x, exe, nil)
		if want := map[bool]string{true: msgNoExe, false: msgBad}[name == "obcy plik"]; updMsg(err) != want {
			t.Errorf("%s: %v", name, err)
		}
		unchanged(name)
	}
	g.setExe(good)

	var ps []float32
	if err := u.install(r, exe, func(p float32) { ps = append(ps, p) }); err != nil {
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
	if err := u.install(r, exe, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != string(good) {
		t.Fatal("drugi .old")
	}
	// program w folderze bez prawa zapisu (albo zniknął): nic nie psujemy
	if err := u.install(r, filepath.Join(dir, "brak", "x.exe"), nil); updMsg(err) != msgWrite {
		t.Fatal(err)
	}

	g.status = 404 // jeszcze żadnego wydania
	if r, err := u.latest(); r != nil || err != nil {
		t.Fatal(r, err)
	}
	for _, s := range []int{403, 429} {
		g.status = s
		if _, err := u.latest(); updMsg(err) != msgBusy {
			t.Fatal(s, err)
		}
	}
	g.status = 500
	if _, err := u.latest(); updMsg(err) != msgNet {
		t.Fatal(err)
	}
	g.srv.Close()
	if _, err := u.latest(); updMsg(err) != msgNet {
		t.Fatal(err)
	}
}

// Podmiana pliku: sprawdza pobrany plik, a gdy zapis się nie uda, przywraca poprzednią wersję.
func TestSwapExe(t *testing.T) {
	waits := updWaits
	updWaits = []time.Duration{1, 1}
	t.Cleanup(func() { updWaits, writeExe = waits, writeFile })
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
	if err := swapExe(exe, staged, sum); updMsg(err) != msgBlock {
		t.Fatal("brak pliku", err)
	}
	same("brak pliku")
	reset()
	os.WriteFile(staged, []byte("MZ podmieniony"), 0o644)
	if err := swapExe(exe, staged, sum); updMsg(err) != msgBad {
		t.Fatal("zmieniony plik", err)
	}
	same("zmieniony plik")
	reset()
	if err := swapExe(exe, staged, ""); updMsg(err) != msgBad {
		t.Fatal("bez skrótu", err)
	}
	same("bez skrótu")

	for why, e := range map[string]error{msgWrite: errors.New("zajęty"), msgBlock: &os.PathError{Op: "write", Err: errVirus}} {
		reset()
		tries := 0
		writeExe = func(name string, b []byte) error {
			tries++
			os.WriteFile(name, b[:3], 0o755) // przerwany zapis
			return e
		}
		if err := swapExe(exe, staged, sum); updMsg(err) != why {
			t.Fatal(why, err)
		}
		if want := map[bool]int{true: 3, false: 1}[why == msgWrite]; tries != want {
			t.Fatal("próby", why, tries)
		}
		same(why)
	}

	// zablokowany na chwilę plik: kolejna próba się udaje
	reset()
	tries := 0
	writeExe = func(name string, b []byte) error {
		if tries++; tries < 3 {
			return errors.New("zajęty")
		}
		return writeFile(name, b)
	}
	if err := swapExe(exe, staged, strings.ToUpper(sum)); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(fresh) {
		t.Fatal("nowa wersja nie na miejscu")
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "stary" {
		t.Fatal("poprzednia wersja powinna zostać jako .old")
	}
	if err := canWrite(dir); err != nil || len(leftovers(dir)) != 1 { // został tylko x.tmp
		t.Fatal("folder z prawem zapisu", err, leftovers(dir))
	}
	if canWrite(filepath.Join(dir, "brak")) == nil {
		t.Fatal("brak folderu")
	}
}

// Program uruchomiony jako administrator zwraca kod, z którego wyspa odczyta właściwy tekst.
func TestUpdExit(t *testing.T) {
	if updExit(nil) != 0 || updExitErr(0) != nil {
		t.Fatal("sukces")
	}
	for _, m := range []string{msgWrite, msgBad, msgBlock} {
		if c := updExit(updFail(m, nil)); c == 0 || updMsg(updExitErr(uint32(c))) != m {
			t.Error(m, c)
		}
	}
	if updExit(updFail(msgNet, nil)) != 1 || updMsg(updExitErr(99)) != msgWrite {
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

func newRel(v string) *ghRelease {
	return &ghRelease{Tag: "v" + v, Ver: v, URL: ghFiles + "v" + v + "/Dynamic.Island.exe", Size: 10, Notes: "- One\n- Two"}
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
	is.updateResult(newRel("9.9"), nil)
	at = run(is, at, 1)
	if n := is.banner; n == nil || n.Update != "9.9" || !strings.Contains(strings.Join(is.updBannerBody(n), " "), "9.9") {
		t.Fatal("brak banera", is.banner)
	}
	at = hit(t, is, at, "bupdate", 0)
	if p.log[len(p.log)-1] != "upd:get:9.9" || is.upd.state != "get" {
		t.Fatal(p.log, is.upd.state)
	}
	is.mouse(3000, 900)
	at = run(is, at, 40)
	if is.banner == nil {
		t.Fatal("baner zniknął w trakcie pobierania")
	}
	is.updateProgress(.5)
	frame(is, 1.5)
	if is.upd.pct != .5 {
		t.Fatal(is.upd.pct)
	}
	is.updateFailed(updFail(msgNet, nil))
	is.mouse(0, 40)
	at = run(is, at, .5)
	at = hit(t, is, at, "bupdate", 0) // „Spróbuj ponownie” pobiera jeszcze raz
	if logCount(p, "upd:get:9.9") != 2 || is.upd.state != "get" {
		t.Fatal("ponowienie", p.log)
	}
	is.updateReady()
	if is.cfg.UpdDone != "v9.9" || is.upd.state != "restart" {
		t.Fatal(is.cfg.UpdDone, is.upd.state)
	}
	run(is, at, 1)
	if logCount(p, "restart") != 1 {
		t.Fatal("brak ponownego uruchomienia", p.log)
	}

	// kliknięcie w treść banera otwiera szczegóły w ustawieniach
	is, _ = mk()
	at = run(is, base, 1)
	is.checkUpdate(false)
	is.updateResult(newRel("9.9"), nil)
	at = run(is, at, 1)
	at = hit(t, is, at, "bopen", 0)
	if !is.open || is.cfg.Page != pgSettings || is.setTab != tabUpdates || is.banner != nil {
		t.Fatal("szczegóły", is.open, is.cfg.Page, is.setTab)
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
		is.updateResult(newRel(v), nil)
		return len(is.queue)
	}
	if found("9.9") != 1 || found("9.9") != 0 {
		t.Fatal("ta sama wersja drugi raz")
	}
	is.cfg.UpdAskedAt -= updRemind + 1
	if found("9.9") != 1 || found("10.0") != 1 {
		t.Fatal("przypomnienie albo nowsza wersja")
	}
	if found(appVersion) != 0 || is.upd.state != "none" {
		t.Fatal("ta sama wersja co program")
	}
	is.checkUpdate(false)
	is.updateResult(nil, updFail(msgNet, nil)) // błąd w tle: bez komunikatu, ponowna próba wcześniej
	if is.upd.state != "none" || is.upd.next != is.now+updRetry {
		t.Fatal(is.upd.state, is.upd.next-is.now)
	}
	r := newRel("11.0")
	r.URL = ""
	is.checkUpdate(false)
	is.updateResult(r, nil)
	if is.upd.state == "new" || len(is.queue) != 0 {
		t.Fatal("wydanie bez programu")
	}
}

func TestUpdateSettings(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.mouse(0, 20)
	is.openPage(pgSettings)
	at = run(is, at, .6)
	at = hit(t, is, at, "stab", tabUpdates)
	at = hit(t, is, at, "ucheck", 0)
	if is.upd.state != "check" || logCount(p, "upd:check") != 1 {
		t.Fatal(is.upd.state, p.log)
	}
	is.updateResult(nil, updFail(msgBusy, nil))
	if is.upd.state != "error" || is.upd.err != msgBusy {
		t.Fatal(is.upd)
	}
	at = run(is, at, .3)
	at = hit(t, is, at, "uretry", 0)
	is.updateResult(newRel(appVersion), nil)
	if is.upd.state != "none" || logCount(p, "upd:check") != 2 {
		t.Fatal("najnowsza", is.upd.state)
	}
	if st, _ := is.updStatus(); !strings.Contains(st[0], "14:05") {
		t.Fatal(st)
	}
	at = hit(t, is, at, "ucheck", 0)
	is.updateResult(newRel("9.9"), nil)
	if is.upd.state != "new" || len(is.queue) != 0 {
		t.Fatal("ręczne sprawdzenie: wynik w ustawieniach, bez banera")
	}
	at = run(is, at, .5)
	at = hit(t, is, at, "uget", 0)
	if p.log[len(p.log)-1] != "upd:get:9.9" {
		t.Fatal(p.log)
	}
	is.updateFailed(updFail(msgWrite, nil))
	at = run(is, at, .5)
	at = hit(t, is, at, "ugit", 0)
	if !strings.HasPrefix(p.log[len(p.log)-1], "uri:https://github.com/"+updRepo+"/releases") {
		t.Fatal(p.log)
	}
	// przełączniki: instalacja bez sprawdzania nie ma sensu
	at = hit(t, is, at, "uopt", 1)
	if !is.cfg.AutoUpdate || is.cfg.NoUpdCheck {
		t.Fatal("auto")
	}
	at = hit(t, is, at, "uopt", 0)
	if is.cfg.AutoUpdate || !is.cfg.NoUpdCheck {
		t.Fatal("wyłączone sprawdzanie")
	}
	n := logCount(p, "upd:check")
	is.upd.next = is.now
	at = run(is, at, 2)
	if logCount(p, "upd:check") != n {
		t.Fatal("sprawdza mimo wyłączenia")
	}
	at = hit(t, is, at, "uopt", 1)
	if !is.cfg.AutoUpdate || is.cfg.NoUpdCheck {
		t.Fatal("auto włącza sprawdzanie")
	}
	run(is, at, 2)
	if logCount(p, "upd:check") != n+1 {
		t.Fatal("po włączeniu sprawdza od razu")
	}
	if pl["Updates"] == "" || tr(msgNet) != msgNet {
		t.Fatal("teksty")
	}
}

// Automatyczna instalacja: bez pytania, ale ponowne uruchomienie dopiero, gdy nikt nie używa wyspy.
func TestAutoUpdate(t *testing.T) {
	is, p := mk()
	is.cfg.AutoUpdate = true
	at := run(is, base, 1)
	is.checkUpdate(false)
	is.updateResult(newRel("9.9"), nil)
	if len(is.queue) != 0 || p.log[len(p.log)-1] != "upd:get:9.9" {
		t.Fatal("powinna sama pobrać", p.log)
	}
	is.updateReady()
	is.mouse(0, 20)
	at = run(is, at, 3)
	if logCount(p, "restart") != 0 {
		t.Fatal("restart pod kursorem")
	}
	is.mouse(3000, 900)
	at = run(is, at, 1.5)
	if logCount(p, "restart") != 1 {
		t.Fatal("brak restartu", p.log)
	}

	// włączenie automatycznej instalacji w otwartych ustawieniach: pobiera, a uruchamia ponownie
	// dopiero po zamknięciu albo po kliknięciu „Uruchom ponownie”
	is, p = mk()
	at = run(is, base, .5)
	is.mouse(0, 20)
	is.setTab = tabUpdates
	is.openPage(pgSettings)
	is.upd.state, is.upd.rel, is.upd.next = "new", newRel("9.9"), is.now+updEvery
	at = run(is, at, .6)
	at = hit(t, is, at, "uopt", 1)
	if p.log[len(p.log)-1] != "upd:get:9.9" {
		t.Fatal("brak pobierania", p.log)
	}
	is.updateReady()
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
	is.updateResult(newRel("9.9"), nil)
	at = run(is, at, .5)
	is.installUpdate(false)
	is.updateReady()
	run(is, at, 1)
	if logCount(p, "restart") != 1 {
		t.Fatal("baner zablokował restart", p.log)
	}

	// folder programu wymaga administratora: instalacja w tle nie prosi o zgodę, tylko pokazuje baner
	is, p = mk()
	is.cfg.AutoUpdate = true
	at = run(is, base, 1)
	is.checkUpdate(false)
	is.updateResult(newRel("9.9"), nil)
	is.updateFailed(updFail(msgAdmin, nil))
	at = run(is, at, 1)
	if is.upd.state != "new" || is.banner == nil || is.banner.Update != "9.9" {
		t.Fatal("baner zamiast pytania o zgodę", is.upd.state, is.banner)
	}
	at = hit(t, is, at, "bupdate", 0)
	if logCount(p, "upd:get:9.9") != 2 || is.upd.state != "get" || !is.upd.user {
		t.Fatal("kliknięcie instaluje jako użytkownik", p.log, is.upd)
	}
	is.updateFailed(updFail(msgAdmin, nil)) // użytkownik nie zgodził się
	if is.upd.state != "error" || is.upd.err != msgAdmin || is.upd.failed != "get" {
		t.Fatal("odmowa zgody", is.upd)
	}
	run(is, at, 1)
	if is.banner == nil || !strings.Contains(strings.Join(is.updBannerBody(is.banner), " "), "administrator") {
		t.Fatal("tekst odmowy na banerze", is.banner)
	}

	// zainstalowana wersja dalej zgłasza się jako nowa (zły numer w programie): pytamy zamiast instalować w kółko
	cfg := defaultConfig()
	cfg.AutoUpdate, cfg.UpdDone = true, "v9.9"
	p = &nop{}
	is = newIsland(p, cfg)
	is.tick(base, .001)
	is.checkUpdate(false)
	is.updateResult(newRel("9.9"), nil)
	if logCount(p, "upd:get:9.9") != 0 || len(is.queue) != 1 {
		t.Fatal("pętla aktualizacji", p.log)
	}
}

func TestNoteVersion(t *testing.T) {
	for _, c := range []struct {
		last   string
		banner bool
	}{{"1.0", true}, {"", false}, {appVersion, false}, {"99.0", false}} {
		is, _ := mk()
		is.cfg.LastVer = c.last
		is.noteVersion()
		if (len(is.queue) == 1) != c.banner || is.cfg.LastVer != appVersion {
			t.Errorf("%q: %d", c.last, len(is.queue))
		}
		if c.banner && !strings.Contains(is.queue[0].Title, appVersion) {
			t.Error(is.queue[0].Title)
		}
	}
	if newer("1.0", appVersion) || !newer(appVersion, "1.0") {
		t.Fatal("wersja programu", appVersion)
	}
}

// Wszystkie stany zakładki i banera rysują się w granicach wyspy.
func TestUpdateViews(t *testing.T) {
	long := newRel("9.9")
	long.Notes = strings.Repeat("- A very long line of release notes that has to wrap on the island\n", 9)
	for _, pol := range []bool{false, true} {
		polish.Store(pol)
		for _, st := range []string{"", "check", "none", "new", "get", "restart", "bye", "error"} {
			for i, failed := range []string{"check", "get", "restart"} {
				pct := []float32{.3, 1, .6}[i]
				is, _ := mk()
				at := run(is, base, .5)
				is.mouse(0, 20)
				is.setTab = tabUpdates
				is.openPage(pgSettings)
				is.upd = updState{state: st, rel: long, err: msgAdmin, failed: failed, at: is.now, pct: pct, next: is.now + updEvery, restartAt: is.now + 1e9}
				run(is, at, .8)
				if is.key != (viewKey{vPage, pgSettings}) {
					t.Fatal("ustawienia zamknięte", is.key)
				}
				if h := is.fullH(pgSettings); h > maxFullH {
					t.Errorf("%s: wysokość %v", st, h)
				}
				frame(is, 1.5)
				for _, z := range is.zones {
					if z.x < -pageW/2-gut || z.x+z.w > pageW/2+gut || z.y+z.h > is.y.v+is.fullH(pgSettings) {
						t.Errorf("%s/%s: strefa %s poza wyspą", st, failed, z.id)
					}
				}
			}
		}
	}
	polish.Store(false)
	if time.Duration(updEvery)*time.Millisecond != 6*time.Hour {
		t.Fatal("co 6 godzin")
	}
}
