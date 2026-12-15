package winapi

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

	"wyspa/internal/version"
)

type GUID struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

type Point struct{ X, Y int32 }
type Rect struct{ L, T, R, B int32 }

func dll(name string) *syscall.LazyDLL {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return syscall.NewLazyDLL(root + `\System32\` + name)
}

var (
	User32   = dll("user32.dll")
	Gdi32    = dll("gdi32.dll")
	kernel32 = dll("kernel32.dll")
	shell32  = dll("shell32.dll")
	shcore   = dll("shcore.dll")
	Dwmapi   = dll("dwmapi.dll")
	winmm    = dll("winmm.dll")
	advapi32 = dll("advapi32.dll")
	combase  = dll("combase.dll")
	ole32    = dll("ole32.dll")
	oleaut32 = dll("oleaut32.dll")
	Uxtheme  = dll("uxtheme.dll")
	crypt32  = dll("crypt32.dll")
	comdlg32 = dll("comdlg32.dll")
	pdh      = dll("pdh.dll")

	PPdhOpenQuery     = pdh.NewProc("PdhOpenQueryW")
	PPdhAddCounter    = pdh.NewProc("PdhAddEnglishCounterW")
	PPdhCollect       = pdh.NewProc("PdhCollectQueryData")
	PPdhValue         = pdh.NewProc("PdhGetFormattedCounterValue")
	PPdhArray         = pdh.NewProc("PdhGetFormattedCounterArrayW")
	PPdhCloseQuery    = pdh.NewProc("PdhCloseQuery")
	PGlobalMemStatus  = kernel32.NewProc("GlobalMemoryStatusEx")
	PGetTickCount64   = kernel32.NewProc("GetTickCount64")
	PGetLogicalDrives = kernel32.NewProc("GetLogicalDriveStringsW")
	PGetDriveType     = kernel32.NewProc("GetDriveTypeW")
	PGetDiskFreeSpace = kernel32.NewProc("GetDiskFreeSpaceExW")
	PGetLastInput     = User32.NewProc("GetLastInputInfo")

	PGetOpenFileName = comdlg32.NewProc("GetOpenFileNameW")
	PGetSaveFileName = comdlg32.NewProc("GetSaveFileNameW")
	PScreenToClient  = User32.NewProc("ScreenToClient")
	PSHCreateItem    = shell32.NewProc("SHCreateItemFromParsingName")
	PSHDoDragDrop    = shell32.NewProc("SHDoDragDrop")
	POleInitialize   = ole32.NewProc("OleInitialize")
	PGetDIBits       = Gdi32.NewProc("GetDIBits")
	PGetObject       = Gdi32.NewProc("GetObjectW")
	PSysMetricsDpi   = User32.NewProc("GetSystemMetricsForDpi")

	PRegisterClassEx   = User32.NewProc("RegisterClassExW")
	PCreateWindowEx    = User32.NewProc("CreateWindowExW")
	PDefWindowProc     = User32.NewProc("DefWindowProcW")
	PPeekMessage       = User32.NewProc("PeekMessageW")
	PTranslateMessage  = User32.NewProc("TranslateMessage")
	PDispatchMessage   = User32.NewProc("DispatchMessageW")
	PPostMessage       = User32.NewProc("PostMessageW")
	PPostQuit          = User32.NewProc("PostQuitMessage")
	PMsgWait           = User32.NewProc("MsgWaitForMultipleObjectsEx")
	PUpdateLayered     = User32.NewProc("UpdateLayeredWindow")
	PShowWindow        = User32.NewProc("ShowWindow")
	PSetWindowPos      = User32.NewProc("SetWindowPos")
	PGetCursorPos      = User32.NewProc("GetCursorPos")
	PSetCapture        = User32.NewProc("SetCapture")
	PReleaseCapture    = User32.NewProc("ReleaseCapture")
	PGetForeground     = User32.NewProc("GetForegroundWindow")
	PSetForeground     = User32.NewProc("SetForegroundWindow")
	pGetClassName      = User32.NewProc("GetClassNameW")
	PGetWindowRect     = User32.NewProc("GetWindowRect")
	PGetWindowLong     = User32.NewProc("GetWindowLongW")
	PIsZoomed          = User32.NewProc("IsZoomed")
	PIsIconic          = User32.NewProc("IsIconic")
	PIsWindowVisible   = User32.NewProc("IsWindowVisible")
	PGetWindowTextLen  = User32.NewProc("GetWindowTextLengthW")
	PMonitorFromPoint  = User32.NewProc("MonitorFromPoint")
	PMonitorFromWindow = User32.NewProc("MonitorFromWindow")
	PGetMonitorInfo    = User32.NewProc("GetMonitorInfoW")
	PGetDC             = User32.NewProc("GetDC")
	PReleaseDC         = User32.NewProc("ReleaseDC")
	PLoadImage         = User32.NewProc("LoadImageW")
	PLoadCursor        = User32.NewProc("LoadCursorW")
	PGetSystemMetrics  = User32.NewProc("GetSystemMetrics")
	PCreatePopupMenu   = User32.NewProc("CreatePopupMenu")
	PAppendMenu        = User32.NewProc("AppendMenuW")
	PTrackPopupMenu    = User32.NewProc("TrackPopupMenu")
	PDestroyMenu       = User32.NewProc("DestroyMenu")
	PRegisterWinMsg    = User32.NewProc("RegisterWindowMessageW")
	PFindWindowEx      = User32.NewProc("FindWindowExW")
	PGetWindowPID      = User32.NewProc("GetWindowThreadProcessId")
	PSetDpiCtx         = User32.NewProc("SetProcessDpiAwarenessContext")

	pGetWindowText    = User32.NewProc("GetWindowTextW")
	PSetWindowLongPtr = User32.NewProc("SetWindowLongPtrW")
	PSetFocus         = User32.NewProc("SetFocus")
	PGetKeyState      = User32.NewProc("GetKeyState")
	PGetAsyncKey      = User32.NewProc("GetAsyncKeyState")
	PMapKey           = User32.NewProc("MapVirtualKeyW")
	PSetCursor        = User32.NewProc("SetCursor")
	PSetCursorPos     = User32.NewProc("SetCursorPos")
	PWindowFromPoint  = User32.NewProc("WindowFromPoint")
	PSendInput        = User32.NewProc("SendInput")
	POpenClipboard    = User32.NewProc("OpenClipboard")
	PCloseClipboard   = User32.NewProc("CloseClipboard")
	PEmptyClipboard   = User32.NewProc("EmptyClipboard")
	PGetClipData      = User32.NewProc("GetClipboardData")
	PSetClipData      = User32.NewProc("SetClipboardData")
	PEnumClipFormats  = User32.NewProc("EnumClipboardFormats")
	PClipFormatName   = User32.NewProc("GetClipboardFormatNameW")
	PClipSeq          = User32.NewProc("GetClipboardSequenceNumber")
	PClipAvailable    = User32.NewProc("IsClipboardFormatAvailable")
	PClipRegister     = User32.NewProc("RegisterClipboardFormatW")
	pGetAUMID         = kernel32.NewProc("GetApplicationUserModelId")
	PPeekPipe         = kernel32.NewProc("PeekNamedPipe")
	PLocalFree        = kernel32.NewProc("LocalFree")
	PProtect          = crypt32.NewProc("CryptProtectData")
	PUnprotect        = crypt32.NewProc("CryptUnprotectData")
	PGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	PGlobalFree       = kernel32.NewProc("GlobalFree")
	PGlobalLock       = kernel32.NewProc("GlobalLock")
	PGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	PGlobalSize       = kernel32.NewProc("GlobalSize")
	PSysAllocLen      = oleaut32.NewProc("SysAllocStringLen")

	PCreateCompatibleDC = Gdi32.NewProc("CreateCompatibleDC")
	PCreateDIBSection   = Gdi32.NewProc("CreateDIBSection")
	PSelectObject       = Gdi32.NewProc("SelectObject")
	PDeleteObject       = Gdi32.NewProc("DeleteObject")

	PGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	PCreateMutex     = kernel32.NewProc("CreateMutexW")
	PCreateEvent     = kernel32.NewProc("CreateEventW")
	PSetEvent        = kernel32.NewProc("SetEvent")
	pOpenProcess     = kernel32.NewProc("OpenProcess")
	PCloseHandle     = kernel32.NewProc("CloseHandle")
	pQueryImageName  = kernel32.NewProc("QueryFullProcessImageNameW")
	PGetProcAddress  = kernel32.NewProc("GetProcAddress")
	PMoveFileEx      = kernel32.NewProc("MoveFileExW")
	PGetPowerStatus  = kernel32.NewProc("GetSystemPowerStatus")

	PShellExecute    = shell32.NewProc("ShellExecuteW")
	PShellExecuteEx  = shell32.NewProc("ShellExecuteExW")
	PShellNotify     = shell32.NewProc("Shell_NotifyIconW")
	PDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	PDragQueryFile   = shell32.NewProc("DragQueryFileW")
	PDragFinish      = shell32.NewProc("DragFinish")
	PChangeMsgFilter = User32.NewProc("ChangeWindowMessageFilterEx")
	PGetDpiForMon    = shcore.NewProc("GetDpiForMonitor")
	pStreamOverRAS   = shcore.NewProc("CreateStreamOverRandomAccessStream")
	PDwmFlush        = Dwmapi.NewProc("DwmFlush")
	pDwmGetAttr      = Dwmapi.NewProc("DwmGetWindowAttribute")
	PPlaySound       = winmm.NewProc("PlaySoundW")

	PRegSet   = advapi32.NewProc("RegSetKeyValueW")
	PRegDel   = advapi32.NewProc("RegDeleteKeyValueW")
	PRegGet   = advapi32.NewProc("RegGetValueW")
	PRegOpen  = advapi32.NewProc("RegOpenKeyExW")
	PRegEnum  = advapi32.NewProc("RegEnumKeyExW")
	PRegClose = advapi32.NewProc("RegCloseKey")

	PRoInitialize   = combase.NewProc("RoInitialize")
	pRoFactory      = combase.NewProc("RoGetActivationFactory")
	pCreateStr      = combase.NewProc("WindowsCreateString")
	PDeleteStr      = combase.NewProc("WindowsDeleteString")
	pStrBuffer      = combase.NewProc("WindowsGetStringRawBuffer")
	PCoInitializeEx = ole32.NewProc("CoInitializeEx")
	PCoUninitialize = ole32.NewProc("CoUninitialize")
	PCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")
	PCoCreate       = ole32.NewProc("CoCreateInstance")
	pSysStringLen   = oleaut32.NewProc("SysStringLen")
	PSysFreeString  = oleaut32.NewProc("SysFreeString")
)

func U16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

// --- COM ---

type HR uint32

func (h HR) Ok() bool      { return int32(h) >= 0 }
func (h HR) Error() string { return fmt.Sprintf("0x%08X", uint32(h)) }

// com wywołuje metodę nr i z tablicy interfejsu.
//
//go:uintptrescapes
func Com(obj uintptr, i int, args ...uintptr) HR {
	if obj == 0 {
		return 0x80004003
	}
	vt := *(*uintptr)(Ptr(obj))
	fn := *(*uintptr)(Ptr(vt + uintptr(i)*unsafe.Sizeof(obj)))
	a := make([]uintptr, 0, 8)
	a = append(append(a, obj), args...)
	r, _, _ := syscall.SyscallN(fn, a...)
	return HR(r)
}

// ptr zamienia adres z systemu na wskaźnik (pamięć spoza zarządzania Go).
func Ptr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func Release(o uintptr) {
	if o != 0 {
		Com(o, 2)
	}
}

func Query(o uintptr, iid *GUID) (uintptr, HR) {
	var out uintptr
	h := Com(o, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, h
}

// get wywołuje metodę zwracającą obiekt.
func Get(o uintptr, i int) uintptr {
	var out uintptr
	if !Com(o, i, uintptr(unsafe.Pointer(&out))).Ok() {
		return 0
	}
	return out
}

func GetInt64(o uintptr, i int) int64 {
	var v int64
	Com(o, i, uintptr(unsafe.Pointer(&v)))
	return v
}

func GetInt32(o uintptr, i int) int32 {
	var v int32
	Com(o, i, uintptr(unsafe.Pointer(&v)))
	return v
}

func GetBool(o uintptr, i int) bool {
	var v uint32 // zapisywany jest 1 bajt
	Com(o, i, uintptr(unsafe.Pointer(&v)))
	return v&0xFF != 0
}

func wide(p uintptr, n int) string {
	if p == 0 || n <= 0 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(Ptr(p)), n))
}

func NewHS(s string) uintptr {
	w, _ := syscall.UTF16FromString(s)
	var h uintptr
	pCreateStr.Call(uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&h)))
	return h
}

func GetHS(o uintptr, i int) string {
	h := Get(o, i)
	if h == 0 {
		return ""
	}
	var n uint32
	p, _, _ := pStrBuffer.Call(h, uintptr(unsafe.Pointer(&n)))
	s := wide(p, int(n))
	PDeleteStr.Call(h)
	return s
}

func GetBSTR(o uintptr, i int) string {
	b := Get(o, i)
	if b == 0 {
		return ""
	}
	n, _, _ := pSysStringLen.Call(b)
	s := wide(b, int(n))
	PSysFreeString.Call(b)
	return s
}

func Factory(class string, iid *GUID) (uintptr, HR) {
	h := NewHS(class)
	defer PDeleteStr.Call(h)
	var out uintptr
	r, _, _ := pRoFactory.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, HR(r)
}

var iidAsyncInfo = GUID{0x36, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
var iidStream = GUID{0x0C, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

// await czeka na zakończenie operacji asynchronicznej WinRT.
func Await(op uintptr, limit time.Duration) HR {
	if op == 0 {
		return 0x80004003
	}
	info, h := Query(op, &iidAsyncInfo)
	if !h.Ok() {
		return h
	}
	defer Release(info)
	end := time.Now().Add(limit)
	nap := time.Millisecond
	for {
		switch GetInt32(info, 7) {
		case 1:
			return 0
		case 2:
			return 0x80004004
		case 3:
			if e := HR(uint32(GetInt32(info, 8))); !e.Ok() {
				return e
			}
			return 0x80004005
		}
		if time.Now().After(end) {
			Com(info, 9)
			return 0x800705B4
		}
		time.Sleep(nap)
		nap = min(nap*2, 15*time.Millisecond)
	}
}

// awaitObj czeka i zwraca wynik (GetResults = metoda 8).
func AwaitObj(op uintptr, limit time.Duration) (uintptr, HR) {
	defer Release(op)
	if h := Await(op, limit); !h.Ok() {
		return 0, h
	}
	var out uintptr
	h := Com(op, 8, uintptr(unsafe.Pointer(&out)))
	return out, h
}

// readStream czyta cały IRandomAccessStreamReference.
func ReadStream(ref uintptr) []byte {
	if ref == 0 {
		return nil
	}
	st, h := AwaitObj(Get(ref, IRandomAccessStreamReference_OpenReadAsync), 2*time.Second)
	if !h.Ok() || st == 0 {
		return nil
	}
	defer Release(st)
	var is uintptr
	r, _, _ := pStreamOverRAS.Call(st, uintptr(unsafe.Pointer(&iidStream)), uintptr(unsafe.Pointer(&is)))
	if !HR(r).Ok() || is == 0 {
		return nil
	}
	defer Release(is)
	var out []byte
	buf := make([]byte, 64<<10)
	for len(out) < 24<<20 {
		var n uint32
		h := Com(is, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)))
		if !h.Ok() || n == 0 {
			break
		}
		out = append(out, buf[:n]...)
	}
	return out
}

// --- pliki programu ---

func DataDir() string {
	d := filepath.Join(os.Getenv("APPDATA"), version.Name)
	os.MkdirAll(d, 0o755)
	return d
}

var (
	logMu   sync.Mutex
	logSeen = map[string]bool{}
)

// logf zapisuje zdarzenie techniczne (bez treści powiadomień), każde tylko raz.
func Logf(f string, a ...any) {
	s := fmt.Sprintf(f, a...)
	logMu.Lock()
	defer logMu.Unlock()
	if logSeen[s] || len(logSeen) > 300 {
		return
	}
	logSeen[s] = true
	w, err := os.OpenFile(filepath.Join(DataDir(), "log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "%s  %s\r\n", time.Now().Format("2006-01-02 15:04:05"), s)
	w.Close()
}

func ExeOf(hwnd uintptr) string {
	var pid uint32
	PGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return ExeOfPID(pid)
}

func ExeOfPID(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer PCloseHandle.Call(h)
	buf := make([]uint16, 520)
	n := uint32(len(buf))
	if r, _, _ := pQueryImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:n])))
}

// aumidOfPID zwraca identyfikator aplikacji ze Sklepu (albo pusty tekst).
func AumidOfPID(pid uint32) string {
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer PCloseHandle.Call(h)
	buf := make([]uint16, 260)
	n := uint32(len(buf))
	if r, _, _ := pGetAUMID.Call(h, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 || n > 260 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func WindowText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := pGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func ClassName(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := pGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func Cloaked(hwnd uintptr) bool {
	var v uint32
	pDwmGetAttr.Call(hwnd, 14, uintptr(unsafe.Pointer(&v)), 4)
	return v != 0
}
