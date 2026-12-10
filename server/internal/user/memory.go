package user

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// MemoryStore keeps users in memory, for tests of code that needs a Store.
// It is safe for concurrent use.
type MemoryStore struct {
	mu    sync.Mutex
	users map[key]User
}

// key identifies an account: subjects are only unique per issuer.
type key struct{ issuer, subject string }

// Compile-time check that MemoryStore satisfies Store.
var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{users: make(map[key]User)}
}

// Ensure implements Store.
func (s *MemoryStore) Ensure(_ context.Context, id Identity) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key{id.Issuer, id.Subject}
	u, ok := s.users[k]
	if !ok {
		u = User{ID: uuid.New(), Issuer: id.Issuer, Subject: id.Subject}
	}
	if id.Email != "" {
		u.Email = id.Email
	}
	if id.Name != "" {
		u.Name = id.Name
	}
	s.users[k] = u
	return u, nil
}
