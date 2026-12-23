package auth

import (
	"net/url"
	"strings"
)

// safeReturnPath returns s if it is a path on this site, otherwise "/". It keeps
// ?return= from sending a user to another site after sign-in (open redirect).
func safeReturnPath(s string) string {
	// Rejects control characters, among others.
	u, err := url.Parse(s)
	if err != nil {
		return "/"
	}
	// "https://evil.example" and "//evil.example" have a scheme or a host;
	// "javascript:…" has a scheme.
	if u.Scheme != "" || u.Host != "" || u.User != nil {
		return "/"
	}
	// u.Path is decoded, so "/%2F/…" and "/%5C…" are caught here as well.
	// Browsers treat "\" like "/", so "/\evil.example" would mean "//evil.example".
	if !strings.HasPrefix(s, "/") ||
		strings.HasPrefix(u.Path, "//") ||
		strings.ContainsRune(u.Path, '\\') {
		return "/"
	}
	return s
}
