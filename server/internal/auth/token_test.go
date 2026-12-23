package auth

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"
)

// signToken builds a JWT with the given alg and claims, signed with key using
// RS256. With alg "none" the signature is empty (an unsigned token).
func signToken(t *testing.T, key *rsa.PrivateKey, alg string, claims map[string]any) string {
	t.Helper()
	header := encodeSegment(t, map[string]any{"alg": alg, "typ": "JWT"})
	payload := encodeSegment(t, claims)
	signed := header + "." + payload
	if alg == "none" {
		return signed + "."
	}
	hash := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, hash[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature)
}

// encodeSegment returns v as base64url-encoded JSON, one part of a JWT.
func encodeSegment(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
