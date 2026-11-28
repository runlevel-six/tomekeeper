package jobs

import (
	"bytes"
	"compress/gzip"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/runlevel-six/tomekeeper/internal/blob"
	"github.com/runlevel-six/tomekeeper/internal/dbtest"
	"github.com/runlevel-six/tomekeeper/internal/extract"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// A slot the extractors cannot fill is offered by the rule-change sweep once per
// change of rules, not on every pass.
//
// The live case this was written for: three articles whose pages "produced no
// content", offered by StaleBodies every minute and re-extracted every minute, for
// as long as the archive ran. Both halves of the loop are exercised for real here —
// the worker's attempt and the sweep's question — because the bug lived in the gap
// between them: the job did its best and recorded nothing the sweep could read.
func TestTheSweepStopsOfferingWhatCannotBeExtracted(t *testing.T) {
	_, s, alice := dbtest.SetupWithUser(t)
	ctx := t.Context()
	system := s.System()

	blobs, err := blob.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatalf("NewFilesystem() = %v", err)
	}
	worker := &ExtractArticleWorker{
		store: s, blobs: blobs, extractor: extract.New(), log: slog.New(slog.DiscardHandler),
	}
	run := func(t *testing.T, id store.ArticleID, reader store.UserID) {
		t.Helper()
		err := worker.Work(ctx, &river.Job[ExtractArticleArgs]{
			JobRow: &rivertype.JobRow{},
			Args:   ExtractArticleArgs{ArticleID: int64(id), UserID: int64(reader)},
		})
		// No river client here, so a successful run's localization tail reports
		// itself; everything under test has happened by then.
		if err != nil && !strings.Contains(err.Error(), "no river client") {
			t.Fatalf("Work(article %d, reader %d) = %v", id, reader, err)
		}
	}
	offered := func(t *testing.T, id store.ArticleID, owner store.UserID) bool {
		t.Helper()
		stale, err := system.StaleBodies(ctx, 100)
		if err != nil {
			t.Fatalf("StaleBodies() = %v", err)
		}
		for _, b := range stale {
			if b.ID == id && b.UserID == owner {
				return true
			}
		}
		return false
	}

	t.Run("the household's page that nothing can read", func(t *testing.T) {
		// Too little on the page for any rung, and no feed body to fall back on.
		id := storedPage(ctx, t, s, blobs, alice, "https://empty.example/story",
			`<html><body><p>Subscribe to read.</p></body></html>`)
		if err := system.UpsertDomainRule(ctx, store.DomainRule{
			Domain: "empty.example", ContentSelector: "article.story",
		}); err != nil {
			t.Fatalf("UpsertDomainRule() = %v", err)
		}

		// Untried, so the sweep must offer it: this is the backstop doing its job.
		if !offered(t, id, store.HouseholdRule) {
			t.Fatal("an untried bodyless article under a rule is not offered; the test proves nothing")
		}

		run(t, id, store.HouseholdRule)
		if _, err := s.CurrentContent(ctx, id, store.Household()); err == nil {
			t.Fatal("the page extracted after all; the test needs one that cannot")
		}

		if offered(t, id, store.HouseholdRule) {
			t.Error("the sweep offers the article again after it was tried under the current rules " +
				"— it will be re-extracted every minute, forever")
		}

		// A different rule is a reason to try again.
		if err := system.UpsertDomainRule(ctx, store.DomainRule{
			Domain: "empty.example", ContentSelector: "main",
		}); err != nil {
			t.Fatalf("UpsertDomainRule(changed) = %v", err)
		}
		if !offered(t, id, store.HouseholdRule) {
			t.Error("changing the rule did not make the article a candidate again")
		}
	})

	t.Run("a reader's slot on a page nothing can read", func(t *testing.T) {
		// A reader's rule on a page no rung can read leaves their slot empty — they
		// fall back to the household's (here, nothing), which is intended — and an
		// empty slot is the loop again, one reader at a time. (A selector that merely
		// matches nothing on a readable page is not this case: the ladder falls
		// through and the reader gets a body of their own.)
		id := storedPage(ctx, t, s, blobs, alice, "https://paywall.example/story",
			`<html><body><p>Log in to continue.</p></body></html>`)
		run(t, id, store.HouseholdRule)

		if err := system.UpsertReaderRule(ctx, alice, store.DomainRule{
			Domain: "paywall.example", ContentSelector: "div.article-body",
		}); err != nil {
			t.Fatalf("UpsertReaderRule() = %v", err)
		}
		if !offered(t, id, alice) {
			t.Fatal("alice's untried slot is not offered; the test proves nothing")
		}

		run(t, id, alice)
		if _, err := s.CurrentContent(ctx, id, store.Owned(alice)); err == nil {
			t.Fatal("alice got a body of her own; the test needs a page nothing can read")
		}

		if offered(t, id, alice) {
			t.Error("alice's slot is offered again after being tried under her current rule")
		}
		// Her attempt is hers: it says nothing about the household's slot, which was
		// tried under no rule — and no household rule names this host, so the
		// household is not the sweep's business here at all.
		if offered(t, id, store.HouseholdRule) {
			t.Error("the household's slot is offered on a host with no household rule")
		}
	})
}

// storedPage archives one page the way a fetch would and subscribes a reader to it.
//
// Takes the caller's context rather than making its own from t: it is called from
// subtests, whose t would give it a different context from the one the rest of the
// test runs under — which contextcheck rightly objects to.
func storedPage(
	ctx context.Context, t *testing.T,
	s *store.Store, blobs blob.Store, reader store.UserID, url, html string,
) store.ArticleID {
	t.Helper()

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write([]byte(html)); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	path := "articles/test/" + strings.NewReplacer("https://", "", "/", "-").Replace(url) + "/raw.html.gz"
	if err := blobs.Put(ctx, path, bytes.NewReader(gz.Bytes())); err != nil {
		t.Fatalf("Put() = %v", err)
	}

	id, _, err := s.UpsertArticle(ctx, store.ArticleParams{URLCanonical: url, URLOriginal: url, Title: "Story"})
	if err != nil {
		t.Fatalf("UpsertArticle() = %v", err)
	}
	if err := s.RecordFetchSuccess(ctx, id, store.FetchedPage{SHA: "sha-" + path, Path: path}); err != nil {
		t.Fatalf("RecordFetchSuccess() = %v", err)
	}
	// The subscription inline rather than through subscribe, which makes its own
	// context for the same reason this function no longer does.
	feedID, _, err := s.UpsertFeed(ctx, reader, store.FeedParams{FeedURL: url + ".xml", Title: "Example"})
	if err != nil {
		t.Fatalf("UpsertFeed() = %v", err)
	}
	if _, err := s.InsertFeedItem(ctx, reader, store.FeedItemParams{
		FeedID: feedID, ArticleID: id, GUID: url, Title: "Story",
	}); err != nil {
		t.Fatalf("InsertFeedItem() = %v", err)
	}
	return id
}
