package person

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"
)

// MemoryStore keeps persons in memory. It is a stand-in until a database exists.
type MemoryStore struct {
	mu      sync.RWMutex
	persons []Person
}

// NewMemoryStore returns a store pre-filled with the given persons.
func NewMemoryStore(persons ...Person) *MemoryStore {
	return &MemoryStore{persons: slices.Clone(persons)}
}

// List returns all persons in insertion order.
func (s *MemoryStore) List(_ context.Context) ([]Person, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.persons), nil
}

// Get returns the person with the given id, or ErrNotFound.
func (s *MemoryStore) Get(_ context.Context, id uuid.UUID) (Person, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.persons {
		if p.ID == id {
			return p, nil
		}
	}
	return Person{}, ErrNotFound
}
