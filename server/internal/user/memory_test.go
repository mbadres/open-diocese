package user

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

const testIssuer = "https://id.example.org"

func ensure(t *testing.T, s Store, id Identity) User {
	t.Helper()
	u, err := s.Ensure(context.Background(), id)
	if err != nil {
		t.Fatalf("Ensure(%+v): %v", id, err)
	}
	return u
}

func TestEnsureCreates(t *testing.T) {
	id := Identity{Issuer: testIssuer, Subject: "123", Email: "anna@example.org", Name: "Anna Beispiel"}
	u := ensure(t, NewMemoryStore(), id)
	if u.ID == uuid.Nil {
		t.Fatal("ID is nil")
	}
	want := User{ID: u.ID, Issuer: testIssuer, Subject: "123", Email: "anna@example.org", Name: "Anna Beispiel"}
	if u != want {
		t.Fatalf("Ensure = %+v, want %+v", u, want)
	}
}

func TestEnsureSameUser(t *testing.T) {
	s := NewMemoryStore()
	id := Identity{Issuer: testIssuer, Subject: "123"}
	first := ensure(t, s, id)
	second := ensure(t, s, id)
	if first.ID != second.ID {
		t.Fatalf("IDs differ: %s, %s", first.ID, second.ID)
	}
}

func TestEnsureUpdates(t *testing.T) {
	s := NewMemoryStore()
	first := ensure(t, s, Identity{Issuer: testIssuer, Subject: "123", Email: "old@example.org", Name: "Anna"})
	second := ensure(t, s, Identity{Issuer: testIssuer, Subject: "123", Email: "new@example.org", Name: "Anna B."})
	if second.ID != first.ID {
		t.Fatalf("ID changed: %s -> %s", first.ID, second.ID)
	}
	if second.Email != "new@example.org" || second.Name != "Anna B." {
		t.Fatalf("not updated: %+v", second)
	}
	// The update is stored, not only returned.
	third := ensure(t, s, Identity{Issuer: testIssuer, Subject: "123"})
	if third.Email != "new@example.org" || third.Name != "Anna B." {
		t.Fatalf("update not stored: %+v", third)
	}
}

// Access tokens often carry no email or name (RFC 9068 does not require them):
// missing claims must not erase what is already known.
func TestEnsureKeepsValuesWhenClaimsMissing(t *testing.T) {
	s := NewMemoryStore()
	ensure(t, s, Identity{Issuer: testIssuer, Subject: "123", Email: "a@example.org", Name: "Anna"})
	u := ensure(t, s, Identity{Issuer: testIssuer, Subject: "123"})
	if u.Email != "a@example.org" || u.Name != "Anna" {
		t.Fatalf("values erased: %+v", u)
	}
}

// Subjects are only unique per issuer.
func TestEnsureIssuerMatters(t *testing.T) {
	s := NewMemoryStore()
	a := ensure(t, s, Identity{Issuer: testIssuer, Subject: "123"})
	b := ensure(t, s, Identity{Issuer: "https://other.example.org", Subject: "123"})
	if a.ID == b.ID {
		t.Fatal("different issuers share a user")
	}
}

func TestContext(t *testing.T) {
	u := User{ID: uuid.New(), Issuer: testIssuer, Subject: "123"}
	got, ok := FromContext(WithUser(context.Background(), u))
	if !ok || got != u {
		t.Fatalf("FromContext = %+v, %v; want %+v, true", got, ok, u)
	}
	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("FromContext on an empty context reports a user")
	}
}
