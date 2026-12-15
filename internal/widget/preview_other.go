//go:build !windows

package widget

// Podgląd na Linuksie: rysuje te same widoki do plików PNG.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"wyspa/internal/calendar"
	"wyspa/internal/gfx"
	"wyspa/internal/lyrics"
	"wyspa/internal/update"
	"wyspa/internal/version"
	"wyspa/internal/weather"
)

type nop struct {
	log       []string
	clipN     uint32          // numer zmiany schowka
	clipS     string          // tekst w schowku
	clipHide  bool            // schowek oznaczony jako tajny (np. z menedżera haseł)
	calURL    string          // ostatni adres kalendarza, o który pytano
	shelfGone map[string]bool // pliki, których „nie ma już na dysku”
	saved     []byte          // ostatnio „zapisany” plik (eksport motywów)
	fetched   []string        // adresy obrazków, o które poproszono
	thumbs    []string        // pliki, o których podgląd poproszono
}

func (n *nop) Media(c string, a int64)     { n.log = append(n.log, "media:"+c) }
func (n *nop) OpenApp(s string)            { n.log = append(n.log, "app:"+s) }
func (n *nop) OpenNotif(x *Notif)          { n.log = append(n.log, "open:"+x.Title) }
func (n *nop) Dismiss(id int64)            { n.log = append(n.log, "dismiss") }
func (n *nop) ToastAction(id int64, i int) { n.log = append(n.log, "action") }
func (n *nop) Ding()                       { n.log = append(n.log, "ding") }
func (n *nop) Ring(on bool)                { n.log = append(n.log, map[bool]string{true: "ring", false: "quiet"}[on]) }
func (n *nop) Save()                       {}
func (n *nop) Menu()                       { n.log = append(n.log, "menu") }
func (n *nop) OpenURI(u string)            { n.log = append(n.log, "uri:"+u) }

func (n *nop) Volume(seq int, d, a float32) { n.log = append(n.log, "vol") }
func (n *nop) Focus(on bool) {
	n.log = append(n.log, map[bool]string{true: "focus", false: "blur"}[on])
}
func (n *nop) Clipboard() string        { return "wklejone\nżółć" }
func (n *nop) ClipSeq() uint32          { return n.clipN }
func (n *nop) ClipText() (string, bool) { return n.clipS, n.clipS != "" && !n.clipHide }
func (n *nop) SetClip(s string)         { n.clipS, n.clipN = s, n.clipN+1; n.log = append(n.log, "clip:set") }
func (n *nop) Calendar(u string)        { n.calURL = u; n.log = append(n.log, "cal:fetch") }
func (n *nop) ShelfOpen(p string)       { n.log = append(n.log, "shelf:open:"+p) }
func (n *nop) ShelfReveal(p string)     { n.log = append(n.log, "shelf:reveal:"+p) }
func (n *nop) ShelfCopy(p string)       { n.log = append(n.log, "shelf:copy:"+p) }
func (n *nop) ShelfThumb(p string)      { n.thumbs = append(n.thumbs, p) }
func (n *nop) Apps() []string           { return []string{"blender.exe", "FL64.exe", "Code.exe"} }
func (n *nop) ShelfInfo(p string) (int64, bool, bool) {
	if n.shelfGone[p] {
		return 0, false, false
	}
	if !strings.Contains(baseName(p), ".") {
		return 0, true, true // podgląd: bez rozszerzenia to folder
	}
	return int64(len(p)) * 61331, false, true
}
func (n *nop) ReplyStart(x *Notif)                        { n.log = append(n.log, "rstart") }
func (n *nop) ReplySend(x *Notif, t string)               { n.log = append(n.log, "rsend:"+t) }
func (n *nop) ReplyCancel(x *Notif)                       { n.log = append(n.log, "rcancel") }
func (n *nop) DiscordConnect(id, s string)                { n.log = append(n.log, "dc:"+id) }
func (n *nop) Autostart(set, on bool) bool                { return on }
func (n *nop) Lyrics(q lyrics.Query)                      { n.log = append(n.log, "lyrics:"+q.Title) }
func (n *nop) Weather(lat, lon float64)                   { n.log = append(n.log, "weather") }
func (n *nop) FindCity(name string)                       { n.log = append(n.log, "city:"+name) }
func (n *nop) CheckUpdate()                               { n.log = append(n.log, "upd:check") }
func (n *nop) InstallUpdate(r *update.Release, user bool) { n.log = append(n.log, "upd:get:"+r.Ver) }
func (n *nop) Restart()                                   { n.log = append(n.log, "restart") }
func (n *nop) Window(name string)                         { n.log = append(n.log, "win:"+name) }
func (n *nop) Quit()                                      { n.log = append(n.log, "quit") }
func (n *nop) SaveFile(name string, b []byte)             { n.log = append(n.log, "save:"+name); n.saved = b }
func (n *nop) OpenFile()                                  { n.log = append(n.log, "open") }
func (n *nop) FetchMedia(u string)                        { n.log = append(n.log, "fetch"); n.fetched = append(n.fetched, u) }

func previewFonts() {
	gfx.Fonts = &gfx.FontSet{Cache: map[gfx.GlyphKey]*gfx.Sprite{}, Picked: map[rune]*gfx.TTF{}}
	for i, n := range []string{"regular", "semibold", "bold", "heavy"} {
		f, err := gfx.LoadTTF("prevfonts/" + n + ".ttf")
		if err != nil {
			panic(err)
		}
		gfx.Fonts.Main[i] = f
	}
	gfx.Fonts.FbPaths = []string{"prevfonts/emoji.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"}
}

func fakeArt() *gfx.Pic {
	m := image.NewRGBA(image.Rect(0, 0, 300, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 300; x++ {
			d := math.Hypot(float64(x-190), float64(y-120))
			c := color.RGBA{uint8(40 + y/3), uint8(30 + x/8), uint8(120 + y/4), 255}
			if d < 70 {
				c = color.RGBA{255, uint8(150 + y/4), 110, 255}
			}
			if float64(y) > 210+20*math.Sin(float64(x)/30) {
				c = color.RGBA{24, 18, 60, 255}
			}
			m.Set(x, y, c)
		}
	}
	return gfx.NewPic(m)
}

var base = time.Date(2026, 12, 8, 14, 5, 0, 0, time.Local)

func run(is *Island, from time.Time, sec float64) time.Time {
	for i := 0; i < int(sec*60); i++ {
		from = from.Add(time.Second / 60)
		is.Tick(from, 1.0/60)
	}
	return from
}

func frame(is *Island, s float32) (*gfx.Canvas, int, int) {
	x, y, w, h := is.Bounds(s)
	c := &gfx.Canvas{W: w, H: h, Pix: make([]byte, w*h*4), Mask: make([]uint8, w*h), S: s, Alpha: 1}
	is.Draw(c, x, y)
	return c, x, y
}

// compose kładzie klatkę na tle przypominającym pulpit.
func compose(dst *image.RGBA, c *gfx.Canvas, x, y, cx, cy int) {
	for j := 0; j < c.H; j++ {
		for i := 0; i < c.W; i++ {
			X, Y := cx+x+i, cy+y+j
			if !(image.Point{X, Y}).In(dst.Rect) {
				continue
			}
			o := (j*c.W + i) * 4
			d := dst.PixOffset(X, Y)
			a := 255 - int(c.Pix[o+3])
			dst.Pix[d] = uint8(min(255, int(c.Pix[o+2])+int(dst.Pix[d])*a/255))
			dst.Pix[d+1] = uint8(min(255, int(c.Pix[o+1])+int(dst.Pix[d+1])*a/255))
			dst.Pix[d+2] = uint8(min(255, int(c.Pix[o])+int(dst.Pix[d+2])*a/255))
		}
	}
}

func desk(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	if os.Getenv("PREVIEW_FLAT") != "" { // jednolite tło, np. do zestawiania zrzutów obok siebie
		for i := 0; i < len(m.Pix); i += 4 {
			m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = 196, 207, 224, 255
		}
		return m
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			t := float64(x+y) / float64(w+h)
			m.Set(x, y, color.RGBA{uint8(120 + 60*t), uint8(165 + 30*t), uint8(215 - 20*t), 255})
		}
	}
	return m
}

func savePNG(p string, m image.Image) {
	f, _ := os.Create(p)
	png.Encode(f, m)
	f.Close()
}

func sampleMedia() *Media {
	return &Media{App: "Spotify.exe", AppName: "Spotify", Title: "Sample Track", Artist: "Test Band", Playing: true, Pos: 83000, Dur: 214000, CanSeek: true, CanNext: true, CanPrev: true, Art: fakeArt()}
}

var defaultLang string

func Preview() {
	previewFonts()
	s := float32(1.5)
	if len(os.Args) > 2 && os.Args[2] == "1" {
		s = 1
	}
	mk := func(f func(is *Island)) *Island {
		cfg := DefaultConfig()
		cfg.Lang, cfg.Seconds = defaultLang, defaultLang != ""
		is := NewIsland(&nop{}, cfg)
		is.setTab = 0
		is.SetBattery(Battery{Ok: true, Pct: .72}) // podgląd jak na laptopie
		is.Tick(base, 0.001)
		f(is)
		run(is, base, 1.5)
		return is
	}
	hov := func(is *Island) { is.Hover = true; is.hoverAt = 0; is.mx = -9000 }
	med := func(is *Island) { m := sampleMedia(); m.PosAt = is.Now; is.SetMedia(m); is.peekUntil = 0; is.Peak = .7 }
	page := func(is *Island, p int) { hov(is); is.openPage(p) }
	nn := func(i int, app, t, b string, ago int64) *Notif {
		return &Notif{ID: int64(i), App: app, AppName: app, Title: t, Body: b, At: base.UnixMilli() - ago*60000}
	}
	list := func(is *Island) {
		is.AddNotif(nn(4, "Outlook", "December invoice", "Please find the document attached.", 190), false)
		is.AddNotif(nn(3, "Steam", "Download complete", "Your game is ready to play", 42), false)
		is.AddNotif(nn(2, "Discord", "Kuba", "Are you in tonight at 8? We need one more player for the squad", 3), false)
		is.AddNotif(nn(1, "Messenger", "Ola", "Sure, see you tonight", 0), false)
	}
	set := map[string]func(is *Island){
		"01_idle":       func(is *Island) {},
		"02_idle_hover": func(is *Island) { list(is); hov(is) },
		"03_tuck":       func(is *Island) { is.Maximized = true },
		"04_media":      med,
		"05_media_hov":  func(is *Island) { med(is); hov(is) },
		"06_two":        func(is *Island) { med(is); is.Cfg.Timer.start(is.Now - 90000) },
		"07_timer":      func(is *Island) { is.Cfg.Timer.start(is.Now - 90000) },
		"08_stop":       func(is *Island) { is.Cfg.Stop.toggle(is.Now - 65000) },
		"10_pmedia":     func(is *Island) { med(is); page(is, PgMedia) },
		"11_pnomedia":   func(is *Island) { page(is, PgMedia) },
		"1h_dots":       func(is *Island) { is.Cfg.Look.Nav = navDotsStyle; med(is); page(is, PgMedia) },
		// 1.5: czcionki, mini wyspa, skróty, dużo stron
		"2a_fdot_media": func(is *Island) {
			is.Cfg.Look.Font = gfx.FamNothing
			is.Cfg.Look.Accent = "D71921"
			med(is)
			page(is, PgMedia)
		},
		"2b_fdot_timer": func(is *Island) { is.Cfg.Look.Font = gfx.FamNothing; is.Cfg.Look.Accent = "D71921"; page(is, PgTimer) },
		"2c_fdot_stop": func(is *Island) {
			is.Cfg.Look.Font = gfx.FamNothing
			is.Cfg.Stop.toggle(is.Now - 65000)
			page(is, PgStop)
		},
		"2d_fmono_media": func(is *Island) { is.Cfg.Look.Font = gfx.FamMono; med(is); page(is, PgMedia) },
		"2e_fmono_timer": func(is *Island) { is.Cfg.Look.Font = gfx.FamMono; page(is, PgTimer) },
		"2f_fmono_comp":  func(is *Island) { is.Cfg.Look.Font = gfx.FamMono; med(is); hov(is) },
		"2g_fdot_light": func(is *Island) {
			is.Cfg.Look.Font = gfx.FamNothing
			is.Cfg.Look.Bg = "F2F2F7"
			is.Cfg.Look.Accent = "D71921"
			page(is, pgWeather)
		},
		"2h_mini":       func(is *Island) { is.Cfg.Mini = true },
		"2i_mini_media": func(is *Island) { is.Cfg.Mini = true; med(is) },
		"2j_mini_timer": func(is *Island) { is.Cfg.Mini = true; is.Cfg.Timer.start(is.Now - 90000); hov(is) },
		"2k_dnd":        func(is *Island) { is.Hotkey(HkMute) },
		"2l_manypages": func(is *Island) {
			for _, p := range []int{pgClip, pgCal, pgShelf} {
				is.setTabOn(p, true)
			}
			page(is, PgTimer)
		},
		"1x_navnone": func(is *Island) { is.Cfg.Look.Nav = navNone; page(is, PgTimer) },
		"04b_lyrics": func(is *Island) {
			med(is)
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
		},
		"04c_lyrshort": func(is *Island) {
			med(is)
			is.media.Pos = 92000
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			is.Cfg.Timer.start(is.Now - 90000)
		},
		"04d_lyrnotch": func(is *Island) {
			notch(is)
			med(is)
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
		},
		"10b_plyrics": func(is *Island) {
			med(is)
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, PgMedia)
		},
		"10i_plyrbass": func(is *Island) { // uderzenie basu: gradient jaśniejszy
			med(is)
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, PgMedia)
			is.Bass = 1
		},
		"10f_plyrlight": func(is *Island) {
			med(is)
			is.Cfg.Look.Bg, is.Cfg.Lyrics = "F2F2F7", true
			is.LyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, PgMedia)
		},
		"10g_plyrnotch": func(is *Island) {
			notch(is)
			med(is)
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, PgMedia)
		},
		"10c_plyrload": func(is *Island) { med(is); is.Cfg.Lyrics = true; page(is, PgMedia) },
		"10d_plyrnone": func(is *Island) {
			med(is)
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(is.media), nil, nil)
			page(is, PgMedia)
		},
		"10e_plyrplain": func(is *Island) {
			med(is)
			is.Cfg.Lyrics = true
			r := sampleLyrics()
			for i := range r.Lines {
				r.Lines[i].At = 0
			}
			r.Synced = false
			is.LyricsResult(lyricsKey(is.media), r, nil)
			page(is, PgMedia)
		},
		"1a_batt":    func(is *Island) { is.SetBattery(Battery{Ok: true, Pct: .64}); med(is); page(is, PgMedia) },
		"1b_battchg": func(is *Island) { is.SetBattery(Battery{Ok: true, Pct: .3, Charging: true}); page(is, PgTimer) },
		"1j_charge": func(is *Island) {
			is.SetBattery(Battery{Ok: true, Pct: .7})
			is.SetBattery(Battery{Ok: true, Pct: .7, Charging: true})
		},
		"1k_chargenotch": func(is *Island) {
			notch(is)
			is.SetBattery(Battery{Ok: true, Pct: .7})
			is.SetBattery(Battery{Ok: true, Pct: .7, Charging: true})
		},
		"1l_todo": func(is *Island) {
			is.Cfg.Todo = sampleTasks(is.Now)
			page(is, pgTodo)
		},
		"1m_todoedit": func(is *Island) {
			is.Cfg.Todo = sampleTasks(is.Now)[:2]
			page(is, pgTodo)
			is.Click("todoadd", 0)
			is.Typed("Call the dentist")
		},
		"1n_todoempty": func(is *Island) { page(is, pgTodo) },
		"1s_clipoff":   func(is *Island) { page(is, pgClip) },
		"1u_caloff":    func(is *Island) { page(is, pgCal) },
		"1x_shelf": func(is *Island) {
			is.Cfg.Shelf = sampleShelf()
			is.setTabOn(pgShelf, true)
			sampleThumbs(is)
			page(is, pgShelf)
		},
		"1z_shelfgrid": func(is *Island) {
			is.Cfg.Shelf = append(sampleShelf(), sampleShelf()...)
			is.Cfg.ShelfRows, is.Cfg.ShelfCols = 2, 5
			is.setTabOn(pgShelf, true)
			sampleThumbs(is)
			page(is, pgShelf)
		},
		"1y_shelfempty": func(is *Island) { page(is, pgShelf) },
		"1v2_calcompact": func(is *Island) {
			is.Cfg.Cal = calendar.Cfg{URL: "https://calendar.example.com/ical/basic.ics", On: true}
			is.Cfg.CalView = calCompact
			is.setTabOn(pgCal, true)
			is.cal, is.calAt, is.calAsked = sampleEvents(is.Now), is.Now, is.Now
			page(is, pgCal)
		},
		"1v_cal": func(is *Island) {
			is.Cfg.Cal = calendar.Cfg{URL: "https://calendar.example.com/ical/basic.ics", On: true}
			is.setTabOn(pgCal, true)
			is.cal, is.calAt, is.calAsked = sampleEvents(is.Now), is.Now, is.Now
			page(is, pgCal)
		},
		"1w_calerr": func(is *Island) {
			is.Cfg.Cal = calendar.Cfg{URL: "https://calendar.example.com/ical/basic.ics", On: true}
			is.calErr, is.calAsked = true, is.Now
			page(is, pgCal)
		},
		"1t_clip": func(is *Island) {
			is.setClipOn(true)
			is.clips = sampleClips(is.Now)
			page(is, pgClip)
		},
		"1o_water": func(is *Island) {
			sampleWater(is)
			page(is, pgWater)
		},
		"1p_waterset": func(is *Island) {
			sampleWater(is)
			page(is, pgWater)
			is.Click("wset", 0)
		},
		"1q_waterbanner": func(is *Island) {
			sampleWater(is)
			is.Cfg.Water.Drinks = is.Cfg.Water.Drinks[:3] // ostatnia szklanka ponad godzinę temu
			is.Cfg.Water.Asked = is.Now - 2*3600000
			is.tickWater()
		},
		"1r_weather": func(is *Island) {
			is.Cfg.Weather = weather.Cfg{City: "Warszawa", Region: "Mazowieckie, Polska"}
			is.wx = sampleWeather(is.Now)
			page(is, pgWeather)
		},
		"1w_wxdays": func(is *Island) {
			is.Cfg.Weather = weather.Cfg{City: "Warszawa", Region: "Mazowieckie, Polska", Days: true}
			is.wx = sampleWeather(is.Now)
			page(is, pgWeather)
		},
		"1s_wxcity": func(is *Island) {
			is.Cfg.Weather = weather.Cfg{City: "Warszawa"}
			is.wx = sampleWeather(is.Now)
			page(is, pgWeather)
			is.Click("wxcity", 0)
			is.Typed("Kraków")
			is.cities = []weather.City{{Name: "Kraków", Region: "Małopolskie, Polska", Lat: 50, Lon: 20}, {Name: "Krakow", Region: "Wisconsin, USA", Lat: 44, Lon: -88}}
		},
		"1t_wxnone": func(is *Island) { page(is, pgWeather) },
		"3a_world": func(is *Island) {
			is.Cfg.Clocks = sampleClocks()
			is.setTabOn(pgWorld, true)
			page(is, pgWorld)
		},
		"3b_worlddial": func(is *Island) {
			is.Cfg.Clocks = sampleClocks()
			is.Cfg.ClockStyle = clockDial
			is.setTabOn(pgWorld, true)
			page(is, pgWorld)
		},
		"3c_worldempty": func(is *Island) { is.setTabOn(pgWorld, true); page(is, pgWorld) },
		"3d_habits": func(is *Island) {
			sampleHabits(is)
			page(is, pgHabit)
		},
		"3e_habitsempty": func(is *Island) { is.setTabOn(pgHabit, true); page(is, pgHabit) },
		"3f_habitbanner": func(is *Island) {
			sampleHabits(is)
			is.Cfg.Habits[2].Remind = 14*60 + 1
			is.tickHabits(0)
		},
		"3g_food": func(is *Island) {
			sampleFood(is)
			page(is, pgFood)
		},
		"3h_foodedit": func(is *Island) {
			sampleFood(is)
			page(is, pgFood)
			is.Click("fooddish", 2)
			is.Typed("Pasta with pesto")
		},
		"3i_foodbanner": func(is *Island) {
			sampleFood(is)
			is.Cfg.Food.Meals[2].At = 14 * 60
			is.tickFood()
		},
		"3j_perf": func(is *Island) {
			samplePerf(is)
			page(is, pgPerf)
		},
		"3k_perfwait": func(is *Island) { is.setTabOn(pgPerf, true); page(is, pgPerf) },
		"1u2_wxcompact": func(is *Island) {
			is.Cfg.Weather = weather.Cfg{City: "Warszawa", Region: "Mazowieckie, Polska"}
			is.Cfg.WxView = wxCompact
			is.wx = sampleWeather(is.Now)
			page(is, pgWeather)
		},
		"1d_nav": func(is *Island) {
			is.Cfg.Look.Nav = navDotsStyle
			page(is, PgTimer)
			run(is, base, .6)
			frame(is, 1.5)
			is.Mouse(0, is.Y.v+is.fullH(PgTimer)-navH/2)
			frame(is, 1.5)
		},
		"1f_noclock":  func(is *Island) { is.SetBattery(Battery{}); is.Cfg.NoClock = true; page(is, PgTimer) },
		"1g_noclockb": func(is *Island) { is.Cfg.NoClock = true; is.Cfg.Timer.start(is.Now - 90000); page(is, PgTimer) },
		"1c_battlow": func(is *Island) {
			is.SetBattery(Battery{Ok: true, Pct: .09})
			is.Cfg.Timer.start(is.Now - 90000)
			list(is)
			is.Notifs[0].Seen = false
			page(is, PgStop)
		},
		"12_ptimer":    func(is *Island) { page(is, PgTimer) },
		"13_ptimerrun": func(is *Island) { is.Cfg.Timer.start(is.Now - 90000); page(is, PgTimer) },
		"94_laps": func(is *Island) {
			sampleLaps(is, 14, 0)
			page(is, PgStop)
		},
		"95_lapsmid": func(is *Island) {
			sampleLaps(is, 14, 5)
			page(is, PgStop)
		},
		"96_lapsend": func(is *Island) {
			sampleLaps(is, 14, 99)
			page(is, PgStop)
		},
		"97_lapslong": func(is *Island) {
			sampleLaps(is, 120, 1)
			page(is, PgStop)
			is.Cfg.Stop.Laps[118] += 2
			for i := 119; i < 120; i++ {
				is.Cfg.Stop.Laps[i] += 5000000
			}
			is.Cfg.Stop.Acc += 5000000
		},
		"98_long0": func(is *Island) {
			med(is)
			is.media.Title = longTitle
			page(is, PgMedia)
			is.titleFor, is.titleLen, is.titleT = longTitle, gfx.Measure(longTitle, 15.5, gfx.Semi), 0
		},
		"98_long1": func(is *Island) {
			med(is)
			is.media.Title = longTitle
			page(is, PgMedia)
			is.titleFor, is.titleLen, is.titleT = longTitle, gfx.Measure(longTitle, 15.5, gfx.Semi), 5
		},
		"98_long2": func(is *Island) {
			med(is)
			is.media.Title = longTitle
			page(is, PgMedia)
			is.titleFor, is.titleLen, is.titleT = longTitle, gfx.Measure(longTitle, 15.5, gfx.Semi), 14
		},
		"98_longc": func(is *Island) { med(is); is.media.Title = longTitle },
		"14_pstop": func(is *Island) {
			is.Cfg.Stop.toggle(is.Now - 95230)
			is.Cfg.Stop.Laps = []int64{31200, 60150, 90480}
			page(is, PgStop)
		},
		"15_palarm": func(is *Island) {
			is.Cfg.Alarms[0].On, is.Cfg.Alarms[0].Daily = true, true
			is.Cfg.Alarms[0].schedule(is.t)
			page(is, pgAlarm)
		},
		"16_pnotif":   func(is *Island) { list(is); page(is, pgNotif) },
		"17_pnonotif": func(is *Island) { page(is, pgNotif) },
		"18_paccess":  func(is *Island) { is.AccessBad = true; page(is, pgNotif) },
		"2n_round200": func(is *Island) { is.Cfg.Look.Corner = 2; page(is, PgTimer) },
		"2o_grad":     func(is *Island) { is.applyTheme(builtinThemes[6]); med(is); page(is, PgMedia) },
		"2p_gradcomp": func(is *Island) { is.applyTheme(builtinThemes[7]); med(is); hov(is) },
		"2m_dcmedia": func(is *Island) {
			media := []MediaRef{{URL: "https://cdn.discordapp.com/a/photo.png", Kind: mImage}, {URL: "https://cdn.discordapp.com/a/funny.gif", Kind: mGIF}}
			emoji := []MediaRef{{URL: "https://cdn.discordapp.com/emojis/1.png", Kind: mEmoji, Name: "smile"}}
			is.DiscordEvent(DiscordNote{Title: "Kuba", Body: "Look at this :smile: from the trip!", Channel: "C", Where: "Direct message", At: is.Now, Media: media, Emoji: emoji})
			is.MediaDone(media[0].URL, samplePic(320, 200, 0), nil)
			is.MediaDone(media[1].URL, samplePic(200, 200, 1), nil)
			is.MediaDone(emoji[0].URL, sampleEmoji(), nil)
		},
		"20_banner": func(is *Island) {
			is.AddNotif(nn(2, "Discord", "Kuba", "Are you in tonight at 8? We need one more player for the squad 🎮", 0), true)
		},
		"21_sysalarm": func(is *Island) {
			n := nn(9, "Clock", "Wake up", "07:00", 0)
			n.Sticky, n.Actions = true, []string{"Snooze", "Dismiss"}
			is.AddNotif(n, true)
		},
		"30_vol":       func(is *Island) { med(is); is.vol = .44; is.volUntil = is.Now + 9999999; hov(is) },
		"31_pmediavol": func(is *Island) { med(is); is.vol = .7; is.volUntil = is.Now + 9999999; page(is, PgMedia) },
		"40_mute": func(is *Island) {
			list(is)
			is.Cfg.Muted = []mutedApp{{"a", "Discord"}, {"b", "Steam"}}
			page(is, pgNotif)
			is.muteOpen = true
		},
		"60_dc": func(is *Island) {
			is.setTab = 2
			page(is, PgSettings)
			is.Dc.id.insert("1234567890123456789")
			is.Dc.state, is.Dc.info = "error", "Add the redirect http://localhost in the OAuth2 tab."
		},
		"61_dcon": func(is *Island) { is.setTab = 2; is.Dc.state, is.Dc.info = "on", "noxxy"; page(is, PgSettings) },
		"63_unsure": func(is *Island) {
			n := nn(2, "Discord", "Kuba (#general)", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.AddNotif(n, true)
			run(is, base, .2)
			is.startReply(n)
			is.ReplyDone(2, false, "Discord doesn't say which server this came from, so it can't be sent safely from here. Turn on Exact replies in Settings.")
		},
		"62_where": func(is *Island) {
			n := nn(2, "Discord", "Kuba (#general)", "Are you in tonight at 8?", 0)
			n.Chat = true
			n.Where = "Retro Gaming Club"
			is.AddNotif(n, true)
		},
		"70_general": func(is *Island) {
			is.setTab = tabGeneral
			is.Cfg.Tabs[1], is.Cfg.Tabs[4] = is.Cfg.Tabs[4], is.Cfg.Tabs[1]
			is.Cfg.Tabs[3].On = false
			page(is, PgSettings)
		},
		"71_alarms": func(is *Island) {
			is.Cfg.Alarms = []alarm{{H: 7, On: true, Daily: true, Label: "Pobudka"}, {H: 8, M: 30}, {H: 15, M: 45, On: true, Label: "Odebrać paczkę z paczkomatu na rynku"}, {H: 20, On: true, Label: "Granie z ekipą"}, {H: 22, Daily: true}}
			page(is, pgAlarm)
		},
		"72_aedit": func(is *Island) {
			page(is, pgAlarm)
			is.Cfg.Alarms[0].Label = "Pobudka"
			is.Cfg.Alarms[0].Daily = true
			is.editAlarm(0)
			is.lblOn, is.Focused = true, true
		},
		"73_noalarm": func(is *Island) { is.Cfg.Alarms = nil; page(is, pgAlarm) },
		"80_acc":     func(is *Island) { is.Cfg.Look.Accent = "BF5AF2"; is.setTab = 1; page(is, PgSettings) },
		"81_acc":     func(is *Island) { is.Cfg.Look.Accent = "BF5AF2"; med(is); page(is, PgMedia) },
		"82_acc": func(is *Island) {
			is.Cfg.Look.Accent = "BF5AF2"
			is.autoOn = true
			page(is, PgSettings)
			is.autoOn = true
		},
		"83_acc": func(is *Island) { is.Cfg.Look.Accent = "BF5AF2"; is.Cfg.Stop.Acc = 95230; page(is, PgStop) },
		"84_acc": func(is *Island) { is.Cfg.Look.Accent = "BF5AF2"; list(is); page(is, pgNotif) },
		"85_acc": func(is *Island) {
			is.Cfg.Look.Accent = "BF5AF2"
			page(is, pgAlarm)
			is.Cfg.Alarms[0].On = true
			is.editAlarm(0)
		},
		"93_tblue": func(is *Island) {
			is.Cfg.Look.Accent = "0A84FF"
			is.Cfg.Look.Bg = "F2F2F7"
			is.setTimer(3600)
			page(is, PgTimer)
		},
		"90_t15":     func(is *Island) { is.setTimer(900); page(is, PgTimer) },
		"91_t2h":     func(is *Island) { is.setTimer(99999); page(is, PgTimer) },
		"92_t130":    func(is *Island) { is.setTimer(90); page(is, PgTimer) },
		"44_blocked": func(is *Island) { list(is); is.blocked = []string{"Discord"}; page(is, pgNotif) },
		"45_onemute": func(is *Island) { is.Cfg.Muted = []mutedApp{{"a", "Discord"}}; page(is, pgNotif) },
		"46_warn":    func(is *Island) { is.SetBlocked([]string{"Discord"}) },
		"47_off":     func(is *Island) { is.Cfg.NoNotifs = true; is.Cfg.MuteUntil = -1; page(is, pgNotif) },
		"41_quiet":   func(is *Island) { list(is); page(is, pgNotif); is.Click("mute", 0) },
		"42_muted": func(is *Island) {
			is.AddNotif(nn(2, "Steam", "Sale", "New deals", 0), true)
			run(is, base, .3)
			is.Click("bmute", 0)
		},
		"43_sreset": func(is *Island) {
			is.Cfg.Stop.Acc = 95230
			page(is, PgStop)
		},
		"32_pnotime": func(is *Island) {
			med(is)
			is.vol = 0
			is.media.NoTime = true
			page(is, PgMedia)
			is.hint, is.hintTill = "This player doesn't allow seeking", is.Now+99999
		},
		"33_ptedit": func(is *Island) {
			page(is, PgTimer)
			is.tedit = &editor{kind: "timer"}
			is.tedit.insert("130")
			is.Focused = true
		},
		"34_chat": func(is *Island) {
			n := nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.AddNotif(n, true)
		},
		"35_reply": func(is *Island) {
			n := nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.AddNotif(n, true)
			run(is, base, .2)
			is.startReply(n)
			is.ReplyReady(2)
			is.Typed("Sure, I'll join a bit after eight, right after dinner")
		},
		"36_fail": func(is *Island) {
			n := nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.AddNotif(n, true)
			run(is, base, .2)
			is.startReply(n)
			is.ReplyDone(2, false, "Couldn't open this conversation, so nothing was sent. Your text is on the clipboard: paste it with Ctrl+V.")
		},
		"37_settings": func(is *Island) { is.Cfg.Vis = visActive; is.autoOn = true; page(is, PgSettings); is.autoOn = true },
		"50_look":     func(is *Island) { is.setTab = 1; page(is, PgSettings) },
		"51_light": func(is *Island) {
			is.Cfg.Look.Bg, is.Cfg.Look.Accent, is.Cfg.Look.Corner, is.Cfg.Look.Pos, is.Cfg.Look.Round = "F2F2F7", "0A84FF", .6, -.4, true
			is.hexed, is.hexFor = &editor{kind: "hex"}, 0
			is.setTab = 1
			page(is, PgSettings)
			is.hexed.insert("#f2c")
		},
		"52_rmedia": func(is *Island) { med(is); is.Cfg.Look.Round = true; is.Cfg.Look.Bg = "14213D"; page(is, PgMedia) },
		"53_rcomp":  func(is *Island) { med(is); is.Cfg.Look.Round = true; is.Cfg.Look.Gap = 0; is.Cfg.Look.Corner = .4 },
		"59_notch":  func(is *Island) { notch(is) },
		"59_notchh": func(is *Island) { notch(is); list(is); hov(is) },
		"59_notcht": func(is *Island) { notch(is); is.Maximized = true },
		"59_notchm": func(is *Island) { notch(is); med(is) },
		"59_notch2": func(is *Island) { notch(is); med(is); is.Cfg.Timer.start(is.Now - 90000) },
		"59_notchp": func(is *Island) { notch(is); med(is); page(is, PgMedia) },
		"59_notchb": func(is *Island) {
			notch(is)
			is.AddNotif(nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0), true)
		},
		"59_notchs": func(is *Island) { notch(is); is.setTab = 1; page(is, PgSettings) },
		"59_notchl": func(is *Island) {
			notch(is)
			is.Cfg.Look.Bg, is.Cfg.Look.Accent = "F2F2F7", "0A84FF"
			is.Cfg.Timer.start(is.Now - 90000)
			page(is, PgTimer)
		},
		"59_notchc": func(is *Island) { notch(is); med(is); is.Cfg.Look.Corner = .4 },
		"99_notchb": func(is *Island) { notch(is); med(is); blurred(is, .5, .5); page(is, PgMedia) },
		"99_blur0":  func(is *Island) { med(is); is.Cfg.Look.Opacity = .5; page(is, PgMedia) },
		"99_blur1":  func(is *Island) { med(is); blurred(is, .1, .5); page(is, PgMedia) },
		"99_blur2":  func(is *Island) { med(is); blurred(is, .5, .5); page(is, PgMedia) },
		"99_blur3":  func(is *Island) { med(is); blurred(is, 1, .5); page(is, PgMedia) },
		"99_blurc":  func(is *Island) { med(is); blurred(is, .5, .5); is.Cfg.Timer.start(is.Now - 90000) },
		"99_blurl":  func(is *Island) { blurred(is, .6, .55); is.Cfg.Look.Bg = "F2F2F7"; page(is, PgTimer) },
		"99_blurs":  func(is *Island) { is.setTab = 1; page(is, PgSettings); is.Click("blur", 0) },
		"58_noblur": func(is *Island) { is.setTab = 1; is.NoBlur = true; page(is, PgSettings) },
		"54_glass":  func(is *Island) { med(is); is.Cfg.Look.Opacity = .55; page(is, PgMedia) },
		"55_ltimer": func(is *Island) { is.Cfg.Look.Bg = "F2F2F7"; is.Cfg.Timer.start(is.Now - 90000); page(is, PgTimer) },
		"56_lnotif": func(is *Island) { is.Cfg.Look.Bg = "F2F2F7"; list(is); page(is, pgNotif); is.Click("mute", 0) },
		"57_lalarm": func(is *Island) { is.Cfg.Look.Bg = "F2F2F7"; is.Cfg.Alarms[0].On = true; page(is, pgAlarm) },
		"38_pnchat": func(is *Island) { list(is); is.Notifs[0].Chat, is.Notifs[1].Chat = true, true; page(is, pgNotif) },
		"22_ring":   func(is *Island) { is.startRing("timer", 0) },
		"23_ringa":  func(is *Island) { is.startRing("alarm", 0) },
		"74_upd": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.at = "none", is.Now
			page(is, PgSettings)
		},
		"75_updnew": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel = "new", sampleRelease()
			page(is, PgSettings)
		},
		"76_updget": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.pct = "get", sampleRelease(), .45
			page(is, PgSettings)
		},
		"77_upderr": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.err, is.upd.failed = "error", sampleRelease(), update.MsgWrite, "get"
			page(is, PgSettings)
		},
		"78_updask": func(is *Island) { is.Cfg.NoUpdCheck = true; is.UpdateResult(sampleRelease(), nil) },
		"79_updbar": func(is *Island) {
			is.Cfg.NoUpdCheck = true
			is.UpdateResult(sampleRelease(), nil)
			is.Click("bupdate", 0)
			is.upd.pct = .62
		},
		"7c_updready": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.restartAt = "restart", sampleRelease(), is.Now+1e9
			page(is, PgSettings)
		},
		"7d_updinst": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.pct = "get", sampleRelease(), 1
			page(is, PgSettings)
		},
		"7e_updadmin": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.err, is.upd.failed = "error", sampleRelease(), update.MsgAdmin, "get"
			page(is, PgSettings)
		},
		"7f_updblock": func(is *Island) {
			is.Cfg.NoUpdCheck = true
			is.UpdateResult(sampleRelease(), nil)
			is.Click("bupdate", 0)
			is.UpdateFailed(update.Fail(update.MsgBlock, nil))
		},
		"7g_updinstbar": func(is *Island) {
			is.Cfg.NoUpdCheck = true
			is.UpdateResult(sampleRelease(), nil)
			is.Click("bupdate", 0)
			is.upd.pct = 1
		},
		"7b_updchk": func(is *Island) {
			is.setTab = tabUpdates
			is.Cfg.NoUpdCheck, is.Cfg.AutoUpdate = false, true
			page(is, PgSettings)
			is.checkUpdate(true)
		},
		"24_hello": func(is *Island) {
			is.AddNotif(&Notif{ID: -1, Own: true, Glyph: "check", AppName: version.Name, Title: version.Name + " is running", Body: "Click the island to expand it. Right-click to open the menu.", At: is.Now}, true)
		},
	}
	if len(os.Args) > 3 && os.Args[3] == "pl" {
		defaultLang = "pl"
	}
	dir := os.Args[1]
	os.MkdirAll(dir, 0o755)
	// osobne okna: ustawienia i powitanie
	sec := func(n int, f func(is *Island, sw *setWin)) func(is *Island) Panel {
		return func(is *Island) Panel {
			sw := NewSetWin(is)
			sw.sec = n
			if f != nil {
				f(is, sw)
			}
			return sw
		}
	}
	wins := map[string]func(is *Island) Panel{
		"s1_settings": sec(secGeneral, nil),
		"s2_setlook":  sec(secLook, nil),
		"s3_setpages": sec(secPages, nil),
		"s4_setmusic": sec(secMusic, func(is *Island, sw *setWin) { is.Cfg.Lyrics = true }),
		"s5_setnotif": sec(secNotif, func(is *Island, sw *setWin) { is.Cfg.Muted = []mutedApp{{"a", "Discord"}, {"b", "Outlook"}} }),
		"s6_setwater": sec(secWater, func(is *Island, sw *setWin) { sampleWater(is) }),
		"s7_setweather": sec(secWeather, func(is *Island, sw *setWin) {
			is.Cfg.Weather = weather.Cfg{City: "Kraków", Region: "Lesser Poland, Poland", Lat: 50.06, Lon: 19.94}
			sw.city.insert("Krak")
			sw.focus = &sw.city
			is.cities = []weather.City{{Name: "Kraków", Region: "Lesser Poland, Poland", Lat: 50.06, Lon: 19.94}, {Name: "Krakow", Region: "Wisconsin, United States", Lat: 44.76, Lon: -88.27}}
		}),
		"s8_setdiscord": sec(secDiscord, func(is *Island, sw *setWin) { is.Dc.state, is.Dc.info = "on", "tester" }),
		"s9_setupdates": sec(secUpdates, func(is *Island, sw *setWin) { is.Cfg.NoUpdCheck = true; is.UpdateResult(sampleRelease(), nil) }),
		"sa_setabout":   sec(secAbout, nil),
		"sb_setsearch": sec(secGeneral, func(is *Island, sw *setWin) {
			sw.q.insert(map[bool]string{true: "dzwiek", false: "sound"}[defaultLang == "pl"])
			sw.focus = &sw.q
		}),
		"sc_setlight":  sec(secLook, func(is *Island, sw *setWin) { is.Cfg.Look.Bg = "F2F2F7" }),
		"sd_setthemed": sec(secGeneral, func(is *Island, sw *setWin) { is.Cfg.Look.Accent = "BF5AF2"; is.Cfg.Look.Bg = "2B1B3D" }),
		"se_setnone":   sec(secGeneral, func(is *Island, sw *setWin) { sw.q.insert("qqqq") }),
		"sf_sethover":  sec(secGeneral, func(is *Island, sw *setWin) { sw.Mouse(swSide+80, 290, true) }),
		"s0_setthemes": sec(secThemes, func(is *Island, sw *setWin) {
			is.Cfg.Themes = []theme{{"Perfect", "000000", "F2F2F2", 1, false, 0, ""}}
			is.applyTheme(builtinThemes[2])
		}),
		"sg_setkeys": sec(secKeys, func(is *Island, sw *setWin) {
			is.Cfg.Keys.Hot[HkToggle] = Hotkey{ModCtrl | ModAlt, 'I'}
			is.Cfg.Keys.Hot[HkMute] = Hotkey{ModWin | ModShift, 'D'}
			is.HotBusy[HkMute] = true
			sw.keyAct(HkPlay, 0)
		}),
		"sg2_setkeysmouse": sec(secKeys, func(is *Island, sw *setWin) {
			is.Cfg.Keys.Hot[HkToggle] = Hotkey{0, VkX2}
			is.Cfg.Keys.Hot[HkPlay] = Hotkey{ModCtrl, VkMiddle}
			is.Cfg.Keys.OnlyKey = true
		}),
		"sh_setdrag": sec(secPages, func(is *Island, sw *setWin) {
			panelImage(sw, 1)
			for _, t := range sw.tiles {
				if t.id == pgCal {
					sw.Mouse(t.x+30, t.y+30, true)
					sw.Down()
					sw.Mouse(t.x+40, t.y-200, true)
					sw.Mouse(sw.onArea.x+tileW*1.6, sw.onArea.y+40, true)
				}
			}
		}),
		"si_setname": sec(secThemes, func(is *Island, sw *setWin) {
			panelImage(sw, 1)
			sw.click(zone{id: "swtheme", arg: themeSave})
		}),
		"sj_setthemeslight": sec(secThemes, func(is *Island, sw *setWin) { is.applyTheme(builtinThemes[4]) }),
		"sl_setworld":       sec(secWorld, func(is *Island, sw *setWin) { is.Cfg.Clocks = sampleClocks()[:3] }),
		"sm_sethabits": sec(secHabit, func(is *Island, sw *setWin) {
			sampleHabits(is)
			sw.pickApp(1)
		}),
		"sn_setfood":  sec(secFood, func(is *Island, sw *setWin) { sampleFood(is) }),
		"so_setperf":  sec(secPerf, nil),
		"sk_setfiles": sec(secShelf, func(is *Island, sw *setWin) { is.Cfg.ShelfRows, is.Cfg.ShelfCols = 2, 5 }),
		"w1_welcome":  func(is *Island) Panel { is.prevVer = "1.3"; return NewWelcome(is) },
		"w2_welcome":  func(is *Island) Panel { w := NewWelcome(is); w.page = 1; return w },
		"w3_welcome":  func(is *Island) Panel { is.prevVer = ""; return NewWelcome(is) },
	}
	for n, f := range wins {
		is := mk(func(*Island) {})
		p := f(is)
		savePNG(dir+"/"+n+".png", panelImage(p, s))
	}
	for n, f := range set {
		is := mk(f)
		c, x, y := frame(is, s)
		dw := max(430, is.W.v+58) // szeroka strona muzyki z napisami potrzebuje szerszego tła
		d := desk(int(dw*s), int((is.H.v+is.Y.v+34)*s))
		var fw, fh int // PREVIEW_DESK=540x376: tło o stałym rozmiarze w pikselach, np. „ekran” do zrzutów w docs/
		if _, err := fmt.Sscanf(os.Getenv("PREVIEW_DESK"), "%dx%d", &fw, &fh); err == nil && fw > 0 && fh > 0 {
			dw, d = float32(fw)/s, desk(fw, fh)
		}
		mid := int(dw / 2 * s)
		if strings.HasPrefix(n, "99_") {
			d = busyDesk(d)
			if is.BlurOn() {
				bx, by, bw, bh := is.BlurArea(s)
				c.Back = blurDesk(d, mid+bx, by, bw, bh, is.BlurSigma(s))
				c.Sx, c.Sy = mid+x, y
				is.Draw(c, x, y)
			}
		}
		compose(d, c, x, y, mid, 0)
		savePNG(dir+"/"+n+".png", d)
	}
}

// sampleRelease: wydanie zawsze nowsze od programu, inaczej podgląd nie pokaże banera.
// sampleWater: dzisiejsze szklanki w ostatnich godzinach (1,1 l z 1,5 l), przypomnienia włączone.
// sampleClocks: cztery miasta, nazwy w języku podglądu (tak jak podaje je Open-Meteo).
func sampleClocks() []worldClock {
	if Polish.Load() {
		return []worldClock{{"Warszawa", "Mazowieckie, Polska", "Europe/Warsaw"}, {"Tokio", "Japonia", "Asia/Tokyo"},
			{"Nowy Jork", "Nowy Jork, USA", "America/New_York"}, {"Londyn", "Anglia, Wielka Brytania", "Europe/London"}}
	}
	return []worldClock{{"Warsaw", "Masovia, Poland", "Europe/Warsaw"}, {"Tokyo", "Japan", "Asia/Tokyo"},
		{"New York", "New York, United States", "America/New_York"}, {"London", "England, United Kingdom", "Europe/London"}}
}

// sampleHabits: cztery nawyki, dwa z przypiętym programem, różne serie.
func sampleHabits(is *Island) {
	day := func(k int) int { return dayKey(is.t.AddDate(0, 0, -k)) }
	is.Cfg.Habits = []habit{
		{Name: "Drink water", Icon: "drop", Goal: 3, Count: 1, CountDay: day(0)},
		{Name: "Blender 3D", Icon: "brush", App: "blender.exe", AppMin: 15, Used: 9 * 60, UsedDay: day(0)},
		{Name: "Reading", Icon: "book", Goal: 1},
		{Name: "Morning run", Icon: "run", Remind: 7*60 + 1},
	}
	// historia z ostatnich tygodni: różne, ale powtarzalne wzory
	for i := range is.Cfg.Habits {
		for k := 1; k < 70; k++ {
			if h := uint32(k*1103515245+i*12345+k*k*7) >> 9; h%100 < []uint32{78, 55, 70, 45}[i] {
				is.Cfg.Habits[i].Done = append(is.Cfg.Habits[i].Done, day(k))
			}
		}
		slices.Sort(is.Cfg.Habits[i].Done)
	}
	is.Cfg.Habits[2].setDone(day(0), true)
	is.setTabOn(pgHabit, true)
}

func sampleFood(is *Island) {
	today := dayKey(is.t)
	is.Cfg.Food = food{Goal: 2200, Remind: true, Meals: []meal{
		{At: 8 * 60, Dish: "Oatmeal with banana", Kcal: 420, Eaten: today},
		{At: 11 * 60, Dish: "Greek yogurt", Kcal: 180, Eaten: today},
		{At: 14*60 + 30, Dish: "Chicken with rice", Kcal: 650},
		{At: 19 * 60},
	}}
	is.setTabOn(pgFood, true)
}

// samplePerf: minuta odczytów z falującym obciążeniem.
func samplePerf(is *Island) {
	is.setTabOn(pgPerf, true)
	for i := 0; i < perfKeep; i++ {
		f := float64(i)
		w := func(a, b, k float64) float32 { return float32(a + b*math.Sin(f*k) + b/2*math.Sin(f*k*2.7+1)) }
		is.SetPerf(PerfSample{CPU: w(28, 12, .21), Threads: 16, Procs: 284, Uptime: 52 * time.Hour, GPU: w(41, 22, .13), GPUMem: 3 << 30,
			RAMUsed: uint64(float64(9.4*(1<<30)) + float64(w(0, 2e8, .05))), RAMTotal: 16 << 30, Disk: max(0, w(6, 8, .4)), DiskR: 12.4e6, DiskW: 3.1e6,
			NetRx: float64(max(2e5, w(3e6, 2.5e6, .3))), NetTx: float64(max(3e4, w(4e5, 3e5, .5))),
			Drives: []PerfDrive{{"C:", 182 << 30, 512 << 30}, {"D:", 41 << 30, 1000 << 30}, {"E:", 690 << 30, 931 << 30}}})
	}
}

func sampleWater(is *Island) {
	w := is.waterToday()
	w.On, w.Asked = true, is.Now-40*60000
	for i, ml := range []int{250, 250, 200, 150, 250} {
		w.Drinks = append(w.Drinks, drink{At: is.Now - int64(5-i)*3600000 + 600000, Ml: ml})
	}
}

// sampleWeather: zachmurzenie, za kilka godzin deszcz, wieczorem pogodnie.
func sampleWeather(now int64) *weather.Now {
	w := &weather.Now{At: now, Temp: 12, Feels: 11, Humidity: 86, Code: 3, Day: true, Wind: 14, WindDir: 45, Min: 7, Max: 15, AQI: 32}
	_, off := time.UnixMilli(now).Zone()
	w.Offset = int64(off)
	d0 := time.UnixMilli(now).Truncate(24 * time.Hour).UnixMilli()
	w.Sunrise, w.Sunset = d0+(7*60+32)*60000-int64(off)*1000, d0+(15*60+24)*60000-int64(off)*1000
	h := now / 3600000 * 3600000
	for i := 0; i < weather.Hours; i++ {
		code, rain := 3, []int{10, 20, 70, 90, 80, 50, 30, 15, 10, 0}[i]
		if rain >= 50 {
			code = 61
		}
		if i >= 8 {
			code = 0
		}
		w.Hours = append(w.Hours, weather.Hour{At: h + int64(i)*3600000, Temp: 12 - float64(i)*.45, Rain: rain, Code: code, Day: i < 4})
	}
	t := time.UnixMilli(now)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	for i := 0; i < weather.Days; i++ {
		w.Days = append(w.Days, weather.Day{Date: day.AddDate(0, 0, i), Max: []float64{15, 13, 9, 7, 8, 11, 12}[i], Min: []float64{7, 6, 3, -1, 0, 4, 5}[i],
			Rain: []int{70, 40, 10, 0, 20, 60, 30}[i], Code: []int{61, 3, 2, 0, 71, 61, 2}[i]})
	}
	return w
}

// sampleTasks: przykładowa lista zadań (trzy z pięciu zrobione).
func sampleTasks(now int64) []task {
	return []task{{"Finish the report", true, now}, {"Reply to client emails", true, now}, {"Water the plants", true, now},
		{"Book train tickets for the weekend trip", false, 0}, {"Buy groceries", false, 0}}
}

// sampleLyrics: wymyślony tekst do podglądu napisów (położenie utworu 1:23 wypada na „and count the stars…”).
func sampleLyrics() *lyrics.Result {
	return &lyrics.Result{Synced: true, Lines: lyrics.ParseLRC(`[00:52.10] Morning comes in silver light
[00:58.40] the city hums a quiet song
[01:04.90] we walk where all the rivers bend
[01:11.30] and leave our footprints on the sand
[01:17.60] we walk until the evening ends
[01:23.00] and count the stars until the end of the night
[01:30.20] every road will lead us home
[01:36.40] even when we feel alone
[01:42.80]
[01:49.00] hold the lantern, keep it bright`)}
}

func sampleRelease() *update.Release {
	n := append(update.VerNum(version.App), 0)[:2]
	v := strconv.Itoa(n[0]) + "." + strconv.Itoa(n[1]+1)
	return &update.Release{Tag: "v" + v, Ver: v, Page: "https://github.com/" + version.Repo + "/releases/tag/v" + v,
		URL: "https://github.com/" + version.Repo + "/releases/download/v" + v + "/Dynamic.Island.exe", Size: 7000000,
		Notes: "## What's new\r\n\r\n- Automatic updates from GitHub, right from the island\r\n- **Faster** blur on large screens\r\n- Fixed [alarm labels](https://example.com) in Polish\r\n- Smaller download"}
}

func sampleLaps(is *Island, n, at int) {
	var t int64
	for i := 0; i < n; i++ {
		t += 8000 + int64(i*i*7919%9000)
		is.Cfg.Stop.Laps = append(is.Cfg.Stop.Laps, t)
	}
	is.Cfg.Stop.toggle(is.Now - t - 3210)
	is.lapAt = 0
	is.rollLaps(at)
}

const longTitle = "Sample Track With a Very Long Title (Extended Summer Night Mix) [Official Video]"

func notch(is *Island) { is.Cfg.Look.Notch = true }

func blurred(is *Island, v, op float32) {
	is.Cfg.Look.BlurOn, is.Cfg.Look.Blur, is.Cfg.Look.Opacity = true, v, op
}

// busyDesk: tło z tekstem i mocnymi kształtami, na którym widać rozmycie.
func busyDesk(m *image.RGBA) *image.RGBA {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	c := &gfx.Canvas{W: w, H: h, Pix: make([]byte, w*h*4), Mask: bytes.Repeat([]byte{255}, w*h), S: 1.5, Alpha: 1}
	c.Rect(0, 0, 900, 900, 0, gfx.RGB{R: 250, G: 250, B: 252}, 1)
	c.Rect(40, 30, 90, 90, 8, gfx.RGB{R: 255, G: 69, B: 58}, 1)
	c.Circle(330, 90, 46, gfx.RGB{R: 10, G: 132, B: 255}, 1)
	c.Rect(170, 120, 110, 60, 8, gfx.RGB{R: 48, G: 209, B: 88}, 1)
	for i := 0; i < 30; i++ {
		c.Text(14, float32(16+i*17), "The quick brown fox jumps over the lazy dog and keeps running", 13, gfx.Reg, 0, gfx.RGB{R: 30, G: 30, B: 34}, 1)
	}
	compose(m, c, 0, 0, 0, 0)
	return m
}

func blurDesk(m *image.RGBA, x, y, w, h int, sigma float32) *gfx.Backdrop {
	x1, y1 := min(x+w, m.Rect.Dx()), min(y+h, m.Rect.Dy())
	x, y = max(x, 0)&^7, max(y, 0)&^7
	w, h = x1-x, y1-y
	b := make([]byte, w*h*4)
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			o, d := (j*w+i)*4, m.PixOffset(x+i, y+j)
			b[o], b[o+1], b[o+2] = m.Pix[d+2], m.Pix[d+1], m.Pix[d]
		}
	}
	f := gfx.BlurCell(sigma)
	p, cw, ch := gfx.Shrink(b, w*4, w, h, f)
	return &gfx.Backdrop{X0: x, Y0: y, F: f, W: cw, H: ch, P: gfx.BlurCells(p, cw, ch, sigma/float32(f))}
}

// panelImage rysuje osobne okno (bez paska tytułu) w domyślnym rozmiarze.
func panelImage(p Panel, s float32) *image.RGBA {
	w, h, _, _ := p.Size()
	c := &gfx.Canvas{W: int(w * s), H: int(h * s), S: s, Alpha: 1}
	c.Pix, c.Mask = make([]byte, c.W*c.H*4), bytes.Repeat([]byte{255}, c.W*c.H)
	p.Draw(c) // pierwsza klatka ustala strefy (najechanie)
	p.Draw(c)
	m := image.NewRGBA(image.Rect(0, 0, c.W, c.H))
	for i := 0; i < len(c.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = c.Pix[i+2], c.Pix[i+1], c.Pix[i], 255
	}
	return m
}

func sampleClips(now int64) []clipEntry {
	return []clipEntry{
		{"https://example.com/docs/getting-started?ref=newsletter", now - 20000},
		{"Meeting notes\nAction items for Friday", now - 4*60000},
		{"Ola Kowalska <ola@example.com>", now - 17*60000},
		{"SELECT name, total FROM orders WHERE total > 100 ORDER BY total DESC;", now - 50*60000},
		{"+48 600 000 000", now - 3*3600000},
		{"Thanks, see you tomorrow!", now - 5*3600000},
		{"npm run build", now - 9*3600000},
	}
}

func sampleEvents(now int64) []calendar.Event {
	at := time.UnixMilli(now)
	ev := func(title, where string, from, to time.Duration) calendar.Event {
		return calendar.Event{Title: title, Location: where, Start: at.Add(from), End: at.Add(to)}
	}
	return []calendar.Event{
		ev("Design review", "Room 4, second floor", 18*time.Minute, 63*time.Minute),
		ev("Lunch with Kuba", "Cafe Nova", 2*time.Hour, 3*time.Hour),
		ev("Sprint planning", "", 4*time.Hour, 5*time.Hour+30*time.Minute),
		ev("Dentist", "Main Street 12", 21*time.Hour, 22*time.Hour),
		ev("Team standup", "", 25*time.Hour, 25*time.Hour+15*time.Minute),
		{Title: "Ola's birthday", Start: at.Add(30 * time.Hour), End: at.Add(54 * time.Hour), AllDay: true},
		ev("Quarterly report", "", 50*time.Hour, 51*time.Hour),
	}
}

// samplePic: obrazek do podglądu (krajobraz albo kolorowy kwadrat), przez prawdziwe dekodowanie PNG.
func samplePic(w, h, kind int) *gfx.Picture {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{uint8(90 + y*80/h), uint8(150 + y*60/h), 230, 255}
			if kind == 1 {
				c = color.RGBA{uint8(255 - x/2), uint8(120 + y/3), uint8(80 + x/2), 255}
			}
			if kind == 0 && float64(y) > float64(h)*.62+12*math.Sin(float64(x)/22) {
				c = color.RGBA{40, uint8(110 + y/8), 70, 255}
			}
			if kind == 0 && math.Hypot(float64(x-w*3/4), float64(y-h/4)) < float64(h)/9 {
				c = color.RGBA{255, 220, 120, 255}
			}
			m.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, m)
	p, _ := gfx.DecodePicture(b.Bytes(), 400)
	return p
}

// sampleEmoji: okrągła żółta buźka jako własna emotka.
func sampleEmoji() *gfx.Picture {
	m := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			d := math.Hypot(float64(x)-23.5, float64(y)-23.5)
			switch {
			case d < 22 && (math.Hypot(float64(x-16), float64(y-18)) < 3.5 || math.Hypot(float64(x-31), float64(y-18)) < 3.5 || d > 11 && d < 15 && y > 28):
				m.Set(x, y, color.NRGBA{60, 40, 20, 255})
			case d < 22:
				m.Set(x, y, color.NRGBA{255, 204, 60, 255})
			}
		}
	}
	var b bytes.Buffer
	png.Encode(&b, m)
	p, _ := gfx.DecodePicture(b.Bytes(), 400)
	return p
}

// sampleThumbs: podglądy plików z półki jak od Windows (zdjęcia, strona dokumentu); muzyka zostaje z ikoną.
func sampleThumbs(is *Island) {
	for i, it := range is.Cfg.Shelf {
		if audioFile(it.Path) {
			continue
		}
		is.shelfThumb(it.Path)
		switch strings.ToLower(it.Path[strings.LastIndexByte(it.Path, '.')+1:]) {
		case "jpg", "png":
			is.ThumbDone(it.Path, samplePic(160, 110+i%2*30, 0))
		default:
			is.ThumbDone(it.Path, samplePage())
		}
	}
}

// samplePage: podgląd dokumentu: biała strona z liniami tekstu.
func samplePage() *gfx.Picture {
	m := image.NewRGBA(image.Rect(0, 0, 113, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 113; x++ {
			c := color.RGBA{250, 250, 250, 255}
			if x > 12 && x < 100 && y > 14 && (y-14)%12 < 3 && !(y > 100 && x > 70) {
				c = color.RGBA{150, 155, 165, 255}
			}
			if y < 10 {
				c = color.RGBA{60, 110, 200, 255}
			}
			m.Set(x, y, c)
		}
	}
	return gfx.NewPicture(m, 160)
}

func sampleShelf() []shelfItem {
	return []shelfItem{
		{`C:\Users\tester\Desktop\Quarterly report.pdf`},
		{`C:\Users\tester\Pictures\holiday-2026\beach.jpg`},
		{`C:\Users\tester\Downloads\invoice-1042.docx`},
		{`C:\Users\tester\Documents\notes.txt`},
		{`D:\Projects\design\mockup-final.png`},
		{`C:\Users\tester\Music\playlist.m3u`},
	}
}
