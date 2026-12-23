// Command server starts the HTTP server.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mbadres/open-diocese/server/internal/api"
	"github.com/mbadres/open-diocese/server/internal/appinfo"
	"github.com/mbadres/open-diocese/server/internal/auth"
	"github.com/mbadres/open-diocese/server/internal/database"
	"github.com/mbadres/open-diocese/server/internal/docs"
	"github.com/mbadres/open-diocese/server/internal/person"
	"github.com/mbadres/open-diocese/server/internal/storage"
)

// envOr returns the environment variable key, or fallback if it is unset or empty.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run starts the server and returns only on failure; deferred cleanups (closing
// the database) run before main exits.
func run() error {
	info, err := appinfo.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	log.Printf("starting %s", info)

	addr := ":" + envOr("PORT", "8081")

	// Fail on typos instead of silently picking a default.
	docsEnabled, err := strconv.ParseBool(envOr("API_DOCUMENTATION_ENABLED", "true"))
	if err != nil {
		return fmt.Errorf("API_DOCUMENTATION_ENABLED: %w", err)
	}

	// Before the database, so a wrong configuration exits before any migration runs.
	verifier, err := newVerifier()
	if err != nil {
		return err
	}

	persons, users, closeDB, err := openStores(context.Background(), info.Environment)
	if err != nil {
		return err
	}
	defer closeDB()

	mux := http.NewServeMux()
	mux.Handle("/api/", api.NewRouter(api.NewServer(persons), api.Options{
		Docs:         docsEnabled,
		Authenticate: auth.Authenticate(verifier, users),
	}))
	if docsEnabled {
		log.Printf("API reference enabled at %s", docs.DocsPath)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // protects against slow-header (Slowloris) attacks
	}

	log.Printf("api server listening on %s", addr) // matched by .vscode/launch.json
	return srv.ListenAndServe()
}

// newVerifier reads the OIDC_* variables and runs discovery against the issuer. It
// fails within discoveryTimeout if the issuer is unreachable.
func newVerifier() (*auth.Verifier, error) {
	cfg, err := auth.ConfigFromEnv(os.Getenv)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), discoveryTimeout)
	defer cancel()
	verifier, err := auth.NewVerifier(ctx, cfg.IssuerURL, cfg.Audiences)
	if err != nil {
		return nil, fmt.Errorf("OIDC issuer %s: %w", cfg.IssuerURL, err)
	}
	log.Printf("accepting tokens from %s for %s", cfg.IssuerURL, strings.Join(cfg.Audiences, ", "))
	return verifier, nil
}

// discoveryTimeout bounds the OIDC discovery at startup.
const discoveryTimeout = 10 * time.Second

// openStores connects to the database configured by the DATABASE_* variables,
// applies pending migrations and, in development, inserts sample persons into an
// empty table. Both stores share one client. The password is never logged.
func openStores(ctx context.Context, environment appinfo.Environment) (*storage.Persons, *storage.Users, func() error, error) {
	cfg, err := database.ConfigFromEnv(os.Getenv)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := database.Migrate(ctx, cfg); err != nil {
		return nil, nil, nil, fmt.Errorf("database migration: %w", err)
	}
	db, err := database.Open(ctx, cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	client := database.NewClient(db, cfg.Driver)
	persons := storage.NewPersons(client)
	log.Printf("using %s", cfg)

	if environment == appinfo.Development {
		seeded, err := persons.SeedIfEmpty(ctx, person.SamplePersons())
		if err != nil {
			client.Close()
			return nil, nil, nil, err
		}
		if seeded {
			log.Printf("inserted %d sample persons (development)", len(person.SamplePersons()))
		}
	}
	return persons, storage.NewUsers(client), client.Close, nil
}
