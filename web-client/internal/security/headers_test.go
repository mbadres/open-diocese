package security

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHeaders(t *testing.T) {
	h := Headers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	for name, want := range map[string]string{
		"Content-Security-Policy":      ContentSecurityPolicy(),
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "same-origin",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cache-Control":                "no-store",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if rec.Header().Get("Permissions-Policy") == "" {
		t.Error("missing Permissions-Policy")
	}
}

// Handlers may override the default Cache-Control (e.g. cacheable assets).
func TestHandlerCanOverrideCacheControl(t *testing.T) {
	h := Headers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=60")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=60" {
		t.Errorf("Cache-Control = %q, want the handler's value", got)
	}
}

// Error responses from the standard library keep the headers.
func TestHeadersOnErrors(t *testing.T) {
	h := Headers(http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("status = %d, CSP = %q", rec.Code, rec.Header().Get("Content-Security-Policy"))
	}
}

// Guards the policy against accidental weakening.
func TestPolicyIsStrict(t *testing.T) {
	for _, forbidden := range []string{"'unsafe-inline'", "'unsafe-eval'", "*", "data:", "http:", "https:"} {
		if strings.Contains(ContentSecurityPolicy(), forbidden) {
			t.Errorf("policy contains %s", forbidden)
		}
	}
}

// The origin is allowed for form-action only; every other directive stays the same.
func TestFormActionOrigins(t *testing.T) {
	const origin = "https://issuer.example.org"
	rec := httptest.NewRecorder()
	Headers(http.NotFoundHandler(), origin).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	got := rec.Header().Get("Content-Security-Policy")
	want := strings.Replace(ContentSecurityPolicy(), "form-action 'self';", "form-action 'self' "+origin+";", 1)
	if got != want || !strings.Contains(got, origin) {
		t.Errorf("CSP = %q, want %q", got, want)
	}
}
