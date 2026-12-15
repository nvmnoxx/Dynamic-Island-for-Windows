package windows

// Nawyki z przypiętym programem: lista otwartych programów do wyboru (tylko nazwy plików .exe)
// i program na pierwszym planie. Sprawdzane tylko wtedy, gdy jakiś nawyk ma przypięty program;
// nic nie jest zapisywane poza minutami nawyku i nic nie wychodzi z komputera.

import (
	"slices"
	"strings"
	"time"
	"unsafe"

	"wyspa/internal/winapi"
)

// pomijane: powłoka Windows i sama wyspa
var shellExe = []string{"explorer.exe", "applicationframehost.exe", "textinputhost.exe", "shellexperiencehost.exe",
	"searchhost.exe", "startmenuexperiencehost.exe", "systemsettings.exe", "lockapp.exe"}

// Apps: programy z widocznymi oknami, po nazwie pliku, bez powtórzeń.
func (a *app) Apps() []string {
	own := winapi.ExeOf(a.hwnd)
	var out []string
	enumCallback(func(w uintptr) bool {
		v, _, _ := winapi.PIsWindowVisible.Call(w)
		n, _, _ := winapi.PGetWindowTextLen.Call(w)
		if v == 0 || n == 0 || winapi.Cloaked(w) {
			return true
		}
		gwlExStyle := int32(-20)
		if ex, _, _ := winapi.PGetWindowLong.Call(w, uintptr(gwlExStyle)); ex&0x80 != 0 { // WS_EX_TOOLWINDOW
			return true
		}
		exe := winapi.ExeOf(w)
		if exe == "" || exe == own || slices.Contains(shellExe, exe) || slices.Contains(out, exe) {
			return true
		}
		out = append(out, exe)
		return true
	})()
	slices.Sort(out)
	return out
}

// idleFor: jak długo nikt nie dotykał klawiatury ani myszy.
func idleFor() time.Duration {
	var li struct{ size, t uint32 }
	li.size = uint32(unsafe.Sizeof(li))
	if r, _, _ := winapi.PGetLastInput.Call(uintptr(unsafe.Pointer(&li))); r == 0 {
		return 0
	}
	t, _, _ := winapi.PGetTickCount64.Call()
	return time.Duration(uint32(t)-li.t) * time.Millisecond
}

// watchApp podaje wyspie program na pierwszym planie; po 10 minutach bez ruchu myszy i klawiatury
// czas w programie przestaje się liczyć.
func (a *app) watchApp() {
	if !a.is.WantForeground() {
		a.is.SetForeground("")
		return
	}
	w, _, _ := winapi.PGetForeground.Call()
	if w == 0 || idleFor() > 10*time.Minute {
		a.is.SetForeground("")
		return
	}
	a.is.SetForeground(strings.ToLower(winapi.ExeOf(w)))
}
