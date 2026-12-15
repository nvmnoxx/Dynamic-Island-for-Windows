package windows

// Okna „Zapisz jako” i „Otwórz” (comdlg32) do eksportu i importu motywów. Każde okno działa na osobnym
// wątku, żeby wyspa się w tym czasie nie zatrzymała; wynik wraca do wyspy przez a.post.

import (
	"errors"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

// ofn: OPENFILENAMEW (152 bajty na 64 bitach).
type ofn struct {
	size        uint32
	owner       uintptr
	inst        uintptr
	filter      *uint16
	custFilter  *uint16
	maxCust     uint32
	filterIndex uint32
	file        *uint16
	maxFile     uint32
	fileTitle   *uint16
	maxTitle    uint32
	initDir     *uint16
	title       *uint16
	flags       uint32
	fileOff     uint16
	fileExt     uint16
	defExt      *uint16
	custData    uintptr
	hook        uintptr
	template    *uint16
	reserved    uintptr
	reserved2   uint32
	flagsEx     uint32
}

const maxThemeFile = 1 << 20 // plik z motywami jest malutki

// fileDialog pokazuje okno wyboru pliku i zwraca ścieżkę ("" = anulowano).
func (a *app) fileDialog(save bool, name string) string {
	// wątek zostaje zablokowany do końca gorutyny, więc Go go potem zamyka razem z jego stanem COM
	runtime.LockOSThread()
	winapi.PCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED: okno Eksploratora potrzebuje COM
	buf := make([]uint16, 1024)
	if save {
		copy(buf, syscall.StringToUTF16(name))
	}
	filter := syscall.StringToUTF16(widget.Tr("Themes") + " (*.json)\x00*.json\x00" + widget.Tr("All files") + "\x00*.*\x00")
	ext := syscall.StringToUTF16("json")
	o := ofn{file: &buf[0], maxFile: uint32(len(buf)), filter: &filter[0], filterIndex: 1, defExt: &ext[0],
		flags: 0x80000 | 0x8 | 0x800} // OFN_EXPLORER, OFN_NOCHANGEDIR, OFN_PATHMUSTEXIST
	o.size = uint32(unsafe.Sizeof(o))
	for _, w := range a.wins {
		if w.name == "settings" {
			o.owner = w.hwnd
		}
	}
	p := winapi.PGetOpenFileName
	if save {
		p, o.flags = winapi.PGetSaveFileName, o.flags|0x2 // OFN_OVERWRITEPROMPT
	} else {
		o.flags |= 0x1000 // OFN_FILEMUSTEXIST
	}
	r, _, _ := p.Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(ext)
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// SaveFile: eksport motywów do pliku wybranego przez użytkownika.
func (a *app) SaveFile(name string, data []byte) {
	go func() {
		path := a.fileDialog(true, name)
		if path == "" {
			return
		}
		err := os.WriteFile(path, data, 0o644)
		if err != nil {
			winapi.Logf("themes export: %v", err)
		}
		a.post(func(is *widget.Island) { is.FileSaved(err) })
	}()
}

// OpenFile: import motywów z pliku wybranego przez użytkownika (czytamy najwyżej 1 MB).
func (a *app) OpenFile() {
	go func() {
		path := a.fileDialog(false, "")
		if path == "" {
			return
		}
		var b []byte
		f, err := os.Open(path)
		if err == nil {
			b, err = io.ReadAll(io.LimitReader(f, maxThemeFile+1))
			f.Close()
			if len(b) > maxThemeFile {
				b, err = nil, errors.New("file too large")
			}
		}
		if err != nil {
			winapi.Logf("themes import: %v", err)
		}
		a.post(func(is *widget.Island) { is.FileOpened(b, err) })
	}()
}
