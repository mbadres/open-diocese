package storage

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/server/internal/person"
)

var _ person.Store = (*Persons)(nil)

// newPersons returns a person store on the emptied test database (see newClient).
func newPersons(t *testing.T) *Persons {
	t.Helper()
	return NewPersons(newClient(t))
}

func names(ps []person.Person) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.GivenName+" "+p.FamilyName)
	}
	return out
}

func TestSeedAndList(t *testing.T) {
	s := newPersons(t)
	ctx := context.Background()
	seeded, err := s.SeedIfEmpty(ctx, person.SamplePersons())
	if err != nil || !seeded {
		t.Fatalf("SeedIfEmpty = %v, %v; want true, nil", seeded, err)
	}
	got, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Anna Beispiel", "Erika Musterfrau", "Max Mustermann"}
	if g := names(got); len(g) != len(want) || g[0] != want[0] || g[1] != want[1] || g[2] != want[2] {
		t.Errorf("List = %v, want %v", g, want)
	}
	for _, p := range got {
		if p.ID == uuid.Nil {
			t.Errorf("%v has no ID", p)
		}
	}
}

func TestSeedOnlyIfEmpty(t *testing.T) {
	s := newPersons(t)
	ctx := context.Background()
	if _, err := s.SeedIfEmpty(ctx, person.SamplePersons()); err != nil {
		t.Fatal(err)
	}
	seeded, err := s.SeedIfEmpty(ctx, person.SamplePersons())
	if err != nil || seeded {
		t.Fatalf("second SeedIfEmpty = %v, %v; want false, nil", seeded, err)
	}
	if got, _ := s.List(ctx); len(got) != 3 {
		t.Errorf("len = %d, want 3", len(got))
	}
}

func TestGet(t *testing.T) {
	s := newPersons(t)
	ctx := context.Background()
	samples := person.SamplePersons()
	if _, err := s.SeedIfEmpty(ctx, samples); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, samples[0].ID)
	if err != nil || got != samples[0] {
		t.Errorf("Get = %+v, %v; want %+v", got, err, samples[0])
	}
	if _, err := s.Get(ctx, uuid.New()); !errors.Is(err, person.ErrNotFound) {
		t.Errorf("Get(unknown) err = %v, want ErrNotFound", err)
	}
}

func TestListEmpty(t *testing.T) {
	s := newPersons(t)
	got, err := s.List(context.Background())
	if err != nil || len(got) != 0 {
		t.Errorf("List = %v, %v; want empty, nil", got, err)
	}
}
