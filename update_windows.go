package main

// Aktualizacje po stronie Windows: sprawdzanie i pobieranie w tle, ponowne uruchomienie programu.

import (
	"errors"
	"os"
	"path/filepath"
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

func (a *app) InstallUpdate(r *ghRelease) {
	go func() {
		var last time.Time
		err := errors.New("unknown program path")
		if exePath != "" {
			err = upd.install(r, exePath, func(p float32) {
				if now := time.Now(); now.Sub(last) > 120*time.Millisecond {
					last = now
					a.post(func(is *island) { is.updateProgress(p) })
				}
			})
		} else {
			err = updFail(msgWrite, err)
		}
		if err != nil {
			logf("update: %s: %v", r.Tag, err)
			a.post(func(is *island) { is.updateFailed(err) })
			return
		}
		logf("update: installed %s", r.Tag)
		a.post(func(is *island) { is.updateReady() })
	}()
}

// Restart uruchamia nową wersję i zamyka tę. Nowa czeka, aż ta zwolni blokadę jednej kopii.
func (a *app) Restart() {
	a.saveNow()
	if err := startExe(exePath, "/updated"); err != nil {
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

// cleanupUpdate usuwa poprzednią wersję i niedokończone pobieranie.
func cleanupUpdate() {
	for i := 0; i < 20; i++ {
		left := false
		for _, f := range []string{exePath + ".old", exePath + ".new"} {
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
