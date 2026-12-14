package windows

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

	"wyspa/internal/update"
	"wyspa/internal/version"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var (
	upd     = update.New()
	exePath string // plik programu ustalony przy starcie, zanim aktualizacja go przemianuje
)

func (a *app) CheckUpdate() {
	go func() {
		r, err := upd.Latest()
		switch {
		case err != nil:
			winapi.Logf("update: check: %v", err)
		case r != nil && update.Newer(r.Ver, version.App):
			winapi.Logf("update: found %s", r.Tag)
		}
		a.post(func(is *widget.Island) { is.UpdateResult(r, err) })
	}()
}

func (a *app) InstallUpdate(r *update.Release, user bool) {
	admin, err := needAdmin()
	var prev uintptr
	if err == nil && admin && user {
		// okno zgody administratora wyskakuje od razu tylko nad programem z pierwszego planu,
		// inaczej miga na pasku zadań; po kliknięciu wyspa może jeszcze przejąć pierwszy plan
		prev, _, _ = winapi.PGetForeground.Call()
		winapi.PSetForeground.Call(a.hwnd)
	}
	go func() {
		var last time.Time
		if err == nil {
			err = a.install(r, admin, user, func(p float32) {
				if now := time.Now(); now.Sub(last) > 120*time.Millisecond || p >= 1 {
					last = now
					a.post(func(is *widget.Island) { is.UpdateProgress(p) })
				}
			})
		}
		if err != nil {
			winapi.Logf("update: %s: %v", r.Tag, err)
			a.post(func(is *widget.Island) {
				if fg, _, _ := winapi.PGetForeground.Call(); prev != 0 && fg == a.hwnd {
					winapi.PSetForeground.Call(prev)
				}
				is.UpdateFailed(err)
			})
			return
		}
		winapi.Logf("update: installed %s", r.Tag)
		a.post(func(is *widget.Island) { is.UpdateReady() })
	}()
}

// needAdmin: czy w folderze programu mogą pisać tylko administratorzy (np. Program Files).
func needAdmin() (bool, error) {
	if exePath == "" {
		return false, update.Fail(update.MsgWrite, errors.New("unknown program path"))
	}
	err := update.CanWrite(filepath.Dir(exePath))
	if err == nil {
		return false, nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return true, nil
	}
	return false, update.FileFail(err)
}

// install pobiera nową wersję i podmienia plik programu. Folder, który wymaga uprawnień administratora,
// dostaje podmianę przez ten sam program uruchomiony za zgodą użytkownika; w tle nie prosimy o zgodę.
func (a *app) install(r *update.Release, admin, user bool, progress func(float32)) error {
	if !admin {
		return upd.Install(r, exePath, progress)
	}
	if !user {
		return update.Fail(update.MsgAdmin, errors.New("program folder needs administrator rights"))
	}
	staged, sum, err := upd.Download(r, []string{os.TempDir()}, progress)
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
	if hr, _, _ := winapi.PCoInitializeEx.Call(0, 6); int32(hr) >= 0 { // COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE
		defer winapi.PCoUninitialize.Call()
	}
	si := shellExecInfo{
		mask:   0x40 | 0x100 | 0x400, // SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC | SEE_MASK_FLAG_NO_UI
		hwnd:   a.hwnd,
		verb:   winapi.U16("runas"),
		file:   winapi.U16(exePath),
		params: winapi.U16("/install " + syscall.EscapeArg(staged) + " " + sum),
		dir:    winapi.U16(filepath.Dir(exePath)),
	}
	si.size = uint32(unsafe.Sizeof(si))
	if r, _, err := winapi.PShellExecuteEx.Call(uintptr(unsafe.Pointer(&si))); r == 0 {
		if err == syscall.Errno(1223) { // ERROR_CANCELLED: użytkownik nie zgodził się
			return update.Fail(update.MsgAdmin, err)
		}
		return update.Fail(update.MsgWrite, err)
	}
	runtime.KeepAlive(&si)
	if si.process == 0 {
		return update.Fail(update.MsgWrite, errors.New("no installer process"))
	}
	h := syscall.Handle(si.process)
	defer syscall.CloseHandle(h)
	if ev, err := syscall.WaitForSingleObject(h, 5*60*1000); ev != syscall.WAIT_OBJECT_0 {
		return update.Fail(update.MsgWrite, fmt.Errorf("installer wait %d: %v", ev, err))
	}
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return update.Fail(update.MsgWrite, err)
	}
	return update.ExitError(code)
}

// installAsAdmin działa w programie uruchomionym przez runAsAdmin: podmienia własny plik i kończy działanie.
// Może podmienić tylko plik, z którego sam wystartował, i tylko na plik o podanym skrócie.
func installAsAdmin(staged, sum string) int {
	exe, err := os.Executable()
	if err == nil {
		err = update.SwapExe(exe, staged, sum)
	}
	if err != nil {
		winapi.Logf("update: as administrator: %v", err)
		return update.ExitCode(err)
	}
	// poprzednia wersja jeszcze działa, a nowa bez uprawnień jej nie usunie: Windows zrobi to przy ponownym uruchomieniu
	winapi.PMoveFileEx.Call(uintptr(unsafe.Pointer(winapi.U16(exe+".old"))), 0, 4) // MOVEFILE_DELAY_UNTIL_REBOOT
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
		winapi.Logf("update: restart: %v", err)
		a.is.UpdateFailed(update.Fail(update.MsgStart, err))
		return
	}
	winapi.PPostQuit.Call(0)
}

func startExe(exe, args string) error {
	si := &syscall.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	var pi syscall.ProcessInformation
	err := syscall.CreateProcess(winapi.U16(exe), winapi.U16(syscall.EscapeArg(exe)+" "+args), nil, nil, false, 0, nil, winapi.U16(filepath.Dir(exe)), si, &pi)
	if err != nil {
		return err
	}
	syscall.CloseHandle(pi.Thread)
	syscall.CloseHandle(pi.Process)
	return nil
}

// cleanupUpdate usuwa poprzednią wersję i pozostałości po przerwanym pobieraniu.
func cleanupUpdate() {
	tmp, _ := filepath.Glob(filepath.Join(os.TempDir(), update.TempPattern))
	probe, _ := filepath.Glob(filepath.Join(filepath.Dir(exePath), update.ProbePattern))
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
	winapi.Logf("update: couldn't remove the previous version")
}
