package httputils

import (
	"encoding/json"
	"net/http"
	e "personae-fasti/internal/pkg/errorutils"
)

type Responder interface {
	Respond(w http.ResponseWriter) error
}

type Response struct {
	Status  int
	Body    any
	Cookies []*http.Cookie
	NoStore bool
}

func (r Response) Respond(w http.ResponseWriter) error {
	for _, cookie := range r.Cookies {
		http.SetCookie(w, cookie)
	}
	if r.NoStore {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(r.Status)
	return json.NewEncoder(w).Encode(r.Body)
}

func RespondError(w http.ResponseWriter, status int, msg string) {
	e.NewApiError(status, msg).Respond(w)
}
