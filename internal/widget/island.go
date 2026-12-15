package widget

// Model wyspy: stan, wybór widoku, animacje, obsługa myszy. Bez zależności od systemu.

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"wyspa/internal/calendar"
	"wyspa/internal/gfx"
	"wyspa/internal/lyrics"
	"wyspa/internal/textutil"
	"wyspa/internal/update"
	"wyspa/internal/version"
	"wyspa/internal/weather"
)

type Media struct {
	App, AppName, Title, Artist string
	Album                       string
	Playing                     bool
	Pos, Dur, PosAt             int64
	CanSeek, CanNext, CanPrev   bool
	NoTime                      bool  // znamy położenie suwaka, ale nie czas utworu
	Start                       int64 // początek osi czasu odtwarzacza (100 ns)
	Art                         *gfx.Pic
}

func (m *Media) pos(now int64) int64 {
	p := m.Pos
	if m.Playing && !m.NoTime {
		p += now - m.PosAt
	}
	return min(max(p, 0), m.Dur)
}

// battery: stan baterii laptopa; ok = false, gdy komputer jej nie ma.
type Battery struct {
	Ok, Charging bool
	Pct          float32 // 0..1
}

type Notif struct {
	ID                        int64
	App, AppName, Title, Body string
	At                        int64
	Icon                      *gfx.Pic
	Seen, Sticky, Own, Chat   bool
	Gone                      bool      // aplikacja sama skasowała dymek, zostaje na naszej liście
	WinID                     int64     // numer tego samego powiadomienia w Windows
	Channel, Where            string    // dokładny kanał Discorda i jego serwer
	Draft                     string    // niewysłana odpowiedź, wraca po ponownym „Reply”
	Undo                      *mutedApp // komunikat o wyciszeniu z przyciskiem „Cofnij”
	Actions                   []string  // oryginalne przyciski dymka Windows
	Glyph                     string    // ikona dla komunikatów wyspy
	URI                       string
	Update                    string     // wersja, którą można zainstalować z tego banera
	Kind                      string     // własne banery z przyciskami: "water" (przypomnienie o wodzie)
	Media                     []*dcMedia // obrazki z wiadomości Discorda
	Rich                      string     // treść z emotkami Discorda (znaki zastąpione obrazkami); "" = Body
}

type platform interface {
	Media(cmd string, arg int64)
	OpenApp(aumid string)
	OpenNotif(n *Notif)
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
	ClipSeq() uint32                                       // numer zmiany schowka; rośnie przy każdym skopiowaniu
	ClipText() (string, bool)                              // tekst ze schowka; false = brak tekstu albo aplikacja prosi o pominięcie (np. menedżer haseł)
	SetClip(text string)                                   // wkłada tekst do schowka
	Calendar(url string)                                   // pobiera kalendarz ICS w tle; wynik wraca przez CalendarResult
	ShelfOpen(path string)                                 // otwiera plik z półki
	ShelfReveal(path string)                               // pokazuje plik w Eksploratorze
	ShelfCopy(path string)                                 // wkłada plik do schowka (Ctrl+V wkleja go w folderze, mailu, komunikatorze)
	ShelfInfo(path string) (size int64, dir bool, ok bool) // rozmiar pliku i czy to folder; ok == false: nie ma go już na dysku
	ShelfThumb(path string)                                // podgląd pliku od Windows w tle; wynik przez ThumbDone
	Apps() []string                                        // pliki uruchomionych programów z oknami (do przypięcia nawyku)
	FetchMedia(url string)                                 // pobiera obrazek z Discorda w tle; wynik przez MediaDone
	SaveFile(name string, data []byte)                     // okno „Zapisz jako”; wynik przez FileSaved
	OpenFile()                                             // okno „Otwórz” (plik z motywami); wynik przez FileOpened
	ReplyStart(n *Notif)
	ReplySend(n *Notif, text string)
	ReplyCancel(n *Notif)
	DiscordConnect(id, secret string) // puste id = rozłącz
	Autostart(set, on bool) bool
	Lyrics(q lyrics.Query)                      // tekst piosenki z LRCLIB; wynik wraca przez lyricsResult
	Weather(lat, lon float64)                   // pogoda z Open-Meteo; wynik wraca przez weatherResult
	FindCity(name string)                       // wyszukiwanie miasta; wynik wraca przez cityResult
	CheckUpdate()                               // wynik wraca przez updateResult
	InstallUpdate(r *update.Release, user bool) // pobiera i podmienia plik programu: updateProgress, updateReady albo updateFailed; user = kliknięte
	Restart()                                   // uruchamia program od nowa (po aktualizacji)
	Window(name string)                         // osobne okno: "settings" (ustawienia) albo "welcome" (powitanie)
	Quit()                                      // zamyka program
}

// reply to trwające odpisywanie na wiadomość.
type reply struct {
	n     *Notif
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
	Vis        int          `json:"widocznosc"`
	HoverOpen  bool         `json:"rozwijaj_po_najechaniu"`
	NoNotifs   bool         `json:"bez_powiadomien"`
	NoSound    bool         `json:"bez_dzwieku"`
	Full       bool         `json:"na_pelnym_ekranie"`
	SysVol     bool         `json:"kolko_glosnosc_systemu"`
	Welcomed   bool         `json:"powitanie"`
	Page       int          `json:"strona"`
	Look       look         `json:"wyglad"`
	MuteUntil  int64        `json:"cisza_do"` // 0 = brak, -1 = do odwołania
	Muted      []mutedApp   `json:"wyciszone"`
	Warned     []string     `json:"ostrzezono"`         // o tych blokadach już powiadomiono
	SkipWarn   []string     `json:"ukryte_ostrzezenia"` // te użytkownik ukrył
	Timer      timerState   `json:"minutnik"`
	Stop       stopwatch    `json:"stoper"`
	Alarms     []alarm      `json:"alarmy"`
	Seconds    bool         `json:"sekundy"`
	Lang       string       `json:"jezyk"` // "" angielski, "pl" polski
	Tabs       []tabItem    `json:"katalogi"`
	Todo       []task       `json:"zadania"`
	Water      water        `json:"woda"`
	Weather    weather.Cfg  `json:"pogoda"`
	WxView     int          `json:"pogoda_widok"`     // wxFull albo wxCompact
	Lyrics     bool         `json:"napisy"`           // napisy do muzyki z LRCLIB
	NoClock    bool         `json:"bez_zegara"`       // data i godzina ukryte
	ClipOn     bool         `json:"historia_schowka"` // zapamiętuj skopiowane teksty (tylko w pamięci)
	Cal        calendar.Cfg `json:"kalendarz"`
	CalView    int          `json:"kalendarz_widok"` // calFull albo calCompact
	Clocks     []worldClock `json:"zegary"`          // strefy czasowe: miasta
	ClockStyle int          `json:"zegary_styl"`     // clockDigit albo clockDial
	Habits     []habit      `json:"nawyki"`
	Food       food         `json:"kalorie"`
	Perf       perfCfg      `json:"wydajnosc"`
	Shelf      []shelfItem  `json:"polka"`
	ShelfOff   bool         `json:"bez_polki"`     // nie przyjmuj upuszczanych plików
	ShelfRows  int          `json:"polka_wiersze"` // siatka plików: wiersze (1–6)
	ShelfCols  int          `json:"polka_kolumny"` // i kolumny (1–8); 0: domyślnie 1×5
	PageMode   int          `json:"tryb_stron"`    // pageActive albo pageStatic: co otworzyć po rozwinięciu
	Mini       bool         `json:"mini"`          // malutka wyspa, rozwijana tylko kliknięciem ze skrótem
	Keys       keys         `json:"skroty"`
	Themes     []theme      `json:"motywy"`                // własne motywy
	NoDcMedia  bool         `json:"bez_obrazkow_discorda"` // nie pobieraj obrazków, GIF-ów i emotek z Discorda

	NoUpdCheck bool   `json:"bez_sprawdzania_aktualizacji"`
	AutoUpdate bool   `json:"aktualizuj_sam"`
	UpdAsked   string `json:"aktualizacja_zgloszona"` // o tej wersji już powiadomiono, i kiedy
	UpdAskedAt int64  `json:"aktualizacja_zgloszona_o"`
	UpdDone    string `json:"aktualizacja_zainstalowana"` // ostatnio zainstalowane wydanie
	LastVer    string `json:"wersja"`                     // wersja przy poprzednim uruchomieniu
}

func DefaultConfig() config {
	return config{Look: defaultLook(), Page: PgTimer, Timer: timerState{Set: 300}, Alarms: []alarm{{H: 7}, {H: 8, M: 30}, {H: 22}}}
}

const (
	VHidden = iota
	vTuck
	vIdle
	vCompact
	vMini // malutka wyspa (tryb mini)
	VPage
	vBanner
	vRing
	vHud // krótki komunikat, np. podłączona ładowarka
)

const (
	PgMedia = iota
	PgTimer
	PgStop
	pgAlarm
	pgNotif
	PgSettings
	pgWater   // przypomnienie o wodzie
	pgTodo    // lista zadań
	pgWeather // pogoda
	pgClip    // historia schowka
	pgCal     // kalendarz
	pgShelf   // półka na pliki
	pgWorld   // strefy czasowe (zegary miast)
	pgHabit   // śledzenie nawyków
	pgFood    // licznik kalorii
	pgPerf    // wydajność komputera
)

// tabPages: strony, które można ukryć i przestawiać w ustawieniach (bez ustawień, które są zawsze ostatnie).
var TabPages = []int{PgMedia, PgTimer, PgStop, pgAlarm, pgNotif, pgWater, pgTodo, pgWeather, pgClip, pgCal, pgShelf, pgWorld, pgHabit, pgFood, pgPerf}

const (
	actNone = iota
	actMedia
	actTimer
	actStop
)

type ViewKey struct {
	Kind int
	Sub  int64
}

type spring struct{ v, vel, To float32 }

func (s *spring) step(dt, k, c float32) {
	for dt > 0 {
		h := min(dt, 1.0/240)
		s.vel += (k*(s.To-s.v) - c*s.vel) * h
		s.v += s.vel * h
		dt -= h
	}
	if s.Still() {
		s.v, s.vel = s.To, 0
	}
}
func (s *spring) Still() bool {
	return abs(s.v-s.To) < .05 && abs(s.vel) < .5
}

func abs(v float32) float32 { return float32(math.Abs(float64(v))) }

type zone struct {
	x, y, w, h float32
	id         string
	arg        int
}

type Island struct {
	p   platform
	Cfg config

	media         *Media
	lyr           lyricsState
	batt          Battery
	battSeen      bool   // był już pierwszy odczyt baterii (start programu to nie podłączenie ładowarki)
	hud           string // krótki komunikat: "charge"
	hudUntil      int64
	mediaPausedAt int64
	mediaSeen     bool // coś grało od startu programu
	peekUntil     int64
	Peak          float32
	Bass          float32 // siła uderzenia basu (125 Hz) 0..1: gradient przy napisach pulsuje w rytm
	bars          [5]float32

	Notifs      []*Notif
	queue       []*Notif
	banner      *Notif
	oldBanner   *Notif
	prevBanner  *Notif              // baner zastąpiony nowszym powiadomieniem (do przenikania)
	Mods        int                 // modyfikatory wciśnięte przy ostatnim zdarzeniu myszy (ModCtrl…), ustawia platforma
	HotBusy     [HkN]bool           // tego skrótu nie udało się zarejestrować (zajęty przez inny program)
	miniNudge   int64               // kiedy kliknięto mini wyspę bez skrótu
	KeyRec      bool                // okno ustawień nagrywa nowy skrót: globalne skróty są na ten czas wyłączone
	themeMsg    string              // wynik importu albo eksportu motywów (w oknie ustawień)
	dcPics      map[string]*dcMedia // obrazki i emotki z Discorda według adresu (tylko w pamięci)
	dcRunes     map[rune]*dcMedia   // emotki według znaku w tekście
	dcRune      int
	bannerUntil int64
	rep         *reply
	dnotes      []*DiscordNote // zgłoszenia od samego Discorda
	Dc          struct {
		state, info string // off, wait, auth, on, error
		Saved       bool   // połączenie było już kiedyś zatwierdzone
		id, secret  editor
	}
	upd       updState
	DcCount   int
	dcLast    int64 // kiedy Discord ostatnio coś zgłosił
	dcApp     string
	dcIcon    *gfx.Pic
	lastID    int64
	dced      int      // edytowane pole: 1 ID, 2 Secret
	blocked   []string // blokady w ustawieniach Windows: "*" = wszystkie, inaczej nazwa aplikacji
	AccessBad bool     // brak zgody na odczyt powiadomień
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
	clips                      []clipEntry
	clipSeq                    uint32 // ostatni znany numer zmiany schowka
	clipPoll                   int64  // kiedy ostatnio pytaliśmy o schowek
	clipInit                   bool   // numer zmiany schowka jest już znany
	clipFlash, clipFlashAt     int64  // wpis, który właśnie skopiowano z historii, i do kiedy to pokazać
	cscroll                    int    // pierwszy widoczny wpis historii
	cal                        []calendar.Event
	calAt, calAsked            int64 // kiedy ostatnio pobrano kalendarz i kiedy ostatnio o niego pytano
	calBusy, calErr            bool
	calMsg                     string          // błąd wpisanego linku (bez samego linku)
	calDone                    map[string]bool // wydarzenia, o których już przypomniano
	calSel                     time.Time       // dzień wybrany w kalendarzu (zero: dzisiaj)
	sscroll                    int             // pierwszy widoczny plik na półce
	shelfChk                   int64           // kiedy ostatnio sprawdzano, czy pliki jeszcze są
	shelfFlash                 string          // plik, który właśnie skopiowano do schowka
	shelfFlashAt               int64
	shelfIn                    map[string]int64    // kiedy upuszczony plik zaczyna spadać na swoje miejsce
	shelfAnim                  int64               // do kiedy trwa animacja upuszczania
	shelfPos                   spring              // przewinięcie półki (w kafelkach ×100)
	fileMeta                   map[string]fileMeta // rozmiary plików z półki (tylko w pamięci)
	thumbs                     map[string]*thumb   // podglądy plików z półki (tylko w pamięci)
	grab                       shelfGrab           // wciśnięty kafelek pliku
	dragOut                    string              // plik, który platforma ma zacząć przeciągać poza wyspę
	swOpen                     int                 // kategoria, którą ma pokazać okno ustawień po otwarciu
	wSet                       bool                // na stronie wody zamiast wykresu widać ustawienia
	wx                         *weather.Now
	wxBusy, wxErr              bool
	wxAsked                    int64
	cityEd                     editor // wpisywane miasto
	cityOn                     bool
	cities                     []weather.City
	cityBusy, cityErr          bool
	cityFor                    string  // na co są wyniki wyszukiwania miasta: "" pogoda, "clock" zegar strefy czasowej
	fgApp                      string  // program na pierwszym planie (nawyki z przypiętym programem)
	habitAcc                   float32 // ułamek sekundy do policzenia w nawykach
	hscroll                    int     // pierwszy widoczny nawyk
	habitPos                   spring  // przewinięcie kart nawyków (w kartach ×100)
	foodEdit                   int     // wpisywanie przy posiłku: 2*numer+1 opis dania, 2*numer+2 kalorie; 0 = nie
	foodEd                     editor
	fscroll                    int       // pierwszy widoczny posiłek
	perf                       perfState // odczyty strony Wydajność
	cityNone                   bool
	prevVer                    string // wersja przed aktualizacją (ekran powitalny)
	ascroll                    int
	dragSl                     int // przeciągany suwak ustawień (numer+1)
	slVal                      float32
	NoBlur                     bool   // system nie pozwala podejrzeć tła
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
	Focused                    bool
	autoOn                     bool
	slide                      spring // położenie w kolejności stron (x100), przesuwanie przy zmianie strony
	ArtA                       spring // ile koloru okładki w tle (x100): napisy na stronie muzyki i na małej wyspie

	ring      string // "", "timer", "alarm"
	ringAlarm int
	ringUntil int64

	open                  bool
	Hover                 bool
	hoverAt, LeftAt       int64
	Maximized, Fullscreen bool

	Key, oldKey ViewKey
	fade        float32 // sekundy od zmiany widoku
	W, H, Y, r  spring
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

	Now  int64
	t    time.Time
	anim float64 // zegar animacji (s)
}

func NewIsland(p platform, cfg config) *Island {
	is := &Island{p: p, Cfg: cfg, mx: -9999, my: -9999, vol: -1}
	if is.Cfg.Timer.Set < 1 {
		is.Cfg.Timer.Set = 300
	}
	is.Cfg.Timer.Set = min(is.Cfg.Timer.Set, maxTimer)
	is.rul.v = float32(is.Cfg.Timer.Set) / 60 * tickGap
	is.Cfg.Look.fix()
	is.Cfg.Water.fix()
	is.Cfg.Keys.fix()
	if is.Cfg.PageMode != pageStatic {
		is.Cfg.PageMode = pageActive
	}
	is.fixTabs()
	is.setTab = tabGeneral
	is.lbl.kind = "label"
	Polish.Store(is.Cfg.Lang == "pl")
	is.Dc.state = "off"
	is.Dc.id.kind, is.Dc.secret.kind = "id", "secret"
	is.zoom.v, is.pos.v = is.Cfg.Look.Size*100, is.Cfg.Look.Pos*100
	gfx.Inline = is.inlinePic // własne emotki Discorda w tekście
	if is.Cfg.Look.Notch {
		is.nt.v = 100
	}
	return is
}

// --- co pokazać ---

func (is *Island) mediaActive() bool {
	m := is.media
	if m == nil {
		return false
	}
	if _, ok := is.lyricNow(); ok { // napisy: mała wyspa z tekstem jest cały czas widoczna
		return true
	}
	return is.mediaSeen && (m.Playing || is.Now-is.mediaPausedAt < 20000)
}

func (is *Island) activities() (a, b int) {
	var l []int
	if is.mediaActive() {
		l = append(l, actMedia)
	}
	if is.Cfg.Timer.active() {
		l = append(l, actTimer)
	}
	if is.Cfg.Stop.running() || (is.Cfg.Stop.active() && len(l) == 0) {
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

func (is *Island) unseen() int {
	n := 0
	for _, x := range is.Notifs {
		if !x.Seen {
			n++
		}
	}
	return n
}

func (is *Island) pick() ViewKey {
	if is.ring != "" {
		return ViewKey{vRing, int64(len(is.ring))}
	}
	if is.Hush() && !(is.banner != nil && (is.banner.Sticky || is.rep != nil)) {
		return ViewKey{VHidden, 0}
	}
	if is.banner != nil {
		return ViewKey{vBanner, is.banner.ID}
	}
	if is.hudOn() {
		return ViewKey{vHud, 0}
	}
	if is.open {
		return ViewKey{VPage, int64(is.Cfg.Page)}
	}
	a, _ := is.activities()
	near := is.Hover || (is.LeftAt > 0 && is.Now-is.LeftAt < 350)
	_, lyr := is.lyricNow()
	if a != actNone && (is.Cfg.Vis != visHidden || near || is.Now < is.volUntil || is.Now < is.peekUntil || a == actMedia && lyr) {
		if is.Cfg.Mini {
			return ViewKey{vMini, int64(a)}
		}
		return ViewKey{vCompact, int64(a)}
	}
	if near || is.Cfg.Vis == visAlways || (is.Cfg.Vis == visAuto && !is.Maximized && !is.Fullscreen) {
		if is.Cfg.Mini {
			return ViewKey{vMini, 0}
		}
		return ViewKey{vIdle, 0}
	}
	if is.Cfg.Vis == visAuto && !is.Fullscreen {
		return ViewKey{vTuck, 0}
	}
	return ViewKey{VHidden, 0}
}

// hush: pełny ekran (gra, film), na którym wyspa ma nie przeszkadzać.
func (is *Island) Hush() bool { return is.Fullscreen && !is.Cfg.Full }

const pageW = 372

func (is *Island) size(k ViewKey) (w, h, y, r float32) {
	w, h, y, r = is.baseSize(k)
	if is.Cfg.Look.Notch { // wycięcie ma łagodniejsze rogi niż pastylka
		r = min(r, h*.3)
	}
	return w, h, y, r * is.Cfg.Look.Corner
}

func (is *Island) baseSize(k ViewKey) (w, h, y, r float32) {
	y = is.top()
	big := is.Hover
	switch k.Kind {
	case VHidden:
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
		switch k.Sub {
		case actMedia:
			if is.Now < is.volUntil {
				return 230, 38, y, 19
			}
			if t, ok := is.lyricNow(); ok { // szerokość według bieżącej linijki tekstu
				w = min(max(gfx.Measure(t, 13.5, gfx.Bold)+70, 190), 470)
				if big {
					return w, 38, y, 19
				}
				return w, 34, y, 17
			}
			if big || is.Now < is.peekUntil {
				w = gfx.Measure(is.mediaLine(), 13, gfx.Semi) + 96
				return min(max(w, 220), 360), 38, y, 19
			}
			return 176, 34, y, 17
		case actTimer:
			w = gfx.Measure(fmtLeft(is.Cfg.Timer.left(is.Now)), 14, gfx.Semi) + 112
		default:
			w = gfx.Measure(fmtClock(is.Cfg.Stop.total(is.Now)/1000), 14, gfx.Semi) + 112
		}
		w = float32(math.Ceil(float64(w/6))) * 6
		if big {
			return w + 12, 38, y, 19
		}
		return w, 34, y, 17
	case vMini:
		w, h = is.miniSize(k.Sub)
		return w, h, y, h / 2
	case VPage:
		return is.pageWidth(int(k.Sub)), is.fullH(int(k.Sub)), y, 34
	case vBanner:
		return pageW, is.bannerH(is.banner), y, 32
	case vRing:
		return pageW, 80, y, 40
	case vHud:
		return hudW, hudH, y, hudH / 2
	}
	return 100, 30, y, 15
}

func (is *Island) mediaLine() string {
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

func (is *Island) Tick(t time.Time, dt float32) {
	is.t, is.Now = t, t.UnixMilli()
	now := is.Now
	is.anim += float64(dt)

	if tm := &is.Cfg.Timer; tm.running() && now >= tm.EndAt {
		late := now-tm.EndAt > lateAlarm
		tm.stop()
		is.p.Save()
		if !late {
			is.startRing("timer", 0)
		}
	}
	for i := range is.Cfg.Alarms {
		a := &is.Cfg.Alarms[i]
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
	is.tickClip()
	is.tickCalendar()
	is.tickShelf()
	is.tickHabits(dt)
	is.tickFood()
	if is.banner != nil {
		if is.Hover && !is.banner.Sticky {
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
		(!is.Hush() || is.queue[0].Sticky) {
		is.showBanner(is.queue[0])
		// systemowy alarm dzwoni sam, a komunikaty wyspy są ciche
		if n := is.queue[0]; !is.Cfg.NoSound && !n.Own && !n.Sticky {
			is.p.Ding()
		}
		is.queue = is.queue[1:]
	}
	if is.open && !is.Hover && !is.dragging && is.tedit == nil && is.hexed == nil && is.dced == 0 && !is.lblOn && !is.todoOn && !is.cityOn && is.foodEdit == 0 && now-is.LeftAt > 700 && now > is.stay {
		is.open = false
	}
	if is.tedit != nil && (!is.open || is.Cfg.Page != PgTimer) {
		is.endTimerEdit(true)
	}
	if is.hexed != nil && (!is.open || is.Cfg.Page != PgSettings) {
		is.endHexEdit(true)
	}
	if is.todoOn && (!is.open || is.Cfg.Page != pgTodo) {
		is.endTodo(true)
	}
	if is.cityOn && (!is.open || is.Cfg.Page != pgWeather) {
		is.endCity()
	}
	if is.foodEdit != 0 && (!is.open || is.Cfg.Page != pgFood) {
		is.endFood(true)
	}
	if d := is.t.YearDay(); d != is.todoDay { // nowy dzień: zrobione wczoraj zadania znikają
		is.todoDay = d
		is.todoNewDay()
	}
	if is.aed > 0 && (!is.open || is.Cfg.Page != pgAlarm) {
		is.endLabel()
		is.aed = 0
	}
	if is.dced != 0 && (!is.open || is.Cfg.Page != PgSettings || is.setTab != 2) {
		is.endDiscordEdit()
	}
	if is.Cfg.HoverOpen && !is.Cfg.Mini && is.Hover && !is.open && is.banner == nil && is.ring == "" && now-is.hoverAt > 380 && is.hoverAt > 0 {
		is.Expand()
	}

	k := is.pick()
	if k != is.Key {
		is.oldKey, is.Key, is.fade = is.Key, k, 0
		is.down = ""
	}
	is.fade += dt
	w, h, y, r := is.size(k)
	is.W.To, is.H.To, is.Y.To, is.r.To = w, h, y, r
	_, b := is.activities()
	is.bub.To, is.peek.To, is.glow.To = 0, 0, 0
	if k.Kind == vCompact && b != actNone && is.H.v < 46 {
		is.bub.To = 100
	}
	if (k.Kind == vCompact || k.Kind == vIdle) && (is.Hover || now < is.peekUntil) {
		is.peek.To = 100
	}
	if k.Kind >= VPage {
		is.glow.To = 100
	}
	if !is.started {
		is.started = true
		for _, s := range []*spring{&is.W, &is.H, &is.r} {
			s.v = s.To
		}
		is.Y.v = -44
	}
	kk, c := float32(330), float32(25)
	if k.Kind < VPage {
		kk, c = 380, 31
	}
	is.W.step(dt, kk, c)
	is.H.step(dt, kk, c+3)
	is.r.step(dt, kk, 2*float32(math.Sqrt(float64(kk))))
	is.Y.step(dt, 300, 30)
	if is.bub.To > 0 {
		is.bub.step(dt, 260, 24)
	} else {
		is.bub.step(dt, 900, 60)
	}
	is.peek.step(dt, 300, 34)
	is.glow.step(dt, 200, 28)
	is.rollTitle(dt)
	is.tickSlide(dt)
	is.ArtA.To = is.glowTarget() * 100
	is.ArtA.step(dt, 400, 40)
	is.tickLyrics()
	is.stepLyrics(dt)
	is.rul.To = float32(is.Cfg.Timer.Set) / 60 * tickGap
	if is.dragRul && is.rulMoved {
		is.rul.v, is.rul.vel, is.rul.To = is.rulAt*tickGap, 0, is.rulAt*tickGap
	}
	is.rul.step(dt, 300, 30)
	if is.lapAt == 0 {
		is.laps.To = 0
	} else {
		st := is.lapStep()
		is.laps.To = min(float32(is.lapAt)*st, is.lapEnd(st))
	}
	is.laps.step(dt, 300, 32)
	is.shelfPos.To = is.shelfTo()
	is.shelfPos.step(dt, 260, 30)
	is.habitPos.To = float32(is.hscroll) * 100
	is.habitPos.step(dt, 260, 30)
	is.zoom.To, is.pos.To = is.Cfg.Look.Size*100, is.Cfg.Look.Pos*100
	is.zoom.step(dt, 260, 30)
	is.pos.step(dt, 200, 27)
	is.nt.To = 0
	if is.Cfg.Look.Notch {
		is.nt.To = 100
	}
	is.nt.step(dt, 260, 33)
	is.volMix.To = 0
	if now < is.volUntil {
		is.volMix.To = 100
	}
	is.volMix.step(dt, 420, 40)
	if is.Cfg.MuteUntil > 0 && now >= is.Cfg.MuteUntil {
		is.Cfg.MuteUntil = 0
		is.p.Save()
	}

	// słupki dźwięku
	if is.media != nil && is.media.Playing {
		amp := max(.3, float32(math.Pow(float64(gfx.Clamp01(is.Peak)), .7)))
		ph := [5]float64{0, 1.9, 4.1, 2.7, 5.6}
		sp := [5]float64{7.1, 9.3, 8.2, 10.4, 6.6}
		mx := [5]float32{.62, .9, 1, .84, .58}
		for i := range is.bars {
			n := float32(.5 + .34*math.Sin(is.anim*sp[i]+ph[i]) + .16*math.Sin(is.anim*sp[i]*1.73+ph[i]*2))
			to := gfx.Clamp01((.18 + .95*n) * amp * mx[i])
			is.bars[i] += (to - is.bars[i]) * min(1, dt*16)
		}
	} else {
		for i := range is.bars {
			is.bars[i] += (.12 - is.bars[i]) * min(1, dt*9)
		}
	}
}

// wait zwraca, ile ms można odczekać do następnej klatki (0 = pełna płynność).
func (is *Island) Wait() int {
	for _, s := range []*spring{&is.W, &is.H, &is.Y, &is.r, &is.bub, &is.peek, &is.glow, &is.volMix, &is.zoom, &is.pos, &is.nt, &is.rul, &is.laps, &is.lyr.y, &is.slide, &is.ArtA} {
		if !s.Still() {
			return 0
		}
	}
	if is.fade < .3 || is.dragging || is.titleMove || is.Now < is.shelfAnim || !is.shelfPos.Still() || !is.habitPos.Still() {
		return 0
	}
	if is.ring != "" {
		return 16
	}
	if b := is.banner; b != nil && is.Key.Kind == vBanner && b.animated(is) { // GIF albo animowana emotka
		return 33
	}
	k := is.Key.Kind
	if k == VHidden && !is.Hush() {
		return 60 // czekamy na kursor przy górnej krawędzi
	}
	if k == VHidden || k == vTuck {
		return 250
	}
	if is.Focused || grace(is.LeftAt, is.Now) {
		return 30
	}
	if is.media != nil && is.media.Playing && ((k == vCompact && is.Key.Sub == actMedia) || (k == VPage && is.Key.Sub == PgMedia)) {
		return 33
	}
	if k == VPage && is.Key.Sub == PgStop && is.Cfg.Stop.running() {
		return 33
	}
	if is.Hover || k >= VPage {
		return 40
	}
	if a, _ := is.activities(); a != actNone {
		return 100
	}
	return 250
}

func grace(left, now int64) bool { return left > 0 && now-left < 450 }

// --- zdarzenia z systemu ---

func (is *Island) SetMedia(m *Media) {
	old := is.media
	is.media = m
	if k := lyricsKey(m); k != is.lyr.want { // tytuł i wykonawca zmieniają się osobno: liczymy, od kiedy oba stoją
		is.lyr.want, is.lyr.wantAt = k, is.Now
	}
	if m == nil {
		return
	}
	if m.Playing {
		is.mediaSeen = true
	}
	if old != nil && old.Playing && !m.Playing {
		is.mediaPausedAt = is.Now
	}
	if m.Playing && m.Title != "" && (old == nil || old.Title != m.Title || old.App != m.App) {
		is.peekUntil = is.Now + 3500
	}
}

// addNotif dodaje powiadomienie do listy; pop = wysuń baner.
func (is *Island) AddNotif(n *Notif, pop bool) {
	if is.pairDiscord(n) {
		return
	}
	is.linkDiscord(n)
	if !n.Own {
		is.Notifs = append([]*Notif{n}, is.Notifs...)
		if len(is.Notifs) > 40 {
			is.Notifs = is.Notifs[:40]
		}
	}
	if pop && is.IsMuted(n) {
		pop = false
		n.Seen = n.Seen || is.appMuted(n) >= 0
	}
	if pop && is.replaceBanner(n) {
		return
	}
	if pop {
		if len(is.queue) >= 4 {
			is.queue = is.queue[1:]
		}
		is.queue = append(is.queue, n)
	}
}

// replaceBanner: nowe powiadomienie przyszło, zanim zniknęło poprzednie. Najnowsze od razu zajmuje
// baner, a poprzednie zostaje w historii powiadomień. Nie podmieniamy alarmów, komunikatów wyspy
// ani banera, na którym ktoś właśnie pisze odpowiedź.
func (is *Island) replaceBanner(n *Notif) bool {
	b := is.banner
	if b == nil || n.Own || n.Sticky || b.Own || b.Sticky || b.Update != "" || b.Kind != "" || is.rep != nil || is.ring != "" {
		return false
	}
	is.prevBanner = b
	is.showBanner(n)
	is.down = "" // wciśnięty przycisk dotyczył poprzedniej wiadomości
	// starsze z kolejki są już w historii; pokazywanie ich po najnowszym tylko by myliło
	is.queue = slices.DeleteFunc(is.queue, func(q *Notif) bool { return !q.Own && !q.Sticky })
	if !is.Cfg.NoSound {
		is.p.Ding()
	}
	return true
}

// bannerOf: powiadomienie pokazywane w widoku banera o tym numerze (także poprzednie, gdy oba się przenikają).
func (is *Island) bannerOf(id int64) *Notif {
	for _, n := range []*Notif{is.banner, is.prevBanner, is.oldBanner} {
		if n != nil && n.ID == id {
			return n
		}
	}
	return is.oldBanner
}

// linkDiscord dopisuje do powiadomienia kanał, z którego naprawdę przyszło.
func (is *Island) linkDiscord(n *Notif) {
	if n.Own || n.Channel != "" || len(is.dnotes) == 0 || !strings.HasPrefix(AppToken(n.App), "discord") {
		return
	}
	if d := pickNote(is.dnotes, n.Title, n.Body, n.At); d != nil {
		d.used = true
		n.Channel, n.Where = d.Channel, d.Where
		if !sameBody(n.Body, d.Body) {
			n.Body = d.Body // widoczna treść zawsze należy do kanału, do którego pójdzie odpowiedź
		}
		if !is.IsMuted(n) {
			is.attachMedia(n, d.Media, d.Emoji)
		}
	}
}

// discordEvent: Discord sam zgłosił powiadomienie. Pokazujemy je od razu, nie czekając na Windows.
func (is *Island) DiscordEvent(d DiscordNote) {
	p := &d
	is.dnotes = append(is.dnotes, p)
	if len(is.dnotes) > 100 {
		is.dnotes = is.dnotes[1:]
	}
	is.DcCount++
	is.dcLast = is.Now
	for i := len(is.Notifs) - 1; i >= 0; i-- { // od najstarszych
		is.linkDiscord(is.Notifs[i])
	}
	if p.used || is.Cfg.NoNotifs {
		return
	}
	// Windows zdążył pierwszy, a w treści nie ma czego porównać (emoji, obrazek): pokaż wersję
	// Discorda, żeby widoczna wiadomość i miejsce odpowiedzi zawsze do siebie pasowały
	var same *Notif
	count := 0
	for _, n := range is.Notifs {
		if isDiscordApp(n.App) && n.Channel == "" && strings.TrimSpace(n.Title) == strings.TrimSpace(p.Title) && gapMS(n.At, p.At) < 3000 &&
			(textutil.Fold(plain(n.Body)) == "" || textutil.Fold(plain(p.Body)) == "") {
			same = n
			count++
		}
	}
	p.used = true
	if count == 1 {
		same.Body, same.Channel, same.Where = p.Body, p.Channel, p.Where
		if !is.IsMuted(same) {
			is.attachMedia(same, p.Media, p.Emoji)
		}
		return
	}
	n := &Notif{ID: is.freshID(), App: "com.squirrel.Discord.Discord", AppName: "Discord", Title: p.Title, Body: p.Body, At: is.Now,
		Icon: is.dcIcon, Chat: true, Gone: true, Channel: p.Channel, Where: p.Where}
	if is.dcApp != "" {
		n.App = is.dcApp
	}
	p.n = n
	if !is.IsMuted(n) {
		is.attachMedia(n, p.Media, p.Emoji)
	}
	is.AddNotif(n, true)
}

// freshID: numery nadawane przez wyspę są ujemne, żeby nie myliły się z numerami Windows.
func (is *Island) freshID() int64 {
	is.lastID--
	return is.lastID - 1000000
}

func isDiscordApp(id string) bool { return strings.HasPrefix(AppToken(id), "discord") }

// pairDiscord: czy to powiadomienie z Windows pokazaliśmy już prosto od Discorda.
func (is *Island) pairDiscord(x *Notif) bool {
	if x.Own || x.Channel != "" || !isDiscordApp(x.App) {
		return false
	}
	is.dcApp = x.App
	if x.Icon != nil {
		is.dcIcon = x.Icon
	}
	var best, titled *DiscordNote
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
	for _, n := range is.Notifs {
		if n == best.n {
			return true
		}
	}
	is.p.Dismiss(x.ID) // już załatwione w wyspie
	return true
}

// dismiss usuwa powiadomienie także z centrum powiadomień Windows.
func (is *Island) dismiss(n *Notif) {
	if n.WinID != 0 {
		is.p.Dismiss(n.WinID)
	} else {
		is.p.Dismiss(n.ID)
	}
}

// replaced: Windows podmienił treść powiadomienia pod tym samym numerem.
func (is *Island) Replaced(id int64) {
	for _, n := range is.Notifs {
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

func (is *Island) DiscordState(state, info string) {
	is.Dc.state, is.Dc.info = state, info
	if state == "on" {
		is.Dc.Saved = true
	}
}

func (is *Island) discordLinked() bool {
	return is.Dc.state == "on" || is.Dc.state == "wait" && is.Dc.Saved
}

func (is *Island) endDiscordEdit() {
	if is.dced != 0 {
		is.dced = 0
		is.LeftAt = is.Now
		is.setFocus(false)
	}
}

// dropped: powiadomienie zniknęło z Windows. Discord kasuje swoje dymki po kilku sekundach,
// więc świeże wiadomości z czatów zostają u nas, żeby dało się na nie odpisać.
func (is *Island) Dropped(id int64) {
	for _, n := range is.Notifs {
		if n.ID == id && n.Chat && (is.Now-n.At < 15000 || is.banner == n) {
			n.Gone = true
			return
		}
		if n.WinID == id {
			if n.WinID = 0; is.Now-n.At > 15000 && is.banner != n { // przeczytane w Discordzie
				is.removeNotif(n.ID)
			}
			return
		}
	}
	is.removeNotif(id)
}

// forgetGone usuwa załatwioną wiadomość, której Windows już nie pamięta.
func (is *Island) forgetGone(n *Notif) {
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

func Has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// setBlocked: Windows nie dostarcza powiadomień, więc wyspa nie ma czego pokazać. Mówimy o tym raz.
func (is *Island) SetBlocked(l []string) {
	is.blocked = l
	still := func(s string) bool { return Has(l, s) }
	is.Cfg.Warned, is.Cfg.SkipWarn = without(is.Cfg.Warned, still), without(is.Cfg.SkipWarn, still)
	for _, s := range l {
		if Has(is.Cfg.Warned, s) {
			continue
		}
		is.Cfg.Warned = append(is.Cfg.Warned, s)
		n := &Notif{ID: -4, Own: true, Glyph: "belloff", AppName: version.Name, At: is.Now, URI: "ms-settings:notifications",
			Title: s + Tr(" is off in Windows"), Body: Tr("Turn its notifications back on to see them here. To hide only the pop-ups, turn off banners.")}
		if s == "*" {
			n.Title, n.Body = Tr("Windows notifications are off"), Tr("Turn them back on in Windows Settings to see them here.")
		}
		is.AddNotif(n, true)
	}
	is.p.Save()
}

// alert: widoczny powód, dla którego powiadomienia nie przychodzą, z przyciskiem naprawy.
func (is *Island) alert() (text, btn, id string, hide bool) {
	if is.Cfg.NoNotifs {
		return Tr("Notifications are off here"), Tr("Turn on"), "nenable", false
	}
	for _, s := range is.blocked {
		if Has(is.Cfg.SkipWarn, s) {
			continue
		}
		if s == "*" {
			return Tr("Windows notifications are off"), Tr("Fix"), "mwin", true
		}
		return s + Tr(" is off in Windows"), Tr("Fix"), "mwin", true
	}
	if n := len(is.Cfg.Muted); n > 0 && !is.muteOpen && !is.Quiet() {
		if n == 1 {
			return Tr("Muted: ") + is.Cfg.Muted[0].Name, Tr("Unmute"), "munapp", false
		}
		var names []string
		for _, m := range is.Cfg.Muted {
			names = append(names, m.Name)
		}
		return Tr("Muted: ") + strings.Join(names, ", "), Tr("Show"), "mopen", false
	}
	return
}

func (is *Island) muteKey(n *Notif) string {
	if n.App != "" {
		return n.App
	}
	return n.AppName
}

func (is *Island) appMuted(n *Notif) int {
	for i, m := range is.Cfg.Muted {
		if m.ID == is.muteKey(n) {
			return i
		}
	}
	return -1
}

func (is *Island) Quiet() bool {
	return is.Cfg.MuteUntil < 0 || is.Cfg.MuteUntil > is.Now
}

// isMuted: alarmy systemowe i komunikaty wyspy przechodzą zawsze.
func (is *Island) IsMuted(n *Notif) bool {
	return !n.Own && !n.Sticky && (is.Quiet() || is.appMuted(n) >= 0)
}

func (is *Island) unmute(id string) {
	for i, m := range is.Cfg.Muted {
		if m.ID == id {
			is.Cfg.Muted = append(is.Cfg.Muted[:i:i], is.Cfg.Muted[i+1:]...)
			break
		}
	}
	is.p.Save()
}

func (is *Island) removeNotif(id int64) {
	for i, n := range is.Notifs {
		if n.ID == id {
			is.Notifs = append(is.Notifs[:i:i], is.Notifs[i+1:]...)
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
	is.scroll = max(0, min(is.scroll, len(is.Notifs)-3))
}

func (is *Island) showBanner(n *Notif) {
	is.banner, is.oldBanner = n, n
	is.bannerUntil = is.Now + 6500
	if n.Own {
		is.bannerUntil = is.Now + 12000
	}
	if n.Update != "" {
		is.bannerUntil = is.Now + 20000
	}
	if n.Sticky {
		is.bannerUntil = is.Now + 5*60000
	}
}

func (is *Island) closeBanner() {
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

func (is *Island) startRing(kind string, i int) {
	is.ring, is.ringAlarm = kind, i
	is.ringUntil = is.Now + 3*60000
	if kind == "alarm" {
		is.ringUntil = is.Now + 10*60000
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

func (is *Island) stopRing() {
	is.ring = ""
	is.hoverAt = 0
	is.p.Ring(false)
}

// --- mysz ---

// inside sprawdza, czy punkt (logiczny, x względem środka ekranu) należy do wyspy.
func (is *Island) inside(x, y float32) bool {
	if is.Key.Kind == VHidden {
		return false
	}
	if is.Hover && y >= -4 && y <= 12 && abs(x) < max(112, is.W.v/2+20) {
		return true // kursor czeka przy samej krawędzi ekranu
	}
	m := float32(0)
	if is.Hover {
		m = 10
	}
	top := is.Y.v
	if is.Hover {
		top = -4
	}
	right := is.W.v / 2
	if is.bub.v > 50 {
		right += is.bubGap() + is.bubH()
	}
	return x >= -is.W.v/2-m && x <= right+m && y >= top && y <= is.Y.v+is.H.v+m
}

func (is *Island) Mouse(x, y float32) {
	if is.MouseOff() { // tryb „tylko skrót”: kursor nad zwiniętą wyspą nic nie robi
		x, y = -1e4, -1e4
	}
	is.mx, is.my = x, y
	in := is.inside(x, y) || is.dragging
	if is.Key.Kind == VHidden && !is.Hush() && y >= 0 && y < 1.5 && abs(x) < 100 {
		if is.edgeAt == 0 {
			is.edgeAt = is.Now
		}
		in = is.Now-is.edgeAt >= 90
	} else {
		is.edgeAt = 0
	}
	if in && !is.Hover {
		is.Hover, is.hoverAt = true, is.Now
	} else if !in && is.Hover {
		is.Hover, is.LeftAt = false, is.Now
	}
	if is.dragging {
		is.drag()
	}
	is.dragTile()
}

func (is *Island) drag() {
	if is.dragRul {
		is.dragRuler()
		return
	}
	if is.dragSl > 0 {
		s := &sliders[is.dragSl-1]
		x, w := sliderPos(is.dragSl - 1)
		is.slVal = s.snap(s.lo + (s.hi-s.lo)*gfx.Clamp01((is.mx-is.pageLeft()-x)/w))
		if !s.late && is.slVal != *s.at(&is.Cfg.Look) {
			*s.at(&is.Cfg.Look) = is.slVal
		}
		return
	}
	if is.dragVol {
		is.volUntil = is.Now + 1300
		if v := gfx.Clamp01((is.mx - is.pageLeft() - seekX) / seekW); v != is.vol {
			is.volSet = is.Now
			is.SendVol(0, v)
		}
		return
	}
	is.dragPos = gfx.Clamp01((is.mx - is.pageLeft() - seekX) / seekW)
}

func (is *Island) zoneAt() *zone {
	for i := len(is.zones) - 1; i >= 0; i-- {
		z := &is.zones[i]
		if is.mx >= z.x && is.mx < z.x+z.w && is.my >= z.y && is.my < z.y+z.h {
			return z
		}
	}
	return nil
}

// clickable: pod kursorem jest coś, co reaguje na kliknięcie („page” to samo tło).
func (is *Island) Clickable() bool {
	if is.dragging {
		return true
	}
	z := is.zoneAt()
	return is.Hover && z != nil && !passive(z.id)
}

func (is *Island) Press() {
	is.down = ""
	is.grab = shelfGrab{}
	if z := is.zoneAt(); z != nil {
		is.down, is.downArg = z.id, z.arg
		if z.id == "shelfopen" {
			is.grabTile(z.arg)
		}
		if z.id == "truler" {
			if is.tedit != nil {
				is.endTimerEdit(true)
			}
			is.dragging, is.dragRul, is.rulMoved, is.dragSl = true, true, false, 0
			is.rulX, is.rulFrom = is.mx, float32(is.Cfg.Timer.Set)/60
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

func (is *Island) Release() {
	is.grab.active = false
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
			m.Pos, m.PosAt = int64(is.dragPos*float32(m.Dur)), is.Now
			is.p.Media("seek", m.Pos)
		}
		return
	}
	z := is.zoneAt()
	if z != nil && is.down == z.id && is.downArg == z.arg {
		is.Click(z.id, z.arg)
	}
	is.down = ""
}

// tryby rozwijania (Ustawienia → Ogólne)
const (
	pageActive = iota // jak dotąd: najpierw to, co się dzieje (muzyka, minutnik, stoper, nowe powiadomienia)
	pageStatic        // zawsze ostatnio otwarta strona
)

func (is *Island) Expand() {
	if is.Cfg.PageMode == pageStatic {
		if !is.tabOn(is.Cfg.Page) && is.Cfg.Page != PgSettings {
			is.Cfg.Page = is.homeTab()
		}
		is.openPage(is.Cfg.Page)
		return
	}
	switch a, _ := is.activities(); a {
	case actMedia:
		is.Cfg.Page = PgMedia
	case actTimer:
		is.Cfg.Page = PgTimer
	case actStop:
		is.Cfg.Page = PgStop
	default:
		if is.badge() > 0 {
			is.Cfg.Page = pgNotif
		} else if !is.tabOn(is.Cfg.Page) || (is.Cfg.Page == PgMedia && is.media == nil) {
			is.Cfg.Page = is.homeTab()
		}
	}
	is.openPage(is.Cfg.Page)
}

func (is *Island) openPage(p int) {
	if p == pgNotif {
		is.scroll = 0
		for _, n := range is.Notifs {
			n.Seen = true
		}
	}
	is.muteOpen = false
	if p == pgCal && (is.Cfg.Page != pgCal || !is.open) {
		is.calSel = time.Time{} // kalendarz otwiera się zawsze na dzisiejszym dniu
	}
	if p == PgSettings {
		is.autoOn = is.p.Autostart(false, false)
	}
	is.Cfg.Page = p
	is.open = true
}

func WrapInt(v, n int) int { return ((v % n) + n) % n }

func (is *Island) Click(id string, arg int) {
	now := is.Now
	tm, sw := &is.Cfg.Timer, &is.Cfg.Stop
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
	if id != "fooddish" && id != "foodkcal" {
		is.endFood(true)
	}
	if id != "wxcity" && id != "wxpick" {
		is.endCity()
	}
	switch id {
	case "foodeat", "fooddish", "foodkcal", "foodsettings", "foodeaten":
		is.clickFood(id, arg)
	case "habitdo", "habitsettings", "habitdone", "habitprev", "habitnext":
		is.clickHabit(id, arg)
	case "todocheck", "tododel", "todoadd":
		is.clickTodo(id, arg)
	case "wdrink", "wsnooze", "won", "wset", "wgoal", "wglass", "wevery", "wundo":
		is.clickWater(id, arg)
	case "shelfopen", "shelfreveal", "shelfcopy", "shelfdel", "shelfclear", "shelfprev", "shelfnext":
		is.clickShelf(id, arg)
	case "calrefresh", "calsettings", "calopen", "calday":
		is.clickCalendar(id, arg)
	case "clipuse", "clipdel", "clipclear", "clipon":
		is.clickClip(id, arg)
	case "wxcity", "wxpick", "wxrefresh", "wxview", "wxsettings":
		is.clickWeather(id, arg)
	case "worldsettings", "wcadd", "wcdel", "wcstyle":
		is.clickWorld(id, arg)
	case "swtabs": // ustawienia na wyspie: katalogi wybiera się w oknie ustawień
		is.swOpen = secPages
		is.p.Window("settings")
	case "expand":
		is.Expand()
	case "mini":
		is.clickMini()
	case "bubble":
		switch arg {
		case actTimer:
			is.openPage(PgTimer)
		case actStop:
			is.openPage(PgStop)
		}
	case "hud":
		is.hudUntil = now
	case "nav":
		is.openPage(arg)
		is.p.Save()
	case "lyrics":
		is.Cfg.Lyrics = !is.Cfg.Lyrics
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
		a := &is.Cfg.Alarms[arg]
		if a.Snooze > 0 && !a.On {
			a.Snooze = 0
		} else {
			a.On = !a.On
			a.schedule(is.t)
		}
		is.p.Save()
	case "anew":
		if len(is.Cfg.Alarms) < MaxAlarms {
			t := is.t.Add(time.Hour)
			is.Cfg.Alarms = append(is.Cfg.Alarms, alarm{H: t.Hour(), On: true})
			is.Cfg.Alarms[len(is.Cfg.Alarms)-1].schedule(is.t)
			is.editAlarm(len(is.Cfg.Alarms) - 1)
			is.p.Save()
		}
	case "aedit":
		is.editAlarm(arg)
	case "albl":
		is.lblOn = true
		is.setFocus(true)
	case "arep":
		if is.aed > 0 {
			is.Cfg.Alarms[is.aed-1].Daily = arg == 1
			is.p.Save()
		}
	case "adel":
		if i := is.aed - 1; i >= 0 {
			is.Cfg.Alarms = append(is.Cfg.Alarms[:i:i], is.Cfg.Alarms[i+1:]...)
			is.aed = 0
			is.ascroll = max(0, min(is.ascroll, len(is.Cfg.Alarms)-alarmRows))
			is.p.Save()
		}
	case "adone":
		is.aed = 0
		sort.SliceStable(is.Cfg.Alarms, func(i, j int) bool {
			a, b := is.Cfg.Alarms[i], is.Cfg.Alarms[j]
			return a.H*60+a.M < b.H*60+b.M
		})
		is.p.Save()
	case "lang":
		is.Cfg.Lang = []string{"", "pl"}[arg]
		Polish.Store(arg == 1)
		is.p.Save()
	case "tabon":
		is.Cfg.Tabs[arg].On = !is.Cfg.Tabs[arg].On
		is.p.Save()
	case "tabup":
		is.Cfg.Tabs[arg], is.Cfg.Tabs[arg-1] = is.Cfg.Tabs[arg-1], is.Cfg.Tabs[arg]
		is.p.Save()
	case "tabdn":
		is.Cfg.Tabs[arg], is.Cfg.Tabs[arg+1] = is.Cfg.Tabs[arg+1], is.Cfg.Tabs[arg]
		is.p.Save()
	case "ringstop":
		is.stopRing()
	case "ringagain":
		if is.ring == "timer" {
			tm.start(now)
		} else {
			is.Cfg.Alarms[is.ringAlarm].Snooze = now + 10*60000
		}
		is.stopRing()
		is.p.Save()
	case "bopen":
		if n := is.banner; n != nil && n.Update != "" { // szczegóły w ustawieniach
			is.closeBanner()
			is.setTab, is.stay = tabUpdates, now+2000
			is.openPage(PgSettings)
		} else if n != nil && n.Kind == "cal" {
			is.closeBanner()
			is.stay = now + 2000
			is.openPage(pgCal)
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
			is.Cfg.MuteUntil = now + 3600000
		case 1:
			t := is.t
			is.Cfg.MuteUntil = time.Date(t.Year(), t.Month(), t.Day()+1, 8, 0, 0, 0, t.Location()).UnixMilli()
		case 2:
			is.Cfg.MuteUntil = -1
		default:
			is.Cfg.MuteUntil = 0
		}
		is.queue = nil
		is.muteOpen = false
		is.p.Save()
	case "munapp":
		if arg < len(is.Cfg.Muted) {
			is.unmute(is.Cfg.Muted[arg].ID)
		}
	case "nenable":
		is.Cfg.NoNotifs = false
		is.p.Save()
	case "ahide":
		for _, s := range is.blocked {
			if !Has(is.Cfg.SkipWarn, s) {
				is.Cfg.SkipWarn = append(is.Cfg.SkipWarn, s)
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
				is.Cfg.Muted = append([]mutedApp{m}, is.Cfg.Muted...)
				is.p.Save()
			}
			var q []*Notif
			for _, x := range is.queue {
				if !is.IsMuted(x) {
					q = append(q, x)
				}
			}
			is.queue = q
			is.showBanner(&Notif{ID: -3, Own: true, Glyph: "belloff", AppName: version.Name, Title: Tr("Muted: ") + n.AppName,
				Body: Tr("New notifications will only go to the list."), At: now, Undo: &m})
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
		if arg < len(is.Notifs) {
			n := is.Notifs[arg]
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
		is.Cfg.Vis = arg
		is.p.Save()
	case "dfield":
		is.dced = arg
		e := is.editor()
		e.all, e.cur = len(e.txt) > 0, len(e.txt)
		is.setFocus(true)
	case "dportal":
		is.p.OpenURI("https://discord.com/developers/applications")
	case "dconnect":
		if len(is.Dc.id.txt) > 14 && len(is.Dc.secret.txt) > 14 {
			is.Dc.state, is.Dc.info, is.Dc.Saved = "wait", "", false
			is.stay = now + 4000
			is.p.DiscordConnect(is.Dc.id.String(), is.Dc.secret.String())
		} else {
			is.Dc.state, is.Dc.info = "error", Tr("Paste the Application ID and Client Secret first.")
		}
	case "doff":
		is.Dc.Saved = false
		is.Dc.id.txt, is.Dc.secret.txt, is.Dc.id.cur, is.Dc.secret.cur = nil, nil, 0, 0
		is.p.DiscordConnect("", "")
	case "stab":
		is.setTab = arg
	case "swopen": // osobne okno ustawień
		is.p.Window("settings")
	case "color":
		set := [][]string{bgColors, accentColors, bg2Colors}[arg/10]
		is.setColor(arg/10, set[arg%10])
	case "grad": // kierunek gradientu tła (0: bez)
		is.Cfg.Look.Grad = arg
		is.p.Save()
	case "hex":
		is.hexed, is.hexFor = &editor{kind: "hex"}, arg
		is.setFocus(true)
	case "cover":
		is.Cfg.Look.Round = arg == 1
		is.p.Save()
	case "style":
		is.Cfg.Look.Notch = arg == 1
		is.stay = now + 3000 // wyspa przesuwa się spod kursora
		is.p.Save()
	case "blur":
		is.setBlur(!is.Cfg.Look.BlurOn)
	case "navstyle": // na dole ikony, kropki albo nic
		is.Cfg.Look.Nav = arg
		is.p.Save()
	case "lookreset":
		is.Cfg.Look = defaultLook()
		is.stay = now + 3000
		is.p.Save()
	case "opt":
		switch arg {
		case 0:
			is.Cfg.HoverOpen = !is.Cfg.HoverOpen
		case 1:
			is.Cfg.Full = !is.Cfg.Full
		case 2:
			is.Cfg.SysVol = !is.Cfg.SysVol
			is.vol, is.volPend = -1, nil
			is.SendVol(0, -1)
		case 3:
			is.autoOn = is.p.Autostart(true, !is.autoOn)
		case 5:
			is.Cfg.Seconds = !is.Cfg.Seconds
		case 6:
			is.Cfg.NoClock = !is.Cfg.NoClock
		case 4:
			if is.Cfg.NoSound = !is.Cfg.NoSound; !is.Cfg.NoSound && is.ring == "" {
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
		if arg < len(is.Notifs) {
			n := is.Notifs[arg]
			is.p.OpenNotif(n)
			is.open = false
			is.forgetGone(n)
		}
	case "ndel":
		if arg < len(is.Notifs) {
			n := is.Notifs[arg]
			is.dismiss(n)
			is.removeNotif(n.ID)
		}
	case "nclear":
		for _, n := range is.Notifs {
			is.dismiss(n)
		}
		is.Notifs, is.scroll = nil, 0
	case "naccess":
		is.p.OpenURI("ms-settings:privacy-notifications")
	case "ucheck", "uget", "uretry", "urestart", "ugit", "uopt", "bupdate":
		is.clickUpdate(id, arg)
	}
}

func (is *Island) setTimer(s int) {
	is.Cfg.Timer.Set = min(max(s, 1), maxTimer)
}

// endTimerEdit kończy wpisywanie czasu; keep = zachowaj wpisaną wartość.
func (is *Island) endTimerEdit(keep bool) {
	if is.tedit == nil {
		return
	}
	if v := typedSeconds(is.tedit.txt); keep && v > 0 {
		is.setTimer(v)
		is.p.Save()
	}
	is.tedit = nil
	is.LeftAt = is.Now
	is.setFocus(false)
}

func (is *Island) setFocus(on bool) {
	if on || is.Focused {
		is.Focused = on
		is.p.Focus(on)
	}
}

// focusLost: użytkownik kliknął w inne okno.
func (is *Island) FocusLost() {
	is.Focused = false
	if is.tedit != nil {
		is.endTimerEdit(true)
	}
	is.endHexEdit(true)
	is.endDiscordEdit()
	is.endLabel()
	is.endTodo(true)
	is.endCity()
	is.endFood(true)
}

func (is *Island) editor() *editor {
	if is.lblOn {
		return &is.lbl
	}
	if is.todoOn {
		return &is.todoEd
	}
	if is.cityOn {
		return &is.cityEd
	}
	if is.foodEdit != 0 {
		return &is.foodEd
	}
	if is.dced != 0 {
		return []*editor{&is.Dc.id, &is.Dc.secret}[is.dced-1]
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

func (is *Island) Typed(s string) {
	if e := is.editor(); e != nil {
		e.insert(s)
	}
}

func (is *Island) Keydown(vk int, ctrl bool) {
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
		} else if is.foodEdit != 0 {
			is.endFood(false)
		} else if is.rep != nil {
			is.replyBack()
		}
	case e == nil:
	case vk == 0x0D: // Enter
		if is.tedit != nil {
			ok := typedSeconds(is.tedit.txt) > 0
			is.endTimerEdit(true)
			if ok {
				is.Cfg.Timer.start(is.Now)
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
		} else if is.foodEdit != 0 {
			is.endFood(true)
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

func (is *Island) startReply(n *Notif) {
	n.Seen = true
	is.rep = &reply{n: n, state: "open", ed: editor{kind: "reply"}, until: is.Now + 6000}
	is.rep.ed.insert(n.Draft)
	is.p.ReplyStart(n)
}

// replyBack cofa wybór „Reply”: wraca do przycisków Reply / Open / Ignore, tekst zostaje na później.
func (is *Island) replyBack() {
	r := is.rep
	if r == nil || r.state == "send" || r.state == "ok" {
		return
	}
	r.n.Draft = r.ed.String()
	is.rep = nil
	is.p.ReplyCancel(r.n)
	is.setFocus(false)
	is.bannerUntil = is.Now + 8000
}

// replyReady: rozmowa przygotowana, można pisać.
func (is *Island) ReplyReady(id int64) {
	if is.rep != nil && is.rep.n.ID == id && is.rep.state == "open" {
		is.rep.state = "type"
		is.setFocus(true)
	}
}

func (is *Island) sendReply() {
	r := is.rep
	if r == nil || r.state != "type" || len(gfx.SplitWords(r.ed.String())) == 0 {
		return
	}
	r.state, r.until = "send", is.Now+45000
	is.Focused = false // fokus przejmuje komunikator
	is.p.ReplySend(r.n, r.ed.String())
}

func (is *Island) ReplyDone(id int64, ok bool, msg string) {
	r := is.rep
	if r == nil || r.n.ID != id {
		return
	}
	r.msg = msg
	if ok {
		r.n.Draft = ""
		is.forgetGone(r.n)
		r.state, r.until = "ok", is.Now+1600
	} else {
		r.state, r.until = "fail", is.Now+15000
	}
}

func (is *Island) tickReply() {
	r := is.rep
	if r == nil {
		return
	}
	is.bannerUntil = is.Now + 1000
	switch r.state {
	case "open":
		if is.Now > r.until {
			is.ReplyReady(r.n.ID)
		}
	case "type":
		if is.Focused || is.Hover || len(r.ed.txt) > 0 && is.Now-is.LeftAt < 180000 {
			r.until = is.Now + 12000
		}
		if is.Now > r.until {
			is.closeBanner()
		}
	case "send":
		if is.Now > r.until {
			is.ReplyDone(r.n.ID, false, Tr("The chat app isn't responding."))
		}
	default:
		if is.Now > r.until && !(r.state == "fail" && is.Hover) {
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
		return gfx.Clamp01(v + s.delta)
	case s.abs >= 0:
		return s.abs
	}
	return v
}

// sendVol zmienia głośność od razu na wyspie i zleca to samo systemowi.
func (is *Island) SendVol(delta, abs float32) {
	is.volSeq++
	st := volStep{is.volSeq, delta, abs, is.Now}
	is.volPend = append(is.volPend, st)
	if is.vol >= 0 || abs >= 0 && delta == 0 {
		is.vol = st.apply(is.vol)
	}
	is.p.Volume(is.volSeq, delta, abs)
}

// volume dostaje z systemu głośność po poleceniu nr seq. Liczy się ona zawsze,
// także gdy ktoś zmienił głośność w Windows; na wierzch idą tylko zmiany, których system jeszcze nie wykonał.
func (is *Island) Volume(v float32, seq int) {
	k := 0
	for _, s := range is.volPend {
		if s.seq > seq && is.Now-s.at < 3000 {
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

func (is *Island) Say(s string) { is.hint, is.hintTill = s, is.Now+3500 }

func (is *Island) bumpAlarm(i int, hour bool, d int) {
	if i < 0 || i >= len(is.Cfg.Alarms) { // kliknięcie z poprzedniej klatki, a alarmu już nie ma
		return
	}
	a := &is.Cfg.Alarms[i]
	if hour {
		a.H = WrapInt(a.H+d, 24)
	} else {
		a.M = WrapInt(a.M+d, 60)
	}
	a.schedule(is.t)
	is.p.Save()
}

func (is *Island) Wheel(d int) {
	k := is.Key
	if k.Kind == VPage {
		is.wheelPage(d) // samo kółko działa tylko na elementach, które go używają; strony zmienia Ctrl + kółko
		return
	}
	if is.media != nil && k.Kind == vCompact && k.Sub == actMedia {
		is.volSet, is.volUntil = is.Now, is.Now+1300
		is.SendVol(float32(d)*.04, -1)
	}
}

// wheelCtrl: Ctrl + kółko nad rozwiniętą wyspą zmienia stronę, cokolwiek jest pod kursorem
// (w dół: następna strona). Każde zdarzenie od razu, animacja przesuwania nadąża.
func (is *Island) WheelCtrl(d int) {
	if is.Key.Kind == VPage {
		is.navStep(-d)
	}
}

// wheelPage: kółko nad elementem strony, który sam go używa: oś czasu muzyki (głośność), podziałka
// i czas minutnika, przewijane listy powiadomień i alarmów, flagi stopera, suwaki, godzina alarmu.
// Zwraca false, gdy pod kursorem nie ma takiego elementu.
func (is *Island) wheelPage(d int) bool {
	k := is.Key
	for i := len(is.zones) - 1; i >= 0; i-- {
		z := is.zones[i]
		if is.mx < z.x || is.mx >= z.x+z.w || is.my < z.y || is.my >= z.y+z.h {
			continue
		}
		switch z.id {
		case "tlarea", "seek", "vol":
			if k.Sub == PgMedia && is.media != nil {
				is.volSet, is.volUntil = is.Now, is.Now+1300
				is.SendVol(float32(d)*.04, -1)
				return true
			}
		case "truler", "tedit":
			if k.Sub == PgTimer && !is.Cfg.Timer.active() {
				is.endTimerEdit(true)
				if z.id == "tedit" && is.mx > z.x+z.w*.55 { // nad sekundami: co 10 s
					is.setTimer(max(is.Cfg.Timer.Set+d*10, 10))
					is.p.Save()
				} else {
					is.rollTimer(d)
				}
				return true
			}
		case "nopen", "nreply", "ndel":
			if len(is.Notifs) > 3 {
				is.scroll = max(0, min(is.scroll-d, len(is.Notifs)-3))
				return true
			}
		case "shelfopen", "shelfcopy", "shelfreveal", "shelfdel", "shelfprev", "shelfnext":
			if len(is.Cfg.Shelf) > is.shelfPer() {
				is.shelfScroll(-d)
				return true
			}

		case "clipuse", "clipdel":
			if len(is.clips) > clipRows {
				is.cscroll = max(0, min(is.cscroll-d, len(is.clips)-clipRows))
				return true
			}
		case "foodeat", "fooddish", "foodkcal":
			if len(is.Cfg.Food.Meals) > foodRows {
				is.fscroll = max(0, min(is.fscroll-d, len(is.Cfg.Food.Meals)-foodRows))
				return true
			}
		case "habitdo", "habitprev", "habitnext", "habitcard":
			if len(is.Cfg.Habits) > habitCards {
				is.hscroll = max(0, min(is.hscroll-d, len(is.Cfg.Habits)-habitCards))
				return true
			}
		case "todocheck", "tododel":
			if len(is.Cfg.Todo) > todoRows {
				is.tscroll = max(0, min(is.tscroll-d, len(is.Cfg.Todo)-todoRows))
				return true
			}
		case "aedit", "aon":
			if is.aed == 0 && len(is.Cfg.Alarms) > alarmRows {
				is.ascroll = max(0, min(is.ascroll-d, len(is.Cfg.Alarms)-alarmRows))
				return true
			}
		case "laps":
			if is.lapEnd(is.lapStep()) > 0 { // w dół: starsze flagi
				is.rollLaps(-d)
				return true
			}
		case "slider":
			s := &sliders[z.arg]
			is.setSlider(z.arg, *s.at(&is.Cfg.Look)+float32(d)*s.step)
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
	return id == "page" || id == "tlarea" || id == "laps" || id == "habitcard"
}

// setActions dopina do powiadomienia oryginalne przyciski z dymka Windows.
func (is *Island) SetActions(id int64, names []string) {
	for _, n := range is.Notifs {
		if n.ID == id {
			n.Actions = names
		}
	}
}

// setChat: dymek ma własne pole odpowiedzi, więc to wiadomość.
func (is *Island) SetChat(id int64) {
	for _, n := range is.Notifs {
		if n.ID == id {
			n.Chat = true
		}
	}
}

// tickSlide: położenie w kolejności stron goni bieżącą stronę; przy otwieraniu wyspy od razu na miejscu.
func (is *Island) tickSlide(dt float32) {
	at, _ := is.navAt()
	is.slide.To = float32(at) * 100
	if is.Key.Kind != VPage || is.oldKey.Kind != VPage && is.fade < .05 {
		is.slide.v, is.slide.vel = is.slide.To, 0
		return
	}
	is.slide.step(dt, 190, 27) // krytyczne tłumienie: szybko, bez odbicia
}
