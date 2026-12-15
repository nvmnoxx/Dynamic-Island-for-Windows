//go:build !windows

package widget

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"wyspa/internal/weather"
)

// fakeMeteo udaje Open-Meteo: wyszukiwanie miasta, prognozę i jakość powietrza.
func fakeMeteo(t *testing.T, now int64, airOK bool) *weather.Client {
	h := now / 3600000 * 3600 // początek bieżącej godziny (s)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/geo":
			if q.Get("name") == "Nowhere" {
				fmt.Fprint(w, `{"generationtime_ms":0.1}`)
				return
			}
			fmt.Fprint(w, `{"results":[{"name":"Warszawa","latitude":52.23,"longitude":21.01,"country":"Polska","admin1":"Mazowieckie"},{"name":"Warszawa","latitude":51,"longitude":19,"country":"Polska"}]}`)
		case "/api":
			if q.Get("latitude") == "" || q.Get("timeformat") != "unixtime" {
				t.Error("zapytanie", r.URL.RawQuery)
			}
			if q.Get("forecast_days") != "7" || !strings.Contains(q.Get("daily"), "precipitation_probability_max") {
				t.Error("prognoza dzienna", r.URL.RawQuery)
			}
			// północ w Tokio (UTC+9) to jeszcze poprzedni dzień w UTC: data dnia liczona w strefie miasta
			var days []string
			for i := 0; i < 8; i++ {
				days = append(days, fmt.Sprint(time.Date(2026, 12, 8+i, 0, 0, 0, 0, time.FixedZone("JST", 9*3600)).Unix()))
			}
			var times, temps, rain, codes []string
			for i := -2; i < 14; i++ {
				times = append(times, fmt.Sprint(h+int64(i)*3600))
				temps = append(temps, fmt.Sprintf("%.1f", 12-float64(i)*.4))
				p := "10"
				switch {
				case i == 3:
					p = "null" // brak danych z modelu
				case i >= 4 && i <= 6:
					p = "80"
				}
				rain, codes = append(rain, p), append(codes, "3")
			}
			fmt.Fprintf(w, `{"current":{"temperature_2m":11.6,"apparent_temperature":10.8,"relative_humidity_2m":86,"weather_code":61,"wind_speed_10m":12.4,"wind_direction_10m":45,"is_day":1},
				"hourly":{"time":[%s],"temperature_2m":[%s],"precipitation_probability":[%s],"weather_code":[%s]},
				"daily":{"time":[%s],"temperature_2m_max":[15.2,14,null,9,8,7,6,5],"temperature_2m_min":[6.8,5,4,3,2,1,0,-1],
				"weather_code":[61,3,0,0,null,2,2,1],"precipitation_probability_max":[80,null,0,0,10,20,30,40]},"utc_offset_seconds":32400}`,
				strings.Join(times, ","), strings.Join(temps, ","), strings.Join(rain, ","), strings.Join(codes, ","), strings.Join(days, ","))
		case "/air":
			if !airOK {
				w.WriteHeader(500)
				return
			}
			fmt.Fprint(w, `{"current":{"european_aqi":32}}`)
		}
	}))
	t.Cleanup(srv.Close)
	return &weather.Client{Geo: srv.URL + "/geo", Api: srv.URL + "/api", Air: srv.URL + "/air", Web: srv.Client()}
}

func TestWeatherClient(t *testing.T) {
	now := base.UnixMilli()
	wc := fakeMeteo(t, now, true)
	l, err := wc.FindCity("Warszawa", "pl")
	if err != nil || len(l) != 2 || l[0].Region != "Mazowieckie, Polska" || l[1].Region != "Polska" {
		t.Fatal(l, err)
	}
	if l, err := wc.FindCity("Nowhere", ""); err != nil || len(l) != 0 {
		t.Fatal("brak miasta", l, err)
	}
	w, err := wc.Forecast(52.23, 21.01, now)
	if err != nil || w.Temp != 11.6 || w.Humidity != 86 || w.AQI != 32 || w.Min != 6.8 || w.Max != 15.2 || len(w.Hours) != weather.Hours {
		t.Fatal(w, err)
	}
	if w.Hours[0].At > now || now-w.Hours[0].At >= 3600000 || w.Hours[3].Rain != 0 || w.Hours[4].Rain != 80 {
		t.Fatal("od bieżącej godziny", w.Hours[:5])
	}
	// dzień bez najwyższej temperatury pominięty, najwyżej 7 dni, brakujące pola jako zero
	if d := w.Days; len(d) != weather.Days || d[0].Date.Day() != 8 || d[0].Date.Weekday() != time.Tuesday || d[0].Max != 15.2 || d[0].Rain != 80 ||
		d[1].Rain != 0 || d[2].Date.Day() != 11 || d[3].Code != 0 || d[6].Max != 5 {
		t.Fatal("dni", d)
	}
	if s := rainNote(w); !strings.Contains(s, "from about") || !strings.Contains(s, "to") {
		t.Fatal(s)
	}
	if d, ic := wxInfo(w.Code, w.Day); d != "Rain" || ic != "rain" || windDir(45) != "NE" || fmtTemp(-0.4) != "0°" || fmtTemp(math.NaN()) != "–" {
		t.Fatal(d, ic, windDir(45))
	}
	wc = fakeMeteo(t, now, false) // bez jakości powietrza pogoda i tak jest
	if w, err := wc.Forecast(1, 2, now); err != nil || w.AQI != -1 {
		t.Fatal("bez powietrza", w, err)
	}
	wc.Api = "https://127.0.0.1:1/x"
	if _, err := wc.Forecast(1, 2, now); err == nil || strings.Contains(err.Error(), "latitude") {
		t.Fatal("błąd bez adresu", err)
	}
}

// Wybór miasta na stronie pogody: pole, Enter szuka, kliknięcie wyniku pobiera pogodę.
func TestWeatherPage(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(pgWeather)
	at = run(is, at, 1)
	if is.W.v != weatherW || logCount(p, "weather") != 0 {
		t.Fatal("bez miasta nie pyta o pogodę", p.log)
	}
	at = hit(t, is, at, "wxcity", 0)
	is.Typed("Warszawa")
	is.Keydown(0x0D, false)
	if logCount(p, "city:Warszawa") != 1 || !is.cityBusy {
		t.Fatal("wyszukiwanie", p.log)
	}
	is.CityResult([]weather.City{{Name: "Warszawa", Region: "Mazowieckie, Polska", Lat: 52.23, Lon: 21.01}}, nil)
	at = run(is, at, .3)
	at = hit(t, is, at, "wxpick", 0)
	if is.Cfg.Weather.City != "Warszawa" || is.cityOn || logCount(p, "weather") != 1 {
		t.Fatal("wybór miasta", is.Cfg.Weather, p.log)
	}
	wc := fakeMeteo(t, is.Now, true)
	w, _ := wc.Forecast(52.23, 21.01, is.Now)
	is.WeatherResult(w, nil)
	at = run(is, at, 1)
	frame(is, 1.5)
	at = hit(t, is, at, "wxrefresh", 0)
	if logCount(p, "weather") != 2 {
		t.Fatal("odświeżanie", p.log)
	}
	// prognoza: godziny albo dni, zapamiętane w ustawieniach
	at = hit(t, is, at, "wxview", 1)
	if !is.Cfg.Weather.Days {
		t.Fatal("dni")
	}
	at = hit(t, is, at, "wxview", 0)
	if is.Cfg.Weather.Days || logCount(p, "weather") != 2 {
		t.Fatal("godziny", p.log)
	}
	is.WeatherResult(nil, fmt.Errorf("offline")) // błąd: zostają stare dane
	if is.wx != w || !is.wxErr {
		t.Fatal("stare dane po błędzie")
	}
	// po kwadransie dane są stare: na otwartej stronie pobiera je znowu
	is.wx.At -= wxFresh + 1
	run(is, at.Add(2*60e9), .2)
	if logCount(p, "weather") != 3 {
		t.Fatal("nieaktualne dane", p.log)
	}
}
