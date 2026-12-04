package pages

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrNotFound is returned by a PeopleService when the requested person does not exist.
var ErrNotFound = errors.New("not found")

// Person is the view model the pages render.
// It is deliberately independent of the API's wire types.
type Person struct {
	ID         uuid.UUID
	GivenName  string
	FamilyName string
}

// PeopleService is what the pages need to read people.
// It will be implemented on top of the generated API client.
type PeopleService interface {
	List(ctx context.Context) ([]Person, error)
	Get(ctx context.Context, id uuid.UUID) (Person, error)
}
