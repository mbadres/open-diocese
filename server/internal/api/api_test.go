package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mbadres/open-diocese/server/internal/person"
)

const knownID = "6f1c2a9e-3b4d-4c1a-9e2f-1a2b3c4d5e01"

func newTestRouter() http.Handler {
	return NewRouter(NewServer(person.NewMemoryStore(person.SamplePeople()...)))
}

func do(t *testing.T, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	newTestRouter().ServeHTTP(rec, httptest.NewRequest(method, path, nil))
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

func TestPing(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/ping")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := decode[PingResponse](t, rec); got.Status != "ok" {
		t.Errorf("status field = %q, want ok", got.Status)
	}
}

func TestPingRejectsPost(t *testing.T) {
	rec := do(t, http.MethodPost, "/api/v1/ping")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestListPeople(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/people")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	got := decode[[]Person](t, rec)
	if len(got) != len(person.SamplePeople()) {
		t.Fatalf("len = %d, want %d", len(got), len(person.SamplePeople()))
	}
}

func TestGetPerson(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/people/"+knownID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	got := decode[Person](t, rec)
	if got.Id.String() != knownID || got.GivenName != "Max" {
		t.Errorf("got %+v, want id %s with given name Max", got, knownID)
	}
}

func TestGetPersonNotFound(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/people/00000000-0000-4000-8000-000000000000")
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

func TestServesDocsPage(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/docs/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("missing Content-Security-Policy header")
	}
}

func TestGetPersonInvalidID(t *testing.T) {
	rec := do(t, http.MethodGet, "/api/v1/people/not-a-uuid")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	decode[Error](t, rec)
}
