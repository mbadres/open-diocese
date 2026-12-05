package api

import (
	"context"
	"errors"

	"github.com/mbadres/open-diocese/server/internal/person"
)

// Server implements the generated StrictServerInterface.
// Handlers stay thin: they call the domain layer and map its types to API types.
type Server struct {
	persons person.Store
}

// Compile-time check that Server satisfies the generated interface.
var _ StrictServerInterface = (*Server)(nil)

// NewServer returns a Server backed by the given person store.
func NewServer(persons person.Store) *Server {
	return &Server{persons: persons}
}

// Ping is a liveness check: it answers as long as the server is running.
func (s *Server) Ping(_ context.Context, _ PingRequestObject) (PingResponseObject, error) {
	return Ping200JSONResponse{Status: "ok"}, nil
}

// ListPersons returns all persons.
func (s *Server) ListPersons(ctx context.Context, _ ListPersonsRequestObject) (ListPersonsResponseObject, error) {
	persons, err := s.persons.List(ctx)
	if err != nil {
		return nil, err
	}
	resp := make(ListPersons200JSONResponse, 0, len(persons))
	for _, p := range persons {
		resp = append(resp, toAPIPerson(p))
	}
	return resp, nil
}

// GetPerson returns a single person or 404.
func (s *Server) GetPerson(ctx context.Context, req GetPersonRequestObject) (GetPersonResponseObject, error) {
	p, err := s.persons.Get(ctx, req.ID)
	if errors.Is(err, person.ErrNotFound) {
		return GetPerson404JSONResponse{Message: "person not found"}, nil
	}
	if err != nil {
		return nil, err
	}
	return GetPerson200JSONResponse(toAPIPerson(p)), nil
}

func toAPIPerson(p person.Person) Person {
	return Person{ID: p.ID, GivenName: p.GivenName, FamilyName: p.FamilyName}
}
