package backend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/web-client/internal/apiclient"
	"github.com/mbadres/open-diocese/web-client/internal/pages"
)

var (
	anna   = uuid.MustParse("6f1c2b0e-8d4a-4c3e-9b7a-1f2e3d4c5b6a")
	broken = uuid.MustParse("00000000-0000-0000-0000-000000000500") // makes the fake API fail
)

// fakeAPI answers like the real server would, without needing it to run.
func fakeAPI(t *testing.T) *Persons {
	t.Helper()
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
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client, err := apiclient.NewClientWithResponses(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return NewPersons(client)
}

func TestList(t *testing.T) {
	got, err := fakeAPI(t).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := pages.Person{ID: anna, GivenName: "Anna", FamilyName: "Gerges"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want [%+v]", got, want)
	}
}

func TestGet(t *testing.T) {
	got, err := fakeAPI(t).Get(context.Background(), anna)
	if err != nil {
		t.Fatal(err)
	}
	if got.GivenName != "Anna" {
		t.Fatalf("got %+v", got)
	}
}

func TestGetNotFound(t *testing.T) {
	_, err := fakeAPI(t).Get(context.Background(), uuid.New())
	if !errors.Is(err, pages.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestGetServerError(t *testing.T) {
	_, err := fakeAPI(t).Get(context.Background(), broken)
	if err == nil || errors.Is(err, pages.ErrNotFound) {
		t.Fatalf("got %v, want an unexpected-status error", err)
	}
}
