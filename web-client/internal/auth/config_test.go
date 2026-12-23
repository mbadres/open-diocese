package auth

import (
	"strings"
	"testing"
)

const testSecret = "secret-1"

// env returns a getenv that reads from m; missing keys give "", like os.Getenv.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// validEnv returns a complete, valid environment.
func validEnv() map[string]string {
	return map[string]string{
		"WEB_CLIENT_URL":     "http://web-client.example.org:9000/",
		"OIDC_ISSUER_URL":    "https://issuer.example.org",
		"OIDC_CLIENT_ID":     "client-1",
		"OIDC_CLIENT_SECRET": testSecret,
	}
}

func TestConfigFromEnv(t *testing.T) {
	cfg, err := ConfigFromEnv(env(validEnv()))
	if err != nil {
		t.Fatal(err)
	}
	// The trailing "/" is trimmed, so BaseURL + "/auth/callback" has no "//".
	if got := cfg.BaseURL.String(); got != "http://web-client.example.org:9000" {
		t.Errorf("BaseURL = %q, want %q", got, "http://web-client.example.org:9000")
	}
	if cfg.IssuerURL != "https://issuer.example.org" {
		t.Errorf("IssuerURL = %q, want %q", cfg.IssuerURL, "https://issuer.example.org")
	}
	if cfg.ClientID != "client-1" {
		t.Errorf("ClientID = %q, want %q", cfg.ClientID, "client-1")
	}
	if cfg.ClientSecret != testSecret {
		t.Errorf("ClientSecret = %q, want %q", cfg.ClientSecret, testSecret)
	}
}

func TestConfigFromEnvErrors(t *testing.T) {
	// with returns a valid environment with key set to value ("" means unset).
	with := func(key, value string) map[string]string {
		m := validEnv()
		m[key] = value
		return m
	}

	tests := []struct {
		name    string
		env     map[string]string
		wantVar string // the variable the error message must name
	}{
		{"missing base URL", with("WEB_CLIENT_URL", ""), "WEB_CLIENT_URL"},
		{"base URL without scheme", with("WEB_CLIENT_URL", "web-client.example.org:9000"), "WEB_CLIENT_URL"},
		{"base URL not http(s)", with("WEB_CLIENT_URL", "ftp://web-client.example.org"), "WEB_CLIENT_URL"},
		{"base URL with path", with("WEB_CLIENT_URL", "http://web-client.example.org:9000/app"), "WEB_CLIENT_URL"},
		{"missing issuer", with("OIDC_ISSUER_URL", ""), "OIDC_ISSUER_URL"},
		{"issuer without scheme", with("OIDC_ISSUER_URL", "issuer.example.org:9000"), "OIDC_ISSUER_URL"},
		{"issuer not http(s)", with("OIDC_ISSUER_URL", "ftp://issuer.example.org"), "OIDC_ISSUER_URL"},
		{"issuer without host", with("OIDC_ISSUER_URL", "https://"), "OIDC_ISSUER_URL"},
		{"missing client ID", with("OIDC_CLIENT_ID", ""), "OIDC_CLIENT_ID"},
		{"missing client secret", with("OIDC_CLIENT_SECRET", ""), "OIDC_CLIENT_SECRET"},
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
			if strings.Contains(err.Error(), testSecret) {
				t.Errorf("error %q reveals the client secret", err)
			}
		})
	}
}

func TestIssuerOrigin(t *testing.T) {
	for issuer, want := range map[string]string{
		"https://issuer.example.org":             "https://issuer.example.org",
		"http://issuer.example.org:9000":         "http://issuer.example.org:9000",
		"https://issuer.example.org/realms/app/": "https://issuer.example.org",
	} {
		if got := (Config{IssuerURL: issuer}).IssuerOrigin(); got != want {
			t.Errorf("IssuerOrigin of %q = %q, want %q", issuer, got, want)
		}
	}
}
