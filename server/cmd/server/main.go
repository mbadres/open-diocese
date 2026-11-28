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

func main() {
	addr := ":" + envOr("PORT", "8080")

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewRouter(api.NewServer(person.NewMemoryStore(person.SamplePeople()...))),
		ReadHeaderTimeout: 5 * time.Second, // protects against slow-header (Slowloris) attacks
	}

	log.Printf("listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}

// envOr returns the environment variable key, or fallback if it is unset or empty.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
