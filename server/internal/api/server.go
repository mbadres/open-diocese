package api

import (
	"context"
	"errors"

	"github.com/mbadres/open-diocese/server/internal/person"
	"github.com/mbadres/open-diocese/server/internal/user"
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

// GetPing is a liveness check: it answers as long as the server is running.
func (s *Server) GetPing(_ context.Context, _ GetPingRequestObject) (GetPingResponseObject, error) {
	return GetPing200JSONResponse{Status: "ok"}, nil
}

// GetPersons returns all persons.
func (s *Server) GetPersons(ctx context.Context, _ GetPersonsRequestObject) (GetPersonsResponseObject, error) {
	persons, err := s.persons.List(ctx)
	if err != nil {
		return nil, err
	}
	resp := make(GetPersons200JSONResponse, 0, len(persons))
	for _, p := range persons {
		resp = append(resp, toAPIPerson(p))
	}
	return resp, nil
}

// GetPersonsByID returns a single person or 404.
func (s *Server) GetPersonsByID(ctx context.Context, req GetPersonsByIDRequestObject) (GetPersonsByIDResponseObject, error) {
	p, err := s.persons.Get(ctx, req.ID)
	if errors.Is(err, person.ErrNotFound) {
		return GetPersonsByID404JSONResponse{Message: "person not found"}, nil
	}
	if err != nil {
		return nil, err
	}
	return GetPersonsByID200JSONResponse(toAPIPerson(p)), nil
}

// GetUsersMe returns the signed-in user, which the authentication middleware put
// into the context.
func (s *Server) GetUsersMe(ctx context.Context, _ GetUsersMeRequestObject) (GetUsersMeResponseObject, error) {
	u, ok := user.FromContext(ctx)
	if !ok {
		// Only reachable through a wiring mistake: Authenticate let the request pass
		// without a user.
		return GetUsersMe401JSONResponse{UnauthorizedJSONResponse{Message: "authentication required"}}, nil
	}
	return GetUsersMe200JSONResponse{ID: u.ID, Email: u.Email, Name: u.Name}, nil
}

func toAPIPerson(p person.Person) Person {
	return Person{ID: p.ID, GivenName: p.GivenName, FamilyName: p.FamilyName}
}
