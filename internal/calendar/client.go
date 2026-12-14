package calendar

// Pobieranie kalendarza: jeden adres https z plikiem ICS (tylko odczyt, bez logowania). Adres bywa tajny
// (np. „tajny adres” Google), więc nigdy nie trafia do komunikatów o błędach ani do dziennika.

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"wyspa/internal/httpx"
	"wyspa/internal/version"
)

// Cfg to ustawienia kalendarza zapisywane w pliku ustawień.
type Cfg struct {
	URL string `json:"adres"`
	On  bool   `json:"wlaczony"`
}

const maxBody = 8 << 20 // większy plik to na pewno nie kalendarz

// Client pobiera i czyta kalendarz.
type Client struct {
	web *http.Client
}

func NewClient() *Client {
	return &Client{web: &http.Client{Timeout: 20 * time.Second, CheckRedirect: httpx.HttpsOnly}}
}

// Normalize zamienia „webcal://” na „https://” i sprawdza, że adres jest bezpieczny.
func Normalize(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if rest, ok := strings.CutPrefix(strings.ToLower(raw), "webcal://"); ok {
		raw = "https://" + raw[len(raw)-len(rest):]
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("the calendar link must start with https://")
	}
	return raw, nil
}

// Host zwraca sam adres serwera z linku, do pokazania w ustawieniach bez tajnej części.
func Host(raw string) string {
	if n, err := Normalize(raw); err == nil {
		if u, err := url.Parse(n); err == nil {
			return u.Host
		}
	}
	return ""
}

// Fetch pobiera kalendarz i zwraca wydarzenia z okresu [from, to).
func (c *Client) Fetch(raw string, def *time.Location, from, to time.Time) ([]Event, error) {
	addr, err := Normalize(raw)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("GET", addr, nil)
	if err != nil {
		return nil, errors.New("invalid calendar link")
	}
	req.Header.Set("User-Agent", "Dynamic-Island-for-Windows/"+version.App+" (https://github.com/"+version.Repo+")")
	req.Header.Set("Accept", "text/calendar, text/plain, */*")
	resp, err := c.web.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // błąd sieci bez adresu
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("calendar server answered " + resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBody {
		return nil, errors.New("calendar file is too large")
	}
	if !strings.Contains(string(b[:min(len(b), 4096)]), "BEGIN:VCALENDAR") {
		return nil, errors.New("this is not a calendar file")
	}
	return Parse(b, def, from, to), nil
}
