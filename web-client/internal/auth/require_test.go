package auth

import (
	"io"
	"net/http"
	"testing"
	"time"
)

// signIn runs the whole sign-in.
func (c *webClient) signIn() {
	c.t.Helper()
	if resp := c.get(c.authorize(c.login("/persons")).String()); resp.StatusCode != http.StatusSeeOther {
		c.t.Fatalf("sign-in: status = %d, want 303", resp.StatusCode)
	}
}

// page requests the protected page; body is the access token the page received.
func (c *webClient) page(path string) (resp *http.Response, body string) {
	c.t.Helper()
	resp, err := c.browser.Get(c.url + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return resp, string(b)
}

func (c *webClient) assertSentToLogin(resp *http.Response, want string) {
	c.t.Helper()
	if got := resp.Header.Get("Location"); resp.StatusCode != http.StatusSeeOther || got != want {
		c.t.Errorf("status = %d, Location = %q; want 303, %q", resp.StatusCode, got, want)
	}
}

func TestAccessTokenContext(t *testing.T) {
	if token, ok := AccessToken(t.Context()); ok || token != "" {
		t.Errorf("empty context: got %q, %v; want no token", token, ok)
	}

	ctx := WithAccessToken(t.Context(), "access-1")
	if token, ok := AccessToken(ctx); !ok || token != "access-1" {
		t.Errorf("got %q, %v; want access-1, true", token, ok)
	}

	// An empty token is no token: it must never be sent as "Bearer ".
	if _, ok := AccessToken(WithAccessToken(t.Context(), "")); ok {
		t.Error("empty token reported as present")
	}
}

func TestRequireLoginWithoutSession(t *testing.T) {
	c := newWebClient(t)
	resp, _ := c.page("/persons?x=1")
	c.assertSentToLogin(resp, "/login?return=%2Fpersons%3Fx%3D1")
}

func TestRequireLoginValidToken(t *testing.T) {
	for name, ttl := range map[string]time.Duration{
		"valid for an hour": time.Hour,
		"no expires_in":     0, // optional in OAuth 2.0
	} {
		t.Run(name, func(t *testing.T) {
			c := newWebClient(t)
			c.provider.setAccessTTL(ttl)
			c.signIn()

			resp, token := c.page("/persons")

			if resp.StatusCode != http.StatusOK || token == "" || token != c.session().AccessToken {
				t.Errorf("status = %d, token = %q; want 200 and the stored token", resp.StatusCode, token)
			}
			if n := c.provider.refreshCount(); n != 0 {
				t.Errorf("%d refresh requests, want 0", n)
			}
		})
	}
}

func TestRequireLoginRefreshes(t *testing.T) {
	c := newWebClient(t)
	c.provider.setAccessTTL(10 * time.Second) // within the 30 s margin
	c.signIn()
	before := c.session()
	c.provider.setAccessTTL(time.Hour)

	resp, token := c.page("/persons")

	after := c.session()
	if resp.StatusCode != http.StatusOK || token == before.AccessToken || token != after.AccessToken {
		t.Errorf("status = %d, token = %q; want 200 and the refreshed token", resp.StatusCode, token)
	}
	if after.RefreshToken == before.RefreshToken {
		t.Error("the rotated refresh token was not stored")
	}
	if !after.Expiry.After(time.Now().Add(time.Minute)) {
		t.Errorf("expiry = %v, want the new one", after.Expiry)
	}

	// The new token is good for an hour: the next page needs no refresh.
	c.page("/persons")
	if n := c.provider.refreshCount(); n != 1 {
		t.Errorf("%d refresh requests, want 1", n)
	}
}

func TestRequireLoginRefreshRejected(t *testing.T) {
	c := newWebClient(t)
	c.provider.setAccessTTL(10 * time.Second)
	c.signIn()
	c.provider.setRefreshFails(true)

	resp, _ := c.page("/persons")

	c.assertSentToLogin(resp, "/login?return=%2Fpersons")
	if s := c.session(); s.AccessToken != "" || s.Name != "" {
		t.Errorf("session not destroyed: %+v", s)
	}
}

func TestRequireLoginWithoutRefreshToken(t *testing.T) {
	c := newWebClient(t)
	c.provider.setAccessTTL(10 * time.Second)
	c.provider.setNoRefreshToken(true)
	c.signIn()

	resp, _ := c.page("/persons")
	c.assertSentToLogin(resp, "/login?return=%2Fpersons")
}

// A short outage of the provider must not sign users out.
func TestRequireLoginRefreshWhileProviderDown(t *testing.T) {
	c := newWebClient(t)
	c.provider.setAccessTTL(10 * time.Second)
	c.signIn()

	c.provider.setDown(true)
	if resp, _ := c.page("/persons"); resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("provider down: status = %d, want 500", resp.StatusCode)
	}

	c.provider.setDown(false)
	if resp, _ := c.page("/persons"); resp.StatusCode != http.StatusOK {
		t.Errorf("provider back up: status = %d, want 200", resp.StatusCode)
	}
}

func TestViewer(t *testing.T) {
	c := newWebClient(t)
	if _, got := c.page("/test/viewer"); got != " false" {
		t.Errorf("signed out: Viewer = %q, want no name, false", got)
	}
	c.signIn()
	if _, got := c.page("/test/viewer"); got != testName+" true" {
		t.Errorf("signed in: Viewer = %q, want %q", got, testName+" true")
	}
}
