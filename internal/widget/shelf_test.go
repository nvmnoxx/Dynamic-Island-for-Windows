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
	if is.W.v != shelfW {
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
