package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mbadres/open-diocese/server/internal/person"
	"github.com/mbadres/open-diocese/server/openapi"
)

const knownID = "6f1c2a9e-3b4d-4c1a-9e2f-1a2b3c4d5e01"

func newTestRouter(opts Options) http.Handler {
	return NewRouter(NewServer(person.NewMemoryStore(person.SamplePersons()...)), opts)
}

// do sends a request to a router with all optional features enabled.
func do(t *testing.T, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	return doWith(t, Options{Docs: true}, method, path)
}

func doWith(t *testing.T, opts Options, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	newTestRouter(opts).ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return v
}

func TestGetPing(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/ping")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := decode[Pong](t, rec); got.Status != "ok" {
		t.Errorf("status field = %q, want ok", got.Status)
	}
}

func TestGetPingRejectsPost(t *testing.T) {
	rec := do(t, http.MethodPost, "/api/v1/ping")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestGetPersons(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/persons")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	got := decode[[]Person](t, rec)
	if len(got) != len(person.SamplePersons()) {
		t.Fatalf("len = %d, want %d", len(got), len(person.SamplePersons()))
	}
}

func TestGetPersonsByID(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/persons/"+knownID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	got := decode[Person](t, rec)
	if got.ID.String() != knownID || got.GivenName != "Max" {
		t.Errorf("got %+v, want id %s with given name Max", got, knownID)
	}
}

func TestGetPersonsByIDNotFound(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/persons/00000000-0000-4000-8000-000000000000")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	decode[Error](t, rec)
}

func TestServesSpec(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/openapi.yaml")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.HasPrefix(rec.Body.String(), "openapi:") {
		t.Errorf("body does not look like an OpenAPI document")
	}
}

// The reference page loads the spec relatively, so it must also be served next to it.
func TestServesSpecNextToDocsPage(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/docs/openapi.yaml")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.HasPrefix(rec.Body.String(), "openapi:") {
		t.Errorf("body does not look like an OpenAPI document")
	}
}

// BasePath is defined in Go and in openapi.yaml; this keeps the two in sync.
func TestBasePathMatchesSpec(t *testing.T) {
	want := "servers:\n  - url: " + BasePath + "\n"
	if !strings.Contains(string(openapi.Spec), want) {
		t.Errorf("openapi.yaml servers[0].url does not match BasePath %q", BasePath)
	}
}

func TestServesDocsPage(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/docs/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("missing Content-Security-Policy header")
	}
}

func TestDocsDisabled(t *testing.T) {
	off := Options{Docs: false}
	for _, path := range []string{"/api/docs/", "/api/docs/openapi.yaml"} {
		if rec := doWith(t, off, http.MethodGet, path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want %d", path, rec.Code, http.StatusNotFound)
		}
	}
	// The spec stays available: clients generate code from it.
	if rec := doWith(t, off, http.MethodGet, "/api/v1/openapi.yaml"); rec.Code != http.StatusOK {
		t.Errorf("GET /api/v1/openapi.yaml: status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestGetPersonsByIDInvalidID(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/persons/not-a-uuid")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	decode[Error](t, rec)
}

func TestSecurityHeaders(t *testing.T) {
	for _, path := range []string{"/api/v1/ping", "/api/v1/persons", "/api/v1/persons/not-a-uuid", "/api/v1/nope", "/api/v1/openapi.yaml"} {
		rec := do(t, http.MethodGet, path)
		for name, want := range map[string]string{
			"Content-Security-Policy": apiContentSecurityPolicy,
			"X-Content-Type-Options":  "nosniff",
			"Referrer-Policy":         "no-referrer",
			"Cache-Control":           "no-store",
		} {
			if got := rec.Header().Get(name); got != want {
				t.Errorf("GET %s: %s = %q, want %q", path, name, got, want)
			}
		}
	}
}

// The reference page needs its own, less strict policy (it runs Scalar).
func TestDocsPageKeepsOwnPolicy(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/docs/")
	if got := rec.Header().Get("Content-Security-Policy"); got == apiContentSecurityPolicy || !strings.Contains(got, "script-src 'self'") {
		t.Errorf("docs CSP = %q, want the docs policy", got)
	}
}
