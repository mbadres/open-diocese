// Package auth verifies bearer access tokens (JWT) and puts the authenticated
// user into the request context.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/mbadres/open-diocese/server/internal/user"
)

// ErrInvalidToken is returned when a token fails verification.
var ErrInvalidToken = errors.New("invalid token")

// TokenVerifier verifies a raw bearer token and returns the identity it carries.
type TokenVerifier interface {
	Verify(ctx context.Context, rawToken string) (user.Identity, error)
}

// Verifier verifies JWT access tokens against an OIDC provider's keys.
type Verifier struct {
	tokens    *oidc.IDTokenVerifier
	audiences []string
}

var _ TokenVerifier = (*Verifier)(nil)

// NewVerifier runs OIDC discovery for issuerURL; it fails if the issuer is unreachable.
// A token is accepted only if its aud claim contains at least one of audiences.
func NewVerifier(ctx context.Context, issuerURL string, audiences []string) (*Verifier, error) {
	if len(audiences) == 0 {
		return nil, errors.New("no token audiences configured")
	}
	// go-oidc uses this client for discovery and for every later key download;
	// without it, it falls back to http.DefaultClient, which never times out.
	ctx = oidc.ClientContext(ctx, &http.Client{Timeout: httpTimeout})
	provider, err := oidc.NewProvider(ctx, issuerURL)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC provider: %w", err)
	}
	// go-oidc checks a single client ID; the audience check is done in Verify instead.
	tokens := provider.Verifier(&oidc.Config{SkipClientIDCheck: true})
	return newVerifier(tokens, audiences), nil
}

// httpTimeout bounds each request to the provider (discovery, key downloads).
const httpTimeout = 10 * time.Second

// newVerifier lets tests supply a verifier with static keys.
func newVerifier(tokens *oidc.IDTokenVerifier, audiences []string) *Verifier {
	return &Verifier{tokens: tokens, audiences: audiences}
}

// Verify checks signature, issuer, expiry, not-before and audience, and returns
// the identity. Every failure wraps ErrInvalidToken.
func (v *Verifier) Verify(ctx context.Context, rawToken string) (user.Identity, error) {
	token, err := v.tokens.Verify(ctx, rawToken)
	if err != nil {
		return user.Identity{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if token.Subject == "" {
		return user.Identity{}, fmt.Errorf("%w: no subject", ErrInvalidToken)
	}
	if !slices.ContainsFunc(token.Audience, v.accepts) {
		return user.Identity{}, fmt.Errorf("%w: audience %q not accepted", ErrInvalidToken, token.Audience)
	}
	// email and name are optional; access tokens often do not carry them.
	var claims struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := token.Claims(&claims); err != nil {
		return user.Identity{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return user.Identity{
		Issuer:  token.Issuer,
		Subject: token.Subject,
		Email:   claims.Email,
		Name:    claims.Name,
	}, nil
}

func (v *Verifier) accepts(audience string) bool {
	return slices.Contains(v.audiences, audience)
}
