package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2"
)

// refreshMargin is how long before its expiry an access token is refreshed, so it
// does not expire on the way to the API.
const refreshMargin = 30 * time.Second

// RequireLogin lets only signed-in users through to next, with a valid access token
// in the request context (see AccessToken). Everyone else is sent to /login and
// comes back to the requested page afterwards.
func (a *Authenticator) RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		token := a.sessions.GetString(ctx, keyAccessToken)
		if token == "" {
			redirectToLogin(w, r)
			return
		}

		if a.expiresSoon(ctx) {
			refreshToken := a.sessions.GetString(ctx, keyRefreshToken)
			if refreshToken == "" {
				a.endSession(w, r)
				return
			}
			fresh, err := a.refresh(ctx, refreshToken)
			if rejected(err) {
				a.endSession(w, r)
				return
			}
			if err != nil {
				// The provider is down: keep the session, it works again later.
				a.onError(w, r, http.StatusInternalServerError, fmt.Errorf("refresh token: %w", err))
				return
			}
			a.storeToken(ctx, fresh)
			token = fresh.AccessToken
		}

		next.ServeHTTP(w, r.WithContext(WithAccessToken(ctx, token)))
	})
}

// Viewer returns the display name of the signed-in user, for the page header. The
// name can be empty. It only reads the session and never contacts the provider.
func (a *Authenticator) Viewer(r *http.Request) (name string, signedIn bool) {
	ctx := r.Context()
	if a.sessions.GetString(ctx, keyAccessToken) == "" {
		return "", false
	}
	return a.sessions.GetString(ctx, keyName), true
}

// expiresSoon reports whether the access token expires within refreshMargin. A
// token with unknown expiry is used until the session ends.
func (a *Authenticator) expiresSoon(ctx context.Context) bool {
	expiry := a.sessions.GetInt64(ctx, keyExpiry)
	return expiry != 0 && time.Until(time.Unix(expiry, 0)) < refreshMargin
}

// refresh gets a new access token. The result carries the old refresh token if the
// provider did not return a new one (x/oauth2 takes care of that).
func (a *Authenticator) refresh(ctx context.Context, refreshToken string) (*oauth2.Token, error) {
	p, err := a.oidcProvider(ctx)
	if err != nil {
		return nil, err
	}
	// Without an access token the source refreshes at once.
	return a.oauth2Config(p).TokenSource(a.withClient(ctx), &oauth2.Token{RefreshToken: refreshToken}).Token()
}

// endSession drops the expired session and sends the user to /login.
func (a *Authenticator) endSession(w http.ResponseWriter, r *http.Request) {
	if err := a.sessions.Destroy(r.Context()); err != nil {
		a.onError(w, r, http.StatusInternalServerError, fmt.Errorf("destroy session: %w", err))
		return
	}
	redirectToLogin(w, r)
}

func redirectToLogin(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/login?return="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
}

// tokenKey is the context key for the access token.
type tokenKey struct{}

// WithAccessToken returns a context that carries the access token for API calls.
func WithAccessToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, tokenKey{}, token)
}

// AccessToken returns the access token of the signed-in user, or false if the
// context has none.
func AccessToken(ctx context.Context) (string, bool) {
	token, _ := ctx.Value(tokenKey{}).(string)
	return token, token != ""
}
