package widget

// Strona „Pogoda”: dane z Open-Meteo (bez klucza i konta) dla miasta wpisanego na stronie.
// Do Open-Meteo trafia tylko wpisana nazwa miasta (wyszukiwanie) i współrzędne wybranego miasta.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"wyspa/internal/gfx"
	"wyspa/internal/weather"
)

const (
	weatherW = 660
	wxFresh  = 15 * 60000 // tak długo dane są aktualne
	wxRetry  = 60000
	wxLeft   = 300 // szerokość lewej kolumny
	wxRainAt = 50  // od tylu procent mówimy o opadach
)

// --- opis pogody ---

// wxInfo: opis i ikona dla kodu pogody WMO.
func wxInfo(code int, day bool) (string, string) {
	switch {
	case code == 0:
		if !day {
			return "Clear sky", "moon"
		}
		return "Sunny", "sun"
	case code == 1 || code == 2:
		if !day {
			return "Partly cloudy", "moon"
		}
		return "Partly cloudy", "cloudsun"
	case code == 3:
		return "Cloudy", "cloud"
	case code == 45 || code == 48:
		return "Fog", "fog"
	case code >= 51 && code <= 57:
		return "Drizzle", "rain"
	case code >= 61 && code <= 67, code >= 80 && code <= 82:
		return "Rain", "rain"
	case code >= 71 && code <= 77, code == 85 || code == 86:
		return "Snow", "snow"
	case code >= 95:
		return "Thunderstorm", "storm"
	}
	return "Cloudy", "cloud"
}

// wxColor: słońce w kolorze akcentu, deszcz na niebiesko, reszta biała.
func wxColor(ic string) gfx.RGB {
	switch ic {
	case "sun", "cloudsun":
		return orange
	case "rain", "storm":
		return blue
	}
	return White
}

func fmtTemp(t float64) string {
	if math.IsNaN(t) {
		return "–"
	}
	return fmt.Sprintf("%d°", int(math.Round(t)))
}

func windDir(deg int) string {
	en := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	pl := []string{"Pn", "Pn-Wsch", "Wsch", "Pd-Wsch", "Pd", "Pd-Zach", "Zach", "Pn-Zach"}
	i := ((deg%360+360)%360 + 22) / 45 % 8
	if Polish.Load() {
		return pl[i]
	}
	return en[i]
}

// rainNote: kiedy zacznie albo przestanie padać (prawdopodobieństwo od 50%).
func rainNote(w *weather.Now) string {
	hh := func(i int) string { return time.UnixMilli(w.Hours[i].At).Format("15:04") }
	if len(w.Hours) == 0 {
		return ""
	}
	wet := func(i int) bool { return w.Hours[i].Rain >= wxRainAt }
	if wet(0) {
		for i := 1; i < len(w.Hours); i++ {
			if !wet(i) {
				return fmt.Sprintf(Tr("Precipitation until about %s."), hh(i))
			}
		}
		return Tr("Precipitation for the next hours.")
	}
	for i := 1; i < len(w.Hours); i++ {
		if wet(i) {
			for j := i + 1; j < len(w.Hours); j++ {
				if !wet(j) {
					return fmt.Sprintf(Tr("Precipitation likely from about %s to %s."), hh(i), hh(j))
				}
			}
			return fmt.Sprintf(Tr("Precipitation likely from about %s."), hh(i))
		}
	}
	return Tr("No precipitation expected in the next hours.")
}

// aqiLabel: opis i kolor europejskiego indeksu jakości powietrza.
func aqiLabel(v int) (string, gfx.RGB) {
	switch {
	case v < 0:
		return "–", gray
	case v <= 40:
		return Tr("Good"), green
	case v <= 60:
		return Tr("Moderate"), orange
	}
	return Tr("Poor"), red
}

// --- stan na wyspie ---

func (is *Island) tickWeather() {
	c := &is.Cfg.Weather
	if is.Key != (ViewKey{VPage, pgWeather}) || c.City == "" || is.wxBusy || is.Now-is.wxAsked < wxRetry {
		return
	}
	if is.wx == nil || is.Now-is.wx.At > wxFresh {
		is.askWeather()
	}
}

func (is *Island) askWeather() {
	c := &is.Cfg.Weather
	is.wxBusy, is.wxAsked = true, is.Now
	is.p.Weather(c.Lat, c.Lon)
}

func (is *Island) WeatherResult(w *weather.Now, err error) {
	is.wxBusy = false
	if err != nil {
		is.wxErr = true
		return
	}
	is.wx, is.wxErr = w, false
}

func (is *Island) CityResult(l []weather.City, err error) {
	is.cityBusy = false
	is.cities, is.cityErr = l, err != nil
	is.cityNone = err == nil && len(l) == 0
}

func (is *Island) startCity() {
	is.cityOn, is.cities, is.cityNone, is.cityErr = true, nil, false, false
	is.cityEd = editor{kind: "city"}
	is.setFocus(true)
}

func (is *Island) endCity() {
	if !is.cityOn {
		return
	}
	is.cityOn = false
	is.LeftAt = is.Now
	is.setFocus(false)
}

// searchCity: Enter w polu miasta.
func (is *Island) searchCity() { is.findCity(is.cityEd.String()) }

// findCity: wyszukiwanie miasta z wyspy albo z okna ustawień; wyniki trafiają do is.cities.
func (is *Island) findCity(q string) { is.findCityFor("", q) }

// findCityFor szuka miasta dla pogody ("") albo dla zegara strefy czasowej ("clock").
func (is *Island) findCityFor(kind, q string) {
	is.cityFor = kind
	if q = strings.TrimSpace(q); q != "" {
		is.cityBusy, is.cities, is.cityNone, is.cityErr = true, nil, false, false
		is.p.FindCity(q)
	}
}

func (is *Island) clickWeather(id string, arg int) {
	switch id {
	case "wxcity":
		if is.cityOn {
			is.endCity()
		} else {
			is.startCity()
		}
	case "wxpick":
		if arg >= 0 && arg < len(is.cities) {
			c := is.cities[arg]
			is.Cfg.Weather = weather.Cfg{City: c.Name, Region: c.Region, Lat: c.Lat, Lon: c.Lon}
			is.wx, is.cities = nil, nil
			is.endCity()
			is.askWeather()
			is.p.Save()
		}
	case "wxrefresh":
		if !is.wxBusy && is.Cfg.Weather.City != "" {
			is.askWeather()
		}
	case "wxview": // prognoza: 0 godziny, 1 dni
		is.Cfg.Weather.Days = arg == 1
		is.p.Save()
	case "wxsettings": // kompaktowa pogoda bez miasta: wybór w oknie ustawień
		is.swOpen = secWeather
		is.p.Window("settings")
	}
}

// Wygląd strony pogody (Ustawienia → Pogoda → Układ).
const (
	wxFull    = iota // karta z pogodą teraz i siatka dni albo godzin
	wxCompact        // ikona, temperatura i cztery najbliższe godziny
)

func (is *Island) weatherWidth() float32 {
	if is.Cfg.WxView == wxCompact {
		return pageW
	}
	return weatherW
}

func (is *Island) weatherPageH() float32 {
	if is.Cfg.WxView == wxCompact {
		return 130 + 50
	}
	return 236 + 50
}

// cityTime: czas w mieście (strefa z Open-Meteo), sformatowany wzorem f.
func cityTime(w *weather.Now, ms int64, f string) string {
	return time.Unix(ms/1000+w.Offset, 0).UTC().Format(f)
}

// cityDate: data i godzina w mieście, np. „8 Dec, 14:05”.
func cityDate(w *weather.Now, now int64) (string, string) {
	t := time.Unix(now/1000+w.Offset, 0).UTC()
	m := months[t.Month()-1]
	if Polish.Load() {
		m = monthsPL[t.Month()-1]
	}
	return fmt.Sprintf("%d %s,", t.Day(), m), t.Format("15:04")
}

// wxGlyph: ikona pogody w kółku z delikatną poświatą (duża ikona na karcie).
func wxGlyph(c *gfx.Canvas, ic string, cx, cy, r float32) {
	c.Circle(cx, cy, r, White, .05)
	c.Circle(cx, cy, r*.78, White, .05)
	c.Icon(ic, cx, cy, r*1.15, wxColor(ic), 1)
}

func (is *Island) pageWeather(c *gfx.Canvas) {
	if is.Cfg.WxView == wxCompact {
		is.weatherCompact(c)
		return
	}
	cfg, w := &is.Cfg.Weather, is.wx
	const W = weatherW
	// lewa karta: pogoda teraz
	kx, ky, kw, kh := float32(14), float32(12), float32(wxLeft-14), float32(220)
	c.Rect(kx-1, ky-1, kw+2, kh+2, 23, White, .1)
	c.Rect(kx, ky, kw, kh, 22, bgCol, 1)
	c.Rect(kx, ky, kw, kh, 22, White, .04)
	switch {
	case cfg.City == "":
		c.Icon("cloudsun", kx+kw/2, ky+70, 40, White, .5)
		for i, l := range gfx.Wrap(Tr("Type a city to see its weather."), 13, gfx.Reg, kw-40, 2) {
			c.Text(kx+kw/2, ky+130+float32(i)*18, l, 13, gfx.Reg, .5, gray, 1)
		}
	case w == nil:
		msg := Tr("Loading the weather…")
		if is.wxErr {
			msg = Tr("Couldn't load the weather. Check your internet connection.")
		}
		for i, l := range gfx.Wrap(msg, 13, gfx.Reg, kw-40, 3) {
			c.Text(kx+kw/2, ky+100+float32(i)*18, l, 13, gfx.Reg, .5, gray, 1)
		}
	default:
		desc, ic := wxInfo(w.Code, w.Day)
		wxGlyph(c, ic, kx+44, ky+46, 30)
		tx := kx + kw - 18
		c.Text(tx, ky+64, fmtTemp(w.Temp)+"C", 42, gfx.Semi, 1, White, 1)
		c.Text(tx, ky+86, Tr("H")+" "+fmtTemp(w.Max)+"   "+Tr("L")+" "+fmtTemp(w.Min), 12, gfx.Reg, 1, gray, 1)
		// opis wielkimi literami, obok wschód i zachód słońca
		lines := gfx.Wrap(strings.ToUpper(Tr(desc)), 19, gfx.Bold, kw-130, 2)
		for i, l := range lines {
			c.Text(kx+18, ky+126+float32(i)*22, l, 19, gfx.Bold, 0, White, 1)
		}
		if w.Sunrise > 0 {
			sx := kx + kw - 18
			c.Icon("sun", sx-70, ky+113, 13, wxColor("sun"), .9)
			c.Text(sx, ky+118, cityTime(w, w.Sunrise, "15:04"), 12, gfx.Reg, 1, soft, 1)
			c.Icon("moon", sx-70, ky+138, 12, White, .7)
			c.Text(sx, ky+143, cityTime(w, w.Sunset, "15:04"), 12, gfx.Reg, 1, soft, 1)
		}
		// wiatr i wilgotność na dole karty
		by := ky + kh - 22
		c.Icon("nav", kx+26, by-6, 15, White, .75)
		c.Text(kx+42, by-9, Tr("WIND")+" "+windDir(w.WindDir), 11.5, gfx.Semi, 0, White, .9)
		c.Text(kx+42, by+6, fmt.Sprintf("%d km/h", int(math.Round(w.Wind))), 11.5, gfx.Reg, 0, gray, 1)
		hx := kx + kw/2 + 12
		c.Icon("drop", hx+2, by-6, 15, White, .75)
		c.Text(hx+18, by-9, Tr("HUMIDITY"), 11.5, gfx.Semi, 0, White, .9)
		c.Text(hx+18, by+6, fmt.Sprintf("%d%%", w.Humidity), 11.5, gfx.Reg, 0, gray, 1)
	}
	// prawa strona: miasto (kliknięcie otwiera wyszukiwanie), data i godzina w mieście
	x0, x1 := float32(wxLeft+18), float32(W-18)
	name := strings.ToUpper(cfg.City)
	if name == "" {
		name = Tr("Choose a city")
	}
	if is.cityOn {
		is.cityField(c, x0-4, 12, x1-x0+4)
		is.cityList(c, x0, 52, x1-x0)
		return
	}
	nw := gfx.Measure(name, 13, gfx.Semi)
	if is.zone(x0-8, 14, nw+34, 26, "wxcity", 0) {
		c.Rect(x0-8, 14, nw+34, 26, 13, White, .08)
	}
	c.Text(x0, 32, gfx.Ellipsis(name, 13, gfx.Semi, 200), 13, gfx.Semi, 0, White, 1)
	c.Icon("down", x0+min(nw, 200)+12, 27, 11, White, .6)
	if cfg.City == "" {
		is.cityList(c, x0, 52, x1-x0)
		return
	}
	if w != nil {
		d, t := cityDate(w, is.Now)
		tw := gfx.Measure(t, 13, gfx.Bold)
		c.Text(x1, 32, t, 13, gfx.Bold, 1, White, 1)
		c.Text(x1-tw-5, 32, d, 12.5, gfx.Reg, 1, gray, 1)
		is.weatherGrid(c, w, x0, 46, x1-x0)
	}
	// na dole: zaktualizowano, odświeżanie i przełącznik godziny/dni
	rx := x0 + 7 // odświeżanie na początku linii, przed tekstem
	if w != nil {
		c.Text(x0+20, 226, fmt.Sprintf(Tr("Updated %s · Open-Meteo"), time.UnixMilli(w.At).Format("15:04")), 11, gfx.Reg, 0, gray, 1)
	}
	a := float32(.55)
	if is.zone(rx-12, 212, 24, 22, "wxrefresh", 0) {
		a = 1
	}
	if is.wxBusy {
		a = .25
	}
	c.Icon("reset", rx, 222, 13, White, a)
	is.forecastTabs(c, x1, 210)
}

// weatherGrid: dwa rzędy po cztery kafelki: kolejne dni albo godziny; pierwszy (dziś, teraz) wyróżniony.
func (is *Island) weatherGrid(c *gfx.Canvas, w *weather.Now, x, y, wd float32) {
	cw, ch := wd/4, float32(78)
	type cell struct {
		label, hi, lo, ic string
	}
	var cells []cell
	if is.Cfg.Weather.Days {
		for i, d := range w.Days {
			_, ic := wxInfo(d.Code, true)
			l := dayName(d.Date)
			if i == 0 {
				l = Tr("Today")
			}
			cells = append(cells, cell{l, fmtTemp(d.Max), fmtTemp(d.Min), ic})
		}
	} else {
		for i, h := range w.Hours {
			_, ic := wxInfo(h.Code, h.Day)
			l := cityTime(w, h.At, "15:04")
			if i == 0 {
				l = Tr("Now")
			}
			lo := ""
			if h.Rain >= 10 {
				lo = fmt.Sprintf("%d%%", h.Rain)
			}
			cells = append(cells, cell{l, fmtTemp(h.Temp), lo, ic})
		}
	}
	for i := 0; i < 8; i++ {
		cx := x + float32(i%4)*cw
		cy := y + float32(i/4)*(ch+6)
		if i >= len(cells) { // wolne miejsce: duża, delikatna chmura jak na karcie
			c.Icon("cloud", cx+cw/2, cy+ch/2, 44, White, .1)
			continue
		}
		k := cells[i]
		if i == 0 {
			c.Rect(cx+3, cy, cw-6, ch, 14, White, .22)
			c.Rect(cx+4.5, cy+1.5, cw-9, ch-3, 12.5, bgCol, 1)
			c.Rect(cx+4.5, cy+1.5, cw-9, ch-3, 12.5, White, .06)
		}
		c.Icon(k.ic, cx+cw/2, cy+19, 22, wxColor(k.ic), 1)
		c.Text(cx+cw/2, cy+46, gfx.Ellipsis(k.label, 13, gfx.Semi, cw-8), 13, gfx.Semi, .5, White, 1)
		c.Text(cx+cw/2, cy+62, k.hi, 12, gfx.Reg, .5, soft, 1)
		if k.lo != "" {
			col := gray
			if !is.Cfg.Weather.Days {
				col = blue
			}
			c.Text(cx+cw/2, cy+75, k.lo, 11, gfx.Reg, .5, col, 1)
		}
	}
}

// weatherCompact: po lewej duża ikona, temperatura i opis; po prawej cztery najbliższe godziny.
func (is *Island) weatherCompact(c *gfx.Canvas) {
	cfg, w := &is.Cfg.Weather, is.wx
	W := float32(pageW)
	if cfg.City == "" || w == nil {
		msg := Tr("Loading the weather…")
		switch {
		case cfg.City == "":
			msg = Tr("Choose a city in Settings")
		case is.wxErr:
			msg = Tr("Couldn't load the weather")
		}
		c.Icon("cloudsun", W/2, 50, 32, White, .5)
		c.Text(W/2, 96, msg, 13, gfx.Reg, .5, gray, 1)
		if cfg.City == "" {
			a := float32(.9)
			if is.zone(W/2-70, 108, 140, 30, "wxsettings", 0) {
				a = 1
			}
			c.Rect(W/2-70, 108, 140, 30, 15, blue, a)
			c.Text(W/2, 127.6, Tr("Open Settings"), 12.5, gfx.Semi, .5, onBlue, 1)
		}
		return
	}
	desc, ic := wxInfo(w.Code, w.Day)
	lx := float32(58) // lewa kolumna: duża ikona, temperatura, opis
	wxFilled(c, ic, lx, 52, 46)
	c.Text(lx, 98, fmtTemp(w.Temp), 18, gfx.Semi, .5, White, 1)
	c.Text(lx, 114, gfx.Ellipsis(Tr(desc), 11.5, gfx.Reg, 96), 11.5, gfx.Reg, .5, White, .85)
	x0 := float32(118) // cztery najbliższe godziny: godzina, ikona, temperatura (w linii z temperaturą obok)
	cw := (W - 18 - x0) / 4
	for i := 0; i < 4 && i < len(w.Hours); i++ {
		h := w.Hours[i]
		cx := x0 + float32(i)*cw + cw/2
		_, hic := wxInfo(h.Code, h.Day)
		c.Text(cx, 34, cityTime(w, h.At, "15:04"), 11, gfx.Reg, .5, White, .75)
		wxFilled(c, hic, cx, 64, 28)
		c.Text(cx, 98, fmtTemp(h.Temp), 13, gfx.Semi, .5, White, 1)
	}
	is.zone(x0, 14, W-18-x0, 100, "wxrefresh", 0) // kliknięcie godzin odświeża
}

// wxFilled: wypełniona, kolorowa ikona pogody złożona z warstw (słońce w kolorze akcentu, chmura, krople).
func wxFilled(c *gfx.Canvas, ic string, cx, cy, sz float32) {
	switch ic {
	case "sun":
		c.Icon("sunF", cx, cy, sz, orange, 1)
	case "cloudsun":
		c.Icon("sunHighF", cx, cy, sz, orange, 1)
		c.Icon("cloudLowF", cx, cy, sz, White, 1)
	case "cloud":
		c.Icon("cloudF", cx, cy, sz, White, 1)
	case "rain":
		c.Icon("cloudUpF", cx, cy, sz, White, 1)
		c.Icon("drops", cx, cy, sz, blue, 1)
	case "snow":
		c.Icon("cloudUpF", cx, cy, sz, White, 1)
		c.Icon("flakes", cx, cy, sz, White, .8)
	case "storm":
		c.Icon("cloudUpF", cx, cy, sz, White, 1)
		c.Icon("boltF", cx, cy, sz, orange, 1)
	default:
		c.Icon(ic, cx, cy, sz, White, 1)
	}
}

// forecastTabs: przełącznik „Godziny” / „Dni” wyrównany do prawej krawędzi x1.
func (is *Island) forecastTabs(c *gfx.Canvas, x1, y float32) {
	opts := []string{Tr("Hours"), Tr("Days")}
	tw := float32(0)
	for _, o := range opts {
		tw += gfx.Measure(o, 12, gfx.Semi) + 22
	}
	x := x1 - tw
	c.Rect(x, y, tw, 24, 12, White, .08)
	for i, o := range opts {
		ow := gfx.Measure(o, 12, gfx.Semi) + 22
		on := is.Cfg.Weather.Days == (i == 1)
		al := float32(.6)
		if hot := is.zone(x, y, ow, 24, "wxview", i); on {
			c.Rect(x+2, y+2, ow-4, 20, 10, White, .18)
			al = 1
		} else if hot {
			al = .85
		}
		c.Text(x+ow/2, y+16.4, o, 12, gfx.Semi, .5, White, al)
		x += ow
	}
}

// dayName: krótka nazwa dnia tygodnia („pt.”, „Fri”).
func dayName(t time.Time) string {
	if Polish.Load() {
		return weekDaysPL[t.Weekday()]
	}
	return weekDays[t.Weekday()]
}

// cityField: pole wpisywania miasta (Enter szuka, Esc zamyka).
func (is *Island) cityField(c *gfx.Canvas, x, y, w float32) {
	is.zone(x, y, w, 32, "wxcity", 0)
	c.Rect(x, y, w, 32, 16, White, .14)
	e := &is.cityEd
	if len(e.txt) == 0 {
		c.Text(x+16, y+20.6, Tr("City, e.g. Warsaw"), 13, gfx.Reg, 0, gray, 1)
	}
	t, cx := e.visible(13, w-32)
	if e.all && t != "" {
		c.Rect(x+14, y+6, gfx.Measure(t, 13, gfx.Reg)+4, 20, 4, blue, .6)
	}
	c.Text(x+16, y+20.6, t, 13, gfx.Reg, 0, White, 1)
	if !e.all && math.Mod(is.anim, 1) < .55 {
		c.Rect(x+16+cx, y+7, 1.6, 18, .8, White, 1)
	}
}

// cityList: wyniki wyszukiwania w prawej kolumnie.
func (is *Island) cityList(c *gfx.Canvas, x0, y, w float32) {
	msg := ""
	switch {
	case is.cityBusy:
		msg = Tr("Searching…")
	case is.cityErr:
		msg = Tr("Couldn't search. Check your internet connection.")
	case is.cityNone:
		msg = Tr("No city with that name.")
	case len(is.cities) == 0:
		msg = Tr("Type a city and press Enter.")
	}
	if msg != "" {
		c.Text(x0, y+22, msg, 13, gfx.Reg, 0, gray, 1)
		return
	}
	for i, ct := range is.cities {
		ba := float32(.06)
		if is.zone(x0, y, w, 42, "wxpick", i) {
			ba = .12
		}
		c.Rect(x0, y, w, 42, 12, White, ba)
		c.Text(x0+14, y+19, gfx.Ellipsis(ct.Name, 13.5, gfx.Semi, w-28), 13.5, gfx.Semi, 0, White, 1)
		c.Text(x0+14, y+35, gfx.Ellipsis(ct.Region, 11.5, gfx.Reg, w-28), 11.5, gfx.Reg, 0, gray, 1)
		y += 46
	}
}
