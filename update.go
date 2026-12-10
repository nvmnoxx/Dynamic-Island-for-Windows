package main

// Aktualizacje z GitHuba: sprawdzanie najnowszego wydania, pobieranie i podmiana pliku programu.
// Wyspa decyduje, kiedy sprawdzić i kiedy uruchomić się ponownie; sieć i pliki obsługuje updater.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const updRepo = "nvmnoxx/Dynamic-Island-for-Windows"

const (
	updFirst   = 20000        // pierwsze sprawdzenie po starcie (ms)
	updEvery   = 6 * 3600000  // kolejne co 6 godzin
	updRetry   = 30 * 60000   // po błędzie sieci
	updRemind  = 3 * 86400000 // „Nie teraz”: o tej samej wersji przypomnij po 3 dniach
	updMaxSize = 200 << 20    // większy plik to na pewno nie program
	tabUpdates = 4            // zakładka ustawień
)

// Teksty błędów dla użytkownika (tłumaczone przez tr).
const (
	msgNet   = "Couldn't reach GitHub. Check your internet connection."
	msgBusy  = "GitHub is busy right now. Try again later."
	msgNoExe = "The new version has no program file to download."
	msgBad   = "The download was damaged. Try again."
	msgWrite = "Couldn't replace the program file. Download the new version from GitHub."
	msgStart = "The update is installed and starts the next time you open the program."
	msgAdmin = "The program folder needs administrator permission. Click Try again and allow it."
	msgBlock = "Your antivirus blocked the new version. Download it from GitHub."
)

var updMsgs = []string{msgNet, msgBusy, msgNoExe, msgBad, msgWrite, msgStart, msgAdmin, msgBlock}

// updError niesie tekst dla użytkownika i szczegóły do dziennika.
type updError struct {
	msg string
	why error
}

func (e *updError) Error() string {
	if e.why != nil {
		return e.msg + " (" + e.why.Error() + ")"
	}
	return e.msg
}

func updFail(msg string, why error) error { return &updError{msg, why} }

// updMsg: tekst błędu do pokazania na wyspie.
func updMsg(err error) string {
	var e *updError
	if errors.As(err, &e) {
		return e.msg
	}
	return msgNet
}

// ghRelease to najnowsze wydanie na GitHubie.
type ghRelease struct {
	Tag, Ver string
	Notes    string // opis wydania (Markdown)
	Page     string // strona wydania
	URL      string // plik .exe do pobrania; pusty = wydanie bez programu
	Size     int64
	Sum      string // sha256 pliku (szesnastkowo), gdy GitHub go podaje
}

// verNum zamienia „v1.2.3” na liczby; nil = to nie jest numer wersji.
func verNum(s string) []int {
	s = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "v"), "V")
	if s == "" {
		return nil
	}
	var out []int
	for _, p := range strings.Split(s, ".") {
		n := 0
		for n < len(p) && p[n] >= '0' && p[n] <= '9' {
			n++
		}
		v, err := strconv.Atoi(p[:n])
		if err != nil {
			return nil
		}
		out = append(out, v)
		if n < len(p) { // „1.2-beta”: dalej już nie liczby
			break
		}
	}
	return out
}

// newer: czy wersja a jest nowsza od b.
func newer(a, b string) bool {
	x, y := verNum(a), verNum(b)
	if x == nil || y == nil {
		return false
	}
	for i := 0; i < max(len(x), len(y)); i++ {
		p, q := 0, 0
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p > q
		}
	}
	return false
}

// parseRelease czyta odpowiedź API GitHuba; files to dozwolony początek adresu pliku.
func parseRelease(b []byte, files string) (*ghRelease, error) {
	var v struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Page   string `json:"html_url"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
			State  string `json:"state"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, updFail(msgNet, err)
	}
	if verNum(v.Tag) == nil {
		return nil, updFail(msgNet, fmt.Errorf("tag %q", v.Tag))
	}
	r := &ghRelease{Tag: v.Tag, Ver: strings.TrimLeft(v.Tag, "vV"), Notes: v.Body, Page: v.Page}
	best := -1
	for _, a := range v.Assets {
		n := strings.ToLower(a.Name)
		if !strings.HasSuffix(n, ".exe") || !strings.HasPrefix(a.URL, files) || a.Size <= 0 || (a.State != "" && a.State != "uploaded") {
			continue
		}
		score := 1
		if strings.Contains(n, "dynamic") {
			score = 2
		}
		if score > best {
			best = score
			r.URL, r.Size, r.Sum = a.URL, a.Size, ""
			if h, ok := strings.CutPrefix(a.Digest, "sha256:"); ok && len(h) == 64 {
				if _, err := hex.DecodeString(h); err == nil {
					r.Sum = strings.ToLower(h)
				}
			}
		}
	}
	return r, nil
}

// releaseNotes zamienia opis wydania na krótkie akapity do pokazania na wyspie.
func releaseNotes(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, "<!--") { // nagłówki nic nie mówią na wyspie
			continue
		}
		l = strings.TrimSpace(strings.TrimLeft(l, ">"))
		bullet := false
		for _, p := range []string{"- ", "* ", "+ "} {
			if strings.HasPrefix(l, p) {
				l, bullet = strings.TrimSpace(l[2:]), true
				break
			}
		}
		l = strings.TrimSpace(strings.NewReplacer("**", "", "__", "", "`", "").Replace(mdText(l)))
		if l == "" {
			continue
		}
		if bullet {
			l = "• " + l
		}
		out = append(out, l)
	}
	return out
}

// mdText zostawia z odnośników [tekst](adres) sam tekst.
func mdText(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "](")
		if i < 0 {
			break
		}
		j := strings.LastIndex(s[:i], "[")
		k := strings.Index(s[i:], ")")
		if j < 0 || k < 0 {
			break
		}
		b.WriteString(strings.TrimSuffix(s[:j], "!"))
		b.WriteString(s[j+1 : i])
		s = s[i+k+1:]
	}
	b.WriteString(s)
	return b.String()
}

// --- sieć i pliki ---

type updater struct {
	api   string // adres najnowszego wydania w API GitHuba
	files string // pliki wolno pobierać tylko spod tego adresu
	web   *http.Client
}

func newUpdater() *updater {
	return &updater{
		api:   "https://api.github.com/repos/" + updRepo + "/releases/latest",
		files: "https://github.com/" + updRepo + "/releases/download/",
		web:   &http.Client{CheckRedirect: httpsOnly},
	}
}

func httpsOnly(r *http.Request, via []*http.Request) error {
	if r.URL.Scheme != "https" || len(via) > 8 {
		return errors.New("redirect to " + r.URL.Scheme)
	}
	return nil
}

func (u *updater) get(ctx context.Context, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "Dynamic-Island-for-Windows/"+appVersion)
	return u.web.Do(req)
}

// latest pyta GitHuba o najnowsze wydanie; nil bez błędu = nie ma jeszcze żadnego.
func (u *updater) latest() (*ghRelease, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := u.get(ctx, u.api, "application/vnd.github+json")
	if err != nil {
		return nil, updFail(msgNet, err)
	}
	defer r.Body.Close()
	switch r.StatusCode {
	case 200:
	case 404:
		return nil, nil
	case 403, 429:
		return nil, updFail(msgBusy, errors.New(r.Status))
	default:
		return nil, updFail(msgNet, errors.New(r.Status))
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return nil, updFail(msgNet, err)
	}
	return parseRelease(b, u.files)
}

// fetch pobiera plik wydania do w i sprawdza jego rozmiar, skrót i nagłówek programu; zwraca skrót SHA-256.
func (u *updater) fetch(rel *ghRelease, w io.Writer, progress func(float32)) (string, error) {
	if rel.URL == "" || !strings.HasPrefix(rel.URL, u.files) {
		return "", updFail(msgNoExe, nil)
	}
	if rel.Size <= 0 || rel.Size > updMaxSize {
		return "", updFail(msgBad, fmt.Errorf("size %d", rel.Size))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	r, err := u.get(ctx, rel.URL, "application/octet-stream")
	if err != nil {
		return "", updFail(msgNet, err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", updFail(msgNet, errors.New(r.Status))
	}
	h := sha256.New()
	var n int64
	var head []byte
	last := float32(-1)
	buf := make([]byte, 64<<10)
	for {
		k, rerr := r.Body.Read(buf)
		if k > 0 {
			if n+int64(k) > rel.Size {
				return "", updFail(msgBad, errors.New("too long"))
			}
			if len(head) < 2 {
				head = append(head, buf[:min(k, 2-len(head))]...)
			}
			h.Write(buf[:k])
			if _, err := w.Write(buf[:k]); err != nil {
				return "", fileFail(err)
			}
			n += int64(k)
			if p := float32(n) / float32(rel.Size); progress != nil && (p-last >= .01 || n == rel.Size) {
				last = p
				progress(p)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", updFail(msgNet, rerr)
		}
	}
	if n != rel.Size {
		return "", updFail(msgBad, fmt.Errorf("got %d of %d bytes", n, rel.Size))
	}
	if string(head) != "MZ" {
		return "", updFail(msgBad, errors.New("not a program"))
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if rel.Sum != "" && sum != rel.Sum {
		return "", updFail(msgBad, errors.New("sha256 "+sum))
	}
	return sum, nil
}

// updTemp: nazwa pliku tymczasowego z pobraną wersją (wzorzec dla os.CreateTemp i filepath.Glob).
const updTemp = "dynamic-island-update-*.tmp"

// download pobiera nową wersję do pliku tymczasowego w pierwszym folderze z dirs, w którym da się go utworzyć.
// Zwraca ścieżkę pliku i jego skrót SHA-256. Folder tymczasowy Windows jest lepszy od folderu programu:
// OneDrive nie zaczyna wysyłać tam świeżego pliku i nie trzyma go otwartego.
func (u *updater) download(rel *ghRelease, dirs []string, progress func(float32)) (string, string, error) {
	var f *os.File
	err := errors.New("no folder")
	for _, d := range dirs {
		if f, err = os.CreateTemp(d, updTemp); err == nil {
			break
		}
	}
	if err != nil {
		return "", "", fileFail(err)
	}
	sum, err := u.fetch(rel, f, progress)
	if e := f.Close(); err == nil && e != nil {
		err = fileFail(e)
	}
	if err != nil {
		os.Remove(f.Name())
		return "", "", err
	}
	return f.Name(), sum, nil
}

// install pobiera nową wersję i podmienia nią plik programu exe.
func (u *updater) install(rel *ghRelease, exe string, progress func(float32)) error {
	staged, sum, err := u.download(rel, []string{os.TempDir(), filepath.Dir(exe)}, progress)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	return swapExe(exe, staged, sum)
}

// Błędy Windows, gdy antywirus zablokował albo usunął plik.
const (
	errVirus    = syscall.Errno(225) // ERROR_VIRUS_INFECTED
	errVirusDel = syscall.Errno(226) // ERROR_VIRUS_DELETED
)

func isVirus(err error) bool { return errors.Is(err, errVirus) || errors.Is(err, errVirusDel) }

// fileFail: błąd operacji na pliku jako tekst dla użytkownika.
func fileFail(err error) error {
	if isVirus(err) {
		return updFail(msgBlock, err)
	}
	return updFail(msgWrite, err)
}

// updWaits: przerwy między kolejnymi próbami operacji na pliku (razem kilkanaście sekund).
var updWaits = []time.Duration{100, 250, 500, 1000, 1500, 2000, 3000, 4000}

// retry powtarza operację na pliku, który ktoś na chwilę zablokował: antywirus sprawdza świeży program,
// OneDrive go wysyła, indeksowanie go czyta. Brak pliku i blokada antywirusa nie miną same.
func retry(f func() error) error {
	err := f()
	for _, d := range updWaits {
		if err == nil || errors.Is(err, fs.ErrNotExist) || isVirus(err) {
			break
		}
		time.Sleep(d * time.Millisecond)
		err = f()
	}
	return err
}

// updProbe: plik próbny, którym canWrite sprawdza prawo zapisu.
const updProbe = ".dynamic-island-*.tmp"

// canWrite sprawdza, czy w folderze można tworzyć pliki (Program Files wymaga administratora).
func canWrite(dir string) error {
	f, err := os.CreateTemp(dir, updProbe)
	if err != nil {
		return err
	}
	f.Close()
	os.Remove(f.Name())
	return nil
}

// swapExe podmienia plik programu exe na pobraną wersję staged o skrócie sum.
// Działający program w Windows można przemianować, ale nie nadpisać: stary plik zostaje obok jako .old,
// a nowy powstaje od zera pod nazwą programu, więc dostaje uprawnienia folderu. Plik tymczasowy jest
// tylko czytany i sprawdzany: nie przeszkadza, że antywirus albo OneDrive trzyma go jeszcze otwartego.
func swapExe(exe, staged, sum string) error {
	b, err := readStaged(staged, sum)
	if err != nil {
		return err
	}
	old := exe + ".old"
	if err := retry(func() error { return os.Rename(exe, old) }); err != nil {
		return fileFail(err)
	}
	if err := retry(func() error { return writeExe(exe, b) }); err != nil {
		os.Remove(exe)
		if e := retry(func() error { return os.Rename(old, exe) }); e != nil { // przywróć poprzednią wersję
			return fileFail(errors.Join(err, e))
		}
		return fileFail(err)
	}
	return nil
}

// readStaged czyta pobrany plik i sprawdza, czy nikt go nie zmienił od pobrania.
func readStaged(staged, sum string) ([]byte, error) {
	if len(sum) != 64 {
		return nil, updFail(msgBad, errors.New("no sha256"))
	}
	var b []byte
	st, err := os.Stat(staged)
	if err == nil && st.Size() > updMaxSize {
		return nil, updFail(msgBad, fmt.Errorf("size %d", st.Size()))
	}
	if err == nil {
		err = retry(func() (err error) {
			b, err = os.ReadFile(staged)
			return err
		})
	}
	switch {
	case errors.Is(err, fs.ErrNotExist) || isVirus(err): // pobrany przed chwilą plik zniknął: antywirus
		return nil, updFail(msgBlock, err)
	case err != nil:
		return nil, updFail(msgWrite, err)
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != strings.ToLower(sum) {
		return nil, updFail(msgBad, errors.New("staged file changed"))
	}
	return b, nil
}

// writeExe zapisuje nowy program; testy udają przez nią zablokowany plik.
var writeExe = writeFile

func writeFile(name string, b []byte) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

// Kody wyjścia programu uruchomionego jako administrator (/install): wyspa pokaże po nich właściwy tekst.
var updCodes = []string{"", msgWrite, msgBad, msgBlock}

func updExit(err error) int {
	if err == nil {
		return 0
	}
	for i, m := range updCodes {
		if i > 0 && updMsg(err) == m {
			return i
		}
	}
	return 1
}

func updExitErr(code uint32) error {
	if code == 0 {
		return nil
	}
	m := msgWrite
	if int(code) < len(updCodes) {
		m = updCodes[code]
	}
	return updFail(m, fmt.Errorf("installer exit code %d", code))
}

// --- stan na wyspie ---

type updState struct {
	state     string // "", check, none, new, get, restart, bye, error
	rel       *ghRelease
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
func (is *island) tickUpdate() {
	u := &is.upd
	if u.next == 0 {
		u.next = is.now + updFirst
	}
	if !is.cfg.NoUpdCheck && !u.busy && !u.installing() && is.now >= u.next {
		is.checkUpdate(false)
	}
	shown := is.banner != nil && is.banner.Update != "" // baner mówi „Uruchamiam ponownie…”
	if u.state == "restart" && is.now >= u.restartAt && (u.user || shown || is.updIdle()) {
		u.state = "bye"
		is.p.Restart()
	}
	if shown && u.installing() {
		is.bannerUntil = max(is.bannerUntil, is.now+1500)
	}
}

// updIdle: nikt nie korzysta z wyspy, więc można ją niezauważenie uruchomić ponownie.
func (is *island) updIdle() bool {
	return !is.open && !is.hover && !is.focused && !is.dragging && is.banner == nil && len(is.queue) == 0 && is.ring == "" && is.rep == nil
}

// checkUpdate zleca sprawdzenie; manual = kliknięte w ustawieniach.
func (is *island) checkUpdate(manual bool) {
	u := &is.upd
	if u.installing() {
		return
	}
	u.next = is.now + updEvery
	if manual {
		u.state, u.manual = "check", true
	}
	if !u.busy {
		u.busy = true
		is.p.CheckUpdate()
	}
}

// updateResult: odpowiedź GitHuba. Nowa wersja z automatycznego sprawdzenia trafia na baner.
func (is *island) updateResult(r *ghRelease, err error) {
	u := &is.upd
	manual := u.manual
	u.busy, u.manual = false, false
	if u.installing() {
		return
	}
	if err != nil {
		u.next = is.now + updRetry
		if manual {
			u.state, u.err, u.failed = "error", updMsg(err), "check"
		}
		return
	}
	u.at, u.next = is.now, is.now+updEvery
	if r == nil || !newer(r.Ver, appVersion) {
		u.state, u.rel, u.err = "none", nil, ""
		return
	}
	if r.URL == "" { // wydanie bez programu: nie ma czego instalować
		if manual {
			u.state, u.err, u.failed = "error", msgNoExe, "check"
		}
		return
	}
	u.state, u.rel, u.err = "new", r, ""
	if manual {
		return // wynik widać w otwartych ustawieniach
	}
	// zainstalowana już raz wersja nadal zgłasza się jako nowa: pytaj, zamiast instalować w kółko
	if is.cfg.AutoUpdate && r.Tag != is.cfg.UpdDone {
		is.installUpdate(false)
		return
	}
	is.offerUpdate(r)
}

// offerUpdate pokazuje baner z nową wersją; tę samą wersję po „Nie teraz” dopiero po kilku dniach.
func (is *island) offerUpdate(r *ghRelease) {
	if r.Ver != is.cfg.UpdAsked || is.now-is.cfg.UpdAskedAt > updRemind {
		is.cfg.UpdAsked, is.cfg.UpdAskedAt = r.Ver, is.now
		is.addNotif(&notif{ID: -5, Own: true, Glyph: "update", AppName: appName, At: is.now, Update: r.Ver,
			Title: tr("Update available"), Body: fmt.Sprintf(tr("Version %s is ready to install. Your settings will stay."), r.Ver)}, true)
		is.p.Save()
	}
}

// installUpdate pobiera i instaluje znalezioną wersję; user = kliknięte przez użytkownika.
func (is *island) installUpdate(user bool) {
	u := &is.upd
	if u.rel == nil || u.installing() {
		return
	}
	u.state, u.pct, u.err, u.user = "get", 0, "", user
	is.p.InstallUpdate(u.rel, user)
}

// retryUpdate ponawia to, co się nie udało.
func (is *island) retryUpdate() {
	u := &is.upd
	switch u.failed {
	case "get":
		is.installUpdate(true)
	case "restart":
		u.state, u.err, u.user, u.restartAt = "restart", "", true, is.now
	default:
		is.checkUpdate(true)
	}
}

func (is *island) updateProgress(p float32) {
	if is.upd.state == "get" {
		is.upd.pct = clamp01(p)
	}
}

func (is *island) updateFailed(err error) {
	u := &is.upd
	if updMsg(err) == msgAdmin && u.state == "get" && !u.user && u.rel != nil {
		// instalacja w tle nie prosi o zgodę administratora: zrobi to dopiero kliknięcie „Zaktualizuj”
		u.state, u.err = "new", ""
		is.offerUpdate(u.rel)
		return
	}
	failed := "get"
	if u.state == "bye" { // plik podmieniony, ale nowa wersja nie wystartowała
		failed = "restart"
	}
	u.state, u.err, u.failed = "error", updMsg(err), failed
	if n := is.banner; n != nil && n.Update != "" {
		is.bannerUntil = max(is.bannerUntil, is.now+15000)
	}
}

// updateReady: nowy plik jest na miejscu, zostało uruchomić go ponownie.
func (is *island) updateReady() {
	u := &is.upd
	if u.state != "get" {
		return
	}
	u.state, u.pct, u.restartAt = "restart", 1, is.now+700
	is.cfg.UpdDone = u.rel.Tag
	is.p.Save()
}

// noteVersion: pierwsze uruchomienie nowej wersji dostaje krótką wiadomość.
func (is *island) noteVersion() {
	v := is.cfg.LastVer
	if v == appVersion {
		return
	}
	if v != "" && newer(appVersion, v) {
		is.addNotif(&notif{ID: -6, Own: true, Glyph: "check", AppName: appName, At: is.now,
			Title: fmt.Sprintf(tr("Updated to version %s"), appVersion), Body: tr("All your settings are kept.")}, true)
	}
	is.cfg.LastVer = appVersion
	is.p.Save()
}

// updPage: strona wydania na GitHubie.
func (is *island) updPage() string {
	if r := is.upd.rel; r != nil && strings.HasPrefix(r.Page, "https://github.com/"+updRepo+"/") {
		return r.Page
	}
	return "https://github.com/" + updRepo + "/releases/latest"
}

func (is *island) clickUpdate(id string, arg int) {
	switch id {
	case "ucheck":
		is.checkUpdate(true)
	case "uget":
		is.installUpdate(true)
	case "uretry":
		is.retryUpdate()
	case "urestart":
		if u := &is.upd; u.state == "restart" {
			u.user, u.restartAt = true, is.now
		}
	case "ugit":
		is.p.OpenURI(is.updPage())
	case "uopt":
		if arg == 0 {
			is.cfg.NoUpdCheck = !is.cfg.NoUpdCheck
			if is.cfg.NoUpdCheck {
				is.cfg.AutoUpdate = false
			} else {
				is.upd.next = is.now + 1500 // włączone: sprawdź od razu
			}
		} else {
			is.cfg.AutoUpdate = !is.cfg.AutoUpdate
			if is.cfg.AutoUpdate && is.cfg.NoUpdCheck {
				is.cfg.NoUpdCheck = false
				is.upd.next = is.now + 1500
			}
			if is.cfg.AutoUpdate && is.upd.state == "new" {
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

func (is *island) updStatus() ([]string, rgb) {
	u := &is.upd
	s, col := tr("Not checked yet"), gray
	switch u.state {
	case "check":
		s = tr("Checking for updates…")
	case "none":
		s = fmt.Sprintf(tr("You're up to date, checked at %s"), time.UnixMilli(u.at).Format("15:04"))
	case "new":
		s, col = fmt.Sprintf(tr("Version %s is available"), u.rel.Ver), orange
	case "get":
		s = fmt.Sprintf(tr("Downloading version %s…"), u.rel.Ver)
		if u.pct >= 1 {
			s = fmt.Sprintf(tr("Installing version %s…"), u.rel.Ver)
		}
	case "restart", "bye":
		s = tr("Restarting…")
		if u.state == "restart" && !u.user { // instalacja w tle czeka, aż wyspa będzie wolna
			s, col = fmt.Sprintf(tr("Version %s is installed"), u.rel.Ver), green
		}
	case "error":
		s, col = tr(u.err), orange
	}
	return wrap(s, 12.5, reg, pageW-70-18, 2), col
}

// updNotes: początek opisu nowej wersji.
func (is *island) updNotes() []string {
	u := &is.upd
	if u.rel == nil || !(u.state == "new" || u.state == "get" || u.state == "error" && u.failed == "get") {
		return nil
	}
	var out []string
	for _, p := range releaseNotes(u.rel.Notes) {
		if len(out) >= 4 {
			break
		}
		out = append(out, wrap(p, 12, reg, pageW-44, 4-len(out))...)
	}
	return out
}

func (is *island) updTop() float32 {
	if st, _ := is.updStatus(); len(st) > 1 {
		return 128
	}
	return 112
}

func (is *island) updPageH() float32 {
	y := is.updTop()
	if n := len(is.updNotes()); n > 0 {
		y += 34 + 16*float32(n)
	}
	return y + 46 + 2*29 + 26 + 50
}

func (is *island) pageUpdates(c *canvas) {
	u := &is.upd
	c.rect(18, 58, 40, 40, 12, white, .12)
	c.icon("update", 38, 78, 22, white, 1)
	c.text(70, 75, appName+" "+appVersion, 14.5, semi, 0, white, 1)
	st, col := is.updStatus()
	for i, l := range st {
		c.text(70, 93+float32(i)*16, l, 12.5, reg, 0, col, 1)
	}
	y := is.updTop()
	if notes := is.updNotes(); len(notes) > 0 {
		c.text(22, y+12, fmt.Sprintf(tr("What's new in %s"), u.rel.Ver), 12.5, semi, 0, white, 1)
		for i, l := range notes {
			c.text(22, y+30+float32(i)*16, l, 12, reg, 0, soft, 1)
		}
		y += 34 + 16*float32(len(notes))
	}
	const gw = 96 // przycisk GitHub
	switch u.state {
	case "check":
		c.rect(18, y, pageW-36, 32, 16, white, .07)
		c.text(pageW/2, y+20.6, tr("Checking…"), 13, semi, .5, white, .6)
	case "new":
		w := float32(pageW - 36 - gw - 8)
		is.pill(c, 18, y, w, 32, fmt.Sprintf(tr("Update to %s"), u.rel.Ver), orange, onAcc, .94, "uget", 0)
		is.pill(c, 18+w+8, y, gw, 32, "GitHub", white, white, .12, "ugit", 0)
	case "get":
		if u.pct >= 1 { // pobrane: trwa podmiana pliku (albo Windows pyta o zgodę administratora)
			c.text(pageW/2, y+20.6, tr("Installing…"), 13, semi, .5, white, .8)
			break
		}
		is.updBar(c, 18, y+12, pageW-36-56)
		c.text(pageW-18, y+20.6, fmt.Sprintf("%d%%", int(u.pct*100)), 13, semi, 1, white, 1)
	case "restart", "bye":
		if u.state == "restart" && !u.user {
			is.pill(c, 18, y, pageW-36, 32, tr("Restart now"), orange, onAcc, .94, "urestart", 0)
			break
		}
		c.text(pageW/2, y+20.6, tr("Restarting…"), 13, semi, .5, white, .8)
	case "error":
		w := float32(pageW - 36)
		if u.failed == "get" {
			w -= gw + 8
			is.pill(c, 18+w+8, y, gw, 32, "GitHub", white, white, .12, "ugit", 0)
		}
		is.pill(c, 18, y, w, 32, tr("Try again"), white, white, .12, "uretry", 0)
	default:
		is.pill(c, 18, y, pageW-36, 32, tr("Check for updates"), white, white, .12, "ucheck", 0)
	}
	y += 46
	for _, o := range []struct {
		arg int
		t   string
		on  bool
	}{
		{0, tr("Check for updates automatically"), !is.cfg.NoUpdCheck},
		{1, tr("Install updates automatically"), is.cfg.AutoUpdate},
	} {
		if is.zone(14, y, pageW-28, 29, "uopt", o.arg) {
			c.rect(14, y, pageW-28, 29, 12, white, .06)
		}
		c.text(26, y+19, ellipsis(o.t, 13, reg, pageW-26-64), 13, reg, 0, white, 1)
		is.toggleAt(c, pageW-40, y+14.5, o.on)
		y += 29
	}
	c.text(pageW/2, y+20, ellipsis(tr("Updates come from GitHub. Your settings stay."), 11.5, reg, pageW-36), 11.5, reg, .5, gray, 1)
}

// updBar: pasek postępu pobierania.
func (is *island) updBar(c *canvas, x, y, w float32) {
	c.rect(x, y, w, 8, 4, white, .16)
	if p := is.upd.pct; p > 0 {
		c.rect(x, y, max(8, w*p), 8, 4, orange, 1)
	}
}

// --- baner z nową wersją ---

func (is *island) updBannerBody(n *notif) []string {
	u := &is.upd
	s := n.Body
	switch {
	case u.state == "get" && u.rel != nil && u.pct >= 1:
		s = fmt.Sprintf(tr("Installing version %s…"), u.rel.Ver)
	case u.state == "get" && u.rel != nil:
		s = fmt.Sprintf(tr("Downloading version %s…"), u.rel.Ver)
	case u.state == "restart" || u.state == "bye":
		s = tr("Restarting…")
	case u.state == "error":
		s = tr(u.err)
	}
	return wrap(s, 13, reg, pageW-72-22, 3)
}

func (is *island) updBanner(c *canvas, y float32) {
	u := &is.upd
	w := float32(pageW-36-8) / 2
	switch u.state {
	case "get":
		if u.pct >= 1 {
			c.text(pageW/2, y+21.6, tr("Installing…"), 13.5, semi, .5, white, .8)
			break
		}
		is.updBar(c, 18, y+13, pageW-36-56)
		c.text(pageW-18, y+21.6, fmt.Sprintf("%d%%", int(u.pct*100)), 13, semi, 1, white, 1)
	case "restart", "bye":
		c.text(pageW/2, y+21.6, tr("Restarting…"), 13.5, semi, .5, white, .8)
	case "error":
		is.pill(c, 18, y, w, 34, tr("Try again"), white, white, .14, "bupdate", 0)
		is.pill(c, 18+w+8, y, w, 34, tr("Close"), white, white, .14, "bclose", 0)
	default:
		is.pill(c, 18, y, w, 34, tr("Update"), orange, onAcc, .94, "bupdate", 0)
		is.pill(c, 18+w+8, y, w, 34, tr("Not now"), white, white, .14, "bclose", 0)
	}
}
