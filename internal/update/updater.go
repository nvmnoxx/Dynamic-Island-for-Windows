package update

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

	"wyspa/internal/httpx"
	"wyspa/internal/version"
)

const (
	First   = 20000        // pierwsze sprawdzenie po starcie (ms)
	Every   = 6 * 3600000  // kolejne co 6 godzin
	Retry   = 30 * 60000   // po błędzie sieci
	Remind  = 3 * 86400000 // „Nie teraz”: o tej samej wersji przypomnij po 3 dniach
	MaxSize = 200 << 20    // większy plik to na pewno nie program

)

// Teksty błędów dla użytkownika (tłumaczone przez tr).
const (
	MsgNet   = "Couldn't reach GitHub. Check your internet connection."
	MsgBusy  = "GitHub is busy right now. Try again later."
	MsgNoExe = "The new version has no program file to download."
	MsgBad   = "The download was damaged. Try again."
	MsgWrite = "Couldn't replace the program file. Download the new version from GitHub."
	MsgStart = "The update is installed and starts the next time you open the program."
	MsgAdmin = "The program folder needs administrator permission. Click Try again and allow it."
	MsgBlock = "Your antivirus blocked the new version. Download it from GitHub."
)

var Msgs = []string{MsgNet, MsgBusy, MsgNoExe, MsgBad, MsgWrite, MsgStart, MsgAdmin, MsgBlock}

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

func Fail(msg string, why error) error { return &updError{msg, why} }

// updMsg: tekst błędu do pokazania na wyspie.
func Msg(err error) string {
	var e *updError
	if errors.As(err, &e) {
		return e.msg
	}
	return MsgNet
}

// ghRelease to najnowsze wydanie na GitHubie.
type Release struct {
	Tag, Ver string
	Notes    string // opis wydania (Markdown)
	Page     string // strona wydania
	URL      string // plik .exe do pobrania; pusty = wydanie bez programu
	Size     int64
	Sum      string // sha256 pliku (szesnastkowo), gdy GitHub go podaje
}

// verNum zamienia „v1.2.3” na liczby; nil = to nie jest numer wersji.
func VerNum(s string) []int {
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
func Newer(a, b string) bool {
	x, y := VerNum(a), VerNum(b)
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
func ParseRelease(b []byte, files string) (*Release, error) {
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
		return nil, Fail(MsgNet, err)
	}
	if VerNum(v.Tag) == nil {
		return nil, Fail(MsgNet, fmt.Errorf("tag %q", v.Tag))
	}
	r := &Release{Tag: v.Tag, Ver: strings.TrimLeft(v.Tag, "vV"), Notes: v.Body, Page: v.Page}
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
func ReleaseNotes(s string) []string {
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

type Updater struct {
	Api   string // adres najnowszego wydania w API GitHuba
	Files string // pliki wolno pobierać tylko spod tego adresu
	Web   *http.Client
}

func New() *Updater {
	return &Updater{
		Api:   "https://api.github.com/repos/" + version.Repo + "/releases/latest",
		Files: "https://github.com/" + version.Repo + "/releases/download/",
		Web:   &http.Client{CheckRedirect: httpx.HttpsOnly},
	}
}

func (u *Updater) get(ctx context.Context, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "Dynamic-Island-for-Windows/"+version.App)
	return u.Web.Do(req)
}

// latest pyta GitHuba o najnowsze wydanie; nil bez błędu = nie ma jeszcze żadnego.
func (u *Updater) Latest() (*Release, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := u.get(ctx, u.Api, "application/vnd.github+json")
	if err != nil {
		return nil, Fail(MsgNet, err)
	}
	defer r.Body.Close()
	switch r.StatusCode {
	case 200:
	case 404:
		return nil, nil
	case 403, 429:
		return nil, Fail(MsgBusy, errors.New(r.Status))
	default:
		return nil, Fail(MsgNet, errors.New(r.Status))
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return nil, Fail(MsgNet, err)
	}
	return ParseRelease(b, u.Files)
}

// fetch pobiera plik wydania do w i sprawdza jego rozmiar, skrót i nagłówek programu; zwraca skrót SHA-256.
func (u *Updater) fetch(rel *Release, w io.Writer, progress func(float32)) (string, error) {
	if rel.URL == "" || !strings.HasPrefix(rel.URL, u.Files) {
		return "", Fail(MsgNoExe, nil)
	}
	if rel.Size <= 0 || rel.Size > MaxSize {
		return "", Fail(MsgBad, fmt.Errorf("size %d", rel.Size))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	r, err := u.get(ctx, rel.URL, "application/octet-stream")
	if err != nil {
		return "", Fail(MsgNet, err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", Fail(MsgNet, errors.New(r.Status))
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
				return "", Fail(MsgBad, errors.New("too long"))
			}
			if len(head) < 2 {
				head = append(head, buf[:min(k, 2-len(head))]...)
			}
			h.Write(buf[:k])
			if _, err := w.Write(buf[:k]); err != nil {
				return "", FileFail(err)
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
			return "", Fail(MsgNet, rerr)
		}
	}
	if n != rel.Size {
		return "", Fail(MsgBad, fmt.Errorf("got %d of %d bytes", n, rel.Size))
	}
	if string(head) != "MZ" {
		return "", Fail(MsgBad, errors.New("not a program"))
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if rel.Sum != "" && sum != rel.Sum {
		return "", Fail(MsgBad, errors.New("sha256 "+sum))
	}
	return sum, nil
}

// updTemp: nazwa pliku tymczasowego z pobraną wersją (wzorzec dla os.CreateTemp i filepath.Glob).
const TempPattern = "dynamic-island-update-*.tmp"

// download pobiera nową wersję do pliku tymczasowego w pierwszym folderze z dirs, w którym da się go utworzyć.
// Zwraca ścieżkę pliku i jego skrót SHA-256. Folder tymczasowy Windows jest lepszy od folderu programu:
// OneDrive nie zaczyna wysyłać tam świeżego pliku i nie trzyma go otwartego.
func (u *Updater) Download(rel *Release, dirs []string, progress func(float32)) (string, string, error) {
	var f *os.File
	err := errors.New("no folder")
	for _, d := range dirs {
		if f, err = os.CreateTemp(d, TempPattern); err == nil {
			break
		}
	}
	if err != nil {
		return "", "", FileFail(err)
	}
	sum, err := u.fetch(rel, f, progress)
	if e := f.Close(); err == nil && e != nil {
		err = FileFail(e)
	}
	if err != nil {
		os.Remove(f.Name())
		return "", "", err
	}
	return f.Name(), sum, nil
}

// install pobiera nową wersję i podmienia nią plik programu exe.
func (u *Updater) Install(rel *Release, exe string, progress func(float32)) error {
	staged, sum, err := u.Download(rel, []string{os.TempDir(), filepath.Dir(exe)}, progress)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	return SwapExe(exe, staged, sum)
}

// Błędy Windows, gdy antywirus zablokował albo usunął plik.
const (
	ErrVirus    = syscall.Errno(225) // ERROR_VIRUS_INFECTED
	errVirusDel = syscall.Errno(226) // ERROR_VIRUS_DELETED
)

func isVirus(err error) bool { return errors.Is(err, ErrVirus) || errors.Is(err, errVirusDel) }

// fileFail: błąd operacji na pliku jako tekst dla użytkownika.
func FileFail(err error) error {
	if isVirus(err) {
		return Fail(MsgBlock, err)
	}
	return Fail(MsgWrite, err)
}

// updWaits: przerwy między kolejnymi próbami operacji na pliku (razem kilkanaście sekund).
var Waits = []time.Duration{100, 250, 500, 1000, 1500, 2000, 3000, 4000}

// retry powtarza operację na pliku, który ktoś na chwilę zablokował: antywirus sprawdza świeży program,
// OneDrive go wysyła, indeksowanie go czyta. Brak pliku i blokada antywirusa nie miną same.
func retry(f func() error) error {
	err := f()
	for _, d := range Waits {
		if err == nil || errors.Is(err, fs.ErrNotExist) || isVirus(err) {
			break
		}
		time.Sleep(d * time.Millisecond)
		err = f()
	}
	return err
}

// updProbe: plik próbny, którym canWrite sprawdza prawo zapisu.
const ProbePattern = ".dynamic-island-*.tmp"

// canWrite sprawdza, czy w folderze można tworzyć pliki (Program Files wymaga administratora).
func CanWrite(dir string) error {
	f, err := os.CreateTemp(dir, ProbePattern)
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
func SwapExe(exe, staged, sum string) error {
	b, err := readStaged(staged, sum)
	if err != nil {
		return err
	}
	old := exe + ".old"
	if err := retry(func() error { return os.Rename(exe, old) }); err != nil {
		return FileFail(err)
	}
	if err := retry(func() error { return WriteExe(exe, b) }); err != nil {
		os.Remove(exe)
		if e := retry(func() error { return os.Rename(old, exe) }); e != nil { // przywróć poprzednią wersję
			return FileFail(errors.Join(err, e))
		}
		return FileFail(err)
	}
	return nil
}

// readStaged czyta pobrany plik i sprawdza, czy nikt go nie zmienił od pobrania.
func readStaged(staged, sum string) ([]byte, error) {
	if len(sum) != 64 {
		return nil, Fail(MsgBad, errors.New("no sha256"))
	}
	var b []byte
	st, err := os.Stat(staged)
	if err == nil && st.Size() > MaxSize {
		return nil, Fail(MsgBad, fmt.Errorf("size %d", st.Size()))
	}
	if err == nil {
		err = retry(func() (err error) {
			b, err = os.ReadFile(staged)
			return err
		})
	}
	switch {
	case errors.Is(err, fs.ErrNotExist) || isVirus(err): // pobrany przed chwilą plik zniknął: antywirus
		return nil, Fail(MsgBlock, err)
	case err != nil:
		return nil, Fail(MsgWrite, err)
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != strings.ToLower(sum) {
		return nil, Fail(MsgBad, errors.New("staged file changed"))
	}
	return b, nil
}

// writeExe zapisuje nowy program; testy udają przez nią zablokowany plik.
var WriteExe = WriteFile

func WriteFile(name string, b []byte) error {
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
var updCodes = []string{"", MsgWrite, MsgBad, MsgBlock}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	for i, m := range updCodes {
		if i > 0 && Msg(err) == m {
			return i
		}
	}
	return 1
}

func ExitError(code uint32) error {
	if code == 0 {
		return nil
	}
	m := MsgWrite
	if int(code) < len(updCodes) {
		m = updCodes[code]
	}
	return Fail(m, fmt.Errorf("installer exit code %d", code))
}
