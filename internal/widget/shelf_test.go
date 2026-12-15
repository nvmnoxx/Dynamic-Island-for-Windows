//go:build !windows

package widget

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func shelfPaths(is *Island) string {
	var out []string
	for _, it := range is.Cfg.Shelf {
		out = append(out, baseName(it.Path))
	}
	return strings.Join(out, "|")
}

func TestShelfNames(t *testing.T) {
	for in, want := range map[string][2]string{
		`C:\Users\Ola\Desktop\report.pdf`: {"report.pdf", "Desktop"},
		`/home/tester/photos/cat.png`:     {"cat.png", "photos"},
		`C:\Projects\`:                    {"Projects", "C:"},
		`D:\file.txt`:                     {"file.txt", "D:"},
		`file.txt`:                        {"file.txt", ""},
	} {
		if baseName(in) != want[0] || dirName(in) != want[1] {
			t.Errorf("%q: %q %q", in, baseName(in), dirName(in))
		}
	}
}

// Upuszczone pliki trafiają na początek półki, bez powtórzeń, z limitem; pierwsze upuszczenie pokazuje stronę.
func TestShelfDrop(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	if is.tabOn(pgShelf) || len(is.Cfg.Shelf) != 0 {
		t.Fatal("domyślnie ukryta i pusta")
	}
	is.Mouse(3000, 900)
	is.ShelfDrop([]string{`C:\Users\Ola\report.pdf`, `C:\tmp\a.txt`, "  "})
	at = run(is, at, 1)
	if shelfPaths(is) != "a.txt|report.pdf" {
		t.Fatal("kolejność", shelfPaths(is))
	}
	if !is.tabOn(pgShelf) || is.Cfg.Page != pgShelf || !is.open {
		t.Fatal("upuszczenie pokazuje stronę", is.Cfg.Page, is.open)
	}
	is.ShelfDrop([]string{`c:\users\ola\REPORT.pdf`})
	if shelfPaths(is) != "REPORT.pdf|a.txt" {
		t.Fatal("ten sam plik w innej wielkości liter nie powtarza się", shelfPaths(is))
	}
	for i := 0; i < shelfMax+5; i++ {
		is.ShelfDrop([]string{fmt.Sprintf(`C:\tmp\f%d.txt`, i)})
	}
	if len(is.Cfg.Shelf) != shelfMax || baseName(is.Cfg.Shelf[0].Path) != fmt.Sprintf("f%d.txt", shelfMax+4) {
		t.Fatal("limit", len(is.Cfg.Shelf))
	}
	is.Cfg.ShelfOff = true
	before := len(is.Cfg.Shelf)
	is.ShelfDrop([]string{`C:\tmp\ignored.txt`})
	if len(is.Cfg.Shelf) != before {
		t.Fatal("wyłączone przyjmowanie plików")
	}
	_ = p
	_ = at
}

func TestShelfPage(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.ShelfDrop([]string{`C:\Users\Ola\one.txt`, `C:\Users\Ola\two.txt`, `C:\Users\Ola\three.txt`})
	at = run(is, at, 1)
	frame(is, 1.5)
	if is.W.v != is.shelfWidth() {
		t.Fatal("szerokość", is.W.v)
	}
	// lista: three, two, one
	at = hit(t, is, at, "shelfopen", 1)
	at = hit(t, is, at, "shelfreveal", 2)
	at = hit(t, is, at, "shelfcopy", 0)
	if got := strings.Join(p.log[len(p.log)-3:], ","); got != `shelf:open:C:\Users\Ola\two.txt,shelf:reveal:C:\Users\Ola\one.txt,shelf:copy:C:\Users\Ola\three.txt` {
		t.Fatal("akcje", got)
	}
	if is.shelfFlash != `C:\Users\Ola\three.txt` {
		t.Fatal("kopiowanie pokazuje potwierdzenie")
	}
	at = hit(t, is, at, "shelfdel", 1)
	if shelfPaths(is) != "three.txt|one.txt" {
		t.Fatal("usuwanie", shelfPaths(is))
	}
	// plik, którego już nie ma, schodzi z listy sam (strona jest otwarta)
	p.shelfGone = map[string]bool{`C:\Users\Ola\one.txt`: true}
	is.Mouse(0, 20)
	at = run(is, at.Add(4*time.Second), .3)
	if shelfPaths(is) != "three.txt" {
		t.Fatal("zniknął z dysku", shelfPaths(is))
	}
	frame(is, 1.5)
	at = hit(t, is, at, "shelfclear", 0)
	if len(is.Cfg.Shelf) != 0 {
		t.Fatal("czyszczenie")
	}
	frame(is, 1.5)
}

// Półka pamięta tylko ścieżki: w ustawieniach jest lista lokalizacji, nic poza nimi.
func TestShelfSavedAsPaths(t *testing.T) {
	is, _ := mk()
	run(is, base, .5)
	is.ShelfDrop([]string{`C:\Users\Ola\one.txt`})
	b := fmt.Sprintf("%+v", is.Cfg.Shelf)
	if !strings.Contains(b, `C:\Users\Ola\one.txt`) || len(is.Cfg.Shelf) != 1 {
		t.Fatal("zapis", b)
	}
}

// Upuszczone pliki spadają z góry jeden po drugim; strzałki przewijają półkę o całą stronę.
func TestShelfAnim(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	var drop []string
	for i := 0; i < 7; i++ {
		drop = append(drop, fmt.Sprintf(`C:\tmp\f%d.png`, i))
	}
	is.ShelfDrop(drop)
	if is.shelfAnim <= is.Now || is.Wait() != 0 {
		t.Fatal("animacja trwa", is.shelfAnim-is.Now)
	}
	first, last := is.shelfIn[strings.ToLower(is.Cfg.Shelf[0].Path)], is.shelfIn[strings.ToLower(is.Cfg.Shelf[6].Path)]
	if last-first != 6*shelfStep {
		t.Fatal("kolejne pliki spadają po sobie", last-first)
	}
	at = run(is, at, 2)
	if is.Now < is.shelfAnim {
		t.Fatal("koniec animacji")
	}
	if m, ok := is.shelfMeta(`C:\tmp\f0.png`, false); !ok || m.Size == 0 {
		t.Fatal("rozmiar z systemu", m)
	}
	frame(is, 1.5)
	at = hit(t, is, at, "shelfnext", 1)
	if is.sscroll != 2 { // 7 plików, widać 5: dalej najwyżej do 2
		t.Fatal("strzałka w prawo", is.sscroll)
	}
	at = run(is, at, 1)
	at = hit(t, is, at, "shelfprev", 0)
	if is.sscroll != 0 {
		t.Fatal("strzałka w lewo", is.sscroll)
	}
	// podglądy: Windows robi je dla wszystkiego poza muzyką
	if len(p.thumbs) == 0 {
		t.Fatal("prośba o podgląd")
	}
	is.ThumbDone(p.thumbs[0], samplePic(80, 60, 0))
	if th := is.shelfThumb(p.thumbs[0]); th.pic == nil || th.state != mediaOK {
		t.Fatal("podgląd")
	}
	// siatka 2×3: przewijanie całymi ekranami
	is.Cfg.ShelfRows, is.Cfg.ShelfCols = 2, 3
	at = run(is, at, 1)
	frame(is, 1.5)
	if is.shelfPer() != 6 || is.shelfMaxScroll() != 6 || is.W.v != is.shelfWidth() {
		t.Fatal("siatka", is.shelfPer(), is.shelfMaxScroll(), is.W.v)
	}
	n := 0
	for _, z := range is.zones {
		if z.id == "shelfopen" {
			n++
		}
	}
	if n != 6 {
		t.Fatal("widoczne kafelki", n)
	}
	at = hit(t, is, at, "shelfnext", 1)
	if is.sscroll != 6 {
		t.Fatal("następny ekran", is.sscroll)
	}
	_ = at
}

// Marginesy pola z plikami są wszędzie równe: od boków wyspy, od linii z datą i od dołu nad paskiem stron.
func TestShelfMargins(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.ShelfDrop([]string{`C:	mp.png`})
	run(is, at, 2)
	x, y, w, h := is.shelfBox()
	W := is.shelfWidth()
	if x != shelfM || W-(x+w) != shelfM {
		t.Fatal("boki", x, W-(x+w))
	}
	_, base := is.head()
	top := is.bodyY(pgShelf) + y - (base + 6) // od dołu linii z datą
	bottom := is.fullH(pgShelf) - is.navBottom() - (is.bodyY(pgShelf) + y + h)
	if top != shelfM || bottom != shelfM {
		t.Fatal("góra i dół", top, bottom)
	}
}

func TestFileKind(t *testing.T) {
	for path, want := range map[string]string{
		`C:\a\photo.JPG`: "image", `C:\a\song.mp3`: "note", `C:\a\clip.mkv`: "play", `C:\a\noext`: "file",
	} {
		if _, g, _ := fileKind(path, false); g != want {
			t.Errorf("%s: %s", path, g)
		}
	}
	if _, _, l := fileKind(`C:\a\report.pdf`, false); l != "PDF" {
		t.Fatal(l)
	}
	if _, g, _ := fileKind(`C:\a\Projects`, true); g != "folder" {
		t.Fatal(g)
	}
	if s := fmtSize(2_400_000); s != "2.4 MB" {
		t.Fatal(s)
	}
	if s := fmtSize(860_000); s != "860 KB" {
		t.Fatal(s)
	}
}

// Wciśnięty kafelek przesunięty kursorem idzie do przeciągania poza wyspę, a kliknięcie się nie liczy.
func TestShelfDragOut(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.ShelfDrop([]string{`C:\Users\Ola\song.wav`, `C:\Users\Ola\cover.png`})
	at = run(is, at, 1.5)
	frame(is, 1.5)
	var z zone
	for _, q := range is.zones {
		if q.id == "shelfopen" && q.arg == 1 {
			z = q
		}
	}
	is.Mouse(z.x+20, z.y+20)
	is.Press()
	is.Mouse(z.x+22, z.y+21) // drgnięcie ręki to jeszcze kliknięcie
	if is.TakeDragOut() != "" {
		t.Fatal("za wcześnie")
	}
	is.Mouse(z.x+40, z.y+60)
	if got := is.TakeDragOut(); got != `C:\Users\Ola\song.wav` || is.TakeDragOut() != "" {
		t.Fatal("przeciąganie", got)
	}
	is.Release()
	is.DragDone()
	if logCount(p, `shelf:open:C:\Users\Ola\song.wav`) != 0 {
		t.Fatal("po przeciągnięciu plik się nie otwiera")
	}
	_ = at
}
