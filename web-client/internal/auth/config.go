// Package auth signs users in via OpenID Connect (authorization code flow with PKCE)
// and keeps their tokens server-side in the session.
package auth

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Config is the OIDC configuration of the web-client.
type Config struct {
	BaseURL                *url.URL // WEB_CLIENT_URL; callback = BaseURL + "/auth/callback"
	IssuerURL              string
	ClientID, ClientSecret string
}

// IssuerOrigin returns scheme and host of the issuer URL, for the CSP. It is empty if
// IssuerURL is invalid, which ConfigFromEnv rules out.
func (c Config) IssuerOrigin() string {
	u, err := url.Parse(c.IssuerURL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// ConfigFromEnv reads WEB_CLIENT_URL, OIDC_ISSUER_URL, OIDC_CLIENT_ID and
// OIDC_CLIENT_SECRET. All are required; errors name the variable, never the secret.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	base, err := absoluteURL("WEB_CLIENT_URL", getenv("WEB_CLIENT_URL"))
	if err != nil {
		return Config{}, err
	}
	base.Path = strings.TrimSuffix(base.Path, "/")
	if base.Path != "" || base.RawQuery != "" || base.Fragment != "" {
		return Config{}, fmt.Errorf("WEB_CLIENT_URL: %q must not have a path, query or fragment", base)
	}

	issuer := getenv("OIDC_ISSUER_URL")
	if _, err := absoluteURL("OIDC_ISSUER_URL", issuer); err != nil {
		return Config{}, err
	}

	cfg := Config{
		BaseURL:      base,
		IssuerURL:    issuer,
		ClientID:     getenv("OIDC_CLIENT_ID"),
		ClientSecret: getenv("OIDC_CLIENT_SECRET"),
	}
	if cfg.ClientID == "" {
		return Config{}, errors.New("OIDC_CLIENT_ID is required")
	}
	if cfg.ClientSecret == "" {
		return Config{}, errors.New("OIDC_CLIENT_SECRET is required")
	}
	return cfg, nil
}

// absoluteURL parses the value of the variable name and requires an http(s) scheme
// and a host. url.Parse alone accepts "localhost:9000" (scheme "localhost").
func absoluteURL(name, value string) (*url.URL, error) {
	if value == "" {
		return nil, fmt.Errorf("%s is required", name)
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%s: %q is not an absolute http(s) URL", name, value)
	}
	return u, nil
}
