package backend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/web-client/internal/apiclient"
	"github.com/mbadres/open-diocese/web-client/internal/auth"
	"github.com/mbadres/open-diocese/web-client/internal/pages"
)

var (
	anna   = uuid.MustParse("6f1c2b0e-8d4a-4c3e-9b7a-1f2e3d4c5b6a")
	broken = uuid.MustParse("00000000-0000-0000-0000-000000000500") // makes the fake API fail
)

const testToken = "tok"

// signedIn returns a context with the access token the fake API accepts.
func signedIn(t *testing.T) context.Context {
	return auth.WithAccessToken(t.Context(), testToken)
}

// fakeAPI answers like the real server would, without needing it to run.
func fakeAPI(t *testing.T) *Persons {
	t.Helper()
	persons, _ := countingAPI(t)
	return persons
}

// countingAPI is fakeAPI plus the number of requests it received.
func countingAPI(t *testing.T) (*Persons, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /persons", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"id":"` + anna.String() + `","givenName":"Anna","familyName":"Gerges"}]`))
	})
	mux.HandleFunc("GET /persons/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.PathValue("id") {
		case anna.String():
			w.Write([]byte(`{"id":"` + anna.String() + `","givenName":"Anna","familyName":"Gerges"}`))
		case broken.String():
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"message":"not found"}`))
		}
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"authentication required"}`))
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	client, err := apiclient.NewClientWithResponses(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return NewPersons(client), &requests
}

func TestList(t *testing.T) {
	got, err := fakeAPI(t).List(signedIn(t))
	if err != nil {
		t.Fatal(err)
	}
	want := pages.Person{ID: anna, GivenName: "Anna", FamilyName: "Gerges"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want [%+v]", got, want)
	}
}

func TestGet(t *testing.T) {
	got, err := fakeAPI(t).Get(signedIn(t), anna)
	if err != nil {
		t.Fatal(err)
	}
	if got.GivenName != "Anna" {
		t.Fatalf("got %+v", got)
	}
}

func TestGetNotFound(t *testing.T) {
	_, err := fakeAPI(t).Get(signedIn(t), uuid.New())
	if !errors.Is(err, pages.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestGetServerError(t *testing.T) {
	_, err := fakeAPI(t).Get(signedIn(t), broken)
	if err == nil || errors.Is(err, pages.ErrNotFound) {
		t.Fatalf("got %v, want an unexpected-status error", err)
	}
}

// calls runs every API call of Persons with ctx and returns the errors by name.
func calls(ctx context.Context, p *Persons) map[string]error {
	_, listErr := p.List(ctx)
	_, getErr := p.Get(ctx, anna)
	return map[string]error{"List": listErr, "Get": getErr}
}

func TestWithoutToken(t *testing.T) {
	persons, requests := countingAPI(t)
	for name, err := range calls(t.Context(), persons) {
		if err == nil {
			t.Errorf("%s without a token: want an error", name)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("the API got %d requests, want 0", n)
	}
}

func TestRejectedToken(t *testing.T) {
	ctx := auth.WithAccessToken(t.Context(), "rejected-token")
	for name, err := range calls(ctx, fakeAPI(t)) {
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Errorf("%s: err = %v, want one that names status 401", name, err)
			continue
		}
		if strings.Contains(err.Error(), "rejected-token") {
			t.Errorf("%s: error %q reveals the token", name, err)
		}
	}
}
