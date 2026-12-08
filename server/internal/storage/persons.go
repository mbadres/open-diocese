// Package storage implements the domain stores on top of the Ent client.
// It maps Ent entities to domain types; nothing outside this package sees Ent.
package storage

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/server/ent"
	entperson "github.com/mbadres/open-diocese/server/ent/person"
	"github.com/mbadres/open-diocese/server/internal/person"
)

// Persons is the database-backed person.Store.
type Persons struct {
	c *ent.Client
}

// NewPersons returns a person store on c.
func NewPersons(c *ent.Client) *Persons {
	return &Persons{c: c}
}

// List returns all persons ordered by family name, given name and id.
func (s *Persons) List(ctx context.Context) ([]person.Person, error) {
	rows, err := s.c.Person.Query().
		Order(
			ent.Asc(entperson.FieldFamilyName),
			ent.Asc(entperson.FieldGivenName),
			ent.Asc(entperson.FieldID),
		).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("list persons: %w", err)
	}
	out := make([]person.Person, len(rows))
	for i, r := range rows {
		out[i] = toPerson(r)
	}
	return out, nil
}

// Get returns the person with the given id, or person.ErrNotFound.
func (s *Persons) Get(ctx context.Context, id uuid.UUID) (person.Person, error) {
	r, err := s.c.Person.Get(ctx, id)
	if ent.IsNotFound(err) {
		return person.Person{}, person.ErrNotFound
	}
	if err != nil {
		return person.Person{}, fmt.Errorf("get person: %w", err)
	}
	return toPerson(r), nil
}

// SeedIfEmpty inserts ps when no person exists yet and reports whether it did.
// It is meant for development sample data at startup, so restarts do not
// insert the same persons again.
func (s *Persons) SeedIfEmpty(ctx context.Context, ps []person.Person) (bool, error) {
	exists, err := s.c.Person.Query().Exist(ctx)
	if err != nil {
		return false, fmt.Errorf("check persons: %w", err)
	}
	if exists || len(ps) == 0 {
		return false, nil
	}
	builders := make([]*ent.PersonCreate, len(ps))
	for i, p := range ps {
		builders[i] = s.c.Person.Create().
			SetID(p.ID).
			SetGivenName(p.GivenName).
			SetFamilyName(p.FamilyName)
	}
	if err := s.c.Person.CreateBulk(builders...).Exec(ctx); err != nil {
		return false, fmt.Errorf("seed persons: %w", err)
	}
	return true, nil
}

func toPerson(r *ent.Person) person.Person {
	return person.Person{ID: r.ID, GivenName: r.GivenName, FamilyName: r.FamilyName}
}
