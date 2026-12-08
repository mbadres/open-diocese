// Package person contains the domain model for persons.
// It knows nothing about HTTP; the api package translates between the two.
package person

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrNotFound is returned when no person with the requested id exists.
var ErrNotFound = errors.New("person not found")

// Person is a human being registered in a diocese.
type Person struct {
	ID         uuid.UUID
	GivenName  string
	FamilyName string
}

// Store gives access to stored persons.
type Store interface {
	// List returns all persons ordered by family name, given name and id.
	List(ctx context.Context) ([]Person, error)
	Get(ctx context.Context, id uuid.UUID) (Person, error)
}
