package store_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/runlevel-six/tomekeeper/internal/dbtest"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// The stream-order index only helps while the query sorts on the very expression
// it was built over. Change streamSortKey, or the migration, and every list goes
// back to reading the whole archive — correct results, no error, just slow, which
// no other test would notice.
//
// A test database is a few rows, so the planner would rightly prefer a sequential
// scan whatever the indexes. Sequential scans and explicit sorts are therefore
// switched off for the transaction: what is being proved is that the index *can*
// serve this query, which is exactly the property drift would break.
func TestStreamUsesOrderIndex(t *testing.T) {
	pool, s, userID := dbtest.SetupWithUser(t)
	seedStream(t, s, userID, 5)

	for name, q := range map[string]store.StreamQuery{
		"everything": {},
		"unread":     {UnreadOnly: true},
		"a later page": {
			// Inside the range seedStream publishes over, so the cursor is real.
			BeforeSort: time.Date(2026, 8, 1, 12, 3, 0, 0, time.UTC),
			BeforeID:   1 << 40,
		},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("Begin() = %v", err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()

			for _, set := range []string{"SET LOCAL enable_seqscan = off", "SET LOCAL enable_sort = off"} {
				if _, err := tx.Exec(t.Context(), set); err != nil {
					t.Fatalf("%s: %v", set, err)
				}
			}

			query, args := store.StreamSQL(userID, q)
			rows, err := tx.Query(t.Context(), "EXPLAIN "+query, args...)
			if err != nil {
				t.Fatalf("EXPLAIN = %v", err)
			}
			var plan strings.Builder
			for rows.Next() {
				var line string
				if err := rows.Scan(&line); err != nil {
					t.Fatalf("scanning a plan line: %v", err)
				}
				plan.WriteString(line + "\n")
			}
			if err := rows.Err(); err != nil {
				t.Fatalf("reading the plan: %v", err)
			}

			// Both halves, because either alone passes when the index is useless.
			// With sequential scans disabled the planner will read the whole index as
			// a substitute for the table even when it cannot supply the order, then
			// sort — so the index appearing proves nothing. What matters is that the
			// page is read *in index order*: no sort on the stream's own key. (The
			// outer ORDER BY over the fifty chosen rows sorts on p.sort_at, which is
			// cheap and expected.)
			if !strings.Contains(plan.String(), "articles_stream_order_idx") ||
				strings.Contains(plan.String(), "Sort Key: (COALESCE(") {
				t.Errorf("the stream query is not read in articles_stream_order_idx order, so "+
					"every page sorts the whole archive. Has streamSortKey drifted from "+
					"migration 00024?\n%s", plan.String())
			}
		})
	}
}

// Migration 00025 recomputes EffectiveRule.RulesetKey in SQL for rules written
// before the column existed. If the two ever disagree, the backfill writes keys no
// body carries, and the rule-change sweep re-extracts that host every minute
// forever — the bug the migration exists to fix.
//
// The migration's own UPDATE is run, read out of the embedded file, rather than a
// copy of its expression.
func TestRuleKeyBackfillMatchesRulesetKey(t *testing.T) {
	pool, _, _ := dbtest.SetupWithUser(t)
	ctx := t.Context()

	raw, err := os.ReadFile("../db/migrations/00025_backfill_rule_keys.sql")
	if err != nil {
		t.Fatalf("reading the migration: %v", err)
	}
	up := string(raw)
	up = up[strings.Index(up, "-- +goose Up"):strings.Index(up, "-- +goose Down")]

	rules := map[string]store.EffectiveRule{
		"plain.example":     {ContentSelector: "article.post"},
		"strips.example":    {ContentSelector: "main", StripSelectors: []string{"nav", "aside", ".ad"}},
		"onlystrip.example": {StripSelectors: []string{"footer"}},
		// Byte order, not collation order: Go sorts "Z" before "a", and an
		// English collation would not.
		"order.example": {ContentSelector: "div", StripSelectors: []string{"a", "Z", "_b", "ä"}},
		"unicode.example": {ContentSelector: "section[data-name='café']",
			StripSelectors: []string{"[aria-label='Menü']"}},
		// An empty array and a NULL are both "no strip selectors" to Go.
		"emptyarray.example": {ContentSelector: "article", StripSelectors: []string{}},
		// Nothing to extract with — a rule that only sets fetch options.
		"empty.example": {},
	}

	for domain, rule := range rules {
		// Written as an old row would be: the key left at the column's default.
		// A nil slice goes in as NULL, which is what an old rule without strip
		// selectors holds; the empty-array case covers the other spelling.
		if _, err := pool.Exec(ctx, `
			INSERT INTO domain_rules (domain, content_selector, strip_selectors, ruleset_key)
			VALUES ($1, NULLIF($2, ''), $3, '')`,
			domain, rule.ContentSelector, rule.StripSelectors); err != nil {
			t.Fatalf("inserting the rule for %s: %v", domain, err)
		}
	}

	if _, err := pool.Exec(ctx, up); err != nil {
		t.Fatalf("running the backfill: %v", err)
	}

	for domain, rule := range rules {
		var got string
		if err := pool.QueryRow(ctx,
			`SELECT ruleset_key FROM domain_rules WHERE domain = $1`, domain).Scan(&got); err != nil {
			t.Fatalf("reading the key for %s: %v", domain, err)
		}
		if want := rule.RulesetKey(); got != want {
			t.Errorf("%s: backfilled key %q, Go computes %q", domain, got, want)
		}
	}
}
