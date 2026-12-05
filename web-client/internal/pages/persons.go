package pages

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrNotFound is returned by a PersonsService when the requested person does not exist.
var ErrNotFound = errors.New("not found")

// Person is the view model the pages render.
// It is deliberately independent of the API's wire types.
type Person struct {
	ID         uuid.UUID
	GivenName  string
	FamilyName string
}

// PersonsService is what the pages need to read persons.
// It will be implemented on top of the generated API client.
type PersonsService interface {
	List(ctx context.Context) ([]Person, error)
	Get(ctx context.Context, id uuid.UUID) (Person, error)
}
