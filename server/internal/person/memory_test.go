package person

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// MemoryStore must list in the same order as the database store.
func TestMemoryStoreListOrder(t *testing.T) {
	a := uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	b := uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	s := NewMemoryStore(
		Person{ID: b, GivenName: "Anna", FamilyName: "Muster"},
		Person{ID: a, GivenName: "Zoe", FamilyName: "Alt"},
		Person{ID: a, GivenName: "Anna", FamilyName: "Muster"},
		Person{ID: b, GivenName: "Bert", FamilyName: "Alt"},
	)
	got, _ := s.List(context.Background())
	want := []Person{
		{ID: b, GivenName: "Bert", FamilyName: "Alt"},
		{ID: a, GivenName: "Zoe", FamilyName: "Alt"},
		{ID: a, GivenName: "Anna", FamilyName: "Muster"},
		{ID: b, GivenName: "Anna", FamilyName: "Muster"},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("List = %v, want %v", got, want)
		}
	}
}
