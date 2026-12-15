package weather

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

	"wyspa/internal/httpx"
	"wyspa/internal/version"
)

// weatherCfg: wybrane miasto (zapisywane w ustawieniach).
type Cfg struct {
	City   string  `json:"miasto"`
	Region string  `json:"region"`
	Lat    float64 `json:"szerokosc"`
	Lon    float64 `json:"dlugosc"`
	Days   bool    `json:"dni"` // prognoza na kolejne dni zamiast godzin
}

// city: wynik wyszukiwania miasta.
type City struct {
	Name, Region string
	Lat, Lon     float64
	TZ           string // strefa czasowa IANA, np. Europe/Warsaw
}

// weatherNow: pogoda teraz i prognoza na najbliższe godziny.
type Now struct {
	At          int64 // kiedy pobrano (ms)
	Temp, Feels float64
	Humidity    int
	Code        int // kod pogody WMO
	Day         bool
	Wind        float64 // km/h
	WindDir     int     // stopnie
	Min, Max    float64 // dziś
	AQI         int     // europejski indeks jakości powietrza; -1 = brak
	Sunrise     int64   // dzisiejszy wschód i zachód słońca (ms); 0 = brak
	Sunset      int64
	Offset      int64 // strefa czasowa miasta: przesunięcie od UTC w sekundach
	Hours       []Hour
	Days        []Day
}

type Hour struct {
	At   int64
	Temp float64
	Rain int // prawdopodobieństwo opadów (%)
	Code int
	Day  bool
}

// weatherDay: prognoza na jeden dzień; Date to data w strefie czasowej miasta (zapisana jako UTC).
type Day struct {
	Date     time.Time
	Max, Min float64
	Rain     int // największe prawdopodobieństwo opadów w ciągu dnia (%)
	Code     int
}

const (
	Hours        = 10 // godzin na wykresie
	Days         = 7  // dni w prognozie dziennej (z dzisiejszym)
	maxCityFound = 4
)

// --- Open-Meteo ---

type Client struct {
	Geo, Api, Air string
	Web           *http.Client
}

func NewClient() *Client {
	return &Client{Geo: "https://geocoding-api.open-meteo.com/v1/search", Api: "https://api.open-meteo.com/v1/forecast",
		Air: "https://air-quality-api.open-meteo.com/v1/air-quality", Web: &http.Client{Timeout: 15 * time.Second, CheckRedirect: httpx.HttpsOnly}}
}

// getJSON pobiera i dekoduje odpowiedź; w błędzie nie ma adresu (jest w nim nazwa miasta).
func (wc *Client) getJSON(u string, v any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Dynamic-Island-for-Windows/"+version.App+" (https://github.com/"+version.Repo+")")
	r, err := wc.Web.Do(req)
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
func (wc *Client) FindCity(name, lang string) ([]City, error) {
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
	if err := wc.getJSON(wc.Geo+"?"+q.Encode(), &v); err != nil {
		return nil, err
	}
	var out []City
	for _, r := range v.Results {
		reg := r.Admin1
		if r.Country != "" {
			if reg != "" {
				reg += ", "
			}
			reg += r.Country
		}
		out = append(out, City{Name: r.Name, Region: reg, Lat: r.Lat, Lon: r.Lon, TZ: r.Timezone})
	}
	return out, nil
}

// forecast pobiera pogodę teraz, dzisiejsze minimum i maksimum, prognozę godzinową i jakość powietrza.
func (wc *Client) Forecast(lat, lon float64, now int64) (*Now, error) {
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
			Rise []int64    `json:"sunrise"`
			Set  []int64    `json:"sunset"`
		} `json:"daily"`
		Offset int64 `json:"utc_offset_seconds"` // strefa czasowa miasta
	}
	ll := url.Values{"latitude": {fmt.Sprintf("%.4f", lat)}, "longitude": {fmt.Sprintf("%.4f", lon)}, "timezone": {"auto"}, "timeformat": {"unixtime"}}
	q := url.Values{"current": {"temperature_2m,apparent_temperature,relative_humidity_2m,weather_code,wind_speed_10m,wind_direction_10m,is_day"},
		"hourly":        {"temperature_2m,precipitation_probability,weather_code,is_day"},
		"daily":         {"temperature_2m_max,temperature_2m_min,weather_code,precipitation_probability_max,sunrise,sunset"},
		"forecast_days": {strconv.Itoa(Days)}}
	for k, x := range ll {
		q[k] = x
	}
	if err := wc.getJSON(wc.Api+"?"+q.Encode(), &v); err != nil {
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
	w := &Now{At: now, Temp: *v.Current.Temp, Feels: f(v.Current.Feels, *v.Current.Temp), Humidity: int(f(v.Current.Humidity, 0)),
		Code: int(f(v.Current.Code, 0)), Day: f(v.Current.IsDay, 1) != 0, Wind: f(v.Current.Wind, 0), WindDir: int(f(v.Current.WindDir, 0)),
		Min: math.NaN(), Max: math.NaN(), AQI: -1, Offset: v.Offset}
	if len(v.Daily.Rise) > 0 && len(v.Daily.Set) > 0 {
		w.Sunrise, w.Sunset = v.Daily.Rise[0]*1000, v.Daily.Set[0]*1000
	}
	if len(v.Daily.Max) > 0 && len(v.Daily.Min) > 0 {
		w.Min, w.Max = f(v.Daily.Min[0], math.NaN()), f(v.Daily.Max[0], math.NaN())
	}
	h := v.Hourly
	for i, t := range h.Time {
		ms := t * 1000
		if ms+3600000 <= now || i >= len(h.Temp) || h.Temp[i] == nil { // od bieżącej godziny
			continue
		}
		w.Hours = append(w.Hours, Hour{At: ms, Temp: *h.Temp[i], Rain: int(at(h.Rain, i)), Code: int(at(h.Code, i)), Day: i >= len(h.IsDay) || at(h.IsDay, i) != 0})
		if len(w.Hours) == Hours {
			break
		}
	}
	// kolejne dni: daty liczone w strefie czasowej miasta, nie komputera
	d := v.Daily
	for i, t := range d.Time {
		if i >= len(d.Max) || i >= len(d.Min) || d.Max[i] == nil || d.Min[i] == nil {
			continue
		}
		w.Days = append(w.Days, Day{Date: time.Unix(t+v.Offset, 0).UTC(), Max: *d.Max[i], Min: *d.Min[i], Rain: int(at(d.Rain, i)), Code: int(at(d.Code, i))})
		if len(w.Days) == Days {
			break
		}
	}
	// jakość powietrza to dodatek: bez niej pogoda i tak się pokazuje
	var aq struct {
		Current struct {
			AQI *float64 `json:"european_aqi"`
		} `json:"current"`
	}
	if wc.getJSON(wc.Air+"?"+ll.Encode()+"&current=european_aqi", &aq) == nil && aq.Current.AQI != nil {
		w.AQI = int(*aq.Current.AQI + .5)
	}
	return w, nil
}
