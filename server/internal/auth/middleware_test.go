package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mbadres/open-diocese/server/internal/user"
)

// secretReason is the rejection reason of fakeVerifier; it must never reach a response.
const secretReason = "signature does not match key 42"

// fakeVerifier accepts exactly one token.
type fakeVerifier struct {
	token    string
	identity user.Identity
}

func (f fakeVerifier) Verify(_ context.Context, rawToken string) (user.Identity, error) {
	if rawToken != f.token {
		return user.Identity{}, fmt.Errorf("%w: %s", ErrInvalidToken, secretReason)
	}
	return f.identity, nil
}

// failingStore fails every Ensure.
type failingStore struct{}

func (failingStore) Ensure(context.Context, user.Identity) (user.User, error) {
	return user.User{}, errors.New("database down")
}

var testIdentity = user.Identity{Issuer: testIssuer, Subject: "user-1", Email: "anna@example.org"}

var testFakeVerifier = fakeVerifier{token: "good-token", identity: testIdentity}

// result is what serve observed.
type result struct {
	rec        *httptest.ResponseRecorder
	nextCalled bool
	user       user.User
	userFound  bool
}

// serve sends GET / with the given Authorization header (none if empty) through
// Authenticate to a handler that records the user from the context.
func serve(t *testing.T, users user.Store, authorization string) result {
	t.Helper()
	var r result
	next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.nextCalled = true
		r.user, r.userFound = user.FromContext(req.Context())
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	r.rec = httptest.NewRecorder()
	Authenticate(testFakeVerifier, users)(next).ServeHTTP(r.rec, req)
	return r
}

// assertUnauthorized checks the 401 response shared by all rejections.
func assertUnauthorized(t *testing.T, r result, wantChallenge string) {
	t.Helper()
	if r.rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", r.rec.Code)
	}
	if got := r.rec.Header().Get("WWW-Authenticate"); got != wantChallenge {
		t.Errorf("WWW-Authenticate = %q, want %q", got, wantChallenge)
	}
	if got := r.rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body struct{ Message string }
	if err := json.Unmarshal(r.rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not JSON: %v", r.rec.Body, err)
	}
	if body.Message != "authentication required" {
		t.Errorf("message = %q, want %q", body.Message, "authentication required")
	}
	if r.nextCalled {
		t.Error("next handler was called")
	}
}

func TestAuthenticateRejectsMissingOrMalformedHeader(t *testing.T) {
	for _, header := range []string{"", "Basic x", "Bearer", "Bearer ", "good-token"} {
		t.Run(fmt.Sprintf("%q", header), func(t *testing.T) {
			r := serve(t, user.NewMemoryStore(), header)
			assertUnauthorized(t, r, "Bearer")
		})
	}
}

func TestAuthenticateRejectsInvalidToken(t *testing.T) {
	r := serve(t, user.NewMemoryStore(), "Bearer bad-token")

	assertUnauthorized(t, r, `Bearer error="invalid_token"`)
	if strings.Contains(r.rec.Body.String(), secretReason) {
		t.Errorf("body %q reveals the rejection reason", r.rec.Body)
	}
}

func TestAuthenticatePutsUserIntoContext(t *testing.T) {
	users := user.NewMemoryStore()

	r := serve(t, users, "Bearer good-token")

	if r.rec.Code != http.StatusOK || !r.nextCalled {
		t.Fatalf("status = %d, next called = %v; want 200 from next", r.rec.Code, r.nextCalled)
	}
	want, err := users.Ensure(t.Context(), testIdentity)
	if err != nil {
		t.Fatal(err)
	}
	if !r.userFound || r.user != want {
		t.Errorf("user in context = %+v (found %v), want %+v", r.user, r.userFound, want)
	}
}

// The auth scheme is case-insensitive (RFC 9110, section 11.1).
func TestAuthenticateAcceptsLowercaseScheme(t *testing.T) {
	r := serve(t, user.NewMemoryStore(), "bearer good-token")

	if !r.nextCalled {
		t.Errorf("status = %d; want the request to pass", r.rec.Code)
	}
}

func TestAuthenticateStoreFailure(t *testing.T) {
	r := serve(t, failingStore{}, "Bearer good-token")

	if r.rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", r.rec.Code)
	}
	if r.nextCalled {
		t.Error("next handler was called")
	}
}
