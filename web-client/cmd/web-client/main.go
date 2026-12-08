// Command web-client starts the HTML frontend. It reads all data through the JSON API.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/mbadres/open-diocese/web-client/assets"
	"github.com/mbadres/open-diocese/web-client/internal/apiclient"
	"github.com/mbadres/open-diocese/web-client/internal/appinfo"
	"github.com/mbadres/open-diocese/web-client/internal/backend"
	"github.com/mbadres/open-diocese/web-client/internal/pages"
	"github.com/mbadres/open-diocese/web-client/internal/security"
)

// envOr returns the environment variable key, or fallback if it is unset or empty.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	info, err := appinfo.FromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("starting %s", info)

	addr := ":" + envOr("PORT", "8081")
	// Must include the API's base path; the generated client does not add it.
	apiURL := envOr("API_URL", "http://localhost:8080/api/v1")

	// The default http.Client never times out, so a hanging API would hang every page.
	httpClient := &http.Client{Timeout: 10 * time.Second}
	client, err := apiclient.NewClientWithResponses(apiURL, apiclient.WithHTTPClient(httpClient))
	if err != nil {
		log.Fatalf("api client: %v", err)
	}

	// Development only (set by dev.sh): read CSS/JS from disk so watcher output shows up
	// without a rebuild. Unset in production, where the embedded files are served.
	if dir := os.Getenv("ASSETS_DIRECTORY"); dir != "" {
		if err := assets.UseDir(dir); err != nil {
			log.Fatalf("ASSETS_DIRECTORY: %v", err)
		}
		log.Printf("development mode: serving assets from %s", dir)
	}

	mux := http.NewServeMux()
	assets.Register(mux) // static files (CSS, JS)
	pages.Register(mux, info, backend.NewPersons(client))

	srv := &http.Server{
		Addr:              addr,
		Handler:           security.Headers(mux), // CSP etc. on every response
		ReadHeaderTimeout: 5 * time.Second,       // protects against slow-header (Slowloris) attacks
	}

	log.Printf("web-client listening on %s (api: %s)", addr, apiURL) // matched by .vscode/launch.json
	log.Fatal(srv.ListenAndServe())
}
