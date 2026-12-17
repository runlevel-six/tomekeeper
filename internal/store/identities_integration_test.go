package store_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/runlevel-six/tomekeeper/internal/dbtest"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

func TestIdentityLinking(t *testing.T) {
	_, s, userID := dbtest.SetupWithUser(t)
	ctx := t.Context()
	sys := s.System()

	const iss = "https://idp.example"
	if _, err := sys.IdentityAccount(ctx, iss, "alice"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("IdentityAccount() before linking = %v, want ErrNoRows", err)
	}

	if err := sys.LinkIdentity(ctx, userID, iss, "alice"); err != nil {
		t.Fatalf("LinkIdentity() = %v", err)
	}
	// Again, for the same account: not an error.
	if err := sys.LinkIdentity(ctx, userID, iss, "alice"); err != nil {
		t.Fatalf("LinkIdentity() again = %v", err)
	}
	a, err := sys.IdentityAccount(ctx, iss, "alice")
	if err != nil || a.ID != userID {
		t.Fatalf("IdentityAccount() = %v, %v; want user %d", a.ID, err, userID)
	}
	if err := sys.TouchIdentity(ctx, iss, "alice"); err != nil {
		t.Fatalf("TouchIdentity() = %v", err)
	}
	ids, err := sys.Identities(ctx, userID)
	if err != nil || len(ids) != 1 || ids[0].Subject != "alice" || ids[0].LastUsedAt == nil {
		t.Fatalf("Identities() = %+v, %v", ids, err)
	}

	if err := sys.LinkIdentity(ctx, userID, iss, "someone-else"); !errors.Is(err, store.ErrAlreadyLinked) {
		t.Errorf("a second identity from one issuer = %v, want ErrAlreadyLinked", err)
	}

	other, err := sys.CreateUser(ctx, "bob", store.RoleReader)
	if err != nil {
		t.Fatalf("CreateUser() = %v", err)
	}
	if err := sys.LinkIdentity(ctx, other, iss, "alice"); !errors.Is(err, store.ErrIdentityTaken) {
		t.Errorf("linking an identity owned elsewhere = %v, want ErrIdentityTaken", err)
	}

	n, err := sys.UnlinkIdentity(ctx, userID, iss)
	if err != nil || n != 1 {
		t.Fatalf("UnlinkIdentity() = %d, %v", n, err)
	}
	if _, err := sys.IdentityAccount(ctx, iss, "alice"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("IdentityAccount() after unlinking = %v, want ErrNoRows", err)
	}
}

func TestDeletingAUserRemovesTheirIdentities(t *testing.T) {
	_, s, _ := dbtest.SetupWithUser(t)
	ctx := t.Context()
	sys := s.System()

	// A reader, so the deletion is not refused for removing the last administrator.
	id, err := sys.CreateUser(ctx, "carol", store.RoleReader)
	if err != nil {
		t.Fatalf("CreateUser() = %v", err)
	}
	if err := sys.LinkIdentity(ctx, id, "https://idp.example", "carol"); err != nil {
		t.Fatalf("LinkIdentity() = %v", err)
	}
	if err := sys.DeleteUser(ctx, id); err != nil {
		t.Fatalf("DeleteUser() = %v", err)
	}
	ids, err := sys.Identities(ctx, 0)
	if err != nil {
		t.Fatalf("Identities() = %v", err)
	}
	if len(ids) != 0 {
		t.Errorf("identities outlived their account: %+v", ids)
	}
}
