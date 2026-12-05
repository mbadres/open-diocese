// Command web-client starts the HTML frontend. It reads all data through the JSON API.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/mbadres/open-diocese/web-client/internal/apiclient"
	"github.com/mbadres/open-diocese/web-client/internal/backend"
	"github.com/mbadres/open-diocese/web-client/internal/pages"
)

// envOr returns the environment variable key, or fallback if it is unset or empty.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := ":" + envOr("PORT", "8081")
	// Must include the API's base path; the generated client does not add it.
	apiURL := envOr("API_URL", "http://localhost:8080/api/v1")

	// The default http.Client never times out, so a hanging API would hang every page.
	httpClient := &http.Client{Timeout: 10 * time.Second}
	client, err := apiclient.NewClientWithResponses(apiURL, apiclient.WithHTTPClient(httpClient))
	if err != nil {
		log.Fatalf("api client: %v", err)
	}

	mux := http.NewServeMux()
	pages.Register(mux, backend.NewPersons(client))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // protects against slow-header (Slowloris) attacks
	}

	log.Printf("listening on %s (api: %s)", addr, apiURL)
	log.Fatal(srv.ListenAndServe())
}
