package auth

import (
	"net/http"
	"testing"
)

// logout posts to /logout like the button in the header; fetchSite is the
// Sec-Fetch-Site header a browser would send.
func (c *webClient) logout(fetchSite string) *http.Response {
	c.t.Helper()
	req, err := http.NewRequest(http.MethodPost, c.url+"/logout", nil)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", fetchSite)
	resp, err := c.browser.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func (c *webClient) assertSignedOutTo(resp *http.Response, want string) {
	c.t.Helper()
	if got := resp.Header.Get("Location"); resp.StatusCode != http.StatusSeeOther || got != want {
		c.t.Errorf("logout: status = %d, Location = %q; want 303, %q", resp.StatusCode, got, want)
	}
	c.assertNotSignedIn()
	page, _ := c.page("/persons")
	c.assertSentToLogin(page, "/login?return=%2Fpersons")
}

func TestLogout(t *testing.T) {
	c := newWebClient(t)
	c.signIn()
	idToken := c.session().IDToken

	resp := c.logout("same-origin")

	loc, err := resp.Location()
	if err != nil {
		t.Fatal(err)
	}
	c.assertSignedOutTo(resp, loc.String())
	if got, want := loc.Scheme+"://"+loc.Host+loc.Path, c.provider.URL+"/logout"; got != want {
		t.Errorf("redirect to %s, want %s", got, want)
	}

	// The provider ends its own session and sends the browser back home.
	back := c.get(loc.String())
	if got := back.Header.Get("Location"); got != c.url+"/" {
		t.Errorf("provider redirects to %q, want %q", got, c.url+"/")
	}
	if got := c.provider.lastEndSession().Get("id_token_hint"); got != idToken {
		t.Errorf("id_token_hint = %q, want the ID token of the session", got)
	}
}

func TestLogoutWithoutSession(t *testing.T) {
	c := newWebClient(t)
	c.assertSignedOutTo(c.logout("same-origin"), "/")
}

// The end_session_endpoint is optional (OIDC RP-Initiated Logout).
func TestLogoutWithoutEndSessionEndpoint(t *testing.T) {
	c := newWebClient(t)
	c.provider.setNoEndSession(true)
	c.signIn()
	c.assertSignedOutTo(c.logout("same-origin"), "/")
}

// Signing out locally must work whatever the provider does.
func TestLogoutWhileProviderDown(t *testing.T) {
	c := newWebClient(t)
	c.signIn()
	c.provider.setDown(true)
	if resp := c.logout("same-origin"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", resp.StatusCode)
	}
	c.assertNotSignedIn()
}

// Neither another site nor a plain link (GET) may sign a user out.
func TestLogoutNeedsOwnForm(t *testing.T) {
	c := newWebClient(t)
	c.signIn()

	if resp := c.logout("cross-site"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site POST: status = %d, want 403", resp.StatusCode)
	}
	c.get(c.url + "/logout")

	if c.session().AccessToken == "" {
		t.Error("the user was signed out")
	}
}
