//go:build !windows

package main

// Podgląd na Linuksie: rysuje te same widoki do plików PNG.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

type nop struct{ log []string }

func (n *nop) Media(c string, a int64)     { n.log = append(n.log, "media:"+c) }
func (n *nop) OpenApp(s string)            { n.log = append(n.log, "app:"+s) }
func (n *nop) OpenNotif(x *notif)          { n.log = append(n.log, "open:"+x.Title) }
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
func (n *nop) Clipboard() string                     { return "wklejone\nżółć" }
func (n *nop) ReplyStart(x *notif)                   { n.log = append(n.log, "rstart") }
func (n *nop) ReplySend(x *notif, t string)          { n.log = append(n.log, "rsend:"+t) }
func (n *nop) ReplyCancel(x *notif)                  { n.log = append(n.log, "rcancel") }
func (n *nop) DiscordConnect(id, s string)           { n.log = append(n.log, "dc:"+id) }
func (n *nop) Autostart(set, on bool) bool           { return on }
func (n *nop) Lyrics(q lyricsQuery)                  { n.log = append(n.log, "lyrics:"+q.Title) }
func (n *nop) Weather(lat, lon float64)              { n.log = append(n.log, "weather") }
func (n *nop) FindCity(name string)                  { n.log = append(n.log, "city:"+name) }
func (n *nop) Call(action string)                    { n.log = append(n.log, "call:"+action) }
func (n *nop) CheckUpdate()                          { n.log = append(n.log, "upd:check") }
func (n *nop) InstallUpdate(r *ghRelease, user bool) { n.log = append(n.log, "upd:get:"+r.Ver) }
func (n *nop) Restart()                              { n.log = append(n.log, "restart") }
func (n *nop) Window(name string)                    { n.log = append(n.log, "win:"+name) }
func (n *nop) Quit()                                 { n.log = append(n.log, "quit") }

func previewFonts() {
	fonts = &fontSet{cache: map[glyphKey]*sprite{}, picked: map[rune]*ttf{}}
	for i, n := range []string{"regular", "semibold", "bold", "heavy"} {
		f, err := loadTTF("prevfonts/" + n + ".ttf")
		if err != nil {
			panic(err)
		}
		fonts.main[i] = f
	}
	fonts.fbPaths = []string{"prevfonts/emoji.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"}
}

func fakeArt() *pic {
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
	return newPic(m)
}

var base = time.Date(2026, 12, 8, 14, 5, 0, 0, time.Local)

func run(is *island, from time.Time, sec float64) time.Time {
	for i := 0; i < int(sec*60); i++ {
		from = from.Add(time.Second / 60)
		is.tick(from, 1.0/60)
	}
	return from
}

func frame(is *island, s float32) (*canvas, int, int) {
	x, y, w, h := is.bounds(s)
	c := &canvas{w: w, h: h, pix: make([]byte, w*h*4), mask: make([]uint8, w*h), s: s, alpha: 1}
	is.draw(c, x, y)
	return c, x, y
}

// compose kładzie klatkę na tle przypominającym pulpit.
func compose(dst *image.RGBA, c *canvas, x, y, cx, cy int) {
	for j := 0; j < c.h; j++ {
		for i := 0; i < c.w; i++ {
			X, Y := cx+x+i, cy+y+j
			if !(image.Point{X, Y}).In(dst.Rect) {
				continue
			}
			o := (j*c.w + i) * 4
			d := dst.PixOffset(X, Y)
			a := 255 - int(c.pix[o+3])
			dst.Pix[d] = uint8(min(255, int(c.pix[o+2])+int(dst.Pix[d])*a/255))
			dst.Pix[d+1] = uint8(min(255, int(c.pix[o+1])+int(dst.Pix[d+1])*a/255))
			dst.Pix[d+2] = uint8(min(255, int(c.pix[o])+int(dst.Pix[d+2])*a/255))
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

func sampleMedia() *media {
	return &media{App: "Spotify.exe", AppName: "Spotify", Title: "Sample Track", Artist: "Test Band", Playing: true, Pos: 83000, Dur: 214000, CanSeek: true, CanNext: true, CanPrev: true, Art: fakeArt()}
}

var defaultLang string

func main() {
	previewFonts()
	s := float32(1.5)
	if len(os.Args) > 2 && os.Args[2] == "1" {
		s = 1
	}
	mk := func(f func(is *island)) *island {
		cfg := defaultConfig()
		cfg.Lang, cfg.Seconds = defaultLang, defaultLang != ""
		is := newIsland(&nop{}, cfg)
		is.setTab = 0
		is.setBattery(battery{ok: true, pct: .72}) // podgląd jak na laptopie
		is.tick(base, 0.001)
		f(is)
		run(is, base, 1.5)
		return is
	}
	hov := func(is *island) { is.hover = true; is.hoverAt = 0; is.mx = -9000 }
	med := func(is *island) { m := sampleMedia(); m.PosAt = is.now; is.setMedia(m); is.peekUntil = 0; is.peak = .7 }
	page := func(is *island, p int) { hov(is); is.openPage(p) }
	nn := func(i int, app, t, b string, ago int64) *notif {
		return &notif{ID: int64(i), App: app, AppName: app, Title: t, Body: b, At: base.UnixMilli() - ago*60000}
	}
	list := func(is *island) {
		is.addNotif(nn(4, "Outlook", "December invoice", "Please find the document attached.", 190), false)
		is.addNotif(nn(3, "Steam", "Download complete", "Your game is ready to play", 42), false)
		is.addNotif(nn(2, "Discord", "Kuba", "Are you in tonight at 8? We need one more player for the squad", 3), false)
		is.addNotif(nn(1, "Messenger", "Ola", "Sure, see you tonight", 0), false)
	}
	set := map[string]func(is *island){
		"01_idle":       func(is *island) {},
		"02_idle_hover": func(is *island) { list(is); hov(is) },
		"03_tuck":       func(is *island) { is.maximized = true },
		"04_media":      med,
		"05_media_hov":  func(is *island) { med(is); hov(is) },
		"06_two":        func(is *island) { med(is); is.cfg.Timer.start(is.now - 90000) },
		"07_timer":      func(is *island) { is.cfg.Timer.start(is.now - 90000) },
		"08_stop":       func(is *island) { is.cfg.Stop.toggle(is.now - 65000) },
		"10_pmedia":     func(is *island) { med(is); page(is, pgMedia) },
		"11_pnomedia":   func(is *island) { page(is, pgMedia) },
		"1h_dots":       func(is *island) { is.cfg.Look.Nav = navDotsStyle; med(is); page(is, pgMedia) },
		"1x_navnone":    func(is *island) { is.cfg.Look.Nav = navNone; page(is, pgTimer) },
		"04b_lyrics": func(is *island) {
			med(is)
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
		},
		"04c_lyrshort": func(is *island) {
			med(is)
			is.media.Pos = 92000
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			is.cfg.Timer.start(is.now - 90000)
		},
		"04d_lyrnotch": func(is *island) {
			notch(is)
			med(is)
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
		},
		"10b_plyrics": func(is *island) {
			med(is)
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, pgMedia)
		},
		"10i_plyrbass": func(is *island) { // uderzenie basu: gradient jaśniejszy
			med(is)
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, pgMedia)
			is.bass = 1
		},
		"10f_plyrlight": func(is *island) {
			med(is)
			is.cfg.Look.Bg, is.cfg.Lyrics = "F2F2F7", true
			is.lyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, pgMedia)
		},
		"10g_plyrnotch": func(is *island) {
			notch(is)
			med(is)
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(is.media), sampleLyrics(), nil)
			page(is, pgMedia)
		},
		"10c_plyrload": func(is *island) { med(is); is.cfg.Lyrics = true; page(is, pgMedia) },
		"10d_plyrnone": func(is *island) {
			med(is)
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(is.media), nil, nil)
			page(is, pgMedia)
		},
		"10e_plyrplain": func(is *island) {
			med(is)
			is.cfg.Lyrics = true
			r := sampleLyrics()
			for i := range r.Lines {
				r.Lines[i].At = 0
			}
			r.Synced = false
			is.lyricsResult(lyricsKey(is.media), r, nil)
			page(is, pgMedia)
		},
		"1a_batt":    func(is *island) { is.setBattery(battery{ok: true, pct: .64}); med(is); page(is, pgMedia) },
		"1b_battchg": func(is *island) { is.setBattery(battery{ok: true, pct: .3, charging: true}); page(is, pgTimer) },
		"1j_charge": func(is *island) {
			is.setBattery(battery{ok: true, pct: .7})
			is.setBattery(battery{ok: true, pct: .7, charging: true})
		},
		"1k_chargenotch": func(is *island) {
			notch(is)
			is.setBattery(battery{ok: true, pct: .7})
			is.setBattery(battery{ok: true, pct: .7, charging: true})
		},
		"1l_todo": func(is *island) {
			is.cfg.Todo = sampleTasks(is.now)
			page(is, pgTodo)
		},
		"1m_todoedit": func(is *island) {
			is.cfg.Todo = sampleTasks(is.now)[:2]
			page(is, pgTodo)
			is.click("todoadd", 0)
			is.typed("Call the dentist")
		},
		"1n_todoempty": func(is *island) { page(is, pgTodo) },
		"1o_water": func(is *island) {
			sampleWater(is)
			page(is, pgWater)
		},
		"1p_waterset": func(is *island) {
			sampleWater(is)
			page(is, pgWater)
			is.click("wset", 0)
		},
		"1q_waterbanner": func(is *island) {
			sampleWater(is)
			is.cfg.Water.Drinks = is.cfg.Water.Drinks[:3] // ostatnia szklanka ponad godzinę temu
			is.cfg.Water.Asked = is.now - 2*3600000
			is.tickWater()
		},
		"1r_weather": func(is *island) {
			is.cfg.Weather = weatherCfg{City: "Warszawa", Region: "Mazowieckie, Polska"}
			is.wx = sampleWeather(is.now)
			page(is, pgWeather)
		},
		"1w_wxdays": func(is *island) {
			is.cfg.Weather = weatherCfg{City: "Warszawa", Region: "Mazowieckie, Polska", Days: true}
			is.wx = sampleWeather(is.now)
			page(is, pgWeather)
		},
		"1s_wxcity": func(is *island) {
			is.cfg.Weather = weatherCfg{City: "Warszawa"}
			is.wx = sampleWeather(is.now)
			page(is, pgWeather)
			is.click("wxcity", 0)
			is.typed("Kraków")
			is.cities = []city{{"Kraków", "Małopolskie, Polska", 50, 20}, {"Krakow", "Wisconsin, USA", 44, -88}}
		},
		"1t_wxnone": func(is *island) { page(is, pgWeather) },
		"1u_call":   func(is *island) { is.callState(true, "Ola") },
		"1d_nav": func(is *island) {
			is.cfg.Look.Nav = navDotsStyle
			page(is, pgTimer)
			run(is, base, .6)
			frame(is, 1.5)
			is.mouse(0, is.y.v+is.fullH(pgTimer)-navH/2)
			frame(is, 1.5)
		},
		"1f_noclock":  func(is *island) { is.setBattery(battery{}); is.cfg.NoClock = true; page(is, pgTimer) },
		"1g_noclockb": func(is *island) { is.cfg.NoClock = true; is.cfg.Timer.start(is.now - 90000); page(is, pgTimer) },
		"1c_battlow": func(is *island) {
			is.setBattery(battery{ok: true, pct: .09})
			is.cfg.Timer.start(is.now - 90000)
			list(is)
			is.notifs[0].Seen = false
			page(is, pgStop)
		},
		"12_ptimer":    func(is *island) { page(is, pgTimer) },
		"13_ptimerrun": func(is *island) { is.cfg.Timer.start(is.now - 90000); page(is, pgTimer) },
		"94_laps": func(is *island) {
			sampleLaps(is, 14, 0)
			page(is, pgStop)
		},
		"95_lapsmid": func(is *island) {
			sampleLaps(is, 14, 5)
			page(is, pgStop)
		},
		"96_lapsend": func(is *island) {
			sampleLaps(is, 14, 99)
			page(is, pgStop)
		},
		"97_lapslong": func(is *island) {
			sampleLaps(is, 120, 1)
			page(is, pgStop)
			is.cfg.Stop.Laps[118] += 2
			for i := 119; i < 120; i++ {
				is.cfg.Stop.Laps[i] += 5000000
			}
			is.cfg.Stop.Acc += 5000000
		},
		"98_long0": func(is *island) {
			med(is)
			is.media.Title = longTitle
			page(is, pgMedia)
			is.titleFor, is.titleLen, is.titleT = longTitle, measure(longTitle, 15.5, semi), 0
		},
		"98_long1": func(is *island) {
			med(is)
			is.media.Title = longTitle
			page(is, pgMedia)
			is.titleFor, is.titleLen, is.titleT = longTitle, measure(longTitle, 15.5, semi), 5
		},
		"98_long2": func(is *island) {
			med(is)
			is.media.Title = longTitle
			page(is, pgMedia)
			is.titleFor, is.titleLen, is.titleT = longTitle, measure(longTitle, 15.5, semi), 14
		},
		"98_longc": func(is *island) { med(is); is.media.Title = longTitle },
		"14_pstop": func(is *island) {
			is.cfg.Stop.toggle(is.now - 95230)
			is.cfg.Stop.Laps = []int64{31200, 60150, 90480}
			page(is, pgStop)
		},
		"15_palarm": func(is *island) {
			is.cfg.Alarms[0].On, is.cfg.Alarms[0].Daily = true, true
			is.cfg.Alarms[0].schedule(is.t)
			page(is, pgAlarm)
		},
		"16_pnotif":   func(is *island) { list(is); page(is, pgNotif) },
		"17_pnonotif": func(is *island) { page(is, pgNotif) },
		"18_paccess":  func(is *island) { is.accessBad = true; page(is, pgNotif) },
		"20_banner": func(is *island) {
			is.addNotif(nn(2, "Discord", "Kuba", "Are you in tonight at 8? We need one more player for the squad 🎮", 0), true)
		},
		"21_sysalarm": func(is *island) {
			n := nn(9, "Clock", "Wake up", "07:00", 0)
			n.Sticky, n.Actions = true, []string{"Snooze", "Dismiss"}
			is.addNotif(n, true)
		},
		"30_vol":       func(is *island) { med(is); is.vol = .44; is.volUntil = is.now + 9999999; hov(is) },
		"31_pmediavol": func(is *island) { med(is); is.vol = .7; is.volUntil = is.now + 9999999; page(is, pgMedia) },
		"40_mute": func(is *island) {
			list(is)
			is.cfg.Muted = []mutedApp{{"a", "Discord"}, {"b", "Steam"}}
			page(is, pgNotif)
			is.muteOpen = true
		},
		"60_dc": func(is *island) {
			is.setTab = 2
			page(is, pgSettings)
			is.dc.id.insert("1234567890123456789")
			is.dc.state, is.dc.info = "error", "Add the redirect http://localhost in the OAuth2 tab."
		},
		"61_dcon": func(is *island) { is.setTab = 2; is.dc.state, is.dc.info = "on", "noxxy"; page(is, pgSettings) },
		"63_unsure": func(is *island) {
			n := nn(2, "Discord", "Kuba (#general)", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.addNotif(n, true)
			run(is, base, .2)
			is.startReply(n)
			is.replyDone(2, false, "Discord doesn't say which server this came from, so it can't be sent safely from here. Turn on Exact replies in Settings.")
		},
		"62_where": func(is *island) {
			n := nn(2, "Discord", "Kuba (#general)", "Are you in tonight at 8?", 0)
			n.Chat = true
			n.Where = "Retro Gaming Club"
			is.addNotif(n, true)
		},
		"70_general": func(is *island) {
			is.setTab = tabGeneral
			is.cfg.Tabs[1], is.cfg.Tabs[4] = is.cfg.Tabs[4], is.cfg.Tabs[1]
			is.cfg.Tabs[3].On = false
			page(is, pgSettings)
		},
		"71_alarms": func(is *island) {
			is.cfg.Alarms = []alarm{{H: 7, On: true, Daily: true, Label: "Pobudka"}, {H: 8, M: 30}, {H: 15, M: 45, On: true, Label: "Odebrać paczkę z paczkomatu na rynku"}, {H: 20, On: true, Label: "Granie z ekipą"}, {H: 22, Daily: true}}
			page(is, pgAlarm)
		},
		"72_aedit": func(is *island) {
			page(is, pgAlarm)
			is.cfg.Alarms[0].Label = "Pobudka"
			is.cfg.Alarms[0].Daily = true
			is.editAlarm(0)
			is.lblOn, is.focused = true, true
		},
		"73_noalarm": func(is *island) { is.cfg.Alarms = nil; page(is, pgAlarm) },
		"80_acc":     func(is *island) { is.cfg.Look.Accent = "BF5AF2"; is.setTab = 1; page(is, pgSettings) },
		"81_acc":     func(is *island) { is.cfg.Look.Accent = "BF5AF2"; med(is); page(is, pgMedia) },
		"82_acc": func(is *island) {
			is.cfg.Look.Accent = "BF5AF2"
			is.autoOn = true
			page(is, pgSettings)
			is.autoOn = true
		},
		"83_acc": func(is *island) { is.cfg.Look.Accent = "BF5AF2"; is.cfg.Stop.Acc = 95230; page(is, pgStop) },
		"84_acc": func(is *island) { is.cfg.Look.Accent = "BF5AF2"; list(is); page(is, pgNotif) },
		"85_acc": func(is *island) {
			is.cfg.Look.Accent = "BF5AF2"
			page(is, pgAlarm)
			is.cfg.Alarms[0].On = true
			is.editAlarm(0)
		},
		"93_tblue": func(is *island) {
			is.cfg.Look.Accent = "0A84FF"
			is.cfg.Look.Bg = "F2F2F7"
			is.setTimer(3600)
			page(is, pgTimer)
		},
		"90_t15":     func(is *island) { is.setTimer(900); page(is, pgTimer) },
		"91_t2h":     func(is *island) { is.setTimer(99999); page(is, pgTimer) },
		"92_t130":    func(is *island) { is.setTimer(90); page(is, pgTimer) },
		"44_blocked": func(is *island) { list(is); is.blocked = []string{"Discord"}; page(is, pgNotif) },
		"45_onemute": func(is *island) { is.cfg.Muted = []mutedApp{{"a", "Discord"}}; page(is, pgNotif) },
		"46_warn":    func(is *island) { is.setBlocked([]string{"Discord"}) },
		"47_off":     func(is *island) { is.cfg.NoNotifs = true; is.cfg.MuteUntil = -1; page(is, pgNotif) },
		"41_quiet":   func(is *island) { list(is); page(is, pgNotif); is.click("mute", 0) },
		"42_muted": func(is *island) {
			is.addNotif(nn(2, "Steam", "Sale", "New deals", 0), true)
			run(is, base, .3)
			is.click("bmute", 0)
		},
		"43_sreset": func(is *island) {
			is.cfg.Stop.Acc = 95230
			page(is, pgStop)
		},
		"32_pnotime": func(is *island) {
			med(is)
			is.vol = 0
			is.media.NoTime = true
			page(is, pgMedia)
			is.hint, is.hintTill = "This player doesn't allow seeking", is.now+99999
		},
		"33_ptedit": func(is *island) {
			page(is, pgTimer)
			is.tedit = &editor{kind: "timer"}
			is.tedit.insert("130")
			is.focused = true
		},
		"34_chat": func(is *island) {
			n := nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.addNotif(n, true)
		},
		"35_reply": func(is *island) {
			n := nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.addNotif(n, true)
			run(is, base, .2)
			is.startReply(n)
			is.replyReady(2)
			is.typed("Sure, I'll join a bit after eight, right after dinner")
		},
		"36_fail": func(is *island) {
			n := nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0)
			n.Chat = true
			is.addNotif(n, true)
			run(is, base, .2)
			is.startReply(n)
			is.replyDone(2, false, "Couldn't open this conversation, so nothing was sent. Your text is on the clipboard: paste it with Ctrl+V.")
		},
		"37_settings": func(is *island) { is.cfg.Vis = visActive; is.autoOn = true; page(is, pgSettings); is.autoOn = true },
		"50_look":     func(is *island) { is.setTab = 1; page(is, pgSettings) },
		"51_light": func(is *island) {
			is.cfg.Look.Bg, is.cfg.Look.Accent, is.cfg.Look.Corner, is.cfg.Look.Pos, is.cfg.Look.Round = "F2F2F7", "0A84FF", .6, -.4, true
			is.hexed, is.hexFor = &editor{kind: "hex"}, 0
			is.setTab = 1
			page(is, pgSettings)
			is.hexed.insert("#f2c")
		},
		"52_rmedia": func(is *island) { med(is); is.cfg.Look.Round = true; is.cfg.Look.Bg = "14213D"; page(is, pgMedia) },
		"53_rcomp":  func(is *island) { med(is); is.cfg.Look.Round = true; is.cfg.Look.Gap = 0; is.cfg.Look.Corner = .4 },
		"59_notch":  func(is *island) { notch(is) },
		"59_notchh": func(is *island) { notch(is); list(is); hov(is) },
		"59_notcht": func(is *island) { notch(is); is.maximized = true },
		"59_notchm": func(is *island) { notch(is); med(is) },
		"59_notch2": func(is *island) { notch(is); med(is); is.cfg.Timer.start(is.now - 90000) },
		"59_notchp": func(is *island) { notch(is); med(is); page(is, pgMedia) },
		"59_notchb": func(is *island) {
			notch(is)
			is.addNotif(nn(2, "Discord", "Kuba", "Are you in tonight at 8?", 0), true)
		},
		"59_notchs": func(is *island) { notch(is); is.setTab = 1; page(is, pgSettings) },
		"59_notchl": func(is *island) {
			notch(is)
			is.cfg.Look.Bg, is.cfg.Look.Accent = "F2F2F7", "0A84FF"
			is.cfg.Timer.start(is.now - 90000)
			page(is, pgTimer)
		},
		"59_notchc": func(is *island) { notch(is); med(is); is.cfg.Look.Corner = .4 },
		"99_notchb": func(is *island) { notch(is); med(is); blurred(is, .5, .5); page(is, pgMedia) },
		"99_blur0":  func(is *island) { med(is); is.cfg.Look.Opacity = .5; page(is, pgMedia) },
		"99_blur1":  func(is *island) { med(is); blurred(is, .1, .5); page(is, pgMedia) },
		"99_blur2":  func(is *island) { med(is); blurred(is, .5, .5); page(is, pgMedia) },
		"99_blur3":  func(is *island) { med(is); blurred(is, 1, .5); page(is, pgMedia) },
		"99_blurc":  func(is *island) { med(is); blurred(is, .5, .5); is.cfg.Timer.start(is.now - 90000) },
		"99_blurl":  func(is *island) { blurred(is, .6, .55); is.cfg.Look.Bg = "F2F2F7"; page(is, pgTimer) },
		"99_blurs":  func(is *island) { is.setTab = 1; page(is, pgSettings); is.click("blur", 0) },
		"58_noblur": func(is *island) { is.setTab = 1; is.noBlur = true; page(is, pgSettings) },
		"54_glass":  func(is *island) { med(is); is.cfg.Look.Opacity = .55; page(is, pgMedia) },
		"55_ltimer": func(is *island) { is.cfg.Look.Bg = "F2F2F7"; is.cfg.Timer.start(is.now - 90000); page(is, pgTimer) },
		"56_lnotif": func(is *island) { is.cfg.Look.Bg = "F2F2F7"; list(is); page(is, pgNotif); is.click("mute", 0) },
		"57_lalarm": func(is *island) { is.cfg.Look.Bg = "F2F2F7"; is.cfg.Alarms[0].On = true; page(is, pgAlarm) },
		"38_pnchat": func(is *island) { list(is); is.notifs[0].Chat, is.notifs[1].Chat = true, true; page(is, pgNotif) },
		"22_ring":   func(is *island) { is.startRing("timer", 0) },
		"23_ringa":  func(is *island) { is.startRing("alarm", 0) },
		"74_upd": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.at = "none", is.now
			page(is, pgSettings)
		},
		"75_updnew": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel = "new", sampleRelease()
			page(is, pgSettings)
		},
		"76_updget": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.pct = "get", sampleRelease(), .45
			page(is, pgSettings)
		},
		"77_upderr": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.err, is.upd.failed = "error", sampleRelease(), msgWrite, "get"
			page(is, pgSettings)
		},
		"78_updask": func(is *island) { is.cfg.NoUpdCheck = true; is.updateResult(sampleRelease(), nil) },
		"79_updbar": func(is *island) {
			is.cfg.NoUpdCheck = true
			is.updateResult(sampleRelease(), nil)
			is.click("bupdate", 0)
			is.upd.pct = .62
		},
		"7c_updready": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.restartAt = "restart", sampleRelease(), is.now+1e9
			page(is, pgSettings)
		},
		"7d_updinst": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.pct = "get", sampleRelease(), 1
			page(is, pgSettings)
		},
		"7e_updadmin": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.err, is.upd.failed = "error", sampleRelease(), msgAdmin, "get"
			page(is, pgSettings)
		},
		"7f_updblock": func(is *island) {
			is.cfg.NoUpdCheck = true
			is.updateResult(sampleRelease(), nil)
			is.click("bupdate", 0)
			is.updateFailed(updFail(msgBlock, nil))
		},
		"7g_updinstbar": func(is *island) {
			is.cfg.NoUpdCheck = true
			is.updateResult(sampleRelease(), nil)
			is.click("bupdate", 0)
			is.upd.pct = 1
		},
		"7b_updchk": func(is *island) {
			is.setTab = tabUpdates
			is.cfg.NoUpdCheck, is.cfg.AutoUpdate = false, true
			page(is, pgSettings)
			is.checkUpdate(true)
		},
		"24_hello": func(is *island) {
			is.addNotif(&notif{ID: -1, Own: true, Glyph: "check", AppName: appName, Title: appName + " is running", Body: "Click the island to expand it. Right-click to open the menu.", At: is.now}, true)
		},
	}
	if len(os.Args) > 3 && os.Args[3] == "pl" {
		defaultLang = "pl"
	}
	dir := os.Args[1]
	os.MkdirAll(dir, 0o755)
	// osobne okna: ustawienia i powitanie
	sec := func(n int, f func(is *island, sw *setWin)) func(is *island) panel {
		return func(is *island) panel {
			sw := newSetWin(is)
			sw.sec = n
			if f != nil {
				f(is, sw)
			}
			return sw
		}
	}
	wins := map[string]func(is *island) panel{
		"s1_settings": sec(secGeneral, nil),
		"s2_setlook":  sec(secLook, nil),
		"s3_setpages": sec(secPages, nil),
		"s4_setmusic": sec(secMusic, func(is *island, sw *setWin) { is.cfg.Lyrics = true }),
		"s5_setnotif": sec(secNotif, func(is *island, sw *setWin) { is.cfg.Muted = []mutedApp{{"a", "Discord"}, {"b", "Outlook"}} }),
		"s6_setwater": sec(secWater, func(is *island, sw *setWin) { sampleWater(is) }),
		"s7_setweather": sec(secWeather, func(is *island, sw *setWin) {
			is.cfg.Weather = weatherCfg{City: "Kraków", Region: "Lesser Poland, Poland", Lat: 50.06, Lon: 19.94}
			sw.city.insert("Krak")
			sw.focus = &sw.city
			is.cities = []city{{"Kraków", "Lesser Poland, Poland", 50.06, 19.94}, {"Krakow", "Wisconsin, United States", 44.76, -88.27}}
		}),
		"s8_setdiscord": sec(secDiscord, func(is *island, sw *setWin) { is.dc.state, is.dc.info = "on", "tester" }),
		"s9_setupdates": sec(secUpdates, func(is *island, sw *setWin) { is.cfg.NoUpdCheck = true; is.updateResult(sampleRelease(), nil) }),
		"sa_setabout":   sec(secAbout, nil),
		"sb_setsearch": sec(secGeneral, func(is *island, sw *setWin) {
			sw.q.insert(map[bool]string{true: "dzwiek", false: "sound"}[defaultLang == "pl"])
			sw.focus = &sw.q
		}),
		"sc_setlight":  sec(secLook, func(is *island, sw *setWin) { is.cfg.Look.Bg = "F2F2F7" }),
		"sd_setthemed": sec(secGeneral, func(is *island, sw *setWin) { is.cfg.Look.Accent = "BF5AF2"; is.cfg.Look.Bg = "2B1B3D" }),
		"se_setnone":   sec(secGeneral, func(is *island, sw *setWin) { sw.q.insert("qqqq") }),
		"sf_sethover":  sec(secGeneral, func(is *island, sw *setWin) { sw.mouse(swSide+80, 290, true) }),
		"w1_welcome":   func(is *island) panel { is.prevVer = "1.3"; return newWelcome(is) },
		"w2_welcome":   func(is *island) panel { w := newWelcome(is); w.page = 1; return w },
		"w3_welcome":   func(is *island) panel { is.prevVer = ""; return newWelcome(is) },
	}
	for n, f := range wins {
		is := mk(func(*island) {})
		p := f(is)
		savePNG(dir+"/"+n+".png", panelImage(p, s))
	}
	for n, f := range set {
		is := mk(f)
		c, x, y := frame(is, s)
		dw := max(430, is.w.v+58) // szeroka strona muzyki z napisami potrzebuje szerszego tła
		d := desk(int(dw*s), int((is.h.v+is.y.v+34)*s))
		var fw, fh int // PREVIEW_DESK=540x376: tło o stałym rozmiarze w pikselach, np. „ekran” do zrzutów w docs/
		if _, err := fmt.Sscanf(os.Getenv("PREVIEW_DESK"), "%dx%d", &fw, &fh); err == nil && fw > 0 && fh > 0 {
			dw, d = float32(fw)/s, desk(fw, fh)
		}
		mid := int(dw / 2 * s)
		if strings.HasPrefix(n, "99_") {
			d = busyDesk(d)
			if is.blurOn() {
				bx, by, bw, bh := is.blurArea(s)
				c.back = blurDesk(d, mid+bx, by, bw, bh, is.blurSigma(s))
				c.sx, c.sy = mid+x, y
				is.draw(c, x, y)
			}
		}
		compose(d, c, x, y, mid, 0)
		savePNG(dir+"/"+n+".png", d)
	}
}

// sampleRelease: wydanie zawsze nowsze od programu, inaczej podgląd nie pokaże banera.
// sampleWater: dzisiejsze szklanki w ostatnich godzinach (1,1 l z 1,5 l), przypomnienia włączone.
func sampleWater(is *island) {
	w := is.waterToday()
	w.On, w.Asked = true, is.now-40*60000
	for i, ml := range []int{250, 250, 200, 150, 250} {
		w.Drinks = append(w.Drinks, drink{At: is.now - int64(5-i)*3600000 + 600000, Ml: ml})
	}
}

// sampleWeather: zachmurzenie, za kilka godzin deszcz, wieczorem pogodnie.
func sampleWeather(now int64) *weatherNow {
	w := &weatherNow{At: now, Temp: 12, Feels: 11, Humidity: 86, Code: 3, Day: true, Wind: 14, WindDir: 45, Min: 7, Max: 15, AQI: 32}
	h := now / 3600000 * 3600000
	for i := 0; i < wxHours; i++ {
		code, rain := 3, []int{10, 20, 70, 90, 80, 50, 30, 15, 10, 0}[i]
		if rain >= 50 {
			code = 61
		}
		if i >= 8 {
			code = 0
		}
		w.Hours = append(w.Hours, weatherHour{At: h + int64(i)*3600000, Temp: 12 - float64(i)*.45, Rain: rain, Code: code, Day: i < 4})
	}
	t := time.UnixMilli(now)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	for i := 0; i < wxDays; i++ {
		w.Days = append(w.Days, weatherDay{Date: day.AddDate(0, 0, i), Max: []float64{15, 13, 9, 7, 8, 11, 12}[i], Min: []float64{7, 6, 3, -1, 0, 4, 5}[i],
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
func sampleLyrics() *lyricsResult {
	return &lyricsResult{Synced: true, Lines: parseLRC(`[00:52.10] Morning comes in silver light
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

func sampleRelease() *ghRelease {
	n := append(verNum(appVersion), 0)[:2]
	v := strconv.Itoa(n[0]) + "." + strconv.Itoa(n[1]+1)
	return &ghRelease{Tag: "v" + v, Ver: v, Page: "https://github.com/" + updRepo + "/releases/tag/v" + v,
		URL: "https://github.com/" + updRepo + "/releases/download/v" + v + "/Dynamic.Island.exe", Size: 7000000,
		Notes: "## What's new\r\n\r\n- Automatic updates from GitHub, right from the island\r\n- **Faster** blur on large screens\r\n- Fixed [alarm labels](https://example.com) in Polish\r\n- Smaller download"}
}

func sampleLaps(is *island, n, at int) {
	var t int64
	for i := 0; i < n; i++ {
		t += 8000 + int64(i*i*7919%9000)
		is.cfg.Stop.Laps = append(is.cfg.Stop.Laps, t)
	}
	is.cfg.Stop.toggle(is.now - t - 3210)
	is.lapAt = 0
	is.rollLaps(at)
}

const longTitle = "Sample Track With a Very Long Title (Extended Summer Night Mix) [Official Video]"

func notch(is *island) { is.cfg.Look.Notch = true }

func blurred(is *island, v, op float32) {
	is.cfg.Look.BlurOn, is.cfg.Look.Blur, is.cfg.Look.Opacity = true, v, op
}

// busyDesk: tło z tekstem i mocnymi kształtami, na którym widać rozmycie.
func busyDesk(m *image.RGBA) *image.RGBA {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	c := &canvas{w: w, h: h, pix: make([]byte, w*h*4), mask: bytes.Repeat([]byte{255}, w*h), s: 1.5, alpha: 1}
	c.rect(0, 0, 900, 900, 0, rgb{250, 250, 252}, 1)
	c.rect(40, 30, 90, 90, 8, rgb{255, 69, 58}, 1)
	c.circle(330, 90, 46, rgb{10, 132, 255}, 1)
	c.rect(170, 120, 110, 60, 8, rgb{48, 209, 88}, 1)
	for i := 0; i < 30; i++ {
		c.text(14, float32(16+i*17), "The quick brown fox jumps over the lazy dog and keeps running", 13, reg, 0, rgb{30, 30, 34}, 1)
	}
	compose(m, c, 0, 0, 0, 0)
	return m
}

func blurDesk(m *image.RGBA, x, y, w, h int, sigma float32) *backdrop {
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
	f := blurCell(sigma)
	p, cw, ch := shrink(b, w*4, w, h, f)
	return &backdrop{x, y, f, cw, ch, blurCells(p, cw, ch, sigma/float32(f))}
}

// panelImage rysuje osobne okno (bez paska tytułu) w domyślnym rozmiarze.
func panelImage(p panel, s float32) *image.RGBA {
	w, h, _, _ := p.size()
	c := &canvas{w: int(w * s), h: int(h * s), s: s, alpha: 1}
	c.pix, c.mask = make([]byte, c.w*c.h*4), bytes.Repeat([]byte{255}, c.w*c.h)
	p.draw(c) // pierwsza klatka ustala strefy (najechanie)
	p.draw(c)
	m := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
	for i := 0; i < len(c.pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = c.pix[i+2], c.pix[i+1], c.pix[i], 255
	}
	return m
}
