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
func (is *Island) findCity(q string) {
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
	}
}

func (is *Island) weatherPageH() float32 { return 232 + 50 }

func (is *Island) pageWeather(c *gfx.Canvas) {
	cfg, w := &is.Cfg.Weather, is.wx
	// miasto: kliknięcie otwiera pole wyszukiwania
	name := cfg.City
	if name == "" {
		name = Tr("Choose a city")
	}
	if !is.cityOn {
		ba := float32(0)
		tw := gfx.Measure(name, 14, gfx.Semi)
		if is.zone(14, 14, tw+52, 28, "wxcity", 0) {
			ba = .08
		}
		c.Rect(14, 14, tw+52, 28, 14, White, ba)
		c.Icon("nav", 30, 28, 13, White, .85)
		c.Text(42, 33, name, 14, gfx.Semi, 0, White, 1)
		c.Icon("down", 50+tw, 28, 12, White, .6)
	} else {
		is.cityField(c)
	}
	c.Rect(wxLeft+12, 18, 1, 190, 0, White, .12)
	if is.cityOn || cfg.City == "" {
		is.cityList(c)
		if cfg.City == "" {
			c.Text(22, 80, Tr("Type a city to see its weather."), 13, gfx.Reg, 0, gray, 1)
			return
		}
	}
	if w == nil {
		msg := Tr("Loading the weather…")
		if is.wxErr {
			msg = Tr("Couldn't load the weather. Check your internet connection.")
		}
		for i, l := range gfx.Wrap(msg, 13, gfx.Reg, wxLeft-40, 3) {
			c.Text(22, 80+float32(i)*18, l, 13, gfx.Reg, 0, gray, 1)
		}
		return
	}
	// teraz
	x := 22 + c.Text(22, 100, fmtTemp(w.Temp), 52, gfx.Reg, 0, White, 1)
	c.Text(x+2, 78, "C", 18, gfx.Reg, 0, White, .9)
	desc, ic := wxInfo(w.Code, w.Day)
	c.Icon(ic, x+40, 66, 30, wxColor(ic), 1)
	c.Text(x+62, 72, gfx.Ellipsis(Tr(desc), 15, gfx.Semi, wxLeft-x-62), 15, gfx.Semi, 0, White, 1)
	c.Text(x+40-15, 98, fmtTemp(w.Min)+" – "+fmtTemp(w.Max), 12.5, gfx.Reg, 0, gray, 1)
	for i, l := range gfx.Wrap(rainNote(w), 12.5, gfx.Reg, wxLeft-36, 2) {
		c.Text(22, 128+float32(i)*16, l, 12.5, gfx.Reg, 0, soft, 1)
	}
	// odczuwalna, wilgotność, wiatr, powietrze
	aq, ac := aqiLabel(w.AQI)
	stats := []struct {
		k, v string
		w    float32
	}{
		{Tr("Feels like"), fmtTemp(w.Feels), 72},
		{Tr("Humidity"), fmt.Sprintf("%d%%", w.Humidity), 64},
		{Tr("Wind") + " " + windDir(w.WindDir), fmt.Sprintf("%d km/h", int(math.Round(w.Wind))), 86},
		{Tr("Air"), aq, 64},
	}
	sx := float32(22)
	for i, s := range stats {
		sw := s.w
		c.Text(sx, 176, gfx.Ellipsis(s.k, 11.5, gfx.Reg, sw-4), 11.5, gfx.Reg, 0, gray, 1)
		vx := sx
		if i == 3 && w.AQI >= 0 {
			c.Circle(sx+4, 191, 3.5, ac, 1)
			vx += 11
		}
		c.Text(vx, 196, gfx.Ellipsis(s.v, 13, gfx.Semi, sw-6), 13, gfx.Semi, 0, White, 1)
		sx += sw
	}
	// zaktualizowano i odświeżanie
	up := fmt.Sprintf(Tr("Updated %s · Open-Meteo"), time.UnixMilli(w.At).Format("15:04"))
	c.Text(22, 222, up, 11.5, gfx.Reg, 0, gray, 1)
	rx := float32(wxLeft - 8)
	a := float32(.55)
	if is.zone(rx-14, 208, 28, 22, "wxrefresh", 0) {
		a = 1
	}
	if is.wxBusy {
		a = .25
	}
	c.Icon("reset", rx, 218, 14, White, a)
	if !is.cityOn {
		is.forecastTabs(c)
		if is.Cfg.Weather.Days {
			is.weatherDays(c, w)
		} else {
			is.weatherChart(c, w)
		}
	}
}

// forecastTabs: nad prognozą napis i przełącznik „Godziny” / „Dni”.
func (is *Island) forecastTabs(c *gfx.Canvas) {
	x0, x1 := float32(wxLeft+30), float32(weatherW-18)
	opts := []string{Tr("Hours"), Tr("Days")}
	tw := float32(0)
	for _, o := range opts {
		tw += gfx.Measure(o, 12, gfx.Semi) + 24
	}
	x := x1 - tw
	c.Text(x0, 30, gfx.Ellipsis(Tr("Forecast"), 12.5, gfx.Semi, x-x0-8), 12.5, gfx.Semi, 0, gray, 1)
	c.Rect(x, 13, tw, 26, 13, White, .08)
	for i, o := range opts {
		ow := gfx.Measure(o, 12, gfx.Semi) + 24
		on := is.Cfg.Weather.Days == (i == 1)
		al := float32(.6)
		if hot := is.zone(x, 13, ow, 26, "wxview", i); on {
			c.Rect(x+2, 15, ow-4, 22, 11, White, .18)
			al = 1
		} else if hot {
			al = .85
		}
		c.Text(x+ow/2, 30.4, o, 12, gfx.Semi, .5, White, al)
		x += ow
	}
}

// weatherChart: najbliższe godziny: ikony, linia temperatury i słupki szans na opady.
func (is *Island) weatherChart(c *gfx.Canvas, w *weather.Now) {
	n := len(w.Hours)
	if n == 0 {
		return
	}
	x0, x1 := float32(wxLeft+30), float32(weatherW-18)
	step := (x1 - x0) / float32(n)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, h := range w.Hours {
		lo, hi = math.Min(lo, h.Temp), math.Max(hi, h.Temp)
	}
	if hi-lo < 4 { // płaska linia nie udaje dużych zmian
		mid := (hi + lo) / 2
		lo, hi = mid-2, mid+2
	}
	const ty0, ty1 = 94, 128 // linia temperatury
	const by1, bh = 194, 38  // słupki opadów: dół i największa wysokość
	ys := make([]float32, n)
	for i, h := range w.Hours {
		ys[i] = ty1 - float32((h.Temp-lo)/(hi-lo))*(ty1-ty0)
	}
	c.Rect(x0, 48, step, 176, 8, White, .05) // teraz
	for i, h := range w.Hours {
		cx := x0 + step*(float32(i)+.5)
		_, ic := wxInfo(h.Code, h.Day)
		c.Icon(ic, cx, 64, 20, wxColor(ic), 1)
		if i+1 < n { // linia do następnej godziny
			nx := x0 + step*(float32(i)+1.5)
			segs := 8
			for k := 0; k < segs; k++ {
				t := float32(k) / float32(segs)
				c.Circle(cx+(nx-cx)*t, ys[i]+(ys[i+1]-ys[i])*t, 1, White, .9)
			}
		}
		c.Circle(cx, ys[i], 3, White, 1)
		c.Text(cx, ys[i]-9, fmtTemp(h.Temp), 12, gfx.Semi, .5, White, 1)
		bhh := bh * float32(h.Rain) / 100
		if h.Rain > 0 {
			c.Rect(cx-step*.32, by1-max(bhh, 2), step*.64, max(bhh, 2), 3, blue, .9)
		}
		if h.Rain >= 10 {
			c.Text(cx, by1-bhh-5, fmt.Sprintf("%d%%", h.Rain), 11, gfx.Reg, .5, blue, 1)
		}
		lbl := time.UnixMilli(h.At).Format("15")
		if i == 0 {
			lbl = Tr("Now")
		}
		c.Text(cx, 213, lbl, 11.5, gfx.Reg, .5, map[bool]gfx.RGB{true: White, false: gray}[i == 0], 1)
	}
	c.Rect(x0, by1, x1-x0, 1, 0, White, .12)
}

// weatherDays: kolejne dni: nazwa dnia, ikona, najwyższa i najniższa temperatura z paskiem
// zakresu (wspólna skala tygodnia) i szansa na opady.
func (is *Island) weatherDays(c *gfx.Canvas, w *weather.Now) {
	n := len(w.Days)
	if n == 0 {
		return
	}
	x0, x1 := float32(wxLeft+30), float32(weatherW-18)
	step := (x1 - x0) / float32(n)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, d := range w.Days {
		lo, hi = math.Min(lo, d.Min), math.Max(hi, d.Max)
	}
	if hi-lo < 4 {
		mid := (hi + lo) / 2
		lo, hi = mid-2, mid+2
	}
	const ry0, ry1 = 124, 178 // pasek zakresu temperatur
	y := func(t float64) float32 { return ry1 - float32((t-lo)/(hi-lo))*(ry1-ry0) }
	c.Rect(x0, 48, step, 176, 8, White, .05) // dziś
	for i, d := range w.Days {
		cx := x0 + step*(float32(i)+.5)
		lbl := dayName(d.Date)
		if i == 0 {
			lbl = Tr("Today")
		}
		c.Text(cx, 66, gfx.Ellipsis(lbl, 12, gfx.Semi, step-4), 12, gfx.Semi, .5, map[bool]gfx.RGB{true: White, false: gray}[i == 0], 1)
		_, ic := wxInfo(d.Code, true)
		c.Icon(ic, cx, 88, 20, wxColor(ic), 1)
		c.Text(cx, 117, fmtTemp(d.Max), 12.5, gfx.Semi, .5, White, 1)
		top, bot := y(d.Max), y(d.Min)
		if bot-top < 6 {
			m := (top + bot) / 2
			top, bot = m-3, m+3
		}
		c.Rect(cx-3, ry0, 6, ry1-ry0, 3, White, .1)
		c.Rect(cx-3, top, 6, bot-top, 3, orange, 1)
		c.Text(cx, 195, fmtTemp(d.Min), 12.5, gfx.Reg, .5, gray, 1)
		if d.Rain >= 10 {
			c.Text(cx, 213, fmt.Sprintf("%d%%", d.Rain), 11, gfx.Reg, .5, blue, 1)
		}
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
func (is *Island) cityField(c *gfx.Canvas) {
	const x, y, w = 14, 12, wxLeft - 14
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
func (is *Island) cityList(c *gfx.Canvas) {
	x0, w := float32(wxLeft+30), float32(weatherW-wxLeft-48)
	y := float32(16)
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
