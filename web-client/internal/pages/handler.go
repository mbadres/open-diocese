// Package pages serves the server-rendered HTML pages (templ).
// Handlers read data through PersonsService and never touch the server's domain layer.
package pages

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/web-client/internal/appinfo"
)

// Register adds the HTML pages to mux. info (name, version, environment) is shown in
// every page; templates read it from the context via app(ctx).
func Register(mux *http.ServeMux, info appinfo.Info, persons PersonsService) {
	// render writes a page with info available to the templates.
	render := func(w http.ResponseWriter, r *http.Request, c templ.Component) {
		renderPage(w, r.WithContext(context.WithValue(r.Context(), appKey{}, info)), c)
	}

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

// appKey is the context key for the appinfo.Info of the running application.
type appKey struct{}

// app returns the application info for templates. Outside a request rendered by
// Register (e.g. a component rendered on its own) it falls back to the default name.
func app(ctx context.Context) appinfo.Info {
	if info, ok := ctx.Value(appKey{}).(appinfo.Info); ok {
		return info
	}
	return appinfo.Info{Name: appinfo.DefaultName}
}

// renderPage writes a component as an HTML response.
func renderPage(w http.ResponseWriter, r *http.Request, c templ.Component) {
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
