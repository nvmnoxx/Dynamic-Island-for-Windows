package main

// Pogoda po stronie Windows: zapytania do Open-Meteo w tle. Do dziennika trafia tylko błąd, bez nazwy miasta.

import "time"

var wxClient = newWeatherClient()

func (a *app) Weather(lat, lon float64) {
	go func() {
		w, err := wxClient.forecast(lat, lon, time.Now().UnixMilli())
		if err != nil {
			logf("weather: %v", err)
		}
		a.post(func(is *island) { is.weatherResult(w, err) })
	}()
}

func (a *app) FindCity(name string) {
	lang := ""
	if polish.Load() {
		lang = "pl"
	}
	go func() {
		l, err := wxClient.findCity(name, lang)
		if err != nil {
			logf("weather: city search: %v", err)
		}
		a.post(func(is *island) { is.cityResult(l, err) })
	}()
}
