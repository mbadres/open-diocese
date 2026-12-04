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

// People implements pages.PeopleService on top of the JSON API.
type People struct {
	client apiclient.ClientWithResponsesInterface
}

// Compile-time check that People satisfies the interface the pages expect.
var _ pages.PeopleService = (*People)(nil)

// NewPeople returns a People service that talks to the API through client.
func NewPeople(client apiclient.ClientWithResponsesInterface) *People {
	return &People{client: client}
}

// List returns all people.
func (s *People) List(ctx context.Context) ([]pages.Person, error) {
	res, err := s.client.ListPeopleWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("list people: %w", err)
	}
	if res.JSON200 == nil {
		return nil, unexpected("list people", res.HTTPResponse)
	}
	people := make([]pages.Person, 0, len(*res.JSON200))
	for _, p := range *res.JSON200 {
		people = append(people, toPage(p))
	}
	return people, nil
}

// Get returns the person with the given id, or pages.ErrNotFound.
func (s *People) Get(ctx context.Context, id uuid.UUID) (pages.Person, error) {
	res, err := s.client.GetPersonWithResponse(ctx, id)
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
