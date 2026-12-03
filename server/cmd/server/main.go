// Command server starts the HTTP server.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/mbadres/open-diocese/server/internal/api"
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
	addr := ":" + envOr("PORT", "8080")

	// In-memory store with sample data until the database layer exists.
	store := person.NewMemoryStore(person.SamplePeople()...)

	mux := http.NewServeMux()
	mux.Handle("/api/", api.NewRouter(api.NewServer(store)))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // protects against slow-header (Slowloris) attacks
	}

	log.Printf("listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
