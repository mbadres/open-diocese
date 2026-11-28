// Package api contains the HTTP layer of the versioned JSON API.
// The contract lives in api/openapi.yaml; api.gen.go is generated from it.
package api

import (
	"encoding/json"
	"net/http"

	apispec "github.com/mbadres/open-diocese/server/api"
	"github.com/mbadres/open-diocese/server/internal/docs"
)

// BasePath is the prefix of all versioned API routes.
const BasePath = "/api/v1"

// NewRouter returns the HTTP handler with all API routes registered,
// plus the OpenAPI document and the API reference page.
func NewRouter(srv StrictServerInterface) http.Handler {
	mux := http.NewServeMux()
	docs.Register(mux, apispec.OpenAPI)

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
