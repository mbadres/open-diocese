package storage

import (
	"context"
	"fmt"
	"strings"

	"github.com/mbadres/open-diocese/server/ent"
	entuser "github.com/mbadres/open-diocese/server/ent/user"
	"github.com/mbadres/open-diocese/server/internal/user"
)

// Users is the database-backed user.Store.
type Users struct {
	c *ent.Client
}

// NewUsers returns a user store on c.
func NewUsers(c *ent.Client) *Users {
	return &Users{c: c}
}

// Ensure returns the user for the identity, creating it on first sight and updating
// changed, non-empty email and name values. It runs on every authenticated request,
// so it only writes when something changed.
func (s *Users) Ensure(ctx context.Context, id user.Identity) (user.User, error) {
	id = fitClaims(id)
	r, err := s.find(ctx, id)
	if ent.IsNotFound(err) {
		r, err = s.c.User.Create().
			SetIssuer(id.Issuer).
			SetSubject(id.Subject).
			SetEmail(id.Email).
			SetName(id.Name).
			Save(ctx)
		if ent.IsConstraintError(err) {
			// A concurrent request created the same user after our lookup.
			r, err = s.find(ctx, id)
		}
	}
	if err != nil {
		return user.User{}, fmt.Errorf("ensure user: %w", err)
	}

	newEmail := id.Email != "" && id.Email != r.Email
	newName := id.Name != "" && id.Name != r.Name
	if newEmail || newName {
		update := s.c.User.UpdateOne(r)
		if newEmail {
			update.SetEmail(id.Email)
		}
		if newName {
			update.SetName(id.Name)
		}
		if r, err = update.Save(ctx); err != nil {
			return user.User{}, fmt.Errorf("update user: %w", err)
		}
	}
	return toUser(r), nil
}

// find returns the row for the identity's issuer and subject (unique together).
func (s *Users) find(ctx context.Context, id user.Identity) (*ent.User, error) {
	return s.c.User.Query().
		Where(entuser.Issuer(id.Issuer), entuser.Subject(id.Subject)).
		Only(ctx)
}

// maxNameBytes is the MaxLen of the name field in ent/schema/user.go (Ent counts bytes).
const maxNameBytes = 255

// fitClaims makes the optional claims fit their columns, so an overlong value does not
// fail every request of that user. A cut name is still useful; a cut email would be a
// wrong address, so it is dropped instead.
func fitClaims(id user.Identity) user.Identity {
	if len(id.Name) > maxNameBytes {
		// ToValidUTF8 removes a character that was cut in half.
		id.Name = strings.ToValidUTF8(id.Name[:maxNameBytes], "")
	}
	if entuser.EmailValidator(id.Email) != nil {
		id.Email = ""
	}
	return id
}

func toUser(r *ent.User) user.User {
	return user.User{ID: r.ID, Issuer: r.Issuer, Subject: r.Subject, Email: r.Email, Name: r.Name}
}
