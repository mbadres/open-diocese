// Package pages serves the server-rendered HTML pages (templ).
// Handlers read data through PersonsService and never touch the server's domain layer.
package pages

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/web-client/internal/appinfo"
)

// Register adds the HTML pages to mux, plus a catch-all that answers every
// unmatched request with the 404 page. info (name, version, environment) is shown
// in every page; templates read it from the context via app(ctx).
func Register(mux *http.ServeMux, info appinfo.Info, persons PersonsService) {
	h := &handler{info: info, persons: persons}

	// {$} matches only "/" itself; without it, "/" would catch every unknown path.
	mux.HandleFunc("GET /{$}", h.home)
	mux.HandleFunc("GET /persons", h.listPersons)
	mux.HandleFunc("GET /persons/{id}", h.getPerson)

	// Least specific pattern: only requests no other route matches end up here
	// (including wrong methods on known paths, which also get the 404 page).
	mux.HandleFunc("/", h.notFound)
}

type handler struct {
	info    appinfo.Info
	persons PersonsService
}

func (h *handler) home(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, HomePage())
}

func (h *handler) listPersons(w http.ResponseWriter, r *http.Request) {
	list, err := h.persons.List(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, PersonsPage(list))
}

func (h *handler) getPerson(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.notFound(w, r)
		return
	}
	p, err := h.persons.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, PersonPage(p))
}

// notFound answers with the 404 page.
func (h *handler) notFound(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusNotFound, ErrorPage(http.StatusNotFound,
		"Page not found", "The page you are looking for does not exist or has been moved."))
}

// serverError logs the cause and answers with the 500 page, without leaking internals.
func (h *handler) serverError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	h.render(w, r, http.StatusInternalServerError, ErrorPage(http.StatusInternalServerError,
		"Something went wrong", "The page could not be loaded. Please try again later."))
}

// render writes c as an HTML response with the given status. The page is rendered
// into a buffer first, so a failing template yields a clean 500 instead of a
// half-written page with status 200.
func (h *handler) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	ctx := context.WithValue(r.Context(), appKey{}, h.info)
	var buf bytes.Buffer
	if err := c.Render(ctx, &buf); err != nil {
		log.Printf("render %s: %v", r.URL.Path, err)
		// Plain text on purpose: rendering the error page could fail the same way.
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = buf.WriteTo(w)
	}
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
