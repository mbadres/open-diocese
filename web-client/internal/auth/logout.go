package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// logout ends the session here and then at the provider, which sends the user back
// to the home page. Without the second part the next /login would sign the user in
// again without asking.
func (a *Authenticator) logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idToken := a.sessions.GetString(ctx, keyIDToken)
	if err := a.sessions.Destroy(ctx); err != nil {
		a.onError(w, r, http.StatusInternalServerError, fmt.Errorf("destroy session: %w", err))
		return
	}
	target := "/"
	if idToken != "" {
		if u, ok := a.endSessionURL(ctx, idToken); ok {
			target = u
		}
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// endSessionURL returns the provider's logout URL (OIDC RP-Initiated Logout), or
// false if the provider has none or cannot be reached.
func (a *Authenticator) endSessionURL(ctx context.Context, idToken string) (string, bool) {
	p, err := a.oidcProvider(ctx)
	if err != nil {
		return "", false
	}
	var metadata struct {
		EndSessionEndpoint string `json:"end_session_endpoint"`
	}
	if err := p.Claims(&metadata); err != nil || metadata.EndSessionEndpoint == "" {
		return "", false
	}
	u, err := url.Parse(metadata.EndSessionEndpoint)
	if err != nil {
		return "", false
	}
	q := u.Query()
	q.Set("id_token_hint", idToken)
	q.Set("post_logout_redirect_uri", a.cfg.BaseURL.String()+"/")
	u.RawQuery = q.Encode()
	return u.String(), true
}
