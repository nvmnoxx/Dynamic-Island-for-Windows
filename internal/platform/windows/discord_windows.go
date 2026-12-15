package windows

// Strona Windows połączenia z Discordem: potok systemowy i zaszyfrowany zapis danych.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

type winPipe struct{ h syscall.Handle }

func (p *winPipe) Avail() (int, error) {
	var n uint32
	if r, _, e := winapi.PPeekPipe.Call(uintptr(p.h), 0, 0, 0, uintptr(unsafe.Pointer(&n)), 0); r == 0 {
		return 0, e
	}
	return int(n), nil
}

func (p *winPipe) Read(b []byte) (int, error) {
	var n uint32
	err := syscall.ReadFile(p.h, b, &n, nil)
	if err == syscall.ERROR_MORE_DATA {
		err = nil
	}
	if err == nil && n == 0 {
		err = widget.ErrPipe
	}
	return int(n), err
}

func (p *winPipe) Write(b []byte) (int, error) {
	var n uint32
	err := syscall.WriteFile(p.h, b, &n, nil)
	if err == nil && int(n) != len(b) {
		err = widget.ErrPipe
	}
	return int(n), err
}

func (p *winPipe) Close() error { return syscall.CloseHandle(p.h) }

func dialDiscord() (widget.PipeConn, error) {
	for i := 0; i < 10; i++ {
		n := winapi.U16(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i))
		h, err := syscall.CreateFile(n, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
		if err == nil {
			return &winPipe{h}, nil
		}
	}
	return nil, widget.ErrNoDiscord
}

type blob struct {
	n uint32
	p *byte
}

// protect szyfruje dane kluczem konta Windows (odczyta je tylko to konto na tym komputerze).
func protect(b []byte, on bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("no data")
	}
	in, out := &blob{uint32(len(b)), &b[0]}, &blob{}
	f := winapi.PUnprotect
	if on {
		f = winapi.PProtect
	}
	if r, _, e := f.Call(uintptr(unsafe.Pointer(in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(out))); r == 0 {
		return nil, e
	}
	res := append([]byte(nil), unsafe.Slice(out.p, int(out.n))...)
	winapi.PLocalFree.Call(uintptr(unsafe.Pointer(out.p)))
	return res, nil
}

func discordFile() string { return filepath.Join(winapi.DataDir(), "discord.dat") }

func loadDiscord() (c widget.DiscordCreds) {
	if b, err := os.ReadFile(discordFile()); err == nil {
		if b, err = protect(b, false); err == nil {
			json.Unmarshal(b, &c)
		}
	}
	return
}

func saveDiscord(c widget.DiscordCreds) {
	if c.ID == "" {
		os.Remove(discordFile())
		return
	}
	b, _ := json.Marshal(c)
	if b, err := protect(b, true); err == nil {
		os.WriteFile(discordFile(), b, 0o600)
	} else {
		winapi.Logf("discord link: saving: %v", err)
	}
}

var (
	dlink   = widget.NewDiscordLink()
	dlinkOn atomic.Bool
)

func startDiscordLink(post func(func(*widget.Island))) {
	dlink.Dial, dlink.Load, dlink.Save, dlink.Log = dialDiscord, loadDiscord, saveDiscord, winapi.Logf
	dlink.State = func(s, info string) {
		dlinkOn.Store(s == "on")
		post(func(is *widget.Island) { is.DiscordState(s, info) })
	}
	dlink.Note = func(n widget.DiscordNote) {
		post(func(is *widget.Island) {
			is.DiscordEvent(n)
			winapi.Logf("discord link: notification %d, muted=%v, full screen=%v", is.DcCount, is.Quiet(), is.Hush())
		})
	}
	if loadDiscord().Access != "" {
		post(func(is *widget.Island) { is.Dc.Saved = true })
	}
	go dlink.Run()
}

// selectChannel otwiera w Discordzie dokładnie ten kanał; nil = nie udało się.
func selectChannel(id string) *widget.DiscordChannel {
	if !dlinkOn.Load() {
		return nil
	}
	r := widget.SelectReq{Channel: id, Done: make(chan *widget.DiscordChannel, 1)}
	select {
	case dlink.Sel <- r:
	default:
		return nil
	}
	select {
	case c := <-r.Done:
		return c
	case <-time.After(12 * time.Second):
		return nil
	}
}
