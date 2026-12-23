package auth

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Config is the OIDC configuration of the API server.
type Config struct {
	// IssuerURL is the token issuer; discovery runs against it.
	IssuerURL string
	// Audiences are the accepted aud values; a token needs at least one of them.
	Audiences []string
}

// ConfigFromEnv reads OIDC_ISSUER_URL and OIDC_AUDIENCES (comma-separated).
// Both are required; errors name the variable.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	issuer := getenv("OIDC_ISSUER_URL")
	if issuer == "" {
		return Config{}, errors.New("OIDC_ISSUER_URL is required")
	}
	// url.Parse accepts "localhost:58081" (scheme "localhost"), so check the parts.
	u, err := url.Parse(issuer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, fmt.Errorf("OIDC_ISSUER_URL: %q is not an absolute http(s) URL", issuer)
	}

	raw := getenv("OIDC_AUDIENCES")
	if strings.TrimSpace(raw) == "" {
		return Config{}, errors.New("OIDC_AUDIENCES is required")
	}
	var audiences []string
	for a := range strings.SplitSeq(raw, ",") {
		a = strings.TrimSpace(a)
		if a == "" {
			return Config{}, fmt.Errorf("OIDC_AUDIENCES: empty entry in %q", raw)
		}
		audiences = append(audiences, a)
	}
	return Config{IssuerURL: issuer, Audiences: audiences}, nil
}
