package main

// Cienka warstwa na funkcje systemu Windows (bez zewnętrznych bibliotek).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

type point struct{ x, y int32 }
type rect struct{ l, t, r, b int32 }

func dll(name string) *syscall.LazyDLL {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return syscall.NewLazyDLL(root + `\System32\` + name)
}

var (
	user32   = dll("user32.dll")
	gdi32    = dll("gdi32.dll")
	kernel32 = dll("kernel32.dll")
	shell32  = dll("shell32.dll")
	shcore   = dll("shcore.dll")
	dwmapi   = dll("dwmapi.dll")
	winmm    = dll("winmm.dll")
	advapi32 = dll("advapi32.dll")
	combase  = dll("combase.dll")
	ole32    = dll("ole32.dll")
	oleaut32 = dll("oleaut32.dll")
	uxtheme  = dll("uxtheme.dll")
	crypt32  = dll("crypt32.dll")

	pRegisterClassEx   = user32.NewProc("RegisterClassExW")
	pCreateWindowEx    = user32.NewProc("CreateWindowExW")
	pDefWindowProc     = user32.NewProc("DefWindowProcW")
	pPeekMessage       = user32.NewProc("PeekMessageW")
	pTranslateMessage  = user32.NewProc("TranslateMessage")
	pDispatchMessage   = user32.NewProc("DispatchMessageW")
	pPostMessage       = user32.NewProc("PostMessageW")
	pPostQuit          = user32.NewProc("PostQuitMessage")
	pMsgWait           = user32.NewProc("MsgWaitForMultipleObjectsEx")
	pUpdateLayered     = user32.NewProc("UpdateLayeredWindow")
	pShowWindow        = user32.NewProc("ShowWindow")
	pSetWindowPos      = user32.NewProc("SetWindowPos")
	pGetCursorPos      = user32.NewProc("GetCursorPos")
	pSetCapture        = user32.NewProc("SetCapture")
	pReleaseCapture    = user32.NewProc("ReleaseCapture")
	pGetForeground     = user32.NewProc("GetForegroundWindow")
	pSetForeground     = user32.NewProc("SetForegroundWindow")
	pGetClassName      = user32.NewProc("GetClassNameW")
	pGetWindowRect     = user32.NewProc("GetWindowRect")
	pGetWindowLong     = user32.NewProc("GetWindowLongW")
	pIsZoomed          = user32.NewProc("IsZoomed")
	pIsIconic          = user32.NewProc("IsIconic")
	pIsWindowVisible   = user32.NewProc("IsWindowVisible")
	pGetWindowTextLen  = user32.NewProc("GetWindowTextLengthW")
	pMonitorFromPoint  = user32.NewProc("MonitorFromPoint")
	pMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	pGetDC             = user32.NewProc("GetDC")
	pReleaseDC         = user32.NewProc("ReleaseDC")
	pLoadImage         = user32.NewProc("LoadImageW")
	pLoadCursor        = user32.NewProc("LoadCursorW")
	pGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	pCreatePopupMenu   = user32.NewProc("CreatePopupMenu")
	pAppendMenu        = user32.NewProc("AppendMenuW")
	pTrackPopupMenu    = user32.NewProc("TrackPopupMenu")
	pDestroyMenu       = user32.NewProc("DestroyMenu")
	pRegisterWinMsg    = user32.NewProc("RegisterWindowMessageW")
	pFindWindowEx      = user32.NewProc("FindWindowExW")
	pGetWindowPID      = user32.NewProc("GetWindowThreadProcessId")
	pSetDpiCtx         = user32.NewProc("SetProcessDpiAwarenessContext")

	pGetWindowText    = user32.NewProc("GetWindowTextW")
	pSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	pSetFocus         = user32.NewProc("SetFocus")
	pGetKeyState      = user32.NewProc("GetKeyState")
	pGetAsyncKey      = user32.NewProc("GetAsyncKeyState")
	pMapKey           = user32.NewProc("MapVirtualKeyW")
	pSetCursor        = user32.NewProc("SetCursor")
	pSetCursorPos     = user32.NewProc("SetCursorPos")
	pWindowFromPoint  = user32.NewProc("WindowFromPoint")
	pSendInput        = user32.NewProc("SendInput")
	pOpenClipboard    = user32.NewProc("OpenClipboard")
	pCloseClipboard   = user32.NewProc("CloseClipboard")
	pEmptyClipboard   = user32.NewProc("EmptyClipboard")
	pGetClipData      = user32.NewProc("GetClipboardData")
	pSetClipData      = user32.NewProc("SetClipboardData")
	pEnumClipFormats  = user32.NewProc("EnumClipboardFormats")
	pClipFormatName   = user32.NewProc("GetClipboardFormatNameW")
	pGetAUMID         = kernel32.NewProc("GetApplicationUserModelId")
	pPeekPipe         = kernel32.NewProc("PeekNamedPipe")
	pLocalFree        = kernel32.NewProc("LocalFree")
	pProtect          = crypt32.NewProc("CryptProtectData")
	pUnprotect        = crypt32.NewProc("CryptUnprotectData")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalFree       = kernel32.NewProc("GlobalFree")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pGlobalSize       = kernel32.NewProc("GlobalSize")
	pSysAllocLen      = oleaut32.NewProc("SysAllocStringLen")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")

	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex     = kernel32.NewProc("CreateMutexW")
	pCreateEvent     = kernel32.NewProc("CreateEventW")
	pSetEvent        = kernel32.NewProc("SetEvent")
	pOpenProcess     = kernel32.NewProc("OpenProcess")
	pCloseHandle     = kernel32.NewProc("CloseHandle")
	pQueryImageName  = kernel32.NewProc("QueryFullProcessImageNameW")
	pGetProcAddress  = kernel32.NewProc("GetProcAddress")
	pMoveFileEx      = kernel32.NewProc("MoveFileExW")
	pGetPowerStatus  = kernel32.NewProc("GetSystemPowerStatus")

	pShellExecute   = shell32.NewProc("ShellExecuteW")
	pShellExecuteEx = shell32.NewProc("ShellExecuteExW")
	pShellNotify    = shell32.NewProc("Shell_NotifyIconW")
	pGetDpiForMon   = shcore.NewProc("GetDpiForMonitor")
	pStreamOverRAS  = shcore.NewProc("CreateStreamOverRandomAccessStream")
	pDwmFlush       = dwmapi.NewProc("DwmFlush")
	pDwmGetAttr     = dwmapi.NewProc("DwmGetWindowAttribute")
	pPlaySound      = winmm.NewProc("PlaySoundW")

	pRegSet   = advapi32.NewProc("RegSetKeyValueW")
	pRegDel   = advapi32.NewProc("RegDeleteKeyValueW")
	pRegGet   = advapi32.NewProc("RegGetValueW")
	pRegOpen  = advapi32.NewProc("RegOpenKeyExW")
	pRegEnum  = advapi32.NewProc("RegEnumKeyExW")
	pRegClose = advapi32.NewProc("RegCloseKey")

	pRoInitialize   = combase.NewProc("RoInitialize")
	pRoFactory      = combase.NewProc("RoGetActivationFactory")
	pCreateStr      = combase.NewProc("WindowsCreateString")
	pDeleteStr      = combase.NewProc("WindowsDeleteString")
	pStrBuffer      = combase.NewProc("WindowsGetStringRawBuffer")
	pCoInitializeEx = ole32.NewProc("CoInitializeEx")
	pCoUninitialize = ole32.NewProc("CoUninitialize")
	pCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")
	pCoCreate       = ole32.NewProc("CoCreateInstance")
	pSysStringLen   = oleaut32.NewProc("SysStringLen")
	pSysFreeString  = oleaut32.NewProc("SysFreeString")
)

func u16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

// --- COM ---

type hr uint32

func (h hr) ok() bool      { return int32(h) >= 0 }
func (h hr) Error() string { return fmt.Sprintf("0x%08X", uint32(h)) }

// com wywołuje metodę nr i z tablicy interfejsu.
//
//go:uintptrescapes
func com(obj uintptr, i int, args ...uintptr) hr {
	if obj == 0 {
		return 0x80004003
	}
	vt := *(*uintptr)(ptr(obj))
	fn := *(*uintptr)(ptr(vt + uintptr(i)*unsafe.Sizeof(obj)))
	a := make([]uintptr, 0, 8)
	a = append(append(a, obj), args...)
	r, _, _ := syscall.SyscallN(fn, a...)
	return hr(r)
}

// ptr zamienia adres z systemu na wskaźnik (pamięć spoza zarządzania Go).
func ptr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func release(o uintptr) {
	if o != 0 {
		com(o, 2)
	}
}

func query(o uintptr, iid *guid) (uintptr, hr) {
	var out uintptr
	h := com(o, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, h
}

// get wywołuje metodę zwracającą obiekt.
func get(o uintptr, i int) uintptr {
	var out uintptr
	if !com(o, i, uintptr(unsafe.Pointer(&out))).ok() {
		return 0
	}
	return out
}

func getInt64(o uintptr, i int) int64 {
	var v int64
	com(o, i, uintptr(unsafe.Pointer(&v)))
	return v
}

func getInt32(o uintptr, i int) int32 {
	var v int32
	com(o, i, uintptr(unsafe.Pointer(&v)))
	return v
}

func getBool(o uintptr, i int) bool {
	var v uint32 // zapisywany jest 1 bajt
	com(o, i, uintptr(unsafe.Pointer(&v)))
	return v&0xFF != 0
}

func wide(p uintptr, n int) string {
	if p == 0 || n <= 0 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(ptr(p)), n))
}

func newHS(s string) uintptr {
	w, _ := syscall.UTF16FromString(s)
	var h uintptr
	pCreateStr.Call(uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&h)))
	return h
}

func getHS(o uintptr, i int) string {
	h := get(o, i)
	if h == 0 {
		return ""
	}
	var n uint32
	p, _, _ := pStrBuffer.Call(h, uintptr(unsafe.Pointer(&n)))
	s := wide(p, int(n))
	pDeleteStr.Call(h)
	return s
}

func getBSTR(o uintptr, i int) string {
	b := get(o, i)
	if b == 0 {
		return ""
	}
	n, _, _ := pSysStringLen.Call(b)
	s := wide(b, int(n))
	pSysFreeString.Call(b)
	return s
}

func factory(class string, iid *guid) (uintptr, hr) {
	h := newHS(class)
	defer pDeleteStr.Call(h)
	var out uintptr
	r, _, _ := pRoFactory.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, hr(r)
}

var iidAsyncInfo = guid{0x36, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
var iidStream = guid{0x0C, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

// await czeka na zakończenie operacji asynchronicznej WinRT.
func await(op uintptr, limit time.Duration) hr {
	if op == 0 {
		return 0x80004003
	}
	info, h := query(op, &iidAsyncInfo)
	if !h.ok() {
		return h
	}
	defer release(info)
	end := time.Now().Add(limit)
	nap := time.Millisecond
	for {
		switch getInt32(info, 7) {
		case 1:
			return 0
		case 2:
			return 0x80004004
		case 3:
			if e := hr(uint32(getInt32(info, 8))); !e.ok() {
				return e
			}
			return 0x80004005
		}
		if time.Now().After(end) {
			com(info, 9)
			return 0x800705B4
		}
		time.Sleep(nap)
		nap = min(nap*2, 15*time.Millisecond)
	}
}

// awaitObj czeka i zwraca wynik (GetResults = metoda 8).
func awaitObj(op uintptr, limit time.Duration) (uintptr, hr) {
	defer release(op)
	if h := await(op, limit); !h.ok() {
		return 0, h
	}
	var out uintptr
	h := com(op, 8, uintptr(unsafe.Pointer(&out)))
	return out, h
}

// readStream czyta cały IRandomAccessStreamReference.
func readStream(ref uintptr) []byte {
	if ref == 0 {
		return nil
	}
	st, h := awaitObj(get(ref, IRandomAccessStreamReference_OpenReadAsync), 2*time.Second)
	if !h.ok() || st == 0 {
		return nil
	}
	defer release(st)
	var is uintptr
	r, _, _ := pStreamOverRAS.Call(st, uintptr(unsafe.Pointer(&iidStream)), uintptr(unsafe.Pointer(&is)))
	if !hr(r).ok() || is == 0 {
		return nil
	}
	defer release(is)
	var out []byte
	buf := make([]byte, 64<<10)
	for len(out) < 24<<20 {
		var n uint32
		h := com(is, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)))
		if !h.ok() || n == 0 {
			break
		}
		out = append(out, buf[:n]...)
	}
	return out
}

// --- pliki programu ---

func dataDir() string {
	d := filepath.Join(os.Getenv("APPDATA"), appName)
	os.MkdirAll(d, 0o755)
	return d
}

var (
	logMu   sync.Mutex
	logSeen = map[string]bool{}
)

// logf zapisuje zdarzenie techniczne (bez treści powiadomień), każde tylko raz.
func logf(f string, a ...any) {
	s := fmt.Sprintf(f, a...)
	logMu.Lock()
	defer logMu.Unlock()
	if logSeen[s] || len(logSeen) > 300 {
		return
	}
	logSeen[s] = true
	w, err := os.OpenFile(filepath.Join(dataDir(), "log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "%s  %s\r\n", time.Now().Format("2006-01-02 15:04:05"), s)
	w.Close()
}

func exeOf(hwnd uintptr) string {
	var pid uint32
	pGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return exeOfPID(pid)
}

func exeOfPID(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 520)
	n := uint32(len(buf))
	if r, _, _ := pQueryImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:n])))
}

// aumidOfPID zwraca identyfikator aplikacji ze Sklepu (albo pusty tekst).
func aumidOfPID(pid uint32) string {
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 260)
	n := uint32(len(buf))
	if r, _, _ := pGetAUMID.Call(h, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 || n > 260 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func windowText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := pGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func className(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := pGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func cloaked(hwnd uintptr) bool {
	var v uint32
	pDwmGetAttr.Call(hwnd, 14, uintptr(unsafe.Pointer(&v)), 4)
	return v != 0
}
