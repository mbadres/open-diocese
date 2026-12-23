package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
)

// webClient is a web-client under test: the Authenticator on a real HTTP server,
// a browser-like client with a cookie jar that does not follow redirects, and
// the fake provider.
type webClient struct {
	t        *testing.T
	url      string
	browser  *http.Client
	provider *fakeProvider
	sessions *scs.SessionManager

	mu     sync.Mutex
	errors []recordedError // what the Authenticator passed to onError
}

type recordedError struct {
	status int
	err    error
}

// sessionPath is a test-only route that shows what the session holds.
const sessionPath = "/test/session"

func newWebClient(t *testing.T) *webClient {
	t.Helper()
	c := &webClient{t: t, provider: newFakeProvider(t)}

	// The server must exist before the config, because the callback URL
	// contains its address; the handler is set afterwards.
	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c.url = srv.URL

	cfg := c.provider.config(t, srv.URL)
	c.sessions = NewSessionManager(cfg)
	a := New(cfg, c.sessions, &http.Client{Timeout: 5 * time.Second}, c.onError)

	mux := http.NewServeMux()
	a.Register(mux)
	mux.HandleFunc("GET "+sessionPath, c.showSession)
	mux.HandleFunc("GET /test/viewer", func(w http.ResponseWriter, r *http.Request) {
		name, signedIn := a.Viewer(r)
		fmt.Fprintf(w, "%s %v", name, signedIn)
	})
	// A protected page that shows the access token it would send to the API.
	mux.Handle("GET /persons", a.RequireLogin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := AccessToken(r.Context())
		_, _ = io.WriteString(w, token)
	})))
	// Same order as in main.
	handler = http.NewCrossOriginProtection().Handler(c.sessions.LoadAndSave(mux))

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c.browser = &http.Client{
		Jar:           jar,
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c
}

func (c *webClient) onError(w http.ResponseWriter, _ *http.Request, status int, err error) {
	c.mu.Lock()
	c.errors = append(c.errors, recordedError{status, err})
	c.mu.Unlock()
	w.WriteHeader(status)
}

// lastError returns the last status passed to onError, or 0.
func (c *webClient) lastError() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.errors) == 0 {
		return 0
	}
	return c.errors[len(c.errors)-1].status
}

// session is what showSession reports.
type session struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	IDToken      string    `json:"id_token"`
	Expiry       time.Time `json:"expiry"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	LoginState   string    `json:"login_state"`
	LoginNonce   string    `json:"login_nonce"`
	LoginVerify  string    `json:"login_verifier"`
	LoginReturn  string    `json:"login_return"`
}

func (c *webClient) showSession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := session{
		AccessToken:  c.sessions.GetString(ctx, "access_token"),
		RefreshToken: c.sessions.GetString(ctx, "refresh_token"),
		IDToken:      c.sessions.GetString(ctx, "id_token"),
		Expiry:       time.Unix(c.sessions.GetInt64(ctx, "expiry"), 0),
		Name:         c.sessions.GetString(ctx, "name"),
		Email:        c.sessions.GetString(ctx, "email"),
		LoginState:   c.sessions.GetString(ctx, "login_state"),
		LoginNonce:   c.sessions.GetString(ctx, "login_nonce"),
		LoginVerify:  c.sessions.GetString(ctx, "login_verifier"),
		LoginReturn:  c.sessions.GetString(ctx, "login_return"),
	}
	_ = json.NewEncoder(w).Encode(s)
}

// get sends a GET with the browser's cookies and returns the response.
func (c *webClient) get(rawURL string) *http.Response {
	c.t.Helper()
	resp, err := c.browser.Get(rawURL)
	if err != nil {
		c.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

// session returns the current session contents.
func (c *webClient) session() session {
	c.t.Helper()
	resp, err := c.browser.Get(c.url + sessionPath)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var s session
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		c.t.Fatal(err)
	}
	return s
}

// sessionCookie returns the value of the session cookie in the browser's jar.
func (c *webClient) sessionCookie() string {
	c.t.Helper()
	u, _ := url.Parse(c.url)
	for _, k := range c.browser.Jar.Cookies(u) {
		if k.Name == "session" {
			return k.Value
		}
	}
	return ""
}

// login requests /login with the given return path and returns the redirect to
// the provider's authorization endpoint.
func (c *webClient) login(returnPath string) *url.URL {
	c.t.Helper()
	resp := c.get(c.url + "/login?return=" + url.QueryEscape(returnPath))
	if resp.StatusCode != http.StatusSeeOther {
		c.t.Fatalf("/login: status = %d, want 303", resp.StatusCode)
	}
	loc, err := resp.Location()
	if err != nil {
		c.t.Fatal(err)
	}
	return loc
}

// authorize follows the redirect to the provider, which signs the user in at once,
// and returns the callback URL it redirects back to.
func (c *webClient) authorize(authURL *url.URL) *url.URL {
	c.t.Helper()
	resp := c.get(authURL.String())
	if resp.StatusCode != http.StatusSeeOther {
		c.t.Fatalf("authorize: status = %d, want 303", resp.StatusCode)
	}
	loc, err := resp.Location()
	if err != nil {
		c.t.Fatal(err)
	}
	return loc
}

// assertNotSignedIn checks that the session holds no tokens.
func (c *webClient) assertNotSignedIn() {
	c.t.Helper()
	if s := c.session(); s.AccessToken != "" || s.RefreshToken != "" || s.IDToken != "" {
		c.t.Errorf("session holds tokens: %+v", s)
	}
}

func TestLoginRedirectsToProvider(t *testing.T) {
	c := newWebClient(t)

	loc := c.login("/persons")

	if got, want := loc.Scheme+"://"+loc.Host+loc.Path, c.provider.URL+"/authorize"; got != want {
		t.Errorf("redirect to %s, want %s", got, want)
	}
	q := loc.Query()
	for name, want := range map[string]string{
		"response_type":         "code",
		"client_id":             testClientID,
		"redirect_uri":          c.url + "/auth/callback",
		"scope":                 "openid profile email offline_access",
		"code_challenge_method": "S256",
	} {
		if got := q.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"state", "nonce", "code_challenge"} {
		if q.Get(name) == "" {
			t.Errorf("%s is missing", name)
		}
	}
	// The verifier stays in the session; only its hash goes to the provider.
	if s := c.session(); s.LoginVerify == "" || s256(s.LoginVerify) != q.Get("code_challenge") {
		t.Error("code_challenge is not the S256 hash of the stored verifier")
	}
}

func TestLoginStateAndNonceAreRandom(t *testing.T) {
	c := newWebClient(t)
	first, second := c.login("/").Query(), c.login("/").Query()
	for _, name := range []string{"state", "nonce", "code_challenge"} {
		if first.Get(name) == second.Get(name) {
			t.Errorf("%s repeats: %q", name, first.Get(name))
		}
	}
}

func TestSignIn(t *testing.T) {
	c := newWebClient(t)
	callback := c.authorize(c.login("/persons"))
	before := c.sessionCookie()

	resp := c.get(callback.String())

	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("callback: status = %d, want 303 (onError status %d)", resp.StatusCode, c.lastError())
	}
	if got := resp.Header.Get("Location"); got != "/persons" {
		t.Errorf("redirect to %q, want /persons", got)
	}

	s := c.session()
	if s.AccessToken == "" || s.RefreshToken == "" || s.IDToken == "" {
		t.Errorf("tokens missing in session: %+v", s)
	}
	if s.Expiry.Before(time.Now()) {
		t.Errorf("expiry = %v, want in the future", s.Expiry)
	}
	if s.Name != testName || s.Email != testEmail {
		t.Errorf("name, email = %q, %q; want %q, %q", s.Name, s.Email, testName, testEmail)
	}
	if s.LoginState != "" || s.LoginNonce != "" || s.LoginVerify != "" || s.LoginReturn != "" {
		t.Errorf("login_* keys left in session: %+v", s)
	}

	// The session ID is renewed on sign-in, so a session ID planted before
	// sign-in is worthless (session fixation).
	if after := c.sessionCookie(); after == "" || after == before {
		t.Errorf("session cookie not renewed: before %q, after %q", before, after)
	}
	var cookie *http.Cookie
	for _, k := range resp.Cookies() {
		if k.Name == "session" {
			cookie = k
		}
	}
	if cookie == nil {
		t.Fatal("callback sets no session cookie")
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie HttpOnly=%v SameSite=%v Path=%q; want true, Lax, /", cookie.HttpOnly, cookie.SameSite, cookie.Path)
	}
	if cookie.Secure {
		t.Error("cookie is Secure on http; the browser would not send it back")
	}
}

func TestSignInIgnoresUnsafeReturn(t *testing.T) {
	for _, ret := range []string{"//evil.example", `/\evil.example`, "https://evil.example/", ""} {
		t.Run(ret, func(t *testing.T) {
			c := newWebClient(t)
			resp := c.get(c.authorize(c.login(ret)).String())
			if resp.StatusCode != http.StatusSeeOther {
				t.Fatalf("callback: status = %d, want 303", resp.StatusCode)
			}
			if got := resp.Header.Get("Location"); got != "/" {
				t.Errorf("redirect to %q, want /", got)
			}
		})
	}
}

func TestCallbackRejects(t *testing.T) {
	tests := []struct {
		name     string
		callback func(c *webClient) string // returns the callback URL to request
	}{
		{"wrong state", func(c *webClient) string {
			u := c.authorize(c.login("/persons"))
			q := u.Query()
			q.Set("state", "wrong")
			u.RawQuery = q.Encode()
			return u.String()
		}},
		{"wrong nonce", func(c *webClient) string {
			c.provider.setIDTokenNonce("other")
			return c.authorize(c.login("/persons")).String()
		}},
		{"provider error", func(c *webClient) string {
			state := c.login("/persons").Query().Get("state")
			return c.url + "/auth/callback?error=access_denied&state=" + url.QueryEscape(state)
		}},
		{"no prior login", func(c *webClient) string {
			return c.url + "/auth/callback?code=code-1&state=some-state"
		}},
		{"no code", func(c *webClient) string {
			state := c.login("/persons").Query().Get("state")
			return c.url + "/auth/callback?state=" + url.QueryEscape(state)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newWebClient(t)

			resp := c.get(tt.callback(c))

			if resp.StatusCode != http.StatusBadRequest || c.lastError() != http.StatusBadRequest {
				t.Errorf("status = %d, onError status = %d; want 400 for both", resp.StatusCode, c.lastError())
			}
			c.assertNotSignedIn()
		})
	}
}

// A state is valid once: replaying a callback after sign-in must fail.
func TestCallbackReplay(t *testing.T) {
	c := newWebClient(t)
	callback := c.authorize(c.login("/persons")).String()
	if resp := c.get(callback); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("first callback: status = %d, want 303", resp.StatusCode)
	}

	if resp := c.get(callback); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("replayed callback: status = %d, want 400", resp.StatusCode)
	}
}

func TestLoginWhileProviderDown(t *testing.T) {
	c := newWebClient(t)
	c.provider.setDown(true)

	resp := c.get(c.url + "/login")
	if resp.StatusCode != http.StatusInternalServerError || c.lastError() != http.StatusInternalServerError {
		t.Fatalf("provider down: status = %d, onError status = %d; want 500", resp.StatusCode, c.lastError())
	}

	// Discovery is retried on the next request; no restart is needed.
	c.provider.setDown(false)
	if loc := c.login("/"); !strings.HasPrefix(loc.String(), c.provider.URL+"/authorize") {
		t.Errorf("provider back up: redirect to %s, want the authorization endpoint", loc)
	}
}

// The provider can also fail between /login and the callback: that is a server
// error, not a rejected sign-in.
func TestCallbackWhileProviderDown(t *testing.T) {
	c := newWebClient(t)
	callback := c.authorize(c.login("/persons")).String()
	c.provider.setDown(true)

	resp := c.get(callback)

	if resp.StatusCode != http.StatusInternalServerError || c.lastError() != http.StatusInternalServerError {
		t.Errorf("status = %d, onError status = %d; want 500 for both", resp.StatusCode, c.lastError())
	}
	c.assertNotSignedIn()
}

func TestNewSessionManager(t *testing.T) {
	for _, tt := range []struct {
		baseURL    string
		wantSecure bool
	}{
		{"http://web-client.example.org:9000", false},
		{"https://web-client.example.org", true},
	} {
		base, _ := url.Parse(tt.baseURL)
		s := NewSessionManager(Config{BaseURL: base})
		k := s.Cookie
		if k.Name != "session" || k.Path != "/" || !k.HttpOnly || k.SameSite != http.SameSiteLaxMode {
			t.Errorf("%s: cookie %+v; want session, /, HttpOnly, Lax", tt.baseURL, k)
		}
		if k.Secure != tt.wantSecure {
			t.Errorf("%s: Secure = %v, want %v", tt.baseURL, k.Secure, tt.wantSecure)
		}
		if s.IdleTimeout != 2*time.Hour || s.Lifetime != 12*time.Hour {
			t.Errorf("%s: IdleTimeout %v, Lifetime %v; want 2h, 12h", tt.baseURL, s.IdleTimeout, s.Lifetime)
		}
	}
}
