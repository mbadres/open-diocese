// Package pages serves the server-rendered HTML pages (templ).
// Handlers read data through PersonsService and never touch the server's domain layer.
package pages

import (
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/google/uuid"
)

// Register adds the HTML pages to mux.
func Register(mux *http.ServeMux, persons PersonsService) {
	// {$} matches only "/" itself; without it, "/" would catch every unknown path.
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, HomePage())
	})

	mux.HandleFunc("GET /persons", func(w http.ResponseWriter, r *http.Request) {
		list, err := persons.List(r.Context())
		if err != nil {
			serverError(w, err)
			return
		}
		render(w, r, PersonsPage(list))
	})

	mux.HandleFunc("GET /persons/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		p, err := persons.Get(r.Context(), id)
		if errors.Is(err, ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		render(w, r, PersonPage(p))
	})
}

// render writes a component as an HTML response.
func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil {
		log.Printf("render %s: %v", r.URL.Path, err)
	}
}

// serverError logs the cause and answers without leaking internals.
func serverError(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}
