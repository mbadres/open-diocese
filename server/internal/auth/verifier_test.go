package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/mbadres/open-diocese/server/internal/user"
)

const testIssuer = "https://issuer.test"

var testAudiences = []string{"web-client", "mobile-client"}

// newTestVerifier returns a Verifier that trusts only the returned key, without
// any HTTP (no discovery, no JWKS download).
func newTestVerifier(t *testing.T) (*Verifier, *rsa.PrivateKey) {
	t.Helper()
	key := newKey(t)
	keys := &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}
	tokens := oidc.NewVerifier(testIssuer, keys, &oidc.Config{SkipClientIDCheck: true})
	return newVerifier(tokens, testAudiences), key
}

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// validClaims returns the claims of a token the test verifier accepts.
func validClaims() map[string]any {
	return map[string]any{
		"iss":   testIssuer,
		"sub":   "user-1",
		"aud":   "web-client",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"email": "anna@example.org",
		"name":  "Anna Beispiel",
	}
}

func TestVerifyAcceptsValidToken(t *testing.T) {
	v, key := newTestVerifier(t)

	got, err := v.Verify(t.Context(), signToken(t, key, "RS256", validClaims()))
	if err != nil {
		t.Fatal(err)
	}
	want := user.Identity{
		Issuer:  testIssuer,
		Subject: "user-1",
		Email:   "anna@example.org",
		Name:    "Anna Beispiel",
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestVerifyAcceptsTokenWithoutEmailAndName(t *testing.T) {
	v, key := newTestVerifier(t)
	claims := validClaims()
	delete(claims, "email")
	delete(claims, "name")

	got, err := v.Verify(t.Context(), signToken(t, key, "RS256", claims))
	if err != nil {
		t.Fatal(err)
	}
	want := user.Identity{Issuer: testIssuer, Subject: "user-1"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestVerifyAcceptsAudienceList(t *testing.T) {
	v, key := newTestVerifier(t)
	claims := validClaims()
	claims["aud"] = []string{"other-app", "mobile-client"}

	if _, err := v.Verify(t.Context(), signToken(t, key, "RS256", claims)); err != nil {
		t.Fatal(err)
	}
}

func TestNewVerifierRequiresAudiences(t *testing.T) {
	// The check runs before discovery, so the unreachable issuer is never contacted.
	if _, err := NewVerifier(t.Context(), "http://127.0.0.1:0", nil); err == nil {
		t.Fatal("want an error without audiences")
	}
}

func TestVerifyRejects(t *testing.T) {
	// with returns validClaims with one claim changed.
	with := func(name string, value any) map[string]any {
		c := validClaims()
		c[name] = value
		return c
	}

	tests := []struct {
		name  string
		token func(t *testing.T, key *rsa.PrivateKey) string
	}{
		{"expired", func(t *testing.T, key *rsa.PrivateKey) string {
			return signToken(t, key, "RS256", with("exp", time.Now().Add(-time.Minute).Unix()))
		}},
		{"not yet valid", func(t *testing.T, key *rsa.PrivateKey) string {
			// go-oidc allows 5 minutes of clock skew for nbf.
			return signToken(t, key, "RS256", with("nbf", time.Now().Add(time.Hour).Unix()))
		}},
		{"wrong issuer", func(t *testing.T, key *rsa.PrivateKey) string {
			return signToken(t, key, "RS256", with("iss", "https://other-issuer.test"))
		}},
		{"no subject", func(t *testing.T, key *rsa.PrivateKey) string {
			c := validClaims()
			delete(c, "sub")
			return signToken(t, key, "RS256", c)
		}},
		{"no configured audience", func(t *testing.T, key *rsa.PrivateKey) string {
			return signToken(t, key, "RS256", with("aud", []string{"other-app", "another-app"}))
		}},
		{"signed with another key", func(t *testing.T, _ *rsa.PrivateKey) string {
			return signToken(t, newKey(t), "RS256", validClaims())
		}},
		{"alg none", func(t *testing.T, _ *rsa.PrivateKey) string {
			return signToken(t, nil, "none", validClaims())
		}},
		{"not a JWT", func(*testing.T, *rsa.PrivateKey) string {
			return "not-a-jwt"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, key := newTestVerifier(t)

			got, err := v.Verify(t.Context(), tt.token(t, key))
			if !errors.Is(err, ErrInvalidToken) {
				t.Errorf("err = %v, want ErrInvalidToken", err)
			}
			if got != (user.Identity{}) {
				t.Errorf("got identity %+v, want none", got)
			}
		})
	}
}
