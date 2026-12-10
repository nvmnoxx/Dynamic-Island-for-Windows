package main

// Aktualizacje po stronie Windows: sprawdzanie i pobieranie w tle, podmiana pliku (w razie potrzeby
// jako administrator), ponowne uruchomienie programu.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	upd     = newUpdater()
	exePath string // plik programu ustalony przy starcie, zanim aktualizacja go przemianuje
)

func (a *app) CheckUpdate() {
	go func() {
		r, err := upd.latest()
		switch {
		case err != nil:
			logf("update: check: %v", err)
		case r != nil && newer(r.Ver, appVersion):
			logf("update: found %s", r.Tag)
		}
		a.post(func(is *island) { is.updateResult(r, err) })
	}()
}

func (a *app) InstallUpdate(r *ghRelease, user bool) {
	admin, err := needAdmin()
	var prev uintptr
	if err == nil && admin && user {
		// okno zgody administratora wyskakuje od razu tylko nad programem z pierwszego planu,
		// inaczej miga na pasku zadań; po kliknięciu wyspa może jeszcze przejąć pierwszy plan
		prev, _, _ = pGetForeground.Call()
		pSetForeground.Call(a.hwnd)
	}
	go func() {
		var last time.Time
		if err == nil {
			err = a.install(r, admin, user, func(p float32) {
				if now := time.Now(); now.Sub(last) > 120*time.Millisecond || p >= 1 {
					last = now
					a.post(func(is *island) { is.updateProgress(p) })
				}
			})
		}
		if err != nil {
			logf("update: %s: %v", r.Tag, err)
			a.post(func(is *island) {
				if fg, _, _ := pGetForeground.Call(); prev != 0 && fg == a.hwnd {
					pSetForeground.Call(prev)
				}
				is.updateFailed(err)
			})
			return
		}
		logf("update: installed %s", r.Tag)
		a.post(func(is *island) { is.updateReady() })
	}()
}

// needAdmin: czy w folderze programu mogą pisać tylko administratorzy (np. Program Files).
func needAdmin() (bool, error) {
	if exePath == "" {
		return false, updFail(msgWrite, errors.New("unknown program path"))
	}
	err := canWrite(filepath.Dir(exePath))
	if err == nil {
		return false, nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return true, nil
	}
	return false, fileFail(err)
}

// install pobiera nową wersję i podmienia plik programu. Folder, który wymaga uprawnień administratora,
// dostaje podmianę przez ten sam program uruchomiony za zgodą użytkownika; w tle nie prosimy o zgodę.
func (a *app) install(r *ghRelease, admin, user bool, progress func(float32)) error {
	if !admin {
		return upd.install(r, exePath, progress)
	}
	if !user {
		return updFail(msgAdmin, errors.New("program folder needs administrator rights"))
	}
	staged, sum, err := upd.download(r, []string{os.TempDir()}, progress)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	return a.runAsAdmin(staged, sum)
}

// SHELLEXECUTEINFOW
type shellExecInfo struct {
	size    uint32
	mask    uint32
	hwnd    uintptr
	verb    *uint16
	file    *uint16
	params  *uint16
	dir     *uint16
	show    int32
	inst    uintptr
	idList  uintptr
	class   *uint16
	keyCls  uintptr
	hotKey  uint32
	icon    uintptr
	process uintptr
}

// kontrola rozmiaru struktury wymaganego przez Windows x64
var _ [112]byte = [unsafe.Sizeof(shellExecInfo{})]byte{}

// runAsAdmin uruchamia ten sam program jako administrator z parametrem /install (Windows pyta o zgodę)
// i czeka, aż podmieni plik programu.
func (a *app) runAsAdmin(staged, sum string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := pCoInitializeEx.Call(0, 6); int32(hr) >= 0 { // COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE
		defer pCoUninitialize.Call()
	}
	si := shellExecInfo{
		mask:   0x40 | 0x100 | 0x400, // SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC | SEE_MASK_FLAG_NO_UI
		hwnd:   a.hwnd,
		verb:   u16("runas"),
		file:   u16(exePath),
		params: u16("/install " + syscall.EscapeArg(staged) + " " + sum),
		dir:    u16(filepath.Dir(exePath)),
	}
	si.size = uint32(unsafe.Sizeof(si))
	if r, _, err := pShellExecuteEx.Call(uintptr(unsafe.Pointer(&si))); r == 0 {
		if err == syscall.Errno(1223) { // ERROR_CANCELLED: użytkownik nie zgodził się
			return updFail(msgAdmin, err)
		}
		return updFail(msgWrite, err)
	}
	runtime.KeepAlive(&si)
	if si.process == 0 {
		return updFail(msgWrite, errors.New("no installer process"))
	}
	h := syscall.Handle(si.process)
	defer syscall.CloseHandle(h)
	if ev, err := syscall.WaitForSingleObject(h, 5*60*1000); ev != syscall.WAIT_OBJECT_0 {
		return updFail(msgWrite, fmt.Errorf("installer wait %d: %v", ev, err))
	}
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return updFail(msgWrite, err)
	}
	return updExitErr(code)
}

// installAsAdmin działa w programie uruchomionym przez runAsAdmin: podmienia własny plik i kończy działanie.
// Może podmienić tylko plik, z którego sam wystartował, i tylko na plik o podanym skrócie.
func installAsAdmin(staged, sum string) int {
	exe, err := os.Executable()
	if err == nil {
		err = swapExe(exe, staged, sum)
	}
	if err != nil {
		logf("update: as administrator: %v", err)
		return updExit(err)
	}
	// poprzednia wersja jeszcze działa, a nowa bez uprawnień jej nie usunie: Windows zrobi to przy ponownym uruchomieniu
	pMoveFileEx.Call(uintptr(unsafe.Pointer(u16(exe+".old"))), 0, 4) // MOVEFILE_DELAY_UNTIL_REBOOT
	return 0
}

// Restart uruchamia nową wersję i zamyka tę. Nowa czeka, aż ta zwolni blokadę jednej kopii.
func (a *app) Restart() {
	a.saveNow()
	var err error
	for i := 0; i < 6; i++ { // świeży plik może jeszcze czytać antywirus albo OneDrive
		if err = startExe(exePath, "/updated"); err == nil || err != syscall.Errno(32) { // ERROR_SHARING_VIOLATION
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil {
		logf("update: restart: %v", err)
		a.is.updateFailed(updFail(msgStart, err))
		return
	}
	pPostQuit.Call(0)
}

func startExe(exe, args string) error {
	si := &syscall.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	var pi syscall.ProcessInformation
	err := syscall.CreateProcess(u16(exe), u16(syscall.EscapeArg(exe)+" "+args), nil, nil, false, 0, nil, u16(filepath.Dir(exe)), si, &pi)
	if err != nil {
		return err
	}
	syscall.CloseHandle(pi.Thread)
	syscall.CloseHandle(pi.Process)
	return nil
}

// cleanupUpdate usuwa poprzednią wersję i pozostałości po przerwanym pobieraniu.
func cleanupUpdate() {
	tmp, _ := filepath.Glob(filepath.Join(os.TempDir(), updTemp))
	probe, _ := filepath.Glob(filepath.Join(filepath.Dir(exePath), updProbe))
	for _, f := range append(tmp, probe...) {
		os.Remove(f)
	}
	for i := 0; i < 20; i++ {
		left := false
		for _, f := range []string{exePath + ".old", exePath + ".new"} { // .new zostawiały wersje do 1.2
			if _, err := os.Stat(f); err == nil && os.Remove(f) != nil {
				left = true
			}
		}
		if !left {
			return
		}
		time.Sleep(500 * time.Millisecond) // stara wersja jeszcze się zamyka
	}
	logf("update: couldn't remove the previous version")
}
