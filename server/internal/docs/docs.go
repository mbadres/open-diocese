// Package docs serves the OpenAPI document and an interactive API reference (Scalar).
//
// scalar.js is a vendored copy of @scalar/api-reference 1.78.1
// (dist/browser/standalone.js from cdn.jsdelivr.net,
// sha256 db9d00b7ee9259ef90554cbf8b6b0f671c9e0fe8540a33d845630fee68cbb966).
// No external resources are loaded at runtime; the Content-Security-Policy enforces that.
package docs

import (
	"embed"
	"net/http"
)

//go:embed index.html init.js scalar.js
var files embed.FS

// DocsPath is where the reference page is served. It is not versioned:
// the page always shows the spec it is given.
const DocsPath = "/api/docs/"

// specFile is the spec's file name next to the reference page.
// init.js loads it relatively, so the page needs no knowledge of the API version.
const specFile = "openapi.yaml"

// contentSecurityPolicy only allows resources from this server.
// Scalar injects its styles at runtime, hence 'unsafe-inline' for styles only.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; " +
	"font-src 'self' data:; " +
	"connect-src 'self'; " +
	"frame-ancestors 'none'"

// Register adds the reference page to mux, with the spec served next to it.
// The canonical, versioned spec URL is served by the api package, not here,
// so it stays available when the reference page is disabled.
func Register(mux *http.ServeMux, spec []byte) {
	mux.HandleFunc("GET "+DocsPath+specFile, ServeSpec(spec))

	fileServer := http.StripPrefix(DocsPath, http.FileServerFS(files))
	mux.Handle("GET "+DocsPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fileServer.ServeHTTP(w, r)
	}))
}

// ServeSpec returns a handler that answers with the raw OpenAPI document.
func ServeSpec(spec []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(spec)
	}
}
