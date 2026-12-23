package auth

import (
	"log"
	"net/http"
	"strings"

	"github.com/mbadres/open-diocese/server/internal/user"
)

// Authenticate answers 401 unless the request has a valid bearer token, and puts
// the user into the context.
func Authenticate(v TokenVerifier, users user.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
			if !strings.EqualFold(scheme, "Bearer") || token == "" {
				unauthorized(w, "Bearer")
				return
			}

			identity, err := v.Verify(r.Context(), token)
			if err != nil {
				// The reason goes to the log only, never into the response.
				log.Printf("auth: rejected token: %v", err)
				unauthorized(w, `Bearer error="invalid_token"`)
				return
			}

			u, err := users.Ensure(r.Context(), identity)
			if err != nil {
				log.Printf("auth: ensure user: %v", err)
				writeMessage(w, http.StatusInternalServerError, "internal server error")
				return
			}

			next.ServeHTTP(w, r.WithContext(user.WithUser(r.Context(), u)))
		})
	}
}

// unauthorized answers 401 with the given WWW-Authenticate challenge (RFC 6750).
func unauthorized(w http.ResponseWriter, challenge string) {
	w.Header().Set("WWW-Authenticate", challenge)
	writeMessage(w, http.StatusUnauthorized, "authentication required")
}

// writeMessage answers with the API's Error schema. message must not need JSON escaping.
func writeMessage(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write([]byte(`{"message":"` + message + `"}`))
}
