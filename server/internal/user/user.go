// Package user contains the domain model for platform users: the accounts people
// sign in with. A user is not a person (see package person): a person is a registry
// record per diocese, a user is a login. They are linked later, with the domain model.
//
// The package knows nothing about tokens or HTTP; the auth middleware turns a verified
// token into an Identity and puts the resulting User into the request context.
package user

import (
	"context"

	"github.com/google/uuid"
)

// Identity is who a verified token says the caller is. Issuer and Subject identify
// the account at the identity provider; Email and Name are optional and may be empty.
type Identity struct {
	Issuer  string
	Subject string
	Email   string
	Name    string
}

// User is a platform user. ID is our own identifier; roles, audit entries and links
// to persons refer to it, never to the provider's subject, so the provider stays
// swappable.
type User struct {
	ID      uuid.UUID
	Issuer  string
	Subject string
	Email   string
	Name    string
}

// Store gives access to stored users.
type Store interface {
	// Ensure returns the user for the identity (same Issuer and Subject), creating it
	// on first sight. Non-empty Email and Name values that differ from the stored ones
	// are updated; empty values never erase what is stored.
	Ensure(ctx context.Context, id Identity) (User, error)
}

// contextKey is the context key for the current user; unexported, so only this
// package can set it.
type contextKey struct{}

// WithUser returns a copy of ctx that carries u as the current user.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, contextKey{}, u)
}

// FromContext returns the current user, if the request was authenticated.
func FromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(contextKey{}).(User)
	return u, ok
}
