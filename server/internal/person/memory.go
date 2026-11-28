package person

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"
)

// MemoryStore keeps people in memory. It is a stand-in until a database exists.
type MemoryStore struct {
	mu     sync.RWMutex
	people []Person
}

// NewMemoryStore returns a store pre-filled with the given people.
func NewMemoryStore(people ...Person) *MemoryStore {
	return &MemoryStore{people: slices.Clone(people)}
}

// List returns all people in insertion order.
func (s *MemoryStore) List(_ context.Context) ([]Person, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.people), nil
}

// Get returns the person with the given id, or ErrNotFound.
func (s *MemoryStore) Get(_ context.Context, id uuid.UUID) (Person, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.people {
		if p.ID == id {
			return p, nil
		}
	}
	return Person{}, ErrNotFound
}
