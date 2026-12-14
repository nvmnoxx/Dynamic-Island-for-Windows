package windows

// Pogoda po stronie Windows: zapytania do Open-Meteo w tle. Do dziennika trafia tylko błąd, bez nazwy miasta.

import "time"
import "wyspa/internal/widget"
import "wyspa/internal/winapi"
import "wyspa/internal/weather"

var wxClient = weather.NewClient()

func (a *app) Weather(lat, lon float64) {
	go func() {
		w, err := wxClient.Forecast(lat, lon, time.Now().UnixMilli())
		if err != nil {
			winapi.Logf("weather: %v", err)
		}
		a.post(func(is *widget.Island) { is.WeatherResult(w, err) })
	}()
}

func (a *app) FindCity(name string) {
	lang := ""
	if widget.Polish.Load() {
		lang = "pl"
	}
	go func() {
		l, err := wxClient.FindCity(name, lang)
		if err != nil {
			winapi.Logf("weather: city search: %v", err)
		}
		a.post(func(is *widget.Island) { is.CityResult(l, err) })
	}()
}
