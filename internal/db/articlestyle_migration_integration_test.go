package db_test

import (
	"os"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/dbtest"
)

// 00028's Down and Up, by hand in a transaction that is rolled back, for the reason
// TestUserIdentitiesMigrationRollsBackAndReapplies gives. The account is there before
// Up runs, so this is also what an upgrade does to one.
func TestArticleStyleMigrationRollsBackAndReapplies(t *testing.T) {
	pool, _, userID := dbtest.SetupWithUser(t)
	ctx := t.Context()

	raw, err := os.ReadFile("migrations/00028_article_style.sql")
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

	columns := func() int {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'users' AND data_type = 'text' AND is_nullable = 'NO'
			  AND column_name IN ('article_font', 'line_width', 'line_spacing')`).Scan(&n); err != nil {
			t.Fatalf("counting the columns: %v", err)
		}
		return n
	}

	if n := columns(); n != 3 {
		t.Fatalf("users has %d of the three columns after migrating", n)
	}
	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("running Down: %v", err)
	}
	if n := columns(); n != 0 {
		t.Fatalf("%d of the three columns survived Down", n)
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("running Up again: %v", err)
	}
	if n := columns(); n != 3 {
		t.Fatalf("users has %d of the three columns after re-running Up", n)
	}

	var font, width, spacing string
	if err := tx.QueryRow(ctx, `SELECT article_font, line_width, line_spacing FROM users WHERE id = $1`,
		userID).Scan(&font, &width, &spacing); err != nil {
		t.Fatalf("reading the account back: %v", err)
	}
	if font != "literata" || width != "normal" || spacing != "normal" {
		t.Errorf("an account from before the migration has %s, %s, %s, want the defaults", font, width, spacing)
	}
}
