// Package security sets HTTP response headers that harden the web-client.
package security

import (
	"net/http"
	"strings"
)

// ContentSecurityPolicy allows only resources from the web-client's own origin, and no
// inline scripts, inline styles or event handler attributes. Own JS therefore lives in
// files under /assets/ (see assets/static/). The templ live-reload script in dev mode
// is loaded from the same origin, so it is covered as well.
//
// Forms may only be sent to the web-client itself and to formActionOrigins (scheme and
// host, e.g. "https://issuer.example.org"). The sign-out form needs the identity
// provider's origin: it redirects there, and Chrome applies form-action to redirects.
func ContentSecurityPolicy(formActionOrigins ...string) string {
	formAction := strings.Join(append([]string{"form-action 'self'"}, formActionOrigins...), " ")
	return "default-src 'none'; " +
		"script-src 'self'; " +
		"style-src 'self'; " +
		"img-src 'self'; " +
		"font-src 'self'; " +
		"connect-src 'self'; " +
		formAction + "; " +
		"frame-ancestors 'none'; " +
		"base-uri 'none'"
}

// Headers wraps next and sets security headers on every response. formActionOrigins
// are passed on to ContentSecurityPolicy.
//
// HSTS is deliberately not set: TLS is terminated by the reverse proxy in front of the
// web-client, which is the right place for Strict-Transport-Security.
func Headers(next http.Handler, formActionOrigins ...string) http.Handler {
	policy := ContentSecurityPolicy(formActionOrigins...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")           // no MIME sniffing
		h.Set("X-Frame-Options", "DENY")                     // clickjacking, for old browsers
		h.Set("Referrer-Policy", "same-origin")              // no URLs leak to other sites
		h.Set("Cross-Origin-Opener-Policy", "same-origin")   // isolate from opened windows
		h.Set("Cross-Origin-Resource-Policy", "same-origin") // no embedding by other sites
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		// Pages contain personal data: never keep them in browser or shared caches.
		// Handlers with cacheable responses (assets) override this.
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
