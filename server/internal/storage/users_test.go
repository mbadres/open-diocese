package storage

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/server/internal/user"
)

var _ user.Store = (*Users)(nil)

const testIssuer = "https://id.example.org"

// newUsers returns a user store on the emptied test database (see newClient).
func newUsers(t *testing.T) *Users {
	t.Helper()
	return NewUsers(newClient(t))
}

func ensure(t *testing.T, s *Users, id user.Identity) user.User {
	t.Helper()
	u, err := s.Ensure(context.Background(), id)
	if err != nil {
		t.Fatalf("Ensure(%+v): %v", id, err)
	}
	return u
}

func TestEnsureCreates(t *testing.T) {
	u := ensure(t, newUsers(t), user.Identity{
		Issuer: testIssuer, Subject: "123", Email: "anna@example.org", Name: "Anna Beispiel",
	})
	if u.ID == uuid.Nil {
		t.Fatal("ID is nil")
	}
	want := user.User{
		ID: u.ID, Issuer: testIssuer, Subject: "123", Email: "anna@example.org", Name: "Anna Beispiel",
	}
	if u != want {
		t.Fatalf("Ensure = %+v, want %+v", u, want)
	}
}

func TestEnsureSameUser(t *testing.T) {
	s := newUsers(t)
	id := user.Identity{Issuer: testIssuer, Subject: "123"}
	first := ensure(t, s, id)
	second := ensure(t, s, id)
	if first.ID != second.ID {
		t.Fatalf("IDs differ: %s, %s", first.ID, second.ID)
	}
}

func TestEnsureUpdates(t *testing.T) {
	s := newUsers(t)
	first := ensure(t, s, user.Identity{Issuer: testIssuer, Subject: "123", Email: "old@example.org", Name: "Anna"})
	second := ensure(t, s, user.Identity{Issuer: testIssuer, Subject: "123", Email: "new@example.org", Name: "Anna B."})
	if second.ID != first.ID {
		t.Fatalf("ID changed: %s -> %s", first.ID, second.ID)
	}
	if second.Email != "new@example.org" || second.Name != "Anna B." {
		t.Fatalf("not updated: %+v", second)
	}
	// The update is stored, not only returned.
	third := ensure(t, s, user.Identity{Issuer: testIssuer, Subject: "123"})
	if third.Email != "new@example.org" || third.Name != "Anna B." {
		t.Fatalf("update not stored: %+v", third)
	}
}

// Access tokens often carry no email or name: missing claims must not erase what is
// already known.
func TestEnsureKeepsValuesWhenClaimsMissing(t *testing.T) {
	s := newUsers(t)
	ensure(t, s, user.Identity{Issuer: testIssuer, Subject: "123", Email: "a@example.org", Name: "Anna"})
	u := ensure(t, s, user.Identity{Issuer: testIssuer, Subject: "123"})
	if u.Email != "a@example.org" || u.Name != "Anna" {
		t.Fatalf("values erased: %+v", u)
	}
}

// Subjects are only unique per issuer.
func TestEnsureIssuerMatters(t *testing.T) {
	s := newUsers(t)
	a := ensure(t, s, user.Identity{Issuer: testIssuer, Subject: "123"})
	b := ensure(t, s, user.Identity{Issuer: "https://other.example.org", Subject: "123"})
	if a.ID == b.ID {
		t.Fatal("different issuers share a user")
	}
}

// Several first requests of a new user at the same time (e.g. two browser tabs) must
// all get the same user, without an error from the unique index.
func TestEnsureConcurrent(t *testing.T) {
	s := newUsers(t)
	ctx := context.Background()
	id := user.Identity{Issuer: testIssuer, Subject: "123", Email: "anna@example.org"}

	const n = 10
	ids := make([]uuid.UUID, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			u, err := s.Ensure(ctx, id)
			ids[i], errs[i] = u.ID, err // each goroutine writes only its own index
		})
	}
	wg.Wait()

	for i := range n {
		if errs[i] != nil {
			t.Errorf("Ensure #%d: %v", i, errs[i])
		}
		if ids[i] != ids[0] {
			t.Errorf("Ensure #%d: ID %s, want %s", i, ids[i], ids[0])
		}
	}
	count, err := s.c.User.Query().Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("%d users stored, want 1", count)
	}
}

// Overlong optional claims must not lock a user out: the name is cut at a character
// boundary, an overlong email is ignored (a cut address would be a wrong one).
func TestEnsureOverlongClaims(t *testing.T) {
	s := newUsers(t)
	id := user.Identity{
		Issuer: testIssuer, Subject: "123",
		Email: strings.Repeat("a", 320) + "@example.org",
		Name:  strings.Repeat("ü", 200), // 400 bytes; byte 255 is inside a character
	}
	wantName := strings.Repeat("ü", 127)
	for range 2 { // create, then find
		u := ensure(t, s, id)
		if u.Name != wantName {
			t.Errorf("Name = %q, want %q", u.Name, wantName)
		}
		if u.Email != "" {
			t.Errorf("Email = %q, want empty", u.Email)
		}
	}

	// An overlong email does not replace a known one either.
	ensure(t, s, user.Identity{Issuer: testIssuer, Subject: "123", Email: "anna@example.org"})
	if u := ensure(t, s, id); u.Email != "anna@example.org" {
		t.Errorf("Email = %q, want the stored one", u.Email)
	}
}
