package httpx

import (
	"errors"
	"net/http"
)

func HttpsOnly(r *http.Request, via []*http.Request) error {
	if r.URL.Scheme != "https" || len(via) > 8 {
		return errors.New("redirect to " + r.URL.Scheme)
	}
	return nil
}
