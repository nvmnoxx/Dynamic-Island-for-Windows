package main

// Odpisywanie na wiadomości: najpierw przez pole w dymku Windows, a gdy go nie ma,
// przez okno komunikatora. Wiadomość jest wysyłana sama tylko wtedy, gdy wiadomo,
// że otwarta jest właściwa rozmowa, a w polu jest dokładnie wpisany tekst.

import (
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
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
	exe := strings.TrimSuffix(exeOfPID(pid), ".exe")
	tok := appToken(app)
	if exe == "" || tok == "" {
		return false
	}
	if exe == tok {
		return true
	}
	if i := strings.IndexByte(app, '!'); i > 0 {
		id := aumidOfPID(pid)
		return len(id) > i && strings.EqualFold(id[:i], app[:i])
	}
	return len(tok) >= 5 && len(exe) >= 5 && (strings.Contains(exe, tok) || strings.Contains(tok, exe))
}

// findWindow szuka głównego okna aplikacji.
func findWindow(app string) uintptr {
	var found, small uintptr
	core := u16("Windows.UI.Core.CoreWindow")
	enumCallback(func(w uintptr) bool {
		v, _, _ := pIsWindowVisible.Call(w)
		n, _, _ := pGetWindowTextLen.Call(w)
		if v == 0 || n == 0 || w == A.hwnd || cloaked(w) {
			return true
		}
		h := w
		if className(w) == "ApplicationFrameWindow" {
			if c, _, _ := pFindWindowEx.Call(w, 0, uintptr(unsafe.Pointer(core)), 0); c != 0 {
				h = c
			}
		}
		var pid uint32
		pGetWindowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if !sameApp(pid, app) {
			return true
		}
		var r rect
		pGetWindowRect.Call(w, uintptr(unsafe.Pointer(&r)))
		if z, _, _ := pIsIconic.Call(w); z == 0 && (r.r-r.l < 200 || r.b-r.t < 80) {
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
	if z, _, _ := pIsIconic.Call(w); z != 0 {
		pShowWindow.Call(w, 9)
	}
	pSetForeground.Call(w)
	for i := 0; i < 60; i++ {
		if f, _, _ := pGetForeground.Call(); f == w {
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
	z, _, _ := pIsIconic.Call(w)
	return z == 0
}

// hiddenTitle zwraca tytuł okna aplikacji, także schowanego do zasobnika.
func hiddenTitle(app string) string {
	if w := findWindow(app); w != 0 {
		return windowText(w)
	}
	t := ""
	enumCallback(func(w uintptr) bool {
		var pid uint32
		pGetWindowPID.Call(w, uintptr(unsafe.Pointer(&pid)))
		if className(w) == "Chrome_WidgetWin_1" && sameApp(pid, app) {
			if s := windowText(w); len(titleParts(s)) > 0 {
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
	before := place(hiddenTitle(app))
	w0, _, _ := pGetForeground.Call()
	if !open() {
		return nil
	}
	for i := 0; i < 100 && t.hwnd == 0; i++ {
		f, _, _ := pGetForeground.Call()
		if f != 0 && f != A.hwnd {
			var pid uint32
			pGetWindowPID.Call(f, uintptr(unsafe.Pointer(&pid)))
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
		t.exact, t.place = true, place(windowText(t.hwnd))
		return t
	}
	// dowodem przejścia jest zmiana miejsca w tytule okna zaraz po kliknięciu dymka
	for i := 0; i < 60; i++ {
		t.place = place(windowText(t.hwnd))
		if before != "" && t.place != "" && t.place != before {
			time.Sleep(350 * time.Millisecond)
			t.place = place(windowText(t.hwnd))
			t.exact = sameTalk(note, windowText(t.hwnd), true)
			return t
		}
		time.Sleep(25 * time.Millisecond)
	}
	// tytuł się nie zmienił: kliknięcie dymka wyniosło Discorda na wierzch, a rozmowa była już otwarta
	t.exact = before != "" && w0 != t.hwnd && sameTalk(note, windowText(t.hwnd), true)
	return t
}

// putBack chowa komunikator i oddaje miejsce poprzedniemu oknu.
func (t *talk) putBack() {
	if t.prev == t.hwnd {
		return
	}
	if !t.shown {
		pShowWindow.Call(t.hwnd, 6)
	}
	if t.prev != 0 {
		pSetForeground.Call(t.prev)
	}
	// komunikator zostawiony na wierzchu uznałby, że czytasz, i nie wysyłałby powiadomień
	time.Sleep(150 * time.Millisecond)
	if isFront(t.hwnd) {
		pShowWindow.Call(t.hwnd, 6)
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
	if r.r-r.l < 120 || r.b-r.t < 40 {
		return false
	}
	x, y := r.l+(r.r-r.l)*45/100, r.t+(r.b-r.t)/2
	w, _, _ := pWindowFromPoint.Call(uintptr(uint32(x)) | uintptr(uint32(y))<<32)
	if w == 0 || exeOf(w) != "shellexperiencehost.exe" {
		return false
	}
	logf("toasts: clicking with the mouse")
	clickAt(x, y)
	return true
}

func isDiscord(app string) bool { return strings.HasPrefix(appToken(app), "discord") }

func isFront(w uintptr) bool {
	f, _, _ := pGetForeground.Call()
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
	before := windowText(w)
	for _, q := range talkQueries(note) {
		if !switcherOK {
			// próba: po zamknięciu przełącznika zapytania nie może być w polu wiadomości
			if !ask(q) {
				return false
			}
			if strings.TrimSpace(readField()) != strings.TrimSpace(q) {
				logf("discord: text not visible in the switcher")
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
				logf("discord: the switcher did not open")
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
			if sameTalk(note, windowText(w), true) {
				ms(250)
				return true
			}
		}
		logf("discord: window title after switching %s", shape(windowText(w)))
		press(0x1B, false) // gdyby przełącznik został otwarty bez wyników
		ms(200)
	}
	// nie ma potwierdzenia: uznaj przejście, gdy rozmowa się zmieniła albo tytuł nic nie mówi
	now := windowText(w)
	return now != before || len(titleParts(now)) == 0
}

func sendReply(ui, all uintptr, v *toastView, t *talk, q toastReq) (bool, string) {
	copied := tr(" Your text is on the clipboard: paste it with Ctrl+V.")
	keep := func(msg string) (bool, string) {
		clipSet(q.text)
		return false, msg + copied
	}
	if !keysUp() {
		return keep(tr("Couldn't send because a key was held down."))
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
			pSetForeground.Call(p)
		}
		return true, ""
	}
	if q.app == "" {
		return keep(tr("This notification is gone, so it can't be replied to."))
	}
	body := strings.TrimSpace(q.text)
	if strings.HasPrefix(body, "/") {
		return keep(tr("Text starting with a slash is a command. Send it in the app."))
	}
	discord := isDiscord(q.app)
	// najpewniejsza droga: Discord sam podał kanał i sam go otwiera
	var ch *discordChannel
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
				return keep(tr("Couldn't open the chat app."))
			}
			for i := 0; i < 50 && t.hwnd == 0; i++ {
				time.Sleep(200 * time.Millisecond)
				t.hwnd = findWindow(q.app)
			}
			time.Sleep(900 * time.Millisecond)
		}
	}
	if t.hwnd == 0 || !bringUp(t.hwnd) {
		return keep(tr("Couldn't switch to the chat app."))
	}
	time.Sleep(220 * time.Millisecond)

	saved := clipSave()
	now := func() string { return place(windowText(t.hwnd)) }
	sure, there := false, false
	switch {
	case ch != nil:
		for i := 0; i < 20 && !channelShown(ch, windowText(t.hwnd)); i++ {
			time.Sleep(60 * time.Millisecond)
		}
		time.Sleep(250 * time.Millisecond)
		sure, there = channelShown(ch, windowText(t.hwnd)), true
	case !discord:
		sure = sameTalk(q.title, windowText(t.hwnd), t.exact)
		there = sure || t.exact
	case t.exact && now() == t.place:
		sure, there = true, true
	case onServer(q.title): // nie wiadomo, który serwer: niczego nie zgaduj ani nie wklejaj
		return keep(tr("It's not certain which server this came from, so nothing was sent."))
	default: // rozmowa prywatna o tej nazwie: otwórz ją, ale wysyłkę zostaw użytkownikowi
		there = sameTalk(q.title, windowText(t.hwnd), true) || discordGoto(t.hwnd, q.title)
	}
	at := now()
	if !there {
		return keep(tr("Couldn't open this conversation, so nothing was sent."))
	}
	front := func() bool { return isFront(t.hwnd) }
	if !front() || !clipSet(body+" ") {
		return keep(tr("Couldn't paste your reply."))
	}
	press('V', true)
	time.Sleep(260 * time.Millisecond)
	if !front() {
		return keep(tr("The chat app lost focus, so nothing was sent."))
	}
	// w polu musi być dokładnie to, co wpisał użytkownik
	if got := readField(); !sameText(body, got) {
		logf("reply: unexpected field content (%d instead of %d characters)", len([]rune(got)), len([]rune(body)))
		if front() && got != "" {
			press(0x27, false)
			press('Z', true) // cofnij wklejenie, zostaw to, co było w polu
		}
		return keep(tr("The message box already has other text in it, so nothing was sent."))
	}
	press(0x27, false)
	time.Sleep(50 * time.Millisecond)
	if !sure {
		logf("reply: conversation not confirmed, window title %s", shape(windowText(t.hwnd)))
		clipRestore(saved)
		if discord && !dlinkOn.Load() {
			return false, tr("Your reply is pasted in the private chat. Check the person, then press Enter.")
		}
		return false, tr("Your reply is pasted in the chat. Check it's the right conversation, then press Enter.")
	}
	if now() != at {
		return keep(tr("The conversation changed, so nothing was sent."))
	}
	if !front() {
		return keep(tr("The chat app lost focus, so nothing was sent."))
	}
	press(0x0D, false)
	time.Sleep(300 * time.Millisecond)
	clipRestore(saved)
	t.putBack()
	return true, ""
}

func elemRect(el uintptr) rect {
	var r rect
	com(el, IUIAutomationElement_CurrentBoundingRectangle, uintptr(unsafe.Pointer(&r)))
	return r
}

// toastReply wpisuje tekst w pole dymka i naciska przycisk obok niego.
func toastReply(ui, all uintptr, v *toastView, text string) bool {
	var p uintptr
	if !com(v.edit, IUIAutomationElement_GetCurrentPatternAs, 10002, uintptr(unsafe.Pointer(&iid_IUIAutomationValuePattern)), uintptr(unsafe.Pointer(&p))).ok() || p == 0 {
		return false
	}
	defer release(p)
	w, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	b, _, _ := pSysAllocLen.Call(uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1))
	h := com(p, IUIAutomationValuePattern_SetValue, b)
	pSysFreeString.Call(b)
	if !h.ok() {
		return false
	}
	time.Sleep(150 * time.Millisecond)
	if getBSTR(p, IUIAutomationValuePattern_CurrentValue) != text {
		return false
	}
	er := elemRect(v.edit)
	var arr uintptr
	com(v.el, IUIAutomationElement_FindAll, 4, all, uintptr(unsafe.Pointer(&arr)))
	if arr == 0 {
		return false
	}
	defer release(arr)
	sent := false
	for i, n := int32(0), getInt32(arr, IUIAutomationElementArray_Length); i < n && i < 120 && !sent; i++ {
		var el uintptr
		if !com(arr, IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).ok() || el == 0 {
			continue
		}
		if getInt32(el, IUIAutomationElement_CurrentControlType) == 50000 && getInt32(el, IUIAutomationElement_CurrentIsEnabled) != 0 {
			r := elemRect(el)
			my := (r.t + r.b) / 2
			if r.b > r.t && my > er.t && my < er.b && r.l >= er.r-4 {
				sent = invoke(el)
			}
		}
		release(el)
	}
	return sent
}

// centerOpen otwiera centrum powiadomień i klika w nim powiadomienie o danym tytule.
func centerOpen(ui, all uintptr, title string) bool {
	if all == 0 || title == "" {
		return false
	}
	walker := get(ui, IUIAutomation_ControlViewWalker)
	defer release(walker)
	if !shellOpen("ms-actioncenter:") {
		return false
	}
	ok := false
	for end := time.Now().Add(2200 * time.Millisecond); !ok && time.Now().Before(end); {
		time.Sleep(200 * time.Millisecond)
		shellWindows(ui, all, func(el uintptr) bool {
			if getInt32(el, IUIAutomationElement_CurrentControlType) != 50020 || strings.TrimSpace(getBSTR(el, IUIAutomationElement_CurrentName)) != title {
				return true
			}
			cur := el
			for up := 0; up < 6 && cur != 0 && !ok; up++ {
				var par uintptr
				com(walker, IUIAutomationTreeWalker_GetParentElement, cur, uintptr(unsafe.Pointer(&par)))
				if cur != el {
					release(cur)
				}
				cur = par
				if cur != 0 {
					ok = invoke(cur)
				}
			}
			if cur != el {
				release(cur)
			}
			return !ok
		})
	}
	if f, _, _ := pGetForeground.Call(); !ok && exeOf(f) == "shellexperiencehost.exe" {
		press(0x1B, false)
	}
	logf("notification center: found=%v", ok)
	return ok
}

// shellWindows przegląda elementy widocznych okien powłoki z powiadomieniami.
func shellWindows(ui, all uintptr, f func(el uintptr) bool) {
	cls := u16("Windows.UI.Core.CoreWindow")
	var w uintptr
	for k := 0; k < 80; k++ {
		w, _, _ = pFindWindowEx.Call(0, w, uintptr(unsafe.Pointer(cls)), 0)
		if w == 0 {
			return
		}
		if v, _, _ := pIsWindowVisible.Call(w); v == 0 || cloaked(w) || exeOf(w) != "shellexperiencehost.exe" {
			continue
		}
		var root, arr uintptr
		if !com(ui, IUIAutomation_ElementFromHandle, w, uintptr(unsafe.Pointer(&root))).ok() || root == 0 {
			continue
		}
		com(root, IUIAutomationElement_FindAll, 4, all, uintptr(unsafe.Pointer(&arr)))
		release(root)
		if arr == 0 {
			continue
		}
		more := true
		for i, n := int32(0), getInt32(arr, IUIAutomationElementArray_Length); i < n && i < 500 && more; i++ {
			var el uintptr
			if com(arr, IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).ok() && el != 0 {
				more = f(el)
				release(el)
			}
		}
		release(arr)
		if !more {
			return
		}
	}
}
