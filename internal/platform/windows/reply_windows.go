package windows

// Odpisywanie na wiadomości: najpierw przez pole w dymku Windows, a gdy go nie ma,
// przez okno komunikatora. Wiadomość jest wysyłana sama tylko wtedy, gdy wiadomo,
// że otwarta jest właściwa rozmowa, a w polu jest dokładnie wpisany tekst.

import (
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var lastFg atomic.Uintptr // okno, w którym pracował użytkownik

type talk struct {
	hwnd  uintptr
	prev  uintptr
	shown bool   // okno komunikatora było widoczne przed odpisywaniem
	exact bool   // rozmowę otworzyło samo powiadomienie
	place string // miejsce z tytułu okna zaraz po otwarciu rozmowy
}

func sameApp(pid uint32, app string) bool {
	exe := strings.TrimSuffix(winapi.ExeOfPID(pid), ".exe")
	tok := widget.AppToken(app)
	if exe == "" || tok == "" {
		return false
	}
	if exe == tok {
		return true
	}
	if i := strings.IndexByte(app, '!'); i > 0 {
		id := winapi.AumidOfPID(pid)
		return len(id) > i && strings.EqualFold(id[:i], app[:i])
	}
	return len(tok) >= 5 && len(exe) >= 5 && (strings.Contains(exe, tok) || strings.Contains(tok, exe))
}

// findWindow szuka głównego okna aplikacji.
func findWindow(app string) uintptr {
	var found, small uintptr
	core := winapi.U16("Windows.UI.Core.CoreWindow")
	enumCallback(func(w uintptr) bool {
		v, _, _ := winapi.PIsWindowVisible.Call(w)
		n, _, _ := winapi.PGetWindowTextLen.Call(w)
		if v == 0 || n == 0 || w == A.hwnd || winapi.Cloaked(w) {
			return true
		}
		h := w
		if winapi.ClassName(w) == "ApplicationFrameWindow" {
			if c, _, _ := winapi.PFindWindowEx.Call(w, 0, uintptr(unsafe.Pointer(core)), 0); c != 0 {
				h = c
			}
		}
		var pid uint32
		winapi.PGetWindowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if !sameApp(pid, app) {
			return true
		}
		var r winapi.Rect
		winapi.PGetWindowRect.Call(w, uintptr(unsafe.Pointer(&r)))
		if z, _, _ := winapi.PIsIconic.Call(w); z == 0 && (r.R-r.L < 200 || r.B-r.T < 80) {
			small = w
			return true
		}
		found = w
		return false
	})()
	if found == 0 {
		return small
	}
	return found
}

func bringUp(w uintptr) bool {
	if z, _, _ := winapi.PIsIconic.Call(w); z != 0 {
		winapi.PShowWindow.Call(w, 9)
	}
	winapi.PSetForeground.Call(w)
	for i := 0; i < 60; i++ {
		if f, _, _ := winapi.PGetForeground.Call(); f == w {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return false
}

func shownWindow(app string) bool {
	w := findWindow(app)
	if w == 0 {
		return false
	}
	z, _, _ := winapi.PIsIconic.Call(w)
	return z == 0
}

// hiddenTitle zwraca tytuł okna aplikacji, także schowanego do zasobnika.
func hiddenTitle(app string) string {
	if w := findWindow(app); w != 0 {
		return winapi.WindowText(w)
	}
	t := ""
	enumCallback(func(w uintptr) bool {
		var pid uint32
		winapi.PGetWindowPID.Call(w, uintptr(unsafe.Pointer(&pid)))
		if winapi.ClassName(w) == "Chrome_WidgetWin_1" && sameApp(pid, app) {
			if s := winapi.WindowText(w); len(widget.TitleParts(s)) > 0 {
				t = s
				return false
			}
		}
		return true
	})()
	return t
}

// openTalk wykonuje open i czeka, aż komunikator znajdzie się na wierzchu.
func openTalk(app, note string, open func() bool) *talk {
	t := &talk{prev: lastFg.Load(), shown: shownWindow(app)}
	before := widget.Place(hiddenTitle(app))
	w0, _, _ := winapi.PGetForeground.Call()
	if !open() {
		return nil
	}
	for i := 0; i < 100 && t.hwnd == 0; i++ {
		f, _, _ := winapi.PGetForeground.Call()
		if f != 0 && f != A.hwnd {
			var pid uint32
			winapi.PGetWindowPID.Call(f, uintptr(unsafe.Pointer(&pid)))
			if sameApp(pid, app) {
				t.hwnd = f
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if t.hwnd == 0 {
		return nil
	}
	if !isDiscord(app) {
		time.Sleep(450 * time.Millisecond)
		t.exact, t.place = true, widget.Place(winapi.WindowText(t.hwnd))
		return t
	}
	// dowodem przejścia jest zmiana miejsca w tytule okna zaraz po kliknięciu dymka
	for i := 0; i < 60; i++ {
		t.place = widget.Place(winapi.WindowText(t.hwnd))
		if before != "" && t.place != "" && t.place != before {
			time.Sleep(350 * time.Millisecond)
			t.place = widget.Place(winapi.WindowText(t.hwnd))
			t.exact = widget.SameTalk(note, winapi.WindowText(t.hwnd), true)
			return t
		}
		time.Sleep(25 * time.Millisecond)
	}
	// tytuł się nie zmienił: kliknięcie dymka wyniosło Discorda na wierzch, a rozmowa była już otwarta
	t.exact = before != "" && w0 != t.hwnd && widget.SameTalk(note, winapi.WindowText(t.hwnd), true)
	return t
}

// putBack chowa komunikator i oddaje miejsce poprzedniemu oknu.
func (t *talk) putBack() {
	if t.prev == t.hwnd {
		return
	}
	if !t.shown {
		winapi.PShowWindow.Call(t.hwnd, 6)
	}
	if t.prev != 0 {
		winapi.PSetForeground.Call(t.prev)
	}
	// komunikator zostawiony na wierzchu uznałby, że czytasz, i nie wysyłałby powiadomień
	time.Sleep(150 * time.Millisecond)
	if isFront(t.hwnd) {
		winapi.PShowWindow.Call(t.hwnd, 6)
	}
}

// activateToast klika dymek: najpierw przez automatyzację, a gdy dymek jej nie obsługuje, myszą.
func activateToast(v *toastView) bool {
	if v == nil || v.el == 0 {
		return false
	}
	if invoke(v.el) {
		return true
	}
	r := elemRect(v.el)
	if r.R-r.L < 120 || r.B-r.T < 40 {
		return false
	}
	x, y := r.L+(r.R-r.L)*45/100, r.T+(r.B-r.T)/2
	w, _, _ := winapi.PWindowFromPoint.Call(uintptr(uint32(x)) | uintptr(uint32(y))<<32)
	if w == 0 || winapi.ExeOf(w) != "shellexperiencehost.exe" {
		return false
	}
	winapi.Logf("toasts: clicking with the mouse")
	clickAt(x, y)
	return true
}

func isDiscord(app string) bool { return strings.HasPrefix(widget.AppToken(app), "discord") }

func isFront(w uintptr) bool {
	f, _, _ := winapi.PGetForeground.Call()
	return f == w
}

var switcherOK bool // szybki przełącznik Discorda już raz zadziałał

// discordGoto przechodzi do rozmowy szybkim przełącznikiem (Ctrl+K).
// Enter pada dopiero po sprawdzeniu, że tekst trafia do przełącznika, a nie do pola wiadomości.
func discordGoto(w uintptr, note string) bool {
	ms := func(n int) { time.Sleep(time.Duration(n) * time.Millisecond) }
	ask := func(q string) bool { // otwiera przełącznik i wkleja zapytanie
		press('K', true)
		ms(280)
		if !isFront(w) || !clipSet(q) {
			return false
		}
		press('V', true)
		ms(140)
		return true
	}
	before := winapi.WindowText(w)
	for _, q := range widget.TalkQueries(note) {
		if !switcherOK {
			// próba: po zamknięciu przełącznika zapytania nie może być w polu wiadomości
			if !ask(q) {
				return false
			}
			if strings.TrimSpace(readField()) != strings.TrimSpace(q) {
				winapi.Logf("discord: text not visible in the switcher")
			}
			press(0x1B, false)
			ms(260)
			if !isFront(w) {
				return false
			}
			left := strings.TrimSpace(readField())
			press(0x27, false) // zdejmij zaznaczenie, bo zmienia działanie Ctrl+K
			ms(40)
			if len(left) < 4000 && strings.HasSuffix(left, strings.TrimSpace(q)) {
				press('Z', true) // zapytanie wpadło do pola wiadomości: cofnij i nie ryzykuj
				winapi.Logf("discord: the switcher did not open")
				return false
			}
			switcherOK = true
		}
		if !ask(q) {
			return false
		}
		ms(450) // wyniki wyszukiwania
		if !isFront(w) {
			return false
		}
		press(0x0D, false)
		for i := 0; i < 25; i++ {
			ms(80)
			if widget.SameTalk(note, winapi.WindowText(w), true) {
				ms(250)
				return true
			}
		}
		winapi.Logf("discord: window title after switching %s", widget.Shape(winapi.WindowText(w)))
		press(0x1B, false) // gdyby przełącznik został otwarty bez wyników
		ms(200)
	}
	// nie ma potwierdzenia: uznaj przejście, gdy rozmowa się zmieniła albo tytuł nic nie mówi
	now := winapi.WindowText(w)
	return now != before || len(widget.TitleParts(now)) == 0
}

func sendReply(ui, all uintptr, v *toastView, t *talk, q toastReq) (bool, string) {
	copied := widget.Tr(" Your text is on the clipboard: paste it with Ctrl+V.")
	keep := func(msg string) (bool, string) {
		clipSet(q.text)
		return false, msg + copied
	}
	if !keysUp() {
		return keep(widget.Tr("Couldn't send because a key was held down."))
	}
	// Windows używa tych samych elementów dla kolejnych dymków, więc pole odpowiedzi
	// bierzemy z dymka, który w tej chwili pokazuje tę wiadomość, nie z zapamiętanego
	native := false
	if v != nil && v.edit != 0 {
		if f := matchToast(scanToasts(ui, all), q.title, q.body); f != nil {
			native = f.edit != 0 && toastReply(ui, all, f, q.text)
			f.free()
		}
	}
	if native {
		if p := lastFg.Load(); p != 0 && isFront(A.hwnd) {
			winapi.PSetForeground.Call(p)
		}
		return true, ""
	}
	if q.app == "" {
		return keep(widget.Tr("This notification is gone, so it can't be replied to."))
	}
	body := strings.TrimSpace(q.text)
	if strings.HasPrefix(body, "/") {
		return keep(widget.Tr("Text starting with a slash is a command. Send it in the app."))
	}
	discord := isDiscord(q.app)
	// najpewniejsza droga: Discord sam podał kanał i sam go otwiera
	var ch *widget.DiscordChannel
	if q.channel != "" {
		if ch = selectChannel(q.channel); ch != nil {
			t = nil
		}
	}
	if t == nil && !discord {
		t = openTalk(q.app, q.title, func() bool { return centerOpen(ui, all, q.title) })
	}
	if t == nil {
		t = &talk{hwnd: findWindow(q.app), prev: lastFg.Load(), shown: shownWindow(q.app)}
		if t.hwnd == 0 {
			if !openApp(q.app) {
				return keep(widget.Tr("Couldn't open the chat app."))
			}
			for i := 0; i < 50 && t.hwnd == 0; i++ {
				time.Sleep(200 * time.Millisecond)
				t.hwnd = findWindow(q.app)
			}
			time.Sleep(900 * time.Millisecond)
		}
	}
	if t.hwnd == 0 || !bringUp(t.hwnd) {
		return keep(widget.Tr("Couldn't switch to the chat app."))
	}
	time.Sleep(220 * time.Millisecond)

	saved := clipSave()
	now := func() string { return widget.Place(winapi.WindowText(t.hwnd)) }
	sure, there := false, false
	switch {
	case ch != nil:
		for i := 0; i < 20 && !widget.ChannelShown(ch, winapi.WindowText(t.hwnd)); i++ {
			time.Sleep(60 * time.Millisecond)
		}
		time.Sleep(250 * time.Millisecond)
		sure, there = widget.ChannelShown(ch, winapi.WindowText(t.hwnd)), true
	case !discord:
		sure = widget.SameTalk(q.title, winapi.WindowText(t.hwnd), t.exact)
		there = sure || t.exact
	case t.exact && now() == t.place:
		sure, there = true, true
	case widget.OnServer(q.title): // nie wiadomo, który serwer: niczego nie zgaduj ani nie wklejaj
		return keep(widget.Tr("It's not certain which server this came from, so nothing was sent."))
	default: // rozmowa prywatna o tej nazwie: otwórz ją, ale wysyłkę zostaw użytkownikowi
		there = widget.SameTalk(q.title, winapi.WindowText(t.hwnd), true) || discordGoto(t.hwnd, q.title)
	}
	at := now()
	if !there {
		return keep(widget.Tr("Couldn't open this conversation, so nothing was sent."))
	}
	front := func() bool { return isFront(t.hwnd) }
	if !front() || !clipSet(body+" ") {
		return keep(widget.Tr("Couldn't paste your reply."))
	}
	press('V', true)
	time.Sleep(260 * time.Millisecond)
	if !front() {
		return keep(widget.Tr("The chat app lost focus, so nothing was sent."))
	}
	// w polu musi być dokładnie to, co wpisał użytkownik
	if got := readField(); !widget.SameText(body, got) {
		winapi.Logf("reply: unexpected field content (%d instead of %d characters)", len([]rune(got)), len([]rune(body)))
		if front() && got != "" {
			press(0x27, false)
			press('Z', true) // cofnij wklejenie, zostaw to, co było w polu
		}
		return keep(widget.Tr("The message box already has other text in it, so nothing was sent."))
	}
	press(0x27, false)
	time.Sleep(50 * time.Millisecond)
	if !sure {
		winapi.Logf("reply: conversation not confirmed, window title %s", widget.Shape(winapi.WindowText(t.hwnd)))
		clipRestore(saved)
		if discord && !dlinkOn.Load() {
			return false, widget.Tr("Your reply is pasted in the private chat. Check the person, then press Enter.")
		}
		return false, widget.Tr("Your reply is pasted in the chat. Check it's the right conversation, then press Enter.")
	}
	if now() != at {
		return keep(widget.Tr("The conversation changed, so nothing was sent."))
	}
	if !front() {
		return keep(widget.Tr("The chat app lost focus, so nothing was sent."))
	}
	press(0x0D, false)
	time.Sleep(300 * time.Millisecond)
	clipRestore(saved)
	t.putBack()
	return true, ""
}

func elemRect(el uintptr) winapi.Rect {
	var r winapi.Rect
	winapi.Com(el, winapi.IUIAutomationElement_CurrentBoundingRectangle, uintptr(unsafe.Pointer(&r)))
	return r
}

// toastReply wpisuje tekst w pole dymka i naciska przycisk obok niego.
func toastReply(ui, all uintptr, v *toastView, text string) bool {
	var p uintptr
	if !winapi.Com(v.edit, winapi.IUIAutomationElement_GetCurrentPatternAs, 10002, uintptr(unsafe.Pointer(&winapi.IID_IUIAutomationValuePattern)), uintptr(unsafe.Pointer(&p))).Ok() || p == 0 {
		return false
	}
	defer winapi.Release(p)
	w, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	b, _, _ := winapi.PSysAllocLen.Call(uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1))
	h := winapi.Com(p, winapi.IUIAutomationValuePattern_SetValue, b)
	winapi.PSysFreeString.Call(b)
	if !h.Ok() {
		return false
	}
	time.Sleep(150 * time.Millisecond)
	if winapi.GetBSTR(p, winapi.IUIAutomationValuePattern_CurrentValue) != text {
		return false
	}
	er := elemRect(v.edit)
	var arr uintptr
	winapi.Com(v.el, winapi.IUIAutomationElement_FindAll, 4, all, uintptr(unsafe.Pointer(&arr)))
	if arr == 0 {
		return false
	}
	defer winapi.Release(arr)
	sent := false
	for i, n := int32(0), winapi.GetInt32(arr, winapi.IUIAutomationElementArray_Length); i < n && i < 120 && !sent; i++ {
		var el uintptr
		if !winapi.Com(arr, winapi.IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).Ok() || el == 0 {
			continue
		}
		if winapi.GetInt32(el, winapi.IUIAutomationElement_CurrentControlType) == 50000 && winapi.GetInt32(el, winapi.IUIAutomationElement_CurrentIsEnabled) != 0 {
			r := elemRect(el)
			my := (r.T + r.B) / 2
			if r.B > r.T && my > er.T && my < er.B && r.L >= er.R-4 {
				sent = invoke(el)
			}
		}
		winapi.Release(el)
	}
	return sent
}

// centerOpen otwiera centrum powiadomień i klika w nim powiadomienie o danym tytule.
func centerOpen(ui, all uintptr, title string) bool {
	if all == 0 || title == "" {
		return false
	}
	walker := winapi.Get(ui, winapi.IUIAutomation_ControlViewWalker)
	defer winapi.Release(walker)
	if !shellOpen("ms-actioncenter:") {
		return false
	}
	ok := false
	for end := time.Now().Add(2200 * time.Millisecond); !ok && time.Now().Before(end); {
		time.Sleep(200 * time.Millisecond)
		shellWindows(ui, all, func(el uintptr) bool {
			if winapi.GetInt32(el, winapi.IUIAutomationElement_CurrentControlType) != 50020 || strings.TrimSpace(winapi.GetBSTR(el, winapi.IUIAutomationElement_CurrentName)) != title {
				return true
			}
			cur := el
			for up := 0; up < 6 && cur != 0 && !ok; up++ {
				var par uintptr
				winapi.Com(walker, winapi.IUIAutomationTreeWalker_GetParentElement, cur, uintptr(unsafe.Pointer(&par)))
				if cur != el {
					winapi.Release(cur)
				}
				cur = par
				if cur != 0 {
					ok = invoke(cur)
				}
			}
			if cur != el {
				winapi.Release(cur)
			}
			return !ok
		})
	}
	if f, _, _ := winapi.PGetForeground.Call(); !ok && winapi.ExeOf(f) == "shellexperiencehost.exe" {
		press(0x1B, false)
	}
	winapi.Logf("notification center: found=%v", ok)
	return ok
}

// shellWindows przegląda elementy widocznych okien powłoki z powiadomieniami.
func shellWindows(ui, all uintptr, f func(el uintptr) bool) {
	cls := winapi.U16("Windows.UI.Core.CoreWindow")
	var w uintptr
	for k := 0; k < 80; k++ {
		w, _, _ = winapi.PFindWindowEx.Call(0, w, uintptr(unsafe.Pointer(cls)), 0)
		if w == 0 {
			return
		}
		if v, _, _ := winapi.PIsWindowVisible.Call(w); v == 0 || winapi.Cloaked(w) || winapi.ExeOf(w) != "shellexperiencehost.exe" {
			continue
		}
		var root, arr uintptr
		if !winapi.Com(ui, winapi.IUIAutomation_ElementFromHandle, w, uintptr(unsafe.Pointer(&root))).Ok() || root == 0 {
			continue
		}
		winapi.Com(root, winapi.IUIAutomationElement_FindAll, 4, all, uintptr(unsafe.Pointer(&arr)))
		winapi.Release(root)
		if arr == 0 {
			continue
		}
		more := true
		for i, n := int32(0), winapi.GetInt32(arr, winapi.IUIAutomationElementArray_Length); i < n && i < 500 && more; i++ {
			var el uintptr
			if winapi.Com(arr, winapi.IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).Ok() && el != 0 {
				more = f(el)
				winapi.Release(el)
			}
		}
		winapi.Release(arr)
		if !more {
			return
		}
	}
}
