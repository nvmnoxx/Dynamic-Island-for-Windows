package windows

// Pobieranie obrazków, GIF-ów i emotek z wiadomości Discorda (tylko serwery Discorda, tylko do pamięci).
// Do dziennika trafia tylko rodzaj błędu, nigdy adres: zawiera nazwę pliku z wiadomości.

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"wyspa/internal/gfx"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

const (
	maxMediaBytes = 8 << 20
	mediaSide     = 400 // dłuższy bok obrazka po zdekodowaniu
)

var (
	mediaWeb = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if !widget.DcMediaURL(r.URL.String()) || len(via) > 4 {
			return errors.New("redirect outside Discord")
		}
		return nil
	}}
	mediaSlots = make(chan struct{}, 3) // najwyżej trzy pobierania naraz
)

// FetchMedia pobiera obrazek w tle i oddaje go wyspie.
func (a *app) FetchMedia(u string) {
	go func() {
		p, err := fetchMedia(u)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err // bez adresu
			}
			winapi.Logf("discord media: %v", err)
		}
		a.post(func(is *widget.Island) { is.MediaDone(u, p, err) })
	}()
}

func fetchMedia(u string) (*gfx.Picture, error) {
	if !widget.DcMediaURL(u) {
		return nil, errors.New("not a Discord address")
	}
	mediaSlots <- struct{}{}
	defer func() { <-mediaSlots }()
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/png, image/gif, image/jpeg")
	resp, err := mediaWeb.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("server answered " + resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxMediaBytes {
		return nil, errors.New("image too large")
	}
	return gfx.DecodePicture(b, mediaSide)
}
