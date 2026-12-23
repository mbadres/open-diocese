package auth

import (
	"slices"
	"strings"
	"testing"
)

// env returns a getenv that reads from m; missing keys give "", like os.Getenv.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestConfigFromEnv(t *testing.T) {
	cfg, err := ConfigFromEnv(env(map[string]string{
		"OIDC_ISSUER_URL": "https://issuer.example.org",
		"OIDC_AUDIENCES":  " a , b ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IssuerURL != "https://issuer.example.org" {
		t.Errorf("IssuerURL = %q, want %q", cfg.IssuerURL, "https://issuer.example.org")
	}
	if want := []string{"a", "b"}; !slices.Equal(cfg.Audiences, want) {
		t.Errorf("Audiences = %q, want %q", cfg.Audiences, want)
	}
}

func TestConfigFromEnvErrors(t *testing.T) {
	const issuer = "https://issuer.example.org"
	tests := []struct {
		name    string
		env     map[string]string
		wantVar string // the variable the error message must name
	}{
		{"missing issuer", map[string]string{"OIDC_AUDIENCES": "a"}, "OIDC_ISSUER_URL"},
		{"issuer without scheme", map[string]string{"OIDC_ISSUER_URL": "issuer.example.org:9000", "OIDC_AUDIENCES": "a"}, "OIDC_ISSUER_URL"},
		{"issuer not http(s)", map[string]string{"OIDC_ISSUER_URL": "ftp://issuer.example.org", "OIDC_AUDIENCES": "a"}, "OIDC_ISSUER_URL"},
		{"issuer without host", map[string]string{"OIDC_ISSUER_URL": "https://", "OIDC_AUDIENCES": "a"}, "OIDC_ISSUER_URL"},
		{"missing audiences", map[string]string{"OIDC_ISSUER_URL": issuer}, "OIDC_AUDIENCES"},
		{"only spaces", map[string]string{"OIDC_ISSUER_URL": issuer, "OIDC_AUDIENCES": "  "}, "OIDC_AUDIENCES"},
		{"empty entry", map[string]string{"OIDC_ISSUER_URL": issuer, "OIDC_AUDIENCES": "a,,b"}, "OIDC_AUDIENCES"},
		{"trailing comma", map[string]string{"OIDC_ISSUER_URL": issuer, "OIDC_AUDIENCES": "a,"}, "OIDC_AUDIENCES"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ConfigFromEnv(env(tt.env))
			if err == nil {
				t.Fatal("want an error")
			}
			if !strings.Contains(err.Error(), tt.wantVar) {
				t.Errorf("error %q does not name %s", err, tt.wantVar)
			}
		})
	}
}
