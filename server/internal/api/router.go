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

	return HandlerWithOptions(NewStrictHandler(srv, nil), StdHTTPServerOptions{
		BaseURL:          BasePath,
		BaseRouter:       mux,
		ErrorHandlerFunc: writeBadRequest,
	})
}

// writeBadRequest answers request-parsing errors (e.g. an invalid UUID) with a JSON error body.
func writeBadRequest(w http.ResponseWriter, _ *http.Request, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(Error{Message: err.Error()})
}
