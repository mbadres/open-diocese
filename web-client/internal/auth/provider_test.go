package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// The client the fake provider knows, and the user who signs in.
const (
	testClientID = "client-1"
	testSubject  = "user-1"
	testName     = "Anna Beispiel"
	testEmail    = "anna@example.org"
	testKeyID    = "test-key"
)

// fakeProvider is a minimal OIDC provider for tests: discovery, JWKS, an
// authorization endpoint that signs the user in at once, a token endpoint
// (authorization code with PKCE, refresh with rotation) and an end-session endpoint.
// Shared by the tests of sign-in, refresh and logout.
type fakeProvider struct {
	*httptest.Server
	key *rsa.PrivateKey

	mu           sync.Mutex
	down         bool                // every endpoint answers 503
	refreshFails bool                // the refresh grant answers invalid_grant
	nonce        *string             // if set, the ID token carries this nonce instead
	accessTTL    time.Duration       // lifetime of issued access tokens; 0 omits expires_in
	noEndSession bool                // discovery lists no end_session_endpoint
	noRefresh    bool                // issue no refresh tokens
	refreshes    int                 // refresh requests received
	codes        map[string]codeInfo // issued, not yet redeemed codes
	refreshToken string              // the only refresh token that is valid
	issued       int                 // counter for unique token values
	lastAuth     url.Values          // query of the last authorization request
	lastLogout   url.Values          // query of the last end-session request
}

type codeInfo struct {
	redirectURI, challenge, nonce string
}

// newFakeProvider starts a provider; it stops when the test ends.
func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProvider{key: key, accessTTL: time.Hour, codes: map[string]codeInfo{}}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /jwks", p.jwks)
	mux.HandleFunc("GET /authorize", p.authorize)
	mux.HandleFunc("POST /token", p.token)
	mux.HandleFunc("GET /logout", p.endSession)
	p.Server = httptest.NewServer(p.unlessDown(mux))
	t.Cleanup(p.Close)
	return p
}

// config returns the web-client configuration for this provider.
func (p *fakeProvider) config(t *testing.T, baseURL string) Config {
	t.Helper()
	base, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	return Config{BaseURL: base, IssuerURL: p.URL, ClientID: testClientID, ClientSecret: testSecret}
}

// Switches for the tests.

func (p *fakeProvider) setDown(down bool)            { p.lock(func() { p.down = down }) }
func (p *fakeProvider) setRefreshFails(fails bool)   { p.lock(func() { p.refreshFails = fails }) }
func (p *fakeProvider) setIDTokenNonce(nonce string) { p.lock(func() { p.nonce = &nonce }) }
func (p *fakeProvider) setAccessTTL(d time.Duration) { p.lock(func() { p.accessTTL = d }) }

func (p *fakeProvider) setNoRefreshToken(no bool) { p.lock(func() { p.noRefresh = no }) }

func (p *fakeProvider) setNoEndSession(no bool) { p.lock(func() { p.noEndSession = no }) }

func (p *fakeProvider) refreshCount() (n int) {
	p.lock(func() { n = p.refreshes })
	return n
}

func (p *fakeProvider) lastAuthorization() (q url.Values) {
	p.lock(func() { q = p.lastAuth })
	return q
}

func (p *fakeProvider) lastEndSession() (q url.Values) {
	p.lock(func() { q = p.lastLogout })
	return q
}

func (p *fakeProvider) lock(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f()
}

func (p *fakeProvider) unlessDown(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var down bool
		p.lock(func() { down = p.down })
		if down {
			http.Error(w, "provider down", http.StatusServiceUnavailable)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (p *fakeProvider) discovery(w http.ResponseWriter, _ *http.Request) {
	doc := map[string]any{
		"issuer":                                p.URL,
		"authorization_endpoint":                p.URL + "/authorize",
		"token_endpoint":                        p.URL + "/token",
		"jwks_uri":                              p.URL + "/jwks",
		"end_session_endpoint":                  p.URL + "/logout",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	}
	p.lock(func() {
		if p.noEndSession {
			delete(doc, "end_session_endpoint")
		}
	})
	writeJSON(w, http.StatusOK, doc)
}

func (p *fakeProvider) jwks(w http.ResponseWriter, _ *http.Request) {
	pub := p.key.PublicKey
	writeJSON(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
		"kty": "RSA",
		"kid": testKeyID,
		"alg": "RS256",
		"use": "sig",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// authorize signs the user in at once (no login page) and redirects back to
// redirect_uri with a code, like a provider whose session is still alive.
func (p *fakeProvider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var code string
	p.lock(func() {
		p.lastAuth = q
		p.issued++
		code = fmt.Sprintf("code-%d", p.issued)
		p.codes[code] = codeInfo{
			redirectURI: q.Get("redirect_uri"),
			challenge:   q.Get("code_challenge"),
			nonce:       q.Get("nonce"),
		}
	})
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || q.Get("client_id") != testClientID {
		http.Error(w, "bad authorization request", http.StatusBadRequest)
		return
	}
	bq := back.Query()
	bq.Set("code", code)
	bq.Set("state", q.Get("state"))
	back.RawQuery = bq.Encode()
	http.Redirect(w, r, back.String(), http.StatusSeeOther)
}

func (p *fakeProvider) token(w http.ResponseWriter, r *http.Request) {
	if id, secret, ok := r.BasicAuth(); !ok || id != testClientID || secret != testSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		p.redeemCode(w, r)
	case "refresh_token":
		p.refresh(w, r)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
	}
}

func (p *fakeProvider) redeemCode(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	code := r.PostForm.Get("code")
	info, ok := p.codes[code]
	delete(p.codes, code) // a code is valid once
	if !ok || info.redirectURI != r.PostForm.Get("redirect_uri") ||
		s256(r.PostForm.Get("code_verifier")) != info.challenge {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	nonce := info.nonce
	if p.nonce != nil {
		nonce = *p.nonce
	}
	resp := p.issueTokens()
	resp["id_token"] = p.signIDToken(nonce)
	writeJSON(w, http.StatusOK, resp)
}

// refresh rotates the refresh token: the old one is invalid afterwards.
func (p *fakeProvider) refresh(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refreshes++
	if p.refreshFails || r.PostForm.Get("refresh_token") != p.refreshToken {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	writeJSON(w, http.StatusOK, p.issueTokens())
}

// issueTokens returns a new access and refresh token; p.mu must be held.
func (p *fakeProvider) issueTokens() map[string]any {
	p.issued++
	resp := map[string]any{
		"access_token": fmt.Sprintf("access-%d", p.issued),
		"token_type":   "Bearer",
	}
	if p.accessTTL > 0 {
		resp["expires_in"] = int(p.accessTTL.Seconds())
	}
	if !p.noRefresh {
		p.refreshToken = fmt.Sprintf("refresh-%d", p.issued)
		resp["refresh_token"] = p.refreshToken
	}
	return resp
}

func (p *fakeProvider) signIDToken(nonce string) string {
	now := time.Now()
	header := map[string]any{"alg": "RS256", "typ": "JWT", "kid": testKeyID}
	claims := map[string]any{
		"iss":   p.URL,
		"sub":   testSubject,
		"aud":   testClientID,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"nonce": nonce,
		"name":  testName,
		"email": testEmail,
	}
	signed := encodeSegment(header) + "." + encodeSegment(claims)
	hash := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(nil, p.key, crypto.SHA256, hash[:])
	if err != nil {
		panic(err) // cannot happen with a valid key
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (p *fakeProvider) endSession(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p.lock(func() { p.lastLogout = q })
	if back := q.Get("post_logout_redirect_uri"); back != "" {
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// s256 is the PKCE S256 code challenge of verifier (RFC 7636).
func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func encodeSegment(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only maps of strings and numbers are encoded
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
