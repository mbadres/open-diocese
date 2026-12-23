package auth

import "testing"

func TestSafeReturnPath(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		// Local paths pass unchanged.
		{"/", "/"},
		{"/persons", "/persons"},
		{"/persons?x=1", "/persons?x=1"},
		{"/persons/1", "/persons/1"},

		// Everything else becomes "/".
		{"", "/"},
		{"persons", "/"},                 // not an absolute path
		{"//evil.example", "/"},          // protocol-relative: another host
		{`/\evil.example`, "/"},          // browsers treat \ like /
		{"https://evil.example/", "/"},   // absolute URL
		{"/%2F/evil.example", "/"},       // %2F decodes to /
		{"/%5Cevil.example", "/"},        // %5C decodes to \
		{"/persons\n/evil.example", "/"}, // control characters
		{"javascript:alert(1)", "/"},     // other scheme
	}
	for _, tt := range tests {
		if got := safeReturnPath(tt.in); got != tt.want {
			t.Errorf("safeReturnPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
