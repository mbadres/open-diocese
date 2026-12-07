// Package api contains the HTTP layer of the versioned JSON API.
// The contract lives in openapi/openapi.yaml; api.gen.go is generated from it.
package api

import (
	"encoding/json"
	"net/http"

	"github.com/mbadres/open-diocese/server/internal/docs"
	"github.com/mbadres/open-diocese/server/openapi"
)

// BasePath is the prefix of all versioned API routes.
// It must match servers[0].url in openapi/openapi.yaml; a test enforces that.
const BasePath = "/api/v1"

// SpecPath is the canonical URL of the OpenAPI document.
const SpecPath = BasePath + "/openapi.yaml"

// Options configures the router.
type Options struct {
	// Docs serves the interactive API reference page under docs.DocsPath.
	// The spec at SpecPath is served regardless, because clients depend on it.
	Docs bool
}

// NewRouter returns the HTTP handler with all API routes registered,
// plus the OpenAPI document and, if enabled, the API reference page.
func NewRouter(srv StrictServerInterface, opts Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+SpecPath, docs.ServeSpec(openapi.Spec))
	if opts.Docs {
		docs.Register(mux, openapi.Spec)
	}

	return securityHeaders(HandlerWithOptions(NewStrictHandler(srv, nil), StdHTTPServerOptions{
		BaseURL:          BasePath,
		BaseRouter:       mux,
		ErrorHandlerFunc: writeBadRequest,
	}))
}

// apiContentSecurityPolicy allows nothing: JSON responses never load resources and must
// not be framed. The reference page under docs.DocsPath replaces it with its own policy.
const apiContentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'"

// securityHeaders sets defaults for every response; handlers may override them.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", apiContentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff") // never interpret JSON as HTML/JS
		h.Set("Referrer-Policy", "no-referrer")
		// Responses contain personal data: never keep them in browser or shared caches.
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// writeBadRequest answers request-parsing errors (e.g. an invalid UUID) with a JSON error body.
func writeBadRequest(w http.ResponseWriter, _ *http.Request, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(Error{Message: err.Error()})
}
