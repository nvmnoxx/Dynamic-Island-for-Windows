package main

// Model wyspy: stan, wybór widoku, animacje, obsługa myszy. Bez zależności od systemu.

import (
	"math"
	"sort"
	"strings"
	"time"
)

const (
	appName    = "Dynamic Island"
	appVersion = "1.4" // musi się zgadzać z tagiem wydania na GitHubie (v1.4)
	appAuthor  = "noxxy"
)

type media struct {
	App, AppName, Title, Artist string
	Album                       string
	Playing                     bool
	Pos, Dur, PosAt             int64
	CanSeek, CanNext, CanPrev   bool
	NoTime                      bool  // znamy położenie suwaka, ale nie czas utworu
	Start                       int64 // początek osi czasu odtwarzacza (100 ns)
	Art                         *pic
}

func (m *media) pos(now int64) int64 {
	p := m.Pos
	if m.Playing && !m.NoTime {
		p += now - m.PosAt
	}
	return min(max(p, 0), m.Dur)
}

// battery: stan baterii laptopa; ok = false, gdy komputer jej nie ma.
type battery struct {
	ok, charging bool
	pct          float32 // 0..1
}

type notif struct {
	ID                        int64
	App, AppName, Title, Body string
	At                        int64
	Icon                      *pic
	Seen, Sticky, Own, Chat   bool
	Gone                      bool      // aplikacja sama skasowała dymek, zostaje na naszej liście
	WinID                     int64     // numer tego samego powiadomienia w Windows
	Channel, Where            string    // dokładny kanał Discorda i jego serwer
	Draft                     string    // niewysłana odpowiedź, wraca po ponownym „Reply”
	Undo                      *mutedApp // komunikat o wyciszeniu z przyciskiem „Cofnij”
	Actions                   []string  // oryginalne przyciski dymka Windows
	Glyph                     string    // ikona dla komunikatów wyspy
	URI                       string
	Update                    string // wersja, którą można zainstalować z tego banera
	Kind                      string // własne banery z przyciskami: "water" (przypomnienie o wodzie), "call" (połączenie)
}

type platform interface {
	Media(cmd string, arg int64)
	OpenApp(aumid string)
	OpenNotif(n *notif)
	Dismiss(id int64)
	ToastAction(id int64, i int)
	Ring(on bool)
	Ding() // sygnał nowego powiadomienia
	Save()
	Menu()
	OpenURI(uri string)
	Volume(seq int, delta, abs float32) // zmiana o delta albo ustawienie abs (gdy delta == 0); seq numeruje polecenia
	Focus(on bool)                      // klawiatura dla wyspy / z powrotem dla poprzedniego okna
	Clipboard() string
	ReplyStart(n *notif)
	ReplySend(n *notif, text string)
	ReplyCancel(n *notif)
	DiscordConnect(id, secret string) // puste id = rozłącz
	Autostart(set, on bool) bool
	Lyrics(q lyricsQuery)                  // tekst piosenki z LRCLIB; wynik wraca przez lyricsResult
	Weather(lat, lon float64)              // pogoda z Open-Meteo; wynik wraca przez weatherResult
	FindCity(name string)                  // wyszukiwanie miasta; wynik wraca przez cityResult
	Call(action string)                    // połączenie na Discordzie: "accept" albo "decline" w okienku Discorda
	CheckUpdate()                          // wynik wraca przez updateResult
	InstallUpdate(r *ghRelease, user bool) // pobiera i podmienia plik programu: updateProgress, updateReady albo updateFailed; user = kliknięte
	Restart()                              // uruchamia program od nowa (po aktualizacji)
	Window(name string)                    // osobne okno: "settings" (ustawienia) albo "welcome" (powitanie)
	Quit()                                 // zamyka program
}

// reply to trwające odpisywanie na wiadomość.
type reply struct {
	n     *notif
	ed    editor
	state string // open, type, send, ok, fail
	msg   string
	until int64
}

const (
	visAuto = iota
	visAlways
	visHidden // całkowicie schowana, wysuwa się po najechaniu na górną krawędź
	visActive // widoczna, gdy gra muzyka albo działa minutnik lub stoper; inaczej schowana
)

type mutedApp struct {
	ID   string `json:"id"`
	Name string `json:"nazwa"`
}

type config struct {
	Vis       int        `json:"widocznosc"`
	HoverOpen bool       `json:"rozwijaj_po_najechaniu"`
	NoNotifs  bool       `json:"bez_powiadomien"`
	NoSound   bool       `json:"bez_dzwieku"`
	Full      bool       `json:"na_pelnym_ekranie"`
	SysVol    bool       `json:"kolko_glosnosc_systemu"`
	Welcomed  bool       `json:"powitanie"`
	Page      int        `json:"strona"`
	Look      look       `json:"wyglad"`
	MuteUntil int64      `json:"cisza_do"` // 0 = brak, -1 = do odwołania
	Muted     []mutedApp `json:"wyciszone"`
	Warned    []string   `json:"ostrzezono"`         // o tych blokadach już powiadomiono
	SkipWarn  []string   `json:"ukryte_ostrzezenia"` // te użytkownik ukrył
	Timer     timerState `json:"minutnik"`
	Stop      stopwatch  `json:"stoper"`
	Alarms    []alarm    `json:"alarmy"`
	Seconds   bool       `json:"sekundy"`
	Lang      string     `json:"jezyk"` // "" angielski, "pl" polski
	Tabs      []tabItem  `json:"katalogi"`
	Todo      []task     `json:"zadania"`
	Water     water      `json:"woda"`
	Weather   weatherCfg `json:"pogoda"`
	Lyrics    bool       `json:"napisy"`     // napisy do muzyki z LRCLIB
	NoClock   bool       `json:"bez_zegara"` // data i godzina ukryte

	NoUpdCheck bool   `json:"bez_sprawdzania_aktualizacji"`
	AutoUpdate bool   `json:"aktualizuj_sam"`
	UpdAsked   string `json:"aktualizacja_zgloszona"` // o tej wersji już powiadomiono, i kiedy
	UpdAskedAt int64  `json:"aktualizacja_zgloszona_o"`
	UpdDone    string `json:"aktualizacja_zainstalowana"` // ostatnio zainstalowane wydanie
	LastVer    string `json:"wersja"`                     // wersja przy poprzednim uruchomieniu
}

func defaultConfig() config {
	return config{Look: defaultLook(), Page: pgTimer, Timer: timerState{Set: 300}, Alarms: []alarm{{H: 7}, {H: 8, M: 30}, {H: 22}}}
}

const (
	vHidden = iota
	vTuck
	vIdle
	vCompact
	vPage
	vBanner
	vRing
	vHud // krótki komunikat, np. podłączona ładowarka
)

const (
	pgMedia = iota
	pgTimer
	pgStop
	pgAlarm
	pgNotif
	pgSettings
	pgWater   // przypomnienie o wodzie
	pgTodo    // lista zadań
	pgWeather // pogoda
)

// tabPages: strony, które można ukryć i przestawiać w ustawieniach (bez ustawień, które są zawsze ostatnie).
var tabPages = []int{pgMedia, pgTimer, pgStop, pgAlarm, pgNotif, pgWater, pgTodo, pgWeather}

const (
	actNone = iota
	actMedia
	actTimer
	actStop
)

type viewKey struct {
	kind int
	sub  int64
}

type spring struct{ v, vel, to float32 }

func (s *spring) step(dt, k, c float32) {
	for dt > 0 {
		h := min(dt, 1.0/240)
		s.vel += (k*(s.to-s.v) - c*s.vel) * h
		s.v += s.vel * h
		dt -= h
	}
	if s.still() {
		s.v, s.vel = s.to, 0
	}
}
func (s *spring) still() bool {
	return abs(s.v-s.to) < .05 && abs(s.vel) < .5
}

func abs(v float32) float32 { return float32(math.Abs(float64(v))) }

type zone struct {
	x, y, w, h float32
	id         string
	arg        int
}

type island struct {
	p   platform
	cfg config

	media         *media
	lyr           lyricsState
	batt          battery
	battSeen      bool   // był już pierwszy odczyt baterii (start programu to nie podłączenie ładowarki)
	hud           string // krótki komunikat: "charge"
	hudUntil      int64
	mediaPausedAt int64
	mediaSeen     bool // coś grało od startu programu
	peekUntil     int64
	peak          float32
	bass          float32 // siła uderzenia basu (125 Hz) 0..1: gradient przy napisach pulsuje w rytm
	bars          [5]float32

	notifs      []*notif
	queue       []*notif
	banner      *notif
	oldBanner   *notif
	bannerUntil int64
	rep         *reply
	dnotes      []*discordNote // zgłoszenia od samego Discorda
	dc          struct {
		state, info string // off, wait, auth, on, error
		saved       bool   // połączenie było już kiedyś zatwierdzone
		id, secret  editor
	}
	upd       updState
	dcCount   int
	dcLast    int64 // kiedy Discord ostatnio coś zgłosił
	dcApp     string
	dcIcon    *pic
	lastID    int64
	dced      int      // edytowane pole: 1 ID, 2 Secret
	blocked   []string // blokady w ustawieniach Windows: "*" = wszystkie, inaczej nazwa aplikacji
	accessBad bool     // brak zgody na odczyt powiadomień
	scroll    int

	vol                        float32   // głośność 0..1; <0 = nieznana
	volUntil                   int64     // do kiedy pokazywać wskaźnik głośności
	volMix                     spring    // przenikanie osi czasu w suwak głośności
	muteOpen                   bool      // rozwinięte opcje wyciszania
	volSet                     int64     // kiedy ostatnio zmienił ją użytkownik
	volSeq                     int       // numer ostatniego polecenia głośności
	volPend                    []volStep // zmiany, których system jeszcze nie potwierdził
	hint                       string
	hintTill                   int64
	tedit                      *editor // wpisywanie czasu minutnika
	hexed                      *editor // wpisywanie koloru
	hexFor                     int     // 0 tło, 1 akcent
	setTab                     int     // zakładka ustawień
	aed                        int     // edytowany alarm (numer+1)
	lbl                        editor  // opis edytowanego alarmu
	lblOn                      bool    // trwa wpisywanie opisu
	todoEd                     editor  // nowe zadanie na liście
	todoOn                     bool    // trwa wpisywanie zadania
	tscroll                    int     // pierwsze widoczne zadanie
	todoDay                    int     // dzień roku, dla którego posprzątano zrobione zadania
	wSet                       bool    // na stronie wody zamiast wykresu widać ustawienia
	wx                         *weatherNow
	wxBusy, wxErr              bool
	wxAsked                    int64
	cityEd                     editor // wpisywane miasto
	cityOn                     bool
	cities                     []city
	cityBusy, cityErr          bool
	cityNone                   bool
	callIgnored                bool   // użytkownik zignorował trwające połączenie: baner nie wraca
	callSrc                    *notif // dymek Discorda, z którego wiadomo o połączeniu
	callEnd                    int64  // do kiedy baner z dymka czeka bez potwierdzenia z okna Discorda
	callUI                     bool   // Windows widzi przyciski połączenia w Discordzie
	prevVer                    string // wersja przed aktualizacją (ekran powitalny)
	ascroll                    int
	dragSl                     int // przeciągany suwak ustawień (numer+1)
	slVal                      float32
	noBlur                     bool   // system nie pozwala podejrzeć tła
	blurNote                   int64  // do kiedy pokazywać uwagę o zrzutach ekranu
	titleFor                   string // przewijanie za długiego tytułu utworu
	titleT, titleLen, titleOff float32
	titleMove                  bool
	laps                       spring // przesunięcie paska flag stopera
	lapAt                      int    // pierwsza widoczna flaga
	rul                        spring // położenie podziałki minutnika
	dragRul                    bool
	rulMoved                   bool
	rulX                       float32 // kursor i minuta w chwili złapania podziałki
	rulFrom                    float32
	rulAt                      float32
	stay                       int64  // nie zamykaj ustawień do tej chwili
	zoom, pos                  spring // wielkość i położenie (x100)
	nt                         spring // przejście z wyspy w wycięcie (x100)
	focused                    bool
	autoOn                     bool
	navA                       spring // widoczność kropek stron (x100)
	navHot                     bool   // kursor nad paskiem kropek
	slide                      spring // położenie w kolejności stron (x100), przesuwanie przy zmianie strony
	artA                       spring // ile koloru okładki w tle (x100): napisy na stronie muzyki i na małej wyspie

	ring      string // "", "timer", "alarm"
	ringAlarm int
	ringUntil int64

	open                  bool
	hover                 bool
	hoverAt, leftAt       int64
	maximized, fullscreen bool

	key, oldKey viewKey
	fade        float32 // sekundy od zmiany widoku
	w, h, y, r  spring
	bub, peek   spring
	glow        spring // cień i powiększenie rozwiniętej wyspy
	started     bool

	zones    []zone
	bx, by   float32 // początek układu bieżącego widoku
	addZones bool
	mx, my   float32
	down     string
	downArg  int
	dragPos  float32
	dragging bool
	dragVol  bool
	edgeAt   int64 // od kiedy kursor czeka przy górnej krawędzi

	now  int64
	t    time.Time
	anim float64 // zegar animacji (s)
}

func newIsland(p platform, cfg config) *island {
	is := &island{p: p, cfg: cfg, mx: -9999, my: -9999, vol: -1}
	if is.cfg.Timer.Set < 1 {
		is.cfg.Timer.Set = 300
	}
	is.cfg.Timer.Set = min(is.cfg.Timer.Set, maxTimer)
	is.rul.v = float32(is.cfg.Timer.Set) / 60 * tickGap
	is.cfg.Look.fix()
	is.cfg.Water.fix()
	is.fixTabs()
	is.setTab = tabGeneral
	is.lbl.kind = "label"
	polish.Store(is.cfg.Lang == "pl")
	is.dc.state = "off"
	is.dc.id.kind, is.dc.secret.kind = "id", "secret"
	is.zoom.v, is.pos.v = is.cfg.Look.Size*100, is.cfg.Look.Pos*100
	if is.cfg.Look.Notch {
		is.nt.v = 100
	}
	return is
}

// --- co pokazać ---

func (is *island) mediaActive() bool {
	m := is.media
	if m == nil {
		return false
	}
	if _, ok := is.lyricNow(); ok { // napisy: mała wyspa z tekstem jest cały czas widoczna
		return true
	}
	return is.mediaSeen && (m.Playing || is.now-is.mediaPausedAt < 20000)
}

func (is *island) activities() (a, b int) {
	var l []int
	if is.mediaActive() {
		l = append(l, actMedia)
	}
	if is.cfg.Timer.active() {
		l = append(l, actTimer)
	}
	if is.cfg.Stop.running() || (is.cfg.Stop.active() && len(l) == 0) {
		l = append(l, actStop)
	}
	if len(l) > 0 {
		a = l[0]
	}
	if len(l) > 1 {
		b = l[1]
	}
	return
}

func (is *island) unseen() int {
	n := 0
	for _, x := range is.notifs {
		if !x.Seen {
			n++
		}
	}
	return n
}

func (is *island) pick() viewKey {
	if is.ring != "" {
		return viewKey{vRing, int64(len(is.ring))}
	}
	if is.hush() && !(is.banner != nil && (is.banner.Sticky || is.rep != nil)) {
		return viewKey{vHidden, 0}
	}
	if is.banner != nil {
		return viewKey{vBanner, is.banner.ID}
	}
	if is.hudOn() {
		return viewKey{vHud, 0}
	}
	if is.open {
		return viewKey{vPage, int64(is.cfg.Page)}
	}
	a, _ := is.activities()
	near := is.hover || (is.leftAt > 0 && is.now-is.leftAt < 350)
	_, lyr := is.lyricNow()
	if a != actNone && (is.cfg.Vis != visHidden || near || is.now < is.volUntil || is.now < is.peekUntil || a == actMedia && lyr) {
		return viewKey{vCompact, int64(a)}
	}
	if near || is.cfg.Vis == visAlways || (is.cfg.Vis == visAuto && !is.maximized && !is.fullscreen) {
		return viewKey{vIdle, 0}
	}
	if is.cfg.Vis == visAuto && !is.fullscreen {
		return viewKey{vTuck, 0}
	}
	return viewKey{vHidden, 0}
}

// hush: pełny ekran (gra, film), na którym wyspa ma nie przeszkadzać.
func (is *island) hush() bool { return is.fullscreen && !is.cfg.Full }

const pageW = 372

func (is *island) size(k viewKey) (w, h, y, r float32) {
	w, h, y, r = is.baseSize(k)
	if is.cfg.Look.Notch { // wycięcie ma łagodniejsze rogi niż pastylka
		r = min(r, h*.3)
	}
	return w, h, y, r * is.cfg.Look.Corner
}

func (is *island) baseSize(k viewKey) (w, h, y, r float32) {
	y = is.top()
	big := is.hover
	switch k.kind {
	case vHidden:
		return 90, 30, -44, 15
	case vTuck:
		return 100, 30, -25, 15
	case vIdle:
		if big {
			w = 128
			if is.badge() > 0 {
				w = 168
			}
			return w, 36, y, 18
		}
		return 112, 30, y, 15
	case vCompact:
		switch k.sub {
		case actMedia:
			if is.now < is.volUntil {
				return 230, 38, y, 19
			}
			if t, ok := is.lyricNow(); ok { // szerokość według bieżącej linijki tekstu
				w = min(max(measure(t, 13.5, bold)+70, 190), 470)
				if big {
					return w, 38, y, 19
				}
				return w, 34, y, 17
			}
			if big || is.now < is.peekUntil {
				w = measure(is.mediaLine(), 13, semi) + 96
				return min(max(w, 220), 360), 38, y, 19
			}
			return 176, 34, y, 17
		case actTimer:
			w = measure(fmtLeft(is.cfg.Timer.left(is.now)), 14, semi) + 112
		default:
			w = measure(fmtClock(is.cfg.Stop.total(is.now)/1000), 14, semi) + 112
		}
		w = float32(math.Ceil(float64(w/6))) * 6
		if big {
			return w + 12, 38, y, 19
		}
		return w, 34, y, 17
	case vPage:
		return is.pageWidth(int(k.sub)), is.fullH(int(k.sub)), y, 34
	case vBanner:
		return pageW, is.bannerH(is.banner), y, 32
	case vRing:
		return pageW, 80, y, 40
	case vHud:
		return hudW, hudH, y, hudH / 2
	}
	return 100, 30, y, 15
}

func (is *island) mediaLine() string {
	m := is.media
	if m == nil {
		return ""
	}
	if m.Artist == "" {
		return m.Title
	}
	return m.Title + " – " + m.Artist
}

// --- upływ czasu ---

func (is *island) tick(t time.Time, dt float32) {
	is.t, is.now = t, t.UnixMilli()
	now := is.now
	is.anim += float64(dt)

	if tm := &is.cfg.Timer; tm.running() && now >= tm.EndAt {
		late := now-tm.EndAt > lateAlarm
		tm.stop()
		is.p.Save()
		if !late {
			is.startRing("timer", 0)
		}
	}
	for i := range is.cfg.Alarms {
		a := &is.cfg.Alarms[i]
		was := *a
		if a.due(t) {
			is.startRing("alarm", i)
		}
		if *a != was {
			is.p.Save()
		}
	}
	if is.ring != "" && now > is.ringUntil {
		is.stopRing()
	}
	is.tickUpdate()
	is.tickWater()
	is.tickWeather()
	is.tickCall()
	if is.banner != nil {
		if is.hover && !is.banner.Sticky {
			is.bannerUntil = max(is.bannerUntil, now+1500)
		}
		is.tickReply()
	}
	if is.banner != nil {
		if now > is.bannerUntil {
			is.closeBanner()
		}
	}
	if is.banner == nil && len(is.queue) > 0 && is.ring == "" && (!is.open || is.queue[0].Sticky) &&
		(!is.hush() || is.queue[0].Sticky) {
		is.showBanner(is.queue[0])
		// systemowy alarm dzwoni sam, a komunikaty wyspy są ciche
		if n := is.queue[0]; !is.cfg.NoSound && !n.Own && !n.Sticky {
			is.p.Ding()
		}
		is.queue = is.queue[1:]
	}
	if is.open && !is.hover && !is.dragging && is.tedit == nil && is.hexed == nil && is.dced == 0 && !is.lblOn && !is.todoOn && !is.cityOn && now-is.leftAt > 700 && now > is.stay {
		is.open = false
	}
	if is.tedit != nil && (!is.open || is.cfg.Page != pgTimer) {
		is.endTimerEdit(true)
	}
	if is.hexed != nil && (!is.open || is.cfg.Page != pgSettings) {
		is.endHexEdit(true)
	}
	if is.todoOn && (!is.open || is.cfg.Page != pgTodo) {
		is.endTodo(true)
	}
	if is.cityOn && (!is.open || is.cfg.Page != pgWeather) {
		is.endCity()
	}
	if d := is.t.YearDay(); d != is.todoDay { // nowy dzień: zrobione wczoraj zadania znikają
		is.todoDay = d
		is.todoNewDay()
	}
	if is.aed > 0 && (!is.open || is.cfg.Page != pgAlarm) {
		is.endLabel()
		is.aed = 0
	}
	if is.dced != 0 && (!is.open || is.cfg.Page != pgSettings || is.setTab != 2) {
		is.endDiscordEdit()
	}
	if is.cfg.HoverOpen && is.hover && !is.open && is.banner == nil && is.ring == "" && now-is.hoverAt > 380 && is.hoverAt > 0 {
		is.expand()
	}

	k := is.pick()
	if k != is.key {
		is.oldKey, is.key, is.fade = is.key, k, 0
		is.down = ""
	}
	is.fade += dt
	w, h, y, r := is.size(k)
	is.w.to, is.h.to, is.y.to, is.r.to = w, h, y, r
	_, b := is.activities()
	is.bub.to, is.peek.to, is.glow.to = 0, 0, 0
	if k.kind == vCompact && b != actNone && is.h.v < 46 {
		is.bub.to = 100
	}
	if (k.kind == vCompact || k.kind == vIdle) && (is.hover || now < is.peekUntil) {
		is.peek.to = 100
	}
	if k.kind >= vPage {
		is.glow.to = 100
	}
	if !is.started {
		is.started = true
		for _, s := range []*spring{&is.w, &is.h, &is.r} {
			s.v = s.to
		}
		is.y.v = -44
	}
	kk, c := float32(330), float32(25)
	if k.kind < vPage {
		kk, c = 380, 31
	}
	is.w.step(dt, kk, c)
	is.h.step(dt, kk, c+3)
	is.r.step(dt, kk, 2*float32(math.Sqrt(float64(kk))))
	is.y.step(dt, 300, 30)
	if is.bub.to > 0 {
		is.bub.step(dt, 260, 24)
	} else {
		is.bub.step(dt, 900, 60)
	}
	is.peek.step(dt, 300, 34)
	is.glow.step(dt, 200, 28)
	is.rollTitle(dt)
	is.tickNav(dt)
	is.tickSlide(dt)
	is.artA.to = is.glowTarget() * 100
	is.artA.step(dt, 400, 40)
	is.tickLyrics()
	is.stepLyrics(dt)
	is.rul.to = float32(is.cfg.Timer.Set) / 60 * tickGap
	if is.dragRul && is.rulMoved {
		is.rul.v, is.rul.vel, is.rul.to = is.rulAt*tickGap, 0, is.rulAt*tickGap
	}
	is.rul.step(dt, 300, 30)
	if is.lapAt == 0 {
		is.laps.to = 0
	} else {
		st := is.lapStep()
		is.laps.to = min(float32(is.lapAt)*st, is.lapEnd(st))
	}
	is.laps.step(dt, 300, 32)
	is.zoom.to, is.pos.to = is.cfg.Look.Size*100, is.cfg.Look.Pos*100
	is.zoom.step(dt, 260, 30)
	is.pos.step(dt, 200, 27)
	is.nt.to = 0
	if is.cfg.Look.Notch {
		is.nt.to = 100
	}
	is.nt.step(dt, 260, 33)
	is.volMix.to = 0
	if now < is.volUntil {
		is.volMix.to = 100
	}
	is.volMix.step(dt, 420, 40)
	if is.cfg.MuteUntil > 0 && now >= is.cfg.MuteUntil {
		is.cfg.MuteUntil = 0
		is.p.Save()
	}

	// słupki dźwięku
	if is.media != nil && is.media.Playing {
		amp := max(.3, float32(math.Pow(float64(clamp01(is.peak)), .7)))
		ph := [5]float64{0, 1.9, 4.1, 2.7, 5.6}
		sp := [5]float64{7.1, 9.3, 8.2, 10.4, 6.6}
		mx := [5]float32{.62, .9, 1, .84, .58}
		for i := range is.bars {
			n := float32(.5 + .34*math.Sin(is.anim*sp[i]+ph[i]) + .16*math.Sin(is.anim*sp[i]*1.73+ph[i]*2))
			to := clamp01((.18 + .95*n) * amp * mx[i])
			is.bars[i] += (to - is.bars[i]) * min(1, dt*16)
		}
	} else {
		for i := range is.bars {
			is.bars[i] += (.12 - is.bars[i]) * min(1, dt*9)
		}
	}
}

// wait zwraca, ile ms można odczekać do następnej klatki (0 = pełna płynność).
func (is *island) wait() int {
	for _, s := range []*spring{&is.w, &is.h, &is.y, &is.r, &is.bub, &is.peek, &is.glow, &is.volMix, &is.zoom, &is.pos, &is.nt, &is.rul, &is.laps, &is.lyr.y, &is.navA, &is.slide, &is.artA} {
		if !s.still() {
			return 0
		}
	}
	if is.fade < .3 || is.dragging || is.titleMove {
		return 0
	}
	if is.ring != "" {
		return 16
	}
	k := is.key.kind
	if k == vHidden && !is.hush() {
		return 60 // czekamy na kursor przy górnej krawędzi
	}
	if k == vHidden || k == vTuck {
		return 250
	}
	if is.focused || grace(is.leftAt, is.now) {
		return 30
	}
	if is.media != nil && is.media.Playing && ((k == vCompact && is.key.sub == actMedia) || (k == vPage && is.key.sub == pgMedia)) {
		return 33
	}
	if k == vPage && is.key.sub == pgStop && is.cfg.Stop.running() {
		return 33
	}
	if is.hover || k >= vPage {
		return 40
	}
	if a, _ := is.activities(); a != actNone {
		return 100
	}
	return 250
}

func grace(left, now int64) bool { return left > 0 && now-left < 450 }

// --- zdarzenia z systemu ---

func (is *island) setMedia(m *media) {
	old := is.media
	is.media = m
	if k := lyricsKey(m); k != is.lyr.want { // tytuł i wykonawca zmieniają się osobno: liczymy, od kiedy oba stoją
		is.lyr.want, is.lyr.wantAt = k, is.now
	}
	if m == nil {
		return
	}
	if m.Playing {
		is.mediaSeen = true
	}
	if old != nil && old.Playing && !m.Playing {
		is.mediaPausedAt = is.now
	}
	if m.Playing && m.Title != "" && (old == nil || old.Title != m.Title || old.App != m.App) {
		is.peekUntil = is.now + 3500
	}
}

// addNotif dodaje powiadomienie do listy; pop = wysuń baner.
func (is *island) addNotif(n *notif, pop bool) {
	if is.pairDiscord(n) {
		return
	}
	is.linkDiscord(n)
	if !n.Own {
		is.notifs = append([]*notif{n}, is.notifs...)
		if len(is.notifs) > 40 {
			is.notifs = is.notifs[:40]
		}
	}
	if pop && is.isMuted(n) {
		pop = false
		n.Seen = n.Seen || is.appMuted(n) >= 0
	}
	if pop && isCallNote(n) { // połączenie: zamiast zwykłego dymka baner z Odbierz / Odrzuć / Ignoruj
		n.Seen = true
		is.callRing(n)
		return
	}
	if pop {
		if len(is.queue) >= 4 {
			is.queue = is.queue[1:]
		}
		is.queue = append(is.queue, n)
	}
}

// linkDiscord dopisuje do powiadomienia kanał, z którego naprawdę przyszło.
func (is *island) linkDiscord(n *notif) {
	if n.Own || n.Channel != "" || len(is.dnotes) == 0 || !strings.HasPrefix(appToken(n.App), "discord") {
		return
	}
	if d := pickNote(is.dnotes, n.Title, n.Body, n.At); d != nil {
		d.used = true
		n.Channel, n.Where = d.Channel, d.Where
		if !sameBody(n.Body, d.Body) {
			n.Body = d.Body // widoczna treść zawsze należy do kanału, do którego pójdzie odpowiedź
		}
	}
}

// discordEvent: Discord sam zgłosił powiadomienie. Pokazujemy je od razu, nie czekając na Windows.
func (is *island) discordEvent(d discordNote) {
	p := &d
	is.dnotes = append(is.dnotes, p)
	if len(is.dnotes) > 100 {
		is.dnotes = is.dnotes[1:]
	}
	is.dcCount++
	is.dcLast = is.now
	for i := len(is.notifs) - 1; i >= 0; i-- { // od najstarszych
		is.linkDiscord(is.notifs[i])
	}
	if p.used || is.cfg.NoNotifs {
		return
	}
	// Windows zdążył pierwszy, a w treści nie ma czego porównać (emoji, obrazek): pokaż wersję
	// Discorda, żeby widoczna wiadomość i miejsce odpowiedzi zawsze do siebie pasowały
	var same *notif
	count := 0
	for _, n := range is.notifs {
		if isDiscordApp(n.App) && n.Channel == "" && strings.TrimSpace(n.Title) == strings.TrimSpace(p.Title) && gapMS(n.At, p.At) < 3000 &&
			(fold(plain(n.Body)) == "" || fold(plain(p.Body)) == "") {
			same = n
			count++
		}
	}
	p.used = true
	if count == 1 {
		same.Body, same.Channel, same.Where = p.Body, p.Channel, p.Where
		return
	}
	n := &notif{ID: is.freshID(), App: "com.squirrel.Discord.Discord", AppName: "Discord", Title: p.Title, Body: p.Body, At: is.now,
		Icon: is.dcIcon, Chat: true, Gone: true, Channel: p.Channel, Where: p.Where}
	if is.dcApp != "" {
		n.App = is.dcApp
	}
	p.n = n
	is.addNotif(n, true)
}

// freshID: numery nadawane przez wyspę są ujemne, żeby nie myliły się z numerami Windows.
func (is *island) freshID() int64 {
	is.lastID--
	return is.lastID - 1000000
}

func isDiscordApp(id string) bool { return strings.HasPrefix(appToken(id), "discord") }

// pairDiscord: czy to powiadomienie z Windows pokazaliśmy już prosto od Discorda.
func (is *island) pairDiscord(x *notif) bool {
	if x.Own || x.Channel != "" || !isDiscordApp(x.App) {
		return false
	}
	is.dcApp = x.App
	if x.Icon != nil {
		is.dcIcon = x.Icon
	}
	var best, titled *discordNote
	count := 0
	for _, d := range is.dnotes {
		if d.n == nil || d.paired || strings.TrimSpace(d.Title) != strings.TrimSpace(x.Title) {
			continue
		}
		g := gapMS(d.At, x.At)
		if sameBody(d.Body, x.Body) && g < 20000 && (best == nil || g < gapMS(best.At, x.At)) {
			best = d
		}
		if g < 5000 {
			titled = d
			count++
		}
	}
	if best == nil && count == 1 {
		best = titled
	}
	if best == nil {
		return false
	}
	best.paired = true
	best.n.WinID = x.ID
	if x.Icon != nil {
		best.n.Icon = x.Icon
	}
	for _, n := range is.notifs {
		if n == best.n {
			return true
		}
	}
	is.p.Dismiss(x.ID) // już załatwione w wyspie
	return true
}

// dismiss usuwa powiadomienie także z centrum powiadomień Windows.
func (is *island) dismiss(n *notif) {
	if n.WinID != 0 {
		is.p.Dismiss(n.WinID)
	} else {
		is.p.Dismiss(n.ID)
	}
}

// replaced: Windows podmienił treść powiadomienia pod tym samym numerem.
func (is *island) replaced(id int64) {
	for _, n := range is.notifs {
		if n.ID == id && n.Chat { // poprzednia wiadomość zostaje na liście
			n.ID, n.Gone = is.freshID(), true
			return
		}
		if n.WinID == id {
			n.WinID = 0
			return
		}
	}
	is.removeNotif(id)
}

func (is *island) discordState(state, info string) {
	is.dc.state, is.dc.info = state, info
	if state == "on" {
		is.dc.saved = true
	}
}

func (is *island) discordLinked() bool {
	return is.dc.state == "on" || is.dc.state == "wait" && is.dc.saved
}

func (is *island) endDiscordEdit() {
	if is.dced != 0 {
		is.dced = 0
		is.leftAt = is.now
		is.setFocus(false)
	}
}

// dropped: powiadomienie zniknęło z Windows. Discord kasuje swoje dymki po kilku sekundach,
// więc świeże wiadomości z czatów zostają u nas, żeby dało się na nie odpisać.
func (is *island) dropped(id int64) {
	for _, n := range is.notifs {
		if n.ID == id && n.Chat && (is.now-n.At < 15000 || is.banner == n) {
			n.Gone = true
			return
		}
		if n.WinID == id {
			if n.WinID = 0; is.now-n.At > 15000 && is.banner != n { // przeczytane w Discordzie
				is.removeNotif(n.ID)
			}
			return
		}
	}
	is.removeNotif(id)
}

// forgetGone usuwa załatwioną wiadomość, której Windows już nie pamięta.
func (is *island) forgetGone(n *notif) {
	if n.Gone {
		is.removeNotif(n.ID)
	}
}

func without(l []string, keep func(string) bool) []string {
	var out []string
	for _, s := range l {
		if keep(s) {
			out = append(out, s)
		}
	}
	return out
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// setBlocked: Windows nie dostarcza powiadomień, więc wyspa nie ma czego pokazać. Mówimy o tym raz.
func (is *island) setBlocked(l []string) {
	is.blocked = l
	still := func(s string) bool { return has(l, s) }
	is.cfg.Warned, is.cfg.SkipWarn = without(is.cfg.Warned, still), without(is.cfg.SkipWarn, still)
	for _, s := range l {
		if has(is.cfg.Warned, s) {
			continue
		}
		is.cfg.Warned = append(is.cfg.Warned, s)
		n := &notif{ID: -4, Own: true, Glyph: "belloff", AppName: appName, At: is.now, URI: "ms-settings:notifications",
			Title: s + tr(" is off in Windows"), Body: tr("Turn its notifications back on to see them here. To hide only the pop-ups, turn off banners.")}
		if s == "*" {
			n.Title, n.Body = tr("Windows notifications are off"), tr("Turn them back on in Windows Settings to see them here.")
		}
		is.addNotif(n, true)
	}
	is.p.Save()
}

// alert: widoczny powód, dla którego powiadomienia nie przychodzą, z przyciskiem naprawy.
func (is *island) alert() (text, btn, id string, hide bool) {
	if is.cfg.NoNotifs {
		return tr("Notifications are off here"), tr("Turn on"), "nenable", false
	}
	for _, s := range is.blocked {
		if has(is.cfg.SkipWarn, s) {
			continue
		}
		if s == "*" {
			return tr("Windows notifications are off"), tr("Fix"), "mwin", true
		}
		return s + tr(" is off in Windows"), tr("Fix"), "mwin", true
	}
	if n := len(is.cfg.Muted); n > 0 && !is.muteOpen && !is.quiet() {
		if n == 1 {
			return tr("Muted: ") + is.cfg.Muted[0].Name, tr("Unmute"), "munapp", false
		}
		var names []string
		for _, m := range is.cfg.Muted {
			names = append(names, m.Name)
		}
		return tr("Muted: ") + strings.Join(names, ", "), tr("Show"), "mopen", false
	}
	return
}

func (is *island) muteKey(n *notif) string {
	if n.App != "" {
		return n.App
	}
	return n.AppName
}

func (is *island) appMuted(n *notif) int {
	for i, m := range is.cfg.Muted {
		if m.ID == is.muteKey(n) {
			return i
		}
	}
	return -1
}

func (is *island) quiet() bool {
	return is.cfg.MuteUntil < 0 || is.cfg.MuteUntil > is.now
}

// isMuted: alarmy systemowe i komunikaty wyspy przechodzą zawsze.
func (is *island) isMuted(n *notif) bool {
	return !n.Own && !n.Sticky && (is.quiet() || is.appMuted(n) >= 0)
}

func (is *island) unmute(id string) {
	for i, m := range is.cfg.Muted {
		if m.ID == id {
			is.cfg.Muted = append(is.cfg.Muted[:i:i], is.cfg.Muted[i+1:]...)
			break
		}
	}
	is.p.Save()
}

func (is *island) removeNotif(id int64) {
	for i, n := range is.notifs {
		if n.ID == id {
			is.notifs = append(is.notifs[:i:i], is.notifs[i+1:]...)
			break
		}
	}
	for i, n := range is.queue {
		if n.ID == id {
			is.queue = append(is.queue[:i:i], is.queue[i+1:]...)
			break
		}
	}
	if is.banner != nil && is.banner.ID == id && is.rep == nil {
		is.closeBanner()
	}
	is.scroll = max(0, min(is.scroll, len(is.notifs)-3))
}

func (is *island) showBanner(n *notif) {
	is.banner, is.oldBanner = n, n
	is.bannerUntil = is.now + 6500
	if n.Own {
		is.bannerUntil = is.now + 12000
	}
	if n.Update != "" {
		is.bannerUntil = is.now + 20000
	}
	if n.Sticky {
		is.bannerUntil = is.now + 5*60000
	}
}

func (is *island) closeBanner() {
	is.banner = nil
	if is.rep != nil {
		is.p.ReplyCancel(is.rep.n)
		is.rep = nil
	}
	is.setFocus(false)
	if len(is.queue) == 0 {
		is.hoverAt = 0 // nie rozwijaj od razu po zamknięciu banera
	}
}

func (is *island) startRing(kind string, i int) {
	is.ring, is.ringAlarm = kind, i
	is.ringUntil = is.now + 3*60000
	if kind == "alarm" {
		is.ringUntil = is.now + 10*60000
	}
	if is.tedit != nil {
		is.endTimerEdit(false)
	}
	is.endHexEdit(true)
	is.endDiscordEdit()
	is.endLabel()
	is.open = false
	is.p.Ring(true)
}

func (is *island) stopRing() {
	is.ring = ""
	is.hoverAt = 0
	is.p.Ring(false)
}

// --- mysz ---

// inside sprawdza, czy punkt (logiczny, x względem środka ekranu) należy do wyspy.
func (is *island) inside(x, y float32) bool {
	if is.key.kind == vHidden {
		return false
	}
	if is.hover && y >= -4 && y <= 12 && abs(x) < max(112, is.w.v/2+20) {
		return true // kursor czeka przy samej krawędzi ekranu
	}
	m := float32(0)
	if is.hover {
		m = 10
	}
	top := is.y.v
	if is.hover {
		top = -4
	}
	right := is.w.v / 2
	if is.bub.v > 50 {
		right += is.bubGap() + is.bubH()
	}
	return x >= -is.w.v/2-m && x <= right+m && y >= top && y <= is.y.v+is.h.v+m
}

func (is *island) mouse(x, y float32) {
	is.mx, is.my = x, y
	in := is.inside(x, y) || is.dragging
	if is.key.kind == vHidden && !is.hush() && y >= 0 && y < 1.5 && abs(x) < 100 {
		if is.edgeAt == 0 {
			is.edgeAt = is.now
		}
		in = is.now-is.edgeAt >= 90
	} else {
		is.edgeAt = 0
	}
	if in && !is.hover {
		is.hover, is.hoverAt = true, is.now
	} else if !in && is.hover {
		is.hover, is.leftAt = false, is.now
	}
	if is.dragging {
		is.drag()
	}
}

func (is *island) drag() {
	if is.dragRul {
		is.dragRuler()
		return
	}
	if is.dragSl > 0 {
		s := &sliders[is.dragSl-1]
		x, w := sliderPos(is.dragSl - 1)
		is.slVal = s.snap(s.lo + (s.hi-s.lo)*clamp01((is.mx-is.pageLeft()-x)/w))
		if !s.late && is.slVal != *s.at(&is.cfg.Look) {
			*s.at(&is.cfg.Look) = is.slVal
		}
		return
	}
	if is.dragVol {
		is.volUntil = is.now + 1300
		if v := clamp01((is.mx - is.pageLeft() - seekX) / seekW); v != is.vol {
			is.volSet = is.now
			is.sendVol(0, v)
		}
		return
	}
	is.dragPos = clamp01((is.mx - is.pageLeft() - seekX) / seekW)
}

func (is *island) zoneAt() *zone {
	for i := len(is.zones) - 1; i >= 0; i-- {
		z := &is.zones[i]
		if is.mx >= z.x && is.mx < z.x+z.w && is.my >= z.y && is.my < z.y+z.h {
			return z
		}
	}
	return nil
}

// clickable: pod kursorem jest coś, co reaguje na kliknięcie („page” to samo tło).
func (is *island) clickable() bool {
	if is.dragging {
		return true
	}
	z := is.zoneAt()
	return is.hover && z != nil && !passive(z.id)
}

func (is *island) press() {
	is.down = ""
	if z := is.zoneAt(); z != nil {
		is.down, is.downArg = z.id, z.arg
		if z.id == "truler" {
			if is.tedit != nil {
				is.endTimerEdit(true)
			}
			is.dragging, is.dragRul, is.rulMoved, is.dragSl = true, true, false, 0
			is.rulX, is.rulFrom = is.mx, float32(is.cfg.Timer.Set)/60
		}
		if z.id == "seek" || z.id == "vol" || z.id == "slider" {
			is.dragging, is.dragVol, is.dragSl = true, z.id == "vol", 0
			if z.id == "slider" {
				is.dragSl = z.arg + 1
			}
			is.drag()
		}
	}
}

func (is *island) release() {
	if is.dragging {
		is.dragging, is.down = false, ""
		if is.dragRul {
			is.dragRul = false
			is.dropRuler()
			return
		}
		if is.dragSl > 0 {
			is.setSlider(is.dragSl-1, is.slVal)
			is.dragSl = 0
			return
		}
		if is.dragVol {
			return
		}
		if m := is.media; m != nil && m.Dur > 0 {
			m.Pos, m.PosAt = int64(is.dragPos*float32(m.Dur)), is.now
			is.p.Media("seek", m.Pos)
		}
		return
	}
	z := is.zoneAt()
	if z != nil && is.down == z.id && is.downArg == z.arg {
		is.click(z.id, z.arg)
	}
	is.down = ""
}

func (is *island) expand() {
	switch a, _ := is.activities(); a {
	case actMedia:
		is.cfg.Page = pgMedia
	case actTimer:
		is.cfg.Page = pgTimer
	case actStop:
		is.cfg.Page = pgStop
	default:
		if is.badge() > 0 {
			is.cfg.Page = pgNotif
		} else if !is.tabOn(is.cfg.Page) || (is.cfg.Page == pgMedia && is.media == nil) {
			is.cfg.Page = is.homeTab()
		}
	}
	is.openPage(is.cfg.Page)
}

func (is *island) openPage(p int) {
	if p == pgNotif {
		is.scroll = 0
		for _, n := range is.notifs {
			n.Seen = true
		}
	}
	is.muteOpen = false
	if p == pgSettings {
		is.autoOn = is.p.Autostart(false, false)
	}
	is.cfg.Page = p
	is.open = true
}

func wrapInt(v, n int) int { return ((v % n) + n) % n }

func (is *island) click(id string, arg int) {
	now := is.now
	tm, sw := &is.cfg.Timer, &is.cfg.Stop
	if is.tedit != nil && id != "tedit" {
		is.endTimerEdit(true)
	}
	if is.hexed != nil {
		is.endHexEdit(true)
	}
	if id != "dfield" {
		is.endDiscordEdit()
	}
	if id != "albl" {
		is.endLabel()
	}
	if id != "todoadd" && id != "todocheck" && id != "tododel" {
		is.endTodo(true)
	}
	if id != "wxcity" && id != "wxpick" {
		is.endCity()
	}
	switch id {
	case "todocheck", "tododel", "todoadd":
		is.clickTodo(id, arg)
	case "wdrink", "wsnooze", "won", "wset", "wgoal", "wglass", "wevery", "wundo":
		is.clickWater(id, arg)
	case "wxcity", "wxpick", "wxrefresh", "wxview":
		is.clickWeather(id, arg)
	case "caccept", "cdecline", "cignore":
		is.clickCall(id)
	case "expand":
		is.expand()
	case "bubble":
		switch arg {
		case actTimer:
			is.openPage(pgTimer)
		case actStop:
			is.openPage(pgStop)
		}
	case "hud":
		is.hudUntil = now
	case "nav":
		is.openPage(arg)
		is.p.Save()
	case "lyrics":
		is.cfg.Lyrics = !is.cfg.Lyrics
		is.p.Save()
	case "lyric": // kliknięta linijka tekstu: przewiń utwór do niej
		if m, l := is.media, is.lyr.res; m != nil && l != nil && arg >= 0 && arg < len(l.Lines) && m.CanSeek {
			m.Pos, m.PosAt = min(l.Lines[arg].At, m.Dur), now
			is.p.Media("seek", m.Pos)
		}
	case "menu":
		is.p.Menu()
	case "toggle":
		if m := is.media; m != nil {
			m.Pos, m.PosAt = m.pos(now), now
			m.Playing = !m.Playing
			if !m.Playing {
				is.mediaPausedAt = now
			} else {
				is.mediaSeen = true
			}
		}
		is.p.Media("toggle", 0)
	case "next", "prev":
		is.p.Media(id, 0)
	case "app":
		if is.media != nil {
			is.p.OpenApp(is.media.App)
			is.open = false
		}
	case "tedit":
		if is.tedit == nil {
			is.tedit = &editor{kind: "timer"}
		}
		is.setFocus(true)
	case "tstart":
		tm.start(now)
		is.p.Save()
	case "ttoggle":
		tm.toggle(now)
		is.p.Save()
	case "tadd":
		l := tm.left(now)
		if ms := int64(arg) * 1000; ms > 0 {
			tm.add(max(min(ms, maxTimer*1000-l), 0)) // najwyżej 2:00:00
		} else {
			tm.add(max(ms, 1000-l))
		}
		is.p.Save()
	case "tstop":
		tm.stop()
		is.p.Save()
	case "stoggle":
		sw.toggle(now)
		is.p.Save()
	case "slap":
		is.addLap()
		is.p.Save()
	case "sreset":
		sw.reset()
		is.lapAt, is.laps = 0, spring{}
		is.p.Save()
	case "ah", "am":
		d := 1
		if arg < 0 {
			d, arg = -1, -arg
		}
		is.bumpAlarm(arg-1, id == "ah", d)
	case "aon":
		a := &is.cfg.Alarms[arg]
		if a.Snooze > 0 && !a.On {
			a.Snooze = 0
		} else {
			a.On = !a.On
			a.schedule(is.t)
		}
		is.p.Save()
	case "anew":
		if len(is.cfg.Alarms) < maxAlarms {
			t := is.t.Add(time.Hour)
			is.cfg.Alarms = append(is.cfg.Alarms, alarm{H: t.Hour(), On: true})
			is.cfg.Alarms[len(is.cfg.Alarms)-1].schedule(is.t)
			is.editAlarm(len(is.cfg.Alarms) - 1)
			is.p.Save()
		}
	case "aedit":
		is.editAlarm(arg)
	case "albl":
		is.lblOn = true
		is.setFocus(true)
	case "arep":
		if is.aed > 0 {
			is.cfg.Alarms[is.aed-1].Daily = arg == 1
			is.p.Save()
		}
	case "adel":
		if i := is.aed - 1; i >= 0 {
			is.cfg.Alarms = append(is.cfg.Alarms[:i:i], is.cfg.Alarms[i+1:]...)
			is.aed = 0
			is.ascroll = max(0, min(is.ascroll, len(is.cfg.Alarms)-alarmRows))
			is.p.Save()
		}
	case "adone":
		is.aed = 0
		sort.SliceStable(is.cfg.Alarms, func(i, j int) bool {
			a, b := is.cfg.Alarms[i], is.cfg.Alarms[j]
			return a.H*60+a.M < b.H*60+b.M
		})
		is.p.Save()
	case "lang":
		is.cfg.Lang = []string{"", "pl"}[arg]
		polish.Store(arg == 1)
		is.p.Save()
	case "tabon":
		is.cfg.Tabs[arg].On = !is.cfg.Tabs[arg].On
		is.p.Save()
	case "tabup":
		is.cfg.Tabs[arg], is.cfg.Tabs[arg-1] = is.cfg.Tabs[arg-1], is.cfg.Tabs[arg]
		is.p.Save()
	case "tabdn":
		is.cfg.Tabs[arg], is.cfg.Tabs[arg+1] = is.cfg.Tabs[arg+1], is.cfg.Tabs[arg]
		is.p.Save()
	case "ringstop":
		is.stopRing()
	case "ringagain":
		if is.ring == "timer" {
			tm.start(now)
		} else {
			is.cfg.Alarms[is.ringAlarm].Snooze = now + 10*60000
		}
		is.stopRing()
		is.p.Save()
	case "bopen":
		if n := is.banner; n != nil && n.Update != "" { // szczegóły w ustawieniach
			is.closeBanner()
			is.setTab, is.stay = tabUpdates, now+2000
			is.openPage(pgSettings)
		} else if n != nil && n.Kind == "water" {
			is.closeBanner()
			is.stay = now + 2000
			is.openPage(pgWater)
		} else if n != nil {
			if n.Own {
				if n.URI != "" {
					is.p.OpenURI(n.URI)
				}
			} else {
				n.Seen = true
				is.p.OpenNotif(n)
			}
			is.closeBanner()
			is.forgetGone(n)
		}
	case "bact":
		if n := is.banner; n != nil {
			n.Seen = true
			is.p.ToastAction(n.ID, arg)
			is.closeBanner()
		}
	case "mopen":
		is.muteOpen = !is.muteOpen
	case "mute":
		switch arg {
		case 0:
			is.cfg.MuteUntil = now + 3600000
		case 1:
			t := is.t
			is.cfg.MuteUntil = time.Date(t.Year(), t.Month(), t.Day()+1, 8, 0, 0, 0, t.Location()).UnixMilli()
		case 2:
			is.cfg.MuteUntil = -1
		default:
			is.cfg.MuteUntil = 0
		}
		is.queue = nil
		is.muteOpen = false
		is.p.Save()
	case "munapp":
		if arg < len(is.cfg.Muted) {
			is.unmute(is.cfg.Muted[arg].ID)
		}
	case "nenable":
		is.cfg.NoNotifs = false
		is.p.Save()
	case "ahide":
		for _, s := range is.blocked {
			if !has(is.cfg.SkipWarn, s) {
				is.cfg.SkipWarn = append(is.cfg.SkipWarn, s)
				break
			}
		}
		is.p.Save()
	case "mwin":
		is.p.OpenURI("ms-settings:notifications")
	case "bmute":
		if n := is.banner; n != nil && !n.Own {
			n.Seen = true
			m := mutedApp{is.muteKey(n), n.AppName}
			if is.appMuted(n) < 0 {
				is.cfg.Muted = append([]mutedApp{m}, is.cfg.Muted...)
				is.p.Save()
			}
			var q []*notif
			for _, x := range is.queue {
				if !is.isMuted(x) {
					q = append(q, x)
				}
			}
			is.queue = q
			is.showBanner(&notif{ID: -3, Own: true, Glyph: "belloff", AppName: appName, Title: tr("Muted: ") + n.AppName,
				Body: tr("New notifications will only go to the list."), At: now, Undo: &m})
			is.bannerUntil = now + 5000
		}
	case "bundo":
		if n := is.banner; n != nil && n.Undo != nil {
			is.unmute(n.Undo.ID)
			is.closeBanner()
		}
	case "bignore": // zostaje na liście, tylko znika z ekranu
		if n := is.banner; n != nil {
			n.Seen = true
			is.closeBanner()
		}
	case "breply":
		if is.banner != nil {
			is.startReply(is.banner)
		}
	case "nreply":
		if arg < len(is.notifs) {
			n := is.notifs[arg]
			is.open = false
			is.showBanner(n)
			is.startReply(n)
		}
	case "rfield":
		is.setFocus(true)
	case "rsend":
		is.sendReply()
	case "ropen":
		if is.rep != nil {
			n := is.rep.n
			is.rep.state = "ok"
			is.closeBanner()
			is.p.OpenNotif(n)
		}
	case "rback":
		is.replyBack()
	case "rcancel":
		is.closeBanner()
	case "vis":
		is.cfg.Vis = arg
		is.p.Save()
	case "dfield":
		is.dced = arg
		e := is.editor()
		e.all, e.cur = len(e.txt) > 0, len(e.txt)
		is.setFocus(true)
	case "dportal":
		is.p.OpenURI("https://discord.com/developers/applications")
	case "dconnect":
		if len(is.dc.id.txt) > 14 && len(is.dc.secret.txt) > 14 {
			is.dc.state, is.dc.info, is.dc.saved = "wait", "", false
			is.stay = now + 4000
			is.p.DiscordConnect(is.dc.id.String(), is.dc.secret.String())
		} else {
			is.dc.state, is.dc.info = "error", tr("Paste the Application ID and Client Secret first.")
		}
	case "doff":
		is.dc.saved = false
		is.dc.id.txt, is.dc.secret.txt, is.dc.id.cur, is.dc.secret.cur = nil, nil, 0, 0
		is.p.DiscordConnect("", "")
	case "stab":
		is.setTab = arg
	case "swopen": // osobne okno ustawień
		is.p.Window("settings")
	case "color":
		set := [][]string{bgColors, accentColors}[arg/10]
		is.setColor(arg/10, set[arg%10])
	case "hex":
		is.hexed, is.hexFor = &editor{kind: "hex"}, arg
		is.setFocus(true)
	case "cover":
		is.cfg.Look.Round = arg == 1
		is.p.Save()
	case "style":
		is.cfg.Look.Notch = arg == 1
		is.stay = now + 3000 // wyspa przesuwa się spod kursora
		is.p.Save()
	case "blur":
		is.setBlur(!is.cfg.Look.BlurOn)
	case "navstyle": // na dole ikony albo kropki stron
		is.cfg.Look.Dots = arg == 1
		is.p.Save()
	case "lookreset":
		is.cfg.Look = defaultLook()
		is.stay = now + 3000
		is.p.Save()
	case "opt":
		switch arg {
		case 0:
			is.cfg.HoverOpen = !is.cfg.HoverOpen
		case 1:
			is.cfg.Full = !is.cfg.Full
		case 2:
			is.cfg.SysVol = !is.cfg.SysVol
			is.vol, is.volPend = -1, nil
			is.sendVol(0, -1)
		case 3:
			is.autoOn = is.p.Autostart(true, !is.autoOn)
		case 5:
			is.cfg.Seconds = !is.cfg.Seconds
		case 6:
			is.cfg.NoClock = !is.cfg.NoClock
		case 4:
			if is.cfg.NoSound = !is.cfg.NoSound; !is.cfg.NoSound && is.ring == "" {
				is.p.Ding() // od razu słychać, jak brzmi
			}
		}
		is.p.Save()
	case "bclose":
		if n := is.banner; n != nil {
			if n.Own {
				is.closeBanner()
			} else {
				is.dismiss(n)
				is.removeNotif(n.ID)
			}
		}
	case "nopen":
		if arg < len(is.notifs) {
			n := is.notifs[arg]
			is.p.OpenNotif(n)
			is.open = false
			is.forgetGone(n)
		}
	case "ndel":
		if arg < len(is.notifs) {
			n := is.notifs[arg]
			is.dismiss(n)
			is.removeNotif(n.ID)
		}
	case "nclear":
		for _, n := range is.notifs {
			is.dismiss(n)
		}
		is.notifs, is.scroll = nil, 0
	case "naccess":
		is.p.OpenURI("ms-settings:privacy-notifications")
	case "ucheck", "uget", "uretry", "urestart", "ugit", "uopt", "bupdate":
		is.clickUpdate(id, arg)
	}
}

func (is *island) setTimer(s int) {
	is.cfg.Timer.Set = min(max(s, 1), maxTimer)
}

// endTimerEdit kończy wpisywanie czasu; keep = zachowaj wpisaną wartość.
func (is *island) endTimerEdit(keep bool) {
	if is.tedit == nil {
		return
	}
	if v := typedSeconds(is.tedit.txt); keep && v > 0 {
		is.setTimer(v)
		is.p.Save()
	}
	is.tedit = nil
	is.leftAt = is.now
	is.setFocus(false)
}

func (is *island) setFocus(on bool) {
	if on || is.focused {
		is.focused = on
		is.p.Focus(on)
	}
}

// focusLost: użytkownik kliknął w inne okno.
func (is *island) focusLost() {
	is.focused = false
	if is.tedit != nil {
		is.endTimerEdit(true)
	}
	is.endHexEdit(true)
	is.endDiscordEdit()
	is.endLabel()
	is.endTodo(true)
	is.endCity()
}

func (is *island) editor() *editor {
	if is.lblOn {
		return &is.lbl
	}
	if is.todoOn {
		return &is.todoEd
	}
	if is.cityOn {
		return &is.cityEd
	}
	if is.dced != 0 {
		return []*editor{&is.dc.id, &is.dc.secret}[is.dced-1]
	}
	if is.tedit != nil {
		return is.tedit
	}
	if is.hexed != nil {
		return is.hexed
	}
	if is.rep != nil && is.rep.state == "type" {
		return &is.rep.ed
	}
	return nil
}

func (is *island) typed(s string) {
	if e := is.editor(); e != nil {
		e.insert(s)
	}
}

func (is *island) keydown(vk int, ctrl bool) {
	e := is.editor()
	switch {
	case vk == 0x1B: // Esc
		if is.tedit != nil {
			is.endTimerEdit(false)
		} else if is.hexed != nil {
			is.endHexEdit(false)
		} else if is.dced != 0 {
			is.endDiscordEdit()
		} else if is.lblOn {
			is.endLabel()
		} else if is.todoOn {
			is.endTodo(false)
		} else if is.cityOn {
			is.endCity()
		} else if is.rep != nil {
			is.replyBack()
		}
	case e == nil:
	case vk == 0x0D: // Enter
		if is.tedit != nil {
			ok := typedSeconds(is.tedit.txt) > 0
			is.endTimerEdit(true)
			if ok {
				is.cfg.Timer.start(is.now)
				is.p.Save()
			}
		} else if is.hexed != nil {
			is.endHexEdit(true)
		} else if is.dced != 0 {
			is.endDiscordEdit()
		} else if is.lblOn {
			is.endLabel()
		} else if is.todoOn {
			is.addTask() // pole zostaje otwarte na następne zadanie
		} else if is.cityOn {
			is.searchCity()
		} else {
			is.sendReply()
		}
	case vk == 'V' && ctrl:
		e.insert(is.p.Clipboard())
	default:
		e.key(vk, ctrl)
	}
}

// --- odpisywanie ---

func (is *island) startReply(n *notif) {
	n.Seen = true
	is.rep = &reply{n: n, state: "open", ed: editor{kind: "reply"}, until: is.now + 6000}
	is.rep.ed.insert(n.Draft)
	is.p.ReplyStart(n)
}

// replyBack cofa wybór „Reply”: wraca do przycisków Reply / Open / Ignore, tekst zostaje na później.
func (is *island) replyBack() {
	r := is.rep
	if r == nil || r.state == "send" || r.state == "ok" {
		return
	}
	r.n.Draft = r.ed.String()
	is.rep = nil
	is.p.ReplyCancel(r.n)
	is.setFocus(false)
	is.bannerUntil = is.now + 8000
}

// replyReady: rozmowa przygotowana, można pisać.
func (is *island) replyReady(id int64) {
	if is.rep != nil && is.rep.n.ID == id && is.rep.state == "open" {
		is.rep.state = "type"
		is.setFocus(true)
	}
}

func (is *island) sendReply() {
	r := is.rep
	if r == nil || r.state != "type" || len(splitWords(r.ed.String())) == 0 {
		return
	}
	r.state, r.until = "send", is.now+45000
	is.focused = false // fokus przejmuje komunikator
	is.p.ReplySend(r.n, r.ed.String())
}

func (is *island) replyDone(id int64, ok bool, msg string) {
	r := is.rep
	if r == nil || r.n.ID != id {
		return
	}
	r.msg = msg
	if ok {
		r.n.Draft = ""
		is.forgetGone(r.n)
		r.state, r.until = "ok", is.now+1600
	} else {
		r.state, r.until = "fail", is.now+15000
	}
}

func (is *island) tickReply() {
	r := is.rep
	if r == nil {
		return
	}
	is.bannerUntil = is.now + 1000
	switch r.state {
	case "open":
		if is.now > r.until {
			is.replyReady(r.n.ID)
		}
	case "type":
		if is.focused || is.hover || len(r.ed.txt) > 0 && is.now-is.leftAt < 180000 {
			r.until = is.now + 12000
		}
		if is.now > r.until {
			is.closeBanner()
		}
	case "send":
		if is.now > r.until {
			is.replyDone(r.n.ID, false, tr("The chat app isn't responding."))
		}
	default:
		if is.now > r.until && !(r.state == "fail" && is.hover) {
			is.closeBanner()
		}
	}
}

// volStep: zmiana głośności wysłana do systemu.
type volStep struct {
	seq        int
	delta, abs float32
	at         int64
}

func (s volStep) apply(v float32) float32 {
	switch {
	case s.delta != 0:
		return clamp01(v + s.delta)
	case s.abs >= 0:
		return s.abs
	}
	return v
}

// sendVol zmienia głośność od razu na wyspie i zleca to samo systemowi.
func (is *island) sendVol(delta, abs float32) {
	is.volSeq++
	st := volStep{is.volSeq, delta, abs, is.now}
	is.volPend = append(is.volPend, st)
	if is.vol >= 0 || abs >= 0 && delta == 0 {
		is.vol = st.apply(is.vol)
	}
	is.p.Volume(is.volSeq, delta, abs)
}

// volume dostaje z systemu głośność po poleceniu nr seq. Liczy się ona zawsze,
// także gdy ktoś zmienił głośność w Windows; na wierzch idą tylko zmiany, których system jeszcze nie wykonał.
func (is *island) volume(v float32, seq int) {
	k := 0
	for _, s := range is.volPend {
		if s.seq > seq && is.now-s.at < 3000 {
			is.volPend[k] = s
			k++
		}
	}
	is.volPend = is.volPend[:k]
	if v < 0 {
		return
	}
	for _, s := range is.volPend {
		v = s.apply(v)
	}
	is.vol = v
}

func (is *island) say(s string) { is.hint, is.hintTill = s, is.now+3500 }

func (is *island) bumpAlarm(i int, hour bool, d int) {
	if i < 0 || i >= len(is.cfg.Alarms) { // kliknięcie z poprzedniej klatki, a alarmu już nie ma
		return
	}
	a := &is.cfg.Alarms[i]
	if hour {
		a.H = wrapInt(a.H+d, 24)
	} else {
		a.M = wrapInt(a.M+d, 60)
	}
	a.schedule(is.t)
	is.p.Save()
}

func (is *island) wheel(d int) {
	k := is.key
	if k.kind == vPage {
		is.wheelPage(d) // samo kółko działa tylko na elementach, które go używają; strony zmienia Ctrl + kółko
		return
	}
	if is.media != nil && k.kind == vCompact && k.sub == actMedia {
		is.volSet, is.volUntil = is.now, is.now+1300
		is.sendVol(float32(d)*.04, -1)
	}
}

// wheelCtrl: Ctrl + kółko nad rozwiniętą wyspą zmienia stronę, cokolwiek jest pod kursorem
// (w dół: następna strona). Każde zdarzenie od razu, animacja przesuwania nadąża.
func (is *island) wheelCtrl(d int) {
	if is.key.kind == vPage {
		is.navStep(-d)
	}
}

// wheelPage: kółko nad elementem strony, który sam go używa: oś czasu muzyki (głośność), podziałka
// i czas minutnika, przewijane listy powiadomień i alarmów, flagi stopera, suwaki, godzina alarmu.
// Zwraca false, gdy pod kursorem nie ma takiego elementu.
func (is *island) wheelPage(d int) bool {
	k := is.key
	for i := len(is.zones) - 1; i >= 0; i-- {
		z := is.zones[i]
		if is.mx < z.x || is.mx >= z.x+z.w || is.my < z.y || is.my >= z.y+z.h {
			continue
		}
		switch z.id {
		case "tlarea", "seek", "vol":
			if k.sub == pgMedia && is.media != nil {
				is.volSet, is.volUntil = is.now, is.now+1300
				is.sendVol(float32(d)*.04, -1)
				return true
			}
		case "truler", "tedit":
			if k.sub == pgTimer && !is.cfg.Timer.active() {
				is.endTimerEdit(true)
				if z.id == "tedit" && is.mx > z.x+z.w*.55 { // nad sekundami: co 10 s
					is.setTimer(max(is.cfg.Timer.Set+d*10, 10))
					is.p.Save()
				} else {
					is.rollTimer(d)
				}
				return true
			}
		case "nopen", "nreply", "ndel":
			if len(is.notifs) > 3 {
				is.scroll = max(0, min(is.scroll-d, len(is.notifs)-3))
				return true
			}
		case "todocheck", "tododel":
			if len(is.cfg.Todo) > todoRows {
				is.tscroll = max(0, min(is.tscroll-d, len(is.cfg.Todo)-todoRows))
				return true
			}
		case "aedit", "aon":
			if is.aed == 0 && len(is.cfg.Alarms) > alarmRows {
				is.ascroll = max(0, min(is.ascroll-d, len(is.cfg.Alarms)-alarmRows))
				return true
			}
		case "laps":
			if is.lapEnd(is.lapStep()) > 0 { // w dół: starsze flagi
				is.rollLaps(-d)
				return true
			}
		case "slider":
			s := &sliders[z.arg]
			is.setSlider(z.arg, *s.at(&is.cfg.Look)+float32(d)*s.step)
			return true
		case "ah", "am":
			i := z.arg
			if i < 0 {
				i = -i
			}
			is.bumpAlarm(i-1, z.id == "ah", d)
			return true
		}
	}
	return false
}

// passive: strefy, które nie reagują na kliknięcie (tło strony, dół wyspy, obszary dla kółka).
func passive(id string) bool {
	return id == "page" || id == "navbar" || id == "tlarea" || id == "laps"
}

// setActions dopina do powiadomienia oryginalne przyciski z dymka Windows.
func (is *island) setActions(id int64, names []string) {
	for _, n := range is.notifs {
		if n.ID == id {
			n.Actions = names
		}
	}
}

// setChat: dymek ma własne pole odpowiedzi, więc to wiadomość.
func (is *island) setChat(id int64) {
	for _, n := range is.notifs {
		if n.ID == id {
			n.Chat = true
		}
	}
}

// tickNav: kropki stron wysuwają się po najechaniu na dół wyspy (przy ikonach to bez znaczenia).
func (is *island) tickNav(dt float32) {
	page := is.key.kind == vPage && is.hover
	if !page {
		is.navHot = false
	}
	is.navA.to = 0
	if page && is.navHot && !is.dragging && is.cfg.Look.Dots {
		is.navA.to = 100
	}
	is.navA.step(dt, 400, 40)
}

// tickSlide: położenie w kolejności stron goni bieżącą stronę; przy otwieraniu wyspy od razu na miejscu.
func (is *island) tickSlide(dt float32) {
	at, _ := is.navAt()
	is.slide.to = float32(at) * 100
	if is.key.kind != vPage || is.oldKey.kind != vPage && is.fade < .05 {
		is.slide.v, is.slide.vel = is.slide.to, 0
		return
	}
	is.slide.step(dt, 190, 27) // krytyczne tłumienie: szybko, bez odbicia
}
