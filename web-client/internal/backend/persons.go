// Package backend adapts the generated API client to the interfaces the pages need.
// It is the only place that knows about the API's wire types.
package backend

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/web-client/internal/apiclient"
	"github.com/mbadres/open-diocese/web-client/internal/pages"
)

// Persons implements pages.PersonsService on top of the JSON API.
type Persons struct {
	client apiclient.ClientWithResponsesInterface
}

// Compile-time check that Persons satisfies the interface the pages expect.
var _ pages.PersonsService = (*Persons)(nil)

// NewPersons returns a Persons service that talks to the API through client.
func NewPersons(client apiclient.ClientWithResponsesInterface) *Persons {
	return &Persons{client: client}
}

// List returns all persons.
func (s *Persons) List(ctx context.Context) ([]pages.Person, error) {
	res, err := s.client.GetPersonsWithResponse(ctx, bearerToken)
	if err != nil {
		return nil, fmt.Errorf("list persons: %w", err)
	}
	if res.JSON200 == nil {
		return nil, unexpected("list persons", res.HTTPResponse)
	}
	persons := make([]pages.Person, 0, len(*res.JSON200))
	for _, p := range *res.JSON200 {
		persons = append(persons, toPage(p))
	}
	return persons, nil
}

// Get returns the person with the given id, or pages.ErrNotFound.
func (s *Persons) Get(ctx context.Context, id uuid.UUID) (pages.Person, error) {
	res, err := s.client.GetPersonsByIDWithResponse(ctx, id, bearerToken)
	if err != nil {
		return pages.Person{}, fmt.Errorf("get person %s: %w", id, err)
	}
	switch {
	case res.JSON200 != nil:
		return toPage(*res.JSON200), nil
	case res.StatusCode() == http.StatusNotFound:
		return pages.Person{}, pages.ErrNotFound
	default:
		return pages.Person{}, unexpected("get person "+id.String(), res.HTTPResponse)
	}
}

// toPage converts the API's wire type into the pages' view model.
func toPage(p apiclient.Person) pages.Person {
	return pages.Person{
		ID:         p.ID,
		GivenName:  p.GivenName,
		FamilyName: p.FamilyName,
	}
}

// unexpected builds an error for a response the API contract does not allow here.
func unexpected(op string, res *http.Response) error {
	if res == nil {
		return fmt.Errorf("%s: no response", op)
	}
	return fmt.Errorf("%s: unexpected status %s", op, res.Status)
}
