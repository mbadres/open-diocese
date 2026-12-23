package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Session keys. Only this package reads or writes them. Values are strings and
// int64 only: scs encodes the session with gob, which knows these without
// gob.Register (time.Time inside an interface would fail to save).
const (
	// Between /login and /auth/callback.
	keyLoginState    = "login_state"
	keyLoginNonce    = "login_nonce"
	keyLoginVerifier = "login_verifier"
	keyLoginReturn   = "login_return"

	// After sign-in.
	keyAccessToken  = "access_token"
	keyRefreshToken = "refresh_token"
	keyIDToken      = "id_token"
	keyExpiry       = "expiry" // access token expiry, Unix seconds; 0 = unknown
	keyName         = "name"
	keyEmail        = "email"
)

// callbackPath is where the provider sends the user back to; it must be registered
// at the provider as BaseURL + callbackPath.
const callbackPath = "/auth/callback"

// scopes are requested at sign-in: offline_access asks for a refresh token.
var scopes = []string{oidc.ScopeOpenID, "profile", "email", oidc.ScopeOfflineAccess}

// ErrorFunc answers a failed request; err is for the log, never for the response.
type ErrorFunc func(w http.ResponseWriter, r *http.Request, status int, err error)

// Authenticator signs users in via OIDC and keeps their tokens in the session.
type Authenticator struct {
	cfg        Config
	sessions   *scs.SessionManager
	httpClient *http.Client
	onError    ErrorFunc

	mu       sync.Mutex
	provider *oidc.Provider // nil until discovery succeeded once
}

// NewSessionManager returns the session manager for the web-client: sessions in
// memory, cookie "session" (HttpOnly, SameSite=Lax, Secure when BaseURL is https),
// 2 h idle timeout and 12 h absolute lifetime.
func NewSessionManager(cfg Config) *scs.SessionManager {
	s := scs.New() // in-memory store by default
	s.IdleTimeout = 2 * time.Hour
	s.Lifetime = 12 * time.Hour
	s.Cookie.Name = "session"
	s.Cookie.Path = "/"
	s.Cookie.HttpOnly = true
	s.Cookie.SameSite = http.SameSiteLaxMode
	// Browsers drop Secure cookies on plain http, so local development needs it off.
	s.Cookie.Secure = cfg.BaseURL.Scheme == "https"
	return s
}

// New returns an Authenticator. httpClient is used for every request to the
// provider and must have a timeout. Requests to its routes must pass through
// sessions.LoadAndSave.
func New(cfg Config, sessions *scs.SessionManager, httpClient *http.Client, onError ErrorFunc) *Authenticator {
	return &Authenticator{cfg: cfg, sessions: sessions, httpClient: httpClient, onError: onError}
}

// Register adds the sign-in and sign-out routes to mux.
func (a *Authenticator) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /login", a.login)
	mux.HandleFunc("GET "+callbackPath, a.callback)
	// POST only: a link or an image on another site must not sign users out.
	mux.HandleFunc("POST /logout", a.logout)
}

// withClient makes go-oidc and x/oauth2 use a.httpClient (and its timeout).
func (a *Authenticator) withClient(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, a.httpClient)
}

// oidcProvider runs discovery on first use and caches only a success, so the
// web-client starts without the provider and recovers without a restart.
func (a *Authenticator) oidcProvider(ctx context.Context) (*oidc.Provider, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.provider != nil {
		return a.provider, nil
	}
	p, err := oidc.NewProvider(a.withClient(ctx), a.cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery %s: %w", a.cfg.IssuerURL, err)
	}
	a.provider = p
	return p, nil
}

func (a *Authenticator) oauth2Config(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     a.cfg.ClientID,
		ClientSecret: a.cfg.ClientSecret,
		Endpoint:     p.Endpoint(),
		RedirectURL:  a.cfg.BaseURL.String() + callbackPath,
		Scopes:       scopes,
	}
}

// login starts the authorization code flow with PKCE: it stores state, nonce,
// code verifier and the return path in the session and redirects to the provider.
func (a *Authenticator) login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := a.oidcProvider(ctx)
	if err != nil {
		a.onError(w, r, http.StatusInternalServerError, err)
		return
	}

	state, nonce, verifier := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	a.sessions.Put(ctx, keyLoginState, state)
	a.sessions.Put(ctx, keyLoginNonce, nonce)
	a.sessions.Put(ctx, keyLoginVerifier, verifier)
	a.sessions.Put(ctx, keyLoginReturn, safeReturnPath(r.URL.Query().Get("return")))

	authURL := a.oauth2Config(p).AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce))
	http.Redirect(w, r, authURL, http.StatusSeeOther)
}

// callback finishes the flow: it checks state, exchanges the code (with the PKCE
// verifier), verifies the ID token and its nonce, renews the session ID and stores
// the tokens.
func (a *Authenticator) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// Pop: the pending sign-in is used up by this request, whatever happens next,
	// so a callback can never be replayed.
	state := a.sessions.PopString(ctx, keyLoginState)
	nonce := a.sessions.PopString(ctx, keyLoginNonce)
	verifier := a.sessions.PopString(ctx, keyLoginVerifier)
	returnPath := a.sessions.PopString(ctx, keyLoginReturn)

	q := r.URL.Query()
	if state == "" {
		a.onError(w, r, http.StatusBadRequest, errors.New("callback without a pending sign-in"))
		return
	}
	if !equal(q.Get("state"), state) {
		a.onError(w, r, http.StatusBadRequest, errors.New("callback state does not match"))
		return
	}
	if e := q.Get("error"); e != "" {
		a.onError(w, r, http.StatusBadRequest, fmt.Errorf("provider answered %q: %s", e, q.Get("error_description")))
		return
	}
	code := q.Get("code")
	if code == "" {
		a.onError(w, r, http.StatusBadRequest, errors.New("callback without code"))
		return
	}

	p, err := a.oidcProvider(ctx)
	if err != nil {
		a.onError(w, r, http.StatusInternalServerError, err)
		return
	}
	token, err := a.oauth2Config(p).Exchange(a.withClient(ctx), code, oauth2.VerifierOption(verifier))
	if err != nil {
		// 4xx: the provider rejected the code. Otherwise it failed or was unreachable.
		status := http.StatusInternalServerError
		if rejected(err) {
			status = http.StatusBadRequest
		}
		a.onError(w, r, status, fmt.Errorf("exchange code: %w", err))
		return
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		a.onError(w, r, http.StatusInternalServerError, errors.New("token response without id_token"))
		return
	}
	idToken, err := p.Verifier(&oidc.Config{ClientID: a.cfg.ClientID}).Verify(a.withClient(ctx), rawIDToken)
	if err != nil {
		a.onError(w, r, http.StatusBadRequest, fmt.Errorf("verify ID token: %w", err))
		return
	}
	if !equal(idToken.Nonce, nonce) {
		a.onError(w, r, http.StatusBadRequest, errors.New("ID token nonce does not match"))
		return
	}
	var claims struct {
		Name              string `json:"name"`
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idToken.Claims(&claims); err != nil {
		a.onError(w, r, http.StatusBadRequest, fmt.Errorf("ID token claims: %w", err))
		return
	}

	// A new session ID on sign-in: an ID planted before sign-in becomes worthless.
	if err := a.sessions.RenewToken(ctx); err != nil {
		a.onError(w, r, http.StatusInternalServerError, fmt.Errorf("renew session: %w", err))
		return
	}
	a.storeToken(ctx, token)
	a.sessions.Put(ctx, keyIDToken, rawIDToken)
	a.sessions.Put(ctx, keyName, displayName(claims.Name, claims.Email, claims.PreferredUsername))
	a.sessions.Put(ctx, keyEmail, claims.Email)

	if returnPath == "" {
		returnPath = "/"
	}
	http.Redirect(w, r, returnPath, http.StatusSeeOther)
}

// storeToken stores the access token, its expiry and the refresh token.
func (a *Authenticator) storeToken(ctx context.Context, token *oauth2.Token) {
	var expiry int64 // expires_in is optional in OAuth 2.0
	if !token.Expiry.IsZero() {
		expiry = token.Expiry.Unix()
	}
	a.sessions.Put(ctx, keyAccessToken, token.AccessToken)
	a.sessions.Put(ctx, keyRefreshToken, token.RefreshToken)
	a.sessions.Put(ctx, keyExpiry, expiry)
}

// rejected reports whether the token endpoint refused the request (4xx), as opposed
// to a provider that failed or was unreachable.
func rejected(err error) bool {
	re, ok := errors.AsType[*oauth2.RetrieveError](err)
	return ok && re.Response.StatusCode < 500
}

// displayName returns the first non-empty value: name, email, preferred_username.
func displayName(candidates ...string) string {
	for _, c := range candidates {
		if c != "" {
			return c
		}
	}
	return ""
}

// equal compares in constant time, so the duration reveals nothing about a secret.
func equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
