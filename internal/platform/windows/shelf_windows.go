package windows

// Półka na pliki po stronie Windows: przyjmowanie upuszczonych plików (WM_DROPFILES), otwieranie pliku,
// pokazanie go w Eksploratorze, wkładanie do schowka jako plik (potem Ctrl+V) i sprawdzanie, czy jeszcze istnieje.
// Czytamy tylko ścieżki; zawartość plików nigdy nie jest odczytywana.

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"wyspa/internal/winapi"
)

const wmDropFiles = 0x233

// acceptDrops pozwala upuszczać pliki na wyspę, także z programów uruchomionych jako administrator.
func (a *app) acceptDrops() {
	winapi.PDragAcceptFiles.Call(a.hwnd, 1)
	for _, m := range []uintptr{wmDropFiles, 0x4A, 0x49} { // WM_DROPFILES, WM_COPYDATA, WM_COPYGLOBALDATA
		winapi.PChangeMsgFilter.Call(a.hwnd, m, 1, 0)
	}
}

// onDrop czyta ścieżki z komunikatu upuszczenia i oddaje je półce.
func (a *app) onDrop(h uintptr) {
	n, _, _ := winapi.PDragQueryFile.Call(h, 0xFFFFFFFF, 0, 0)
	var paths []string
	for i := uintptr(0); i < n; i++ {
		l, _, _ := winapi.PDragQueryFile.Call(h, i, 0, 0)
		buf := make([]uint16, l+1)
		winapi.PDragQueryFile.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), l+1)
		paths = append(paths, syscall.UTF16ToString(buf))
	}
	winapi.PDragFinish.Call(h)
	a.is.ShelfDrop(paths)
}

func (a *app) ShelfOpen(path string) { go shellOpen(path) }

// ShelfReveal otwiera Eksploratora z zaznaczonym plikiem. Wiersz poleceń składamy ręcznie,
// bo Eksplorator wymaga cudzysłowu wokół samej ścieżki: /select,"C:\ścieżka ze spacją\plik".
func (a *app) ShelfReveal(path string) {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	go func() {
		cmd.Start()
		if cmd.Process != nil {
			cmd.Process.Release()
		}
	}()
}

// ShelfInfo: rozmiar pliku i czy to folder (sam opis z systemu plików, bez czytania zawartości).
func (a *app) ShelfInfo(path string) (int64, bool, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, false, false
	}
	return st.Size(), st.IsDir(), true
}

// ShelfCopy wkłada plik do schowka jako listę plików (CF_HDROP), tak jak robi to Eksplorator przy Ctrl+C.
func (a *app) ShelfCopy(path string) {
	w, err := syscall.UTF16FromString(path)
	if err != nil {
		return
	}
	w = append(w, 0) // lista kończy się podwójnym zerem
	buf := make([]byte, 20+len(w)*2)
	buf[0], buf[16] = 20, 1 // DROPFILES: przesunięcie listy plików = 20 bajtów, nazwy w Unicode
	copy(buf[20:], unsafe.Slice((*byte)(unsafe.Pointer(&w[0])), len(w)*2))
	touchClip()
	if !openClip() {
		return
	}
	defer winapi.PCloseClipboard.Call()
	winapi.PEmptyClipboard.Call()
	putClip(15, buf)
}
