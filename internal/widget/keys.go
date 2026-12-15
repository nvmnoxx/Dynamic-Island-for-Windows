package widget

// Skróty klawiszy: modyfikator, z którym kółko zmienia strony, modyfikator, z którym kliknięcie rozwija
// mini wyspę, oraz globalne skróty (po stronie Windows RegisterHotKey). Program nie śledzi klawiatury:
// system zgłasza tylko dokładnie te kombinacje, które ustawił użytkownik. Skrótem może być też przycisk
// myszy (środkowy z modyfikatorem albo boczne 4 i 5): wtedy Windows podaje programowi same przyciski
// myszy (raw input), tylko gdy taki skrót jest ustawiony.

import (
	"fmt"
	"math"
	"strings"

	"wyspa/internal/gfx"
)

// modyfikatory, jak w RegisterHotKey
const (
	ModAlt   = 1
	ModCtrl  = 2
	ModShift = 4
	ModWin   = 8
)

// Hotkey: kombinacja klawiszy; VK == 0 znaczy „brak”.
type Hotkey struct {
	Mods int `json:"mod"`
	VK   int `json:"klawisz"`
}

// globalne skróty
const (
	HkToggle   = iota // rozwiń albo zwiń wyspę
	HkPlay            // odtwórz albo wstrzymaj muzykę
	HkMute            // nie przeszkadzać
	HkSettings        // okno ustawień
	HkN
)

var hkNames = [HkN]string{"Expand or collapse the island", "Play or pause music", "Do not disturb", "Open settings"}
var hkIcons = [HkN]string{"island", "note", "belloff", "gear"}

type keys struct {
	PageMod int         `json:"strony"` // z tym klawiszem kółko zmienia strony
	MiniMod int         `json:"mini"`   // z tym klawiszem kliknięcie rozwija mini wyspę
	Hot     [HkN]Hotkey `json:"globalne"`
	OnlyKey bool        `json:"tylko_skrot"` // wyspa nie reaguje na mysz, dopóki nie naciśniesz skrótu rozwijania
}

// modOpts: modyfikatory do wyboru dla kółka i kliknięcia.
var modOpts = []int{ModCtrl, ModAlt, ModShift}

func validMod(m int) bool { return m == ModCtrl || m == ModAlt || m == ModShift }

// fKey: klawisze F1–F24 można ustawić bez modyfikatora; pozostałe wymagają Ctrl, Alt, Shift albo Win,
// żeby skrót nie zabierał zwykłego pisania.
func fKey(vk int) bool { return vk >= 0x70 && vk <= 0x87 }

// przyciski myszy, które mogą być skrótem (kody wirtualne Windows)
const (
	VkMiddle = 0x04 // środkowy (kółko)
	VkX1     = 0x05 // boczny 4 (zwykle „wstecz”)
	VkX2     = 0x06 // boczny 5 (zwykle „dalej”)
)

// MouseKey: czy skrót to przycisk myszy.
func MouseKey(vk int) bool { return vk >= VkMiddle && vk <= VkX2 }

// ValidHotkey: czy kombinację można ustawić jako skrót globalny. Środkowy przycisk myszy tylko z Ctrl,
// Alt albo Win (sam zwykle otwiera linki w nowej karcie), boczne także same.
func ValidHotkey(h Hotkey) bool {
	if h.VK <= 0 || h.VK > 0xFE || h.Mods&^15 != 0 || modKey(h.VK) {
		return false
	}
	if MouseKey(h.VK) {
		return h.VK != VkMiddle || h.Mods&^ModShift != 0
	}
	if h.VK < 0x08 { // lewy i prawy przycisk myszy nigdy
		return false
	}
	return h.Mods&^ModShift != 0 || fKey(h.VK)
}

// modKey: sam klawisz modyfikatora (Shift, Ctrl, Alt, Win) nie jest jeszcze skrótem.
func modKey(vk int) bool {
	switch vk {
	case 0x10, 0x11, 0x12, 0x5B, 0x5C, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5:
		return true
	}
	return false
}

func (k *keys) fix() {
	if !validMod(k.PageMod) {
		k.PageMod = ModCtrl
	}
	if !validMod(k.MiniMod) {
		k.MiniMod = ModCtrl
	}
	for i := range k.Hot {
		if !ValidHotkey(k.Hot[i]) {
			k.Hot[i] = Hotkey{}
		}
	}
}

// modName: nazwa modyfikatora do wyświetlenia.
func modName(m int) string {
	var p []string
	for _, x := range []struct {
		m int
		n string
	}{{ModCtrl, "Ctrl"}, {ModAlt, "Alt"}, {ModShift, "Shift"}, {ModWin, "Win"}} {
		if m&x.m != 0 {
			p = append(p, x.n)
		}
	}
	return strings.Join(p, " + ")
}

// keyName: nazwa klawisza (kod wirtualny Windows).
func keyName(vk int) string {
	switch {
	case vk >= '0' && vk <= '9', vk >= 'A' && vk <= 'Z':
		return string(rune(vk))
	case fKey(vk):
		return fmt.Sprintf("F%d", vk-0x6F)
	case vk >= 0x60 && vk <= 0x69:
		return fmt.Sprintf("Num %d", vk-0x60)
	}
	names := map[int]string{
		0x08: "Backspace", 0x09: "Tab", 0x0D: "Enter", 0x13: "Pause", 0x1B: "Esc", 0x20: "Space",
		0x21: "Page Up", 0x22: "Page Down", 0x23: "End", 0x24: "Home", 0x25: "←", 0x26: "↑", 0x27: "→", 0x28: "↓",
		0x2C: "Print Screen", 0x2D: "Insert", 0x2E: "Delete", 0x6A: "Num *", 0x6B: "Num +", 0x6D: "Num -", 0x6E: "Num .", 0x6F: "Num /",
		0xBA: ";", 0xBB: "=", 0xBC: ",", 0xBD: "-", 0xBE: ".", 0xBF: "/", 0xC0: "`", 0xDB: "[", 0xDC: `\`, 0xDD: "]", 0xDE: "'",
		0xAD: Tr("Mute"), 0xB3: Tr("Play/Pause"),
		VkMiddle: Tr("Middle mouse button"), VkX1: Tr("Mouse button 4"), VkX2: Tr("Mouse button 5"),
	}
	if n, ok := names[vk]; ok {
		return n
	}
	return fmt.Sprintf("#%d", vk)
}

// HotkeyName: kombinacja do wyświetlenia, np. „Ctrl + Alt + I”.
func HotkeyName(h Hotkey) string {
	if h.VK == 0 {
		return Tr("Not set")
	}
	if h.Mods == 0 {
		return keyName(h.VK)
	}
	return modName(h.Mods) + " + " + keyName(h.VK)
}

// held: czy w chwili zdarzenia myszy wciśnięty był dokładnie ten modyfikator (platforma ustawia Mods).
func (is *Island) held(m int) bool { return is.Mods&m != 0 && is.Mods&^(m|ModWin) == 0 }

// KeyOnly: tryb „tylko skrót”: działa tylko z ustawionym skrótem rozwijania wyspy.
func (is *Island) KeyOnly() bool { return is.Cfg.Keys.OnlyKey && is.Cfg.Keys.Hot[HkToggle].VK != 0 }

// MouseOff: czy mysz ma teraz przechodzić przez wyspę: w trybie „tylko skrót” zwinięta wyspa nie reaguje
// na najechanie ani kliknięcia (platforma robi okno przezroczystym dla myszy). Rozwinięta skrótem,
// baner powiadomienia i dzwoniący alarm działają jak zwykle.
func (is *Island) MouseOff() bool {
	if !is.KeyOnly() || is.open || is.Focused || is.dragging {
		return false
	}
	switch is.Key.Kind {
	case vBanner, vRing:
		return false
	}
	return true
}

// Hotkey: system zgłosił globalny skrót.
func (is *Island) Hotkey(i int) {
	switch i {
	case HkToggle:
		if is.open {
			is.open, is.stay, is.LeftAt = false, 0, is.Now
			return
		}
		is.Expand()
		is.stay = is.Now + 5000 // otwarte z klawiatury: zostaje, aż kursor wjedzie i wyjedzie albo minie chwila
	case HkPlay:
		if is.media != nil {
			is.p.Media("toggle", 0)
		}
	case HkMute:
		if is.Quiet() {
			is.Click("mute", 3)
		} else {
			is.Click("mute", 2)
		}
		is.hud, is.hudUntil = "dnd", is.Now+2500
	case HkSettings:
		is.p.Window("settings")
	}
}

// --- mini wyspa ---

const (
	miniW, miniH = 60, 14 // malutka wyspa bez niczego
	miniActW     = 78     // z muzyką, minutnikiem albo stoperem
)

// miniSize: wielkość mini wyspy; po najechaniu leciutko rośnie, a kliknięcie bez skrótu nią potrząsa.
func (is *Island) miniSize(act int64) (w, h float32) {
	w, h = miniW, miniH
	if act != actNone || is.badge() > 0 {
		w = miniActW
	}
	if is.Hover {
		w, h = w+8, h+2
	}
	if d := is.Now - is.miniNudge; d >= 0 && d < 420 {
		w += 10 * float32(math.Sin(float64(d)/420*3*math.Pi)) * (1 - float32(d)/420)
	}
	return
}

// drawMini: malutka wyspa. Przy muzyce słupki, przy minutniku pasek postępu, przy stoperze kropka,
// przy nowych powiadomieniach czerwona kropka. Rozwija się tylko kliknięciem z ustawionym klawiszem.
func (is *Island) drawMini(c *gfx.Canvas, act int) {
	w, h := is.W.v, is.H.v
	cy := h / 2
	is.zone(0, -6, w, h+12, "mini", 0)
	switch act {
	case actMedia:
		n := len(is.bars)
		for i, b := range is.bars {
			bh := max(2, (h-6)*b)
			c.Rect(w/2-float32(n)*2.5+float32(i)*5, cy-bh/2, 2.6, bh, 1.3, is.accent(), 1)
		}
	case actTimer:
		lw := w - 26
		c.Rect(13, cy-1.5, lw, 3, 1.5, White, .2)
		c.Rect(13, cy-1.5, max(3, lw*(1-is.timerFrac())), 3, 1.5, orange, 1)
	case actStop:
		a := float32(.5 + .5*math.Sin(is.anim*4))
		c.Circle(w/2, cy, 3, orange, .5+.5*a)
	}
	if is.badge() > 0 {
		c.Circle(w-10, cy, 3, red, 1)
	}
}

func (is *Island) clickMini() {
	if is.held(is.Cfg.Keys.MiniMod) {
		is.Expand()
		is.stay = is.Now + 1500
		return
	}
	is.miniNudge = is.Now // bez skrótu tylko krótkie potrząśnięcie
}

// WheelMod: kółko z ustawionym modyfikatorem (domyślnie Ctrl) przełącza strony, bez niego działa jak zwykle.
func (is *Island) WheelMod(d int) {
	if is.held(is.Cfg.Keys.PageMod) {
		is.WheelCtrl(d)
		return
	}
	is.Wheel(d)
}

// pageModName: nazwa klawisza do zmiany stron, do podpowiedzi („Ctrl + kółko…”).
func (is *Island) pageModName() string { return modName(is.Cfg.Keys.PageMod) }
