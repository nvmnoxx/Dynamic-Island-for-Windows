package main

// Strona „Pogoda”: dane z Open-Meteo (bez klucza i konta) dla miasta wpisanego na stronie.
// Do Open-Meteo trafia tylko wpisana nazwa miasta (wyszukiwanie) i współrzędne wybranego miasta.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// weatherCfg: wybrane miasto (zapisywane w ustawieniach).
type weatherCfg struct {
	City   string  `json:"miasto"`
	Region string  `json:"region"`
	Lat    float64 `json:"szerokosc"`
	Lon    float64 `json:"dlugosc"`
	Days   bool    `json:"dni"` // prognoza na kolejne dni zamiast godzin
}

// city: wynik wyszukiwania miasta.
type city struct {
	Name, Region string
	Lat, Lon     float64
}

// weatherNow: pogoda teraz i prognoza na najbliższe godziny.
type weatherNow struct {
	At          int64 // kiedy pobrano (ms)
	Temp, Feels float64
	Humidity    int
	Code        int // kod pogody WMO
	Day         bool
	Wind        float64 // km/h
	WindDir     int     // stopnie
	Min, Max    float64 // dziś
	AQI         int     // europejski indeks jakości powietrza; -1 = brak
	Hours       []weatherHour
	Days        []weatherDay
}

type weatherHour struct {
	At   int64
	Temp float64
	Rain int // prawdopodobieństwo opadów (%)
	Code int
	Day  bool
}

// weatherDay: prognoza na jeden dzień; Date to data w strefie czasowej miasta (zapisana jako UTC).
type weatherDay struct {
	Date     time.Time
	Max, Min float64
	Rain     int // największe prawdopodobieństwo opadów w ciągu dnia (%)
	Code     int
}

const (
	weatherW     = 660
	wxHours      = 10         // godzin na wykresie
	wxDays       = 7          // dni w prognozie dziennej (z dzisiejszym)
	wxFresh      = 15 * 60000 // tak długo dane są aktualne
	wxRetry      = 60000
	wxLeft       = 300 // szerokość lewej kolumny
	wxRainAt     = 50  // od tylu procent mówimy o opadach
	maxCityFound = 4
)

// --- Open-Meteo ---

type weatherClient struct {
	geo, api, air string
	web           *http.Client
}

func newWeatherClient() *weatherClient {
	return &weatherClient{geo: "https://geocoding-api.open-meteo.com/v1/search", api: "https://api.open-meteo.com/v1/forecast",
		air: "https://air-quality-api.open-meteo.com/v1/air-quality", web: &http.Client{Timeout: 15 * time.Second, CheckRedirect: httpsOnly}}
}

// getJSON pobiera i dekoduje odpowiedź; w błędzie nie ma adresu (jest w nim nazwa miasta).
func (wc *weatherClient) getJSON(u string, v any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Dynamic-Island-for-Windows/"+appVersion+" (https://github.com/"+updRepo+")")
	r, err := wc.web.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New("open-meteo: " + r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("open-meteo: %v", err)
	}
	return nil
}

// findCity szuka miasta po nazwie; lang = "pl" daje polskie nazwy.
func (wc *weatherClient) findCity(name, lang string) ([]city, error) {
	var v struct {
		Results []struct {
			Name     string  `json:"name"`
			Lat      float64 `json:"latitude"`
			Lon      float64 `json:"longitude"`
			Country  string  `json:"country"`
			Admin1   string  `json:"admin1"`
			Timezone string  `json:"timezone"`
		} `json:"results"`
	}
	q := url.Values{"name": {strings.TrimSpace(name)}, "count": {strconv.Itoa(maxCityFound)}, "format": {"json"}}
	if lang != "" {
		q.Set("language", lang)
	}
	if err := wc.getJSON(wc.geo+"?"+q.Encode(), &v); err != nil {
		return nil, err
	}
	var out []city
	for _, r := range v.Results {
		reg := r.Admin1
		if r.Country != "" {
			if reg != "" {
				reg += ", "
			}
			reg += r.Country
		}
		out = append(out, city{Name: r.Name, Region: reg, Lat: r.Lat, Lon: r.Lon})
	}
	return out, nil
}

// forecast pobiera pogodę teraz, dzisiejsze minimum i maksimum, prognozę godzinową i jakość powietrza.
func (wc *weatherClient) forecast(lat, lon float64, now int64) (*weatherNow, error) {
	var v struct {
		Current struct {
			Temp     *float64 `json:"temperature_2m"`
			Feels    *float64 `json:"apparent_temperature"`
			Humidity *float64 `json:"relative_humidity_2m"`
			Code     *float64 `json:"weather_code"`
			Wind     *float64 `json:"wind_speed_10m"`
			WindDir  *float64 `json:"wind_direction_10m"`
			IsDay    *float64 `json:"is_day"`
		} `json:"current"`
		Hourly struct {
			Time  []int64    `json:"time"`
			Temp  []*float64 `json:"temperature_2m"`
			Rain  []*float64 `json:"precipitation_probability"`
			Code  []*float64 `json:"weather_code"`
			IsDay []*float64 `json:"is_day"`
		} `json:"hourly"`
		Daily struct {
			Time []int64    `json:"time"`
			Max  []*float64 `json:"temperature_2m_max"`
			Min  []*float64 `json:"temperature_2m_min"`
			Code []*float64 `json:"weather_code"`
			Rain []*float64 `json:"precipitation_probability_max"`
		} `json:"daily"`
		Offset int64 `json:"utc_offset_seconds"` // strefa czasowa miasta
	}
	ll := url.Values{"latitude": {fmt.Sprintf("%.4f", lat)}, "longitude": {fmt.Sprintf("%.4f", lon)}, "timezone": {"auto"}, "timeformat": {"unixtime"}}
	q := url.Values{"current": {"temperature_2m,apparent_temperature,relative_humidity_2m,weather_code,wind_speed_10m,wind_direction_10m,is_day"},
		"hourly":        {"temperature_2m,precipitation_probability,weather_code,is_day"},
		"daily":         {"temperature_2m_max,temperature_2m_min,weather_code,precipitation_probability_max"},
		"forecast_days": {strconv.Itoa(wxDays)}}
	for k, x := range ll {
		q[k] = x
	}
	if err := wc.getJSON(wc.api+"?"+q.Encode(), &v); err != nil {
		return nil, err
	}
	if v.Current.Temp == nil {
		return nil, errors.New("open-meteo: no current weather")
	}
	f := func(p *float64, d float64) float64 {
		if p == nil {
			return d
		}
		return *p
	}
	at := func(l []*float64, i int) float64 {
		if i < len(l) {
			return f(l[i], 0)
		}
		return 0
	}
	w := &weatherNow{At: now, Temp: *v.Current.Temp, Feels: f(v.Current.Feels, *v.Current.Temp), Humidity: int(f(v.Current.Humidity, 0)),
		Code: int(f(v.Current.Code, 0)), Day: f(v.Current.IsDay, 1) != 0, Wind: f(v.Current.Wind, 0), WindDir: int(f(v.Current.WindDir, 0)),
		Min: math.NaN(), Max: math.NaN(), AQI: -1}
	if len(v.Daily.Max) > 0 && len(v.Daily.Min) > 0 {
		w.Min, w.Max = f(v.Daily.Min[0], math.NaN()), f(v.Daily.Max[0], math.NaN())
	}
	h := v.Hourly
	for i, t := range h.Time {
		ms := t * 1000
		if ms+3600000 <= now || i >= len(h.Temp) || h.Temp[i] == nil { // od bieżącej godziny
			continue
		}
		w.Hours = append(w.Hours, weatherHour{At: ms, Temp: *h.Temp[i], Rain: int(at(h.Rain, i)), Code: int(at(h.Code, i)), Day: i >= len(h.IsDay) || at(h.IsDay, i) != 0})
		if len(w.Hours) == wxHours {
			break
		}
	}
	// kolejne dni: daty liczone w strefie czasowej miasta, nie komputera
	d := v.Daily
	for i, t := range d.Time {
		if i >= len(d.Max) || i >= len(d.Min) || d.Max[i] == nil || d.Min[i] == nil {
			continue
		}
		w.Days = append(w.Days, weatherDay{Date: time.Unix(t+v.Offset, 0).UTC(), Max: *d.Max[i], Min: *d.Min[i], Rain: int(at(d.Rain, i)), Code: int(at(d.Code, i))})
		if len(w.Days) == wxDays {
			break
		}
	}
	// jakość powietrza to dodatek: bez niej pogoda i tak się pokazuje
	var aq struct {
		Current struct {
			AQI *float64 `json:"european_aqi"`
		} `json:"current"`
	}
	if wc.getJSON(wc.air+"?"+ll.Encode()+"&current=european_aqi", &aq) == nil && aq.Current.AQI != nil {
		w.AQI = int(*aq.Current.AQI + .5)
	}
	return w, nil
}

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
func wxColor(ic string) rgb {
	switch ic {
	case "sun", "cloudsun":
		return orange
	case "rain", "storm":
		return blue
	}
	return white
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
	if polish.Load() {
		return pl[i]
	}
	return en[i]
}

// rainNote: kiedy zacznie albo przestanie padać (prawdopodobieństwo od 50%).
func (w *weatherNow) rainNote() string {
	hh := func(i int) string { return time.UnixMilli(w.Hours[i].At).Format("15:04") }
	if len(w.Hours) == 0 {
		return ""
	}
	wet := func(i int) bool { return w.Hours[i].Rain >= wxRainAt }
	if wet(0) {
		for i := 1; i < len(w.Hours); i++ {
			if !wet(i) {
				return fmt.Sprintf(tr("Precipitation until about %s."), hh(i))
			}
		}
		return tr("Precipitation for the next hours.")
	}
	for i := 1; i < len(w.Hours); i++ {
		if wet(i) {
			for j := i + 1; j < len(w.Hours); j++ {
				if !wet(j) {
					return fmt.Sprintf(tr("Precipitation likely from about %s to %s."), hh(i), hh(j))
				}
			}
			return fmt.Sprintf(tr("Precipitation likely from about %s."), hh(i))
		}
	}
	return tr("No precipitation expected in the next hours.")
}

// aqiLabel: opis i kolor europejskiego indeksu jakości powietrza.
func aqiLabel(v int) (string, rgb) {
	switch {
	case v < 0:
		return "–", gray
	case v <= 40:
		return tr("Good"), green
	case v <= 60:
		return tr("Moderate"), orange
	}
	return tr("Poor"), red
}

// --- stan na wyspie ---

func (is *island) tickWeather() {
	c := &is.cfg.Weather
	if is.key != (viewKey{vPage, pgWeather}) || c.City == "" || is.wxBusy || is.now-is.wxAsked < wxRetry {
		return
	}
	if is.wx == nil || is.now-is.wx.At > wxFresh {
		is.askWeather()
	}
}

func (is *island) askWeather() {
	c := &is.cfg.Weather
	is.wxBusy, is.wxAsked = true, is.now
	is.p.Weather(c.Lat, c.Lon)
}

func (is *island) weatherResult(w *weatherNow, err error) {
	is.wxBusy = false
	if err != nil {
		is.wxErr = true
		return
	}
	is.wx, is.wxErr = w, false
}

func (is *island) cityResult(l []city, err error) {
	is.cityBusy = false
	is.cities, is.cityErr = l, err != nil
	is.cityNone = err == nil && len(l) == 0
}

func (is *island) startCity() {
	is.cityOn, is.cities, is.cityNone, is.cityErr = true, nil, false, false
	is.cityEd = editor{kind: "city"}
	is.setFocus(true)
}

func (is *island) endCity() {
	if !is.cityOn {
		return
	}
	is.cityOn = false
	is.leftAt = is.now
	is.setFocus(false)
}

// searchCity: Enter w polu miasta.
func (is *island) searchCity() { is.findCity(is.cityEd.String()) }

// findCity: wyszukiwanie miasta z wyspy albo z okna ustawień; wyniki trafiają do is.cities.
func (is *island) findCity(q string) {
	if q = strings.TrimSpace(q); q != "" {
		is.cityBusy, is.cities, is.cityNone, is.cityErr = true, nil, false, false
		is.p.FindCity(q)
	}
}

func (is *island) clickWeather(id string, arg int) {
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
			is.cfg.Weather = weatherCfg{City: c.Name, Region: c.Region, Lat: c.Lat, Lon: c.Lon}
			is.wx, is.cities = nil, nil
			is.endCity()
			is.askWeather()
			is.p.Save()
		}
	case "wxrefresh":
		if !is.wxBusy && is.cfg.Weather.City != "" {
			is.askWeather()
		}
	case "wxview": // prognoza: 0 godziny, 1 dni
		is.cfg.Weather.Days = arg == 1
		is.p.Save()
	}
}

func (is *island) weatherPageH() float32 { return 232 + 50 }

func (is *island) pageWeather(c *canvas) {
	cfg, w := &is.cfg.Weather, is.wx
	// miasto: kliknięcie otwiera pole wyszukiwania
	name := cfg.City
	if name == "" {
		name = tr("Choose a city")
	}
	if !is.cityOn {
		ba := float32(0)
		tw := measure(name, 14, semi)
		if is.zone(14, 14, tw+52, 28, "wxcity", 0) {
			ba = .08
		}
		c.rect(14, 14, tw+52, 28, 14, white, ba)
		c.icon("nav", 30, 28, 13, white, .85)
		c.text(42, 33, name, 14, semi, 0, white, 1)
		c.icon("down", 50+tw, 28, 12, white, .6)
	} else {
		is.cityField(c)
	}
	c.rect(wxLeft+12, 18, 1, 190, 0, white, .12)
	if is.cityOn || cfg.City == "" {
		is.cityList(c)
		if cfg.City == "" {
			c.text(22, 80, tr("Type a city to see its weather."), 13, reg, 0, gray, 1)
			return
		}
	}
	if w == nil {
		msg := tr("Loading the weather…")
		if is.wxErr {
			msg = tr("Couldn't load the weather. Check your internet connection.")
		}
		for i, l := range wrap(msg, 13, reg, wxLeft-40, 3) {
			c.text(22, 80+float32(i)*18, l, 13, reg, 0, gray, 1)
		}
		return
	}
	// teraz
	x := 22 + c.text(22, 100, fmtTemp(w.Temp), 52, reg, 0, white, 1)
	c.text(x+2, 78, "C", 18, reg, 0, white, .9)
	desc, ic := wxInfo(w.Code, w.Day)
	c.icon(ic, x+40, 66, 30, wxColor(ic), 1)
	c.text(x+62, 72, ellipsis(tr(desc), 15, semi, wxLeft-x-62), 15, semi, 0, white, 1)
	c.text(x+40-15, 98, fmtTemp(w.Min)+" – "+fmtTemp(w.Max), 12.5, reg, 0, gray, 1)
	for i, l := range wrap(w.rainNote(), 12.5, reg, wxLeft-36, 2) {
		c.text(22, 128+float32(i)*16, l, 12.5, reg, 0, soft, 1)
	}
	// odczuwalna, wilgotność, wiatr, powietrze
	aq, ac := aqiLabel(w.AQI)
	stats := []struct {
		k, v string
		w    float32
	}{
		{tr("Feels like"), fmtTemp(w.Feels), 72},
		{tr("Humidity"), fmt.Sprintf("%d%%", w.Humidity), 64},
		{tr("Wind") + " " + windDir(w.WindDir), fmt.Sprintf("%d km/h", int(math.Round(w.Wind))), 86},
		{tr("Air"), aq, 64},
	}
	sx := float32(22)
	for i, s := range stats {
		sw := s.w
		c.text(sx, 176, ellipsis(s.k, 11.5, reg, sw-4), 11.5, reg, 0, gray, 1)
		vx := sx
		if i == 3 && w.AQI >= 0 {
			c.circle(sx+4, 191, 3.5, ac, 1)
			vx += 11
		}
		c.text(vx, 196, ellipsis(s.v, 13, semi, sw-6), 13, semi, 0, white, 1)
		sx += sw
	}
	// zaktualizowano i odświeżanie
	up := fmt.Sprintf(tr("Updated %s · Open-Meteo"), time.UnixMilli(w.At).Format("15:04"))
	c.text(22, 222, up, 11.5, reg, 0, gray, 1)
	rx := float32(wxLeft - 8)
	a := float32(.55)
	if is.zone(rx-14, 208, 28, 22, "wxrefresh", 0) {
		a = 1
	}
	if is.wxBusy {
		a = .25
	}
	c.icon("reset", rx, 218, 14, white, a)
	if !is.cityOn {
		is.forecastTabs(c)
		if is.cfg.Weather.Days {
			is.weatherDays(c, w)
		} else {
			is.weatherChart(c, w)
		}
	}
}

// forecastTabs: nad prognozą napis i przełącznik „Godziny” / „Dni”.
func (is *island) forecastTabs(c *canvas) {
	x0, x1 := float32(wxLeft+30), float32(weatherW-18)
	opts := []string{tr("Hours"), tr("Days")}
	tw := float32(0)
	for _, o := range opts {
		tw += measure(o, 12, semi) + 24
	}
	x := x1 - tw
	c.text(x0, 30, ellipsis(tr("Forecast"), 12.5, semi, x-x0-8), 12.5, semi, 0, gray, 1)
	c.rect(x, 13, tw, 26, 13, white, .08)
	for i, o := range opts {
		ow := measure(o, 12, semi) + 24
		on := is.cfg.Weather.Days == (i == 1)
		al := float32(.6)
		if hot := is.zone(x, 13, ow, 26, "wxview", i); on {
			c.rect(x+2, 15, ow-4, 22, 11, white, .18)
			al = 1
		} else if hot {
			al = .85
		}
		c.text(x+ow/2, 30.4, o, 12, semi, .5, white, al)
		x += ow
	}
}

// weatherChart: najbliższe godziny: ikony, linia temperatury i słupki szans na opady.
func (is *island) weatherChart(c *canvas, w *weatherNow) {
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
	c.rect(x0, 48, step, 176, 8, white, .05) // teraz
	for i, h := range w.Hours {
		cx := x0 + step*(float32(i)+.5)
		_, ic := wxInfo(h.Code, h.Day)
		c.icon(ic, cx, 64, 20, wxColor(ic), 1)
		if i+1 < n { // linia do następnej godziny
			nx := x0 + step*(float32(i)+1.5)
			segs := 8
			for k := 0; k < segs; k++ {
				t := float32(k) / float32(segs)
				c.circle(cx+(nx-cx)*t, ys[i]+(ys[i+1]-ys[i])*t, 1, white, .9)
			}
		}
		c.circle(cx, ys[i], 3, white, 1)
		c.text(cx, ys[i]-9, fmtTemp(h.Temp), 12, semi, .5, white, 1)
		bhh := bh * float32(h.Rain) / 100
		if h.Rain > 0 {
			c.rect(cx-step*.32, by1-max(bhh, 2), step*.64, max(bhh, 2), 3, blue, .9)
		}
		if h.Rain >= 10 {
			c.text(cx, by1-bhh-5, fmt.Sprintf("%d%%", h.Rain), 11, reg, .5, blue, 1)
		}
		lbl := time.UnixMilli(h.At).Format("15")
		if i == 0 {
			lbl = tr("Now")
		}
		c.text(cx, 213, lbl, 11.5, reg, .5, map[bool]rgb{true: white, false: gray}[i == 0], 1)
	}
	c.rect(x0, by1, x1-x0, 1, 0, white, .12)
}

// weatherDays: kolejne dni: nazwa dnia, ikona, najwyższa i najniższa temperatura z paskiem
// zakresu (wspólna skala tygodnia) i szansa na opady.
func (is *island) weatherDays(c *canvas, w *weatherNow) {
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
	c.rect(x0, 48, step, 176, 8, white, .05) // dziś
	for i, d := range w.Days {
		cx := x0 + step*(float32(i)+.5)
		lbl := dayName(d.Date)
		if i == 0 {
			lbl = tr("Today")
		}
		c.text(cx, 66, ellipsis(lbl, 12, semi, step-4), 12, semi, .5, map[bool]rgb{true: white, false: gray}[i == 0], 1)
		_, ic := wxInfo(d.Code, true)
		c.icon(ic, cx, 88, 20, wxColor(ic), 1)
		c.text(cx, 117, fmtTemp(d.Max), 12.5, semi, .5, white, 1)
		top, bot := y(d.Max), y(d.Min)
		if bot-top < 6 {
			m := (top + bot) / 2
			top, bot = m-3, m+3
		}
		c.rect(cx-3, ry0, 6, ry1-ry0, 3, white, .1)
		c.rect(cx-3, top, 6, bot-top, 3, orange, 1)
		c.text(cx, 195, fmtTemp(d.Min), 12.5, reg, .5, gray, 1)
		if d.Rain >= 10 {
			c.text(cx, 213, fmt.Sprintf("%d%%", d.Rain), 11, reg, .5, blue, 1)
		}
	}
}

// dayName: krótka nazwa dnia tygodnia („pt.”, „Fri”).
func dayName(t time.Time) string {
	if polish.Load() {
		return weekDaysPL[t.Weekday()]
	}
	return weekDays[t.Weekday()]
}

// cityField: pole wpisywania miasta (Enter szuka, Esc zamyka).
func (is *island) cityField(c *canvas) {
	const x, y, w = 14, 12, wxLeft - 14
	is.zone(x, y, w, 32, "wxcity", 0)
	c.rect(x, y, w, 32, 16, white, .14)
	e := &is.cityEd
	if len(e.txt) == 0 {
		c.text(x+16, y+20.6, tr("City, e.g. Warsaw"), 13, reg, 0, gray, 1)
	}
	t, cx := e.visible(13, w-32)
	if e.all && t != "" {
		c.rect(x+14, y+6, measure(t, 13, reg)+4, 20, 4, blue, .6)
	}
	c.text(x+16, y+20.6, t, 13, reg, 0, white, 1)
	if !e.all && math.Mod(is.anim, 1) < .55 {
		c.rect(x+16+cx, y+7, 1.6, 18, .8, white, 1)
	}
}

// cityList: wyniki wyszukiwania w prawej kolumnie.
func (is *island) cityList(c *canvas) {
	x0, w := float32(wxLeft+30), float32(weatherW-wxLeft-48)
	y := float32(16)
	msg := ""
	switch {
	case is.cityBusy:
		msg = tr("Searching…")
	case is.cityErr:
		msg = tr("Couldn't search. Check your internet connection.")
	case is.cityNone:
		msg = tr("No city with that name.")
	case len(is.cities) == 0:
		msg = tr("Type a city and press Enter.")
	}
	if msg != "" {
		c.text(x0, y+22, msg, 13, reg, 0, gray, 1)
		return
	}
	for i, ct := range is.cities {
		ba := float32(.06)
		if is.zone(x0, y, w, 42, "wxpick", i) {
			ba = .12
		}
		c.rect(x0, y, w, 42, 12, white, ba)
		c.text(x0+14, y+19, ellipsis(ct.Name, 13.5, semi, w-28), 13.5, semi, 0, white, 1)
		c.text(x0+14, y+35, ellipsis(ct.Region, 11.5, reg, w-28), 11.5, reg, 0, gray, 1)
		y += 46
	}
}
