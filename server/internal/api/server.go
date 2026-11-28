package api

import (
	"context"
	"errors"

	"github.com/mbadres/open-diocese/server/internal/person"
)

// Server implements the generated StrictServerInterface.
// Handlers stay thin: they call the domain layer and map its types to API types.
type Server struct {
	people person.Store
}

// Compile-time check that Server satisfies the generated interface.
var _ StrictServerInterface = (*Server)(nil)

// NewServer returns a Server backed by the given person store.
func NewServer(people person.Store) *Server {
	return &Server{people: people}
}

// Ping is a liveness check: it answers as long as the server is running.
func (s *Server) Ping(_ context.Context, _ PingRequestObject) (PingResponseObject, error) {
	return Ping200JSONResponse{Status: "ok"}, nil
}

// ListPeople returns all people.
func (s *Server) ListPeople(ctx context.Context, _ ListPeopleRequestObject) (ListPeopleResponseObject, error) {
	people, err := s.people.List(ctx)
	if err != nil {
		return nil, err
	}
	resp := make(ListPeople200JSONResponse, 0, len(people))
	for _, p := range people {
		resp = append(resp, toAPIPerson(p))
	}
	return resp, nil
}

// GetPerson returns a single person or 404.
func (s *Server) GetPerson(ctx context.Context, req GetPersonRequestObject) (GetPersonResponseObject, error) {
	p, err := s.people.Get(ctx, req.Id)
	if errors.Is(err, person.ErrNotFound) {
		return GetPerson404JSONResponse{Message: "person not found"}, nil
	}
	if err != nil {
		return nil, err
	}
	return GetPerson200JSONResponse(toAPIPerson(p)), nil
}

func toAPIPerson(p person.Person) Person {
	return Person{Id: p.ID, GivenName: p.GivenName, FamilyName: p.FamilyName}
}
