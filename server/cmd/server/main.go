// Command server starts the HTTP server.
package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/mbadres/open-diocese/server/internal/api"
	"github.com/mbadres/open-diocese/server/internal/appinfo"
	"github.com/mbadres/open-diocese/server/internal/docs"
	"github.com/mbadres/open-diocese/server/internal/person"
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

	addr := ":" + envOr("PORT", "8080")

	// Fail on typos instead of silently picking a default.
	docsEnabled, err := strconv.ParseBool(envOr("API_DOCS_ENABLED", "true"))
	if err != nil {
		log.Fatalf("API_DOCS_ENABLED: %v", err)
	}

	// In-memory store with sample data until the database layer exists.
	store := person.NewMemoryStore(person.SamplePersons()...)

	mux := http.NewServeMux()
	mux.Handle("/api/", api.NewRouter(api.NewServer(store), api.Options{Docs: docsEnabled}))
	if docsEnabled {
		log.Printf("API reference enabled at %s", docs.DocsPath)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // protects against slow-header (Slowloris) attacks
	}

	log.Printf("api server listening on %s", addr) // matched by .vscode/launch.json
	log.Fatal(srv.ListenAndServe())
}
