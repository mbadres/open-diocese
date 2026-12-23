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

// Options configures the pages.
type Options struct {
	// RequireLogin wraps every page that shows data. It must send visitors who are
	// not signed in away (auth.Authenticator.RequireLogin does). Required: Register
	// panics without it, so a wiring mistake never leaves the pages open.
	RequireLogin func(http.Handler) http.Handler

	// Viewer tells the header who is signed in (auth.Authenticator.Viewer does).
	// Without it the header looks signed out.
	Viewer func(r *http.Request) (name string, signedIn bool)
}

// Register adds the HTML pages to mux, plus a catch-all that answers every
// unmatched request with the 404 page. info (name, version, environment) is shown
// in every page; templates read it from the context via app(ctx).
func Register(mux *http.ServeMux, info appinfo.Info, persons PersonsService, opts Options) {
	if opts.RequireLogin == nil {
		panic("pages: Options.RequireLogin is required")
	}
	h := &handler{info: info, persons: persons, viewer: opts.Viewer}

	// Pages with data: register them only through protected.
	protected := func(pattern string, page http.HandlerFunc) {
		mux.Handle(pattern, opts.RequireLogin(page))
	}
	protected("GET /persons", h.listPersons)
	protected("GET /persons/{id}", h.getPerson)

	// Public. {$} matches only "/" itself; without it, "/" would catch every unknown path.
	mux.HandleFunc("GET /{$}", h.home)

	// Least specific pattern: only requests no other route matches end up here
	// (including wrong methods on known paths, which also get the 404 page).
	mux.HandleFunc("/", h.notFound)
}

type handler struct {
	info    appinfo.Info
	persons PersonsService
	viewer  func(r *http.Request) (name string, signedIn bool) // may be nil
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

// ErrorRenderer returns a function that logs err and answers with the styled error
// page for status 400, 404 or 500; any other status gets the 500 page. Other
// packages (auth) use it so their failures look like every other error page.
// 400 is only used for failed sign-ins so far, hence its wording.
func ErrorRenderer(info appinfo.Info) func(w http.ResponseWriter, r *http.Request, status int, err error) {
	h := &handler{info: info}
	return h.errorPage
}

func (h *handler) errorPage(w http.ResponseWriter, r *http.Request, status int, err error) {
	switch status {
	case http.StatusBadRequest:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		h.render(w, r, http.StatusBadRequest, ErrorPage(http.StatusBadRequest,
			"Sign-in failed", "Signing in did not work. Please try again."))
	case http.StatusNotFound:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		h.notFound(w, r)
	default:
		h.serverError(w, r, err)
	}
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
	if h.viewer != nil {
		name, signedIn := h.viewer(r)
		ctx = context.WithValue(ctx, viewerKey{}, pageViewer{Name: name, SignedIn: signedIn})
	}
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

// pageViewer is who looks at the page; the zero value is a signed-out visitor.
type pageViewer struct {
	Name     string // may be empty
	SignedIn bool
}

// viewerKey is the context key for the pageViewer.
type viewerKey struct{}

// currentViewer returns the viewer for templates.
func currentViewer(ctx context.Context) pageViewer {
	v, _ := ctx.Value(viewerKey{}).(pageViewer)
	return v
}
