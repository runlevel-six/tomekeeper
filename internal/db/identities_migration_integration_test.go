package db_test

import (
	"os"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/dbtest"
)

// 00027's Down and Up, run by hand inside a transaction that is rolled back.
//
// Not through goose, for the reason TestSchemaStateUpToDate gives: the
// integration tests share one database, and moving its recorded version would
// break every other package. The SQL is what goose would run, so running it
// directly is the same test without the shared damage.
func TestUserIdentitiesMigrationRollsBackAndReapplies(t *testing.T) {
	pool, _, userID := dbtest.SetupWithUser(t)
	ctx := t.Context()

	raw, err := os.ReadFile("migrations/00027_user_identities.sql")
	if err != nil {
		t.Fatalf("reading the migration: %v", err)
	}
	up, down, ok := strings.Cut(string(raw), "-- +goose Down")
	if !ok {
		t.Fatal("the migration has no goose Down section")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin() = %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	exists := func() bool {
		t.Helper()
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass('public.user_identities') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("checking for the table: %v", err)
		}
		return ok
	}

	if !exists() {
		t.Fatal("user_identities is missing after migrating")
	}
	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("running Down: %v", err)
	}
	if exists() {
		t.Fatal("user_identities survived Down")
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("running Up again: %v", err)
	}
	if !exists() {
		t.Fatal("user_identities is missing after re-running Up")
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO user_identities (user_id, issuer, subject) VALUES ($1, 'https://idp', 'abc')`, userID); err != nil {
		t.Fatalf("inserting an identity: %v", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("deleting the user: %v", err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM user_identities`).Scan(&n); err != nil {
		t.Fatalf("counting identities: %v", err)
	}
	if n != 0 {
		t.Errorf("%d identities outlived their user", n)
	}
}
