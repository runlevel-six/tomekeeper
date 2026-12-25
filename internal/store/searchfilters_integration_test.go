package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/runlevel-six/tomekeeper/internal/dbtest"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// Each filter alone and several at once, over articles that all match the words.
func TestSearchFilters(t *testing.T) {
	_, s, userID := dbtest.SetupWithUser(t)
	ctx := t.Context()

	feed := func(slug, category string) store.FeedID {
		id, _, err := s.UpsertFeed(ctx, userID, store.FeedParams{
			FeedURL: "https://example.com/" + slug + ".xml", Title: slug, Category: category,
		})
		if err != nil {
			t.Fatalf("UpsertFeed() = %v", err)
		}
		return id
	}
	comics, loose := feed("comics", "Comics"), feed("loose", "")

	names := map[store.ArticleID]string{}
	add := func(name string, feedID store.FeedID, published string) store.ArticleID {
		id := searchable(t, s, userID, feedID, name, name, "A shared topic appears here.")
		at, err := time.Parse(time.RFC3339Nano, published)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Pool().Exec(ctx, `UPDATE articles SET published_at = $2 WHERE id = $1`, id, at); err != nil {
			t.Fatal(err)
		}
		names[id] = name
		return id
	}
	// Either side of both ends of 10 to 12 March, to the smallest step there is.
	add("before", comics, "2026-03-09T23:59:59.999999Z")
	first := add("first", comics, "2026-03-10T00:00:00Z")
	last := add("last", loose, "2026-03-12T23:59:59.999999Z")
	add("after", loose, "2026-03-13T00:00:00Z")
	// The date a list sorts by is when it arrived, for an article that gives none.
	undated := add("undated", loose, "2026-03-11T00:00:00Z")
	if _, err := s.Pool().Exec(ctx, `UPDATE articles SET first_seen_at = published_at, published_at = NULL
		WHERE id = $1`, undated); err != nil {
		t.Fatal(err)
	}

	if err := s.AddTag(ctx, userID, first, "keep"); err != nil {
		t.Fatalf("AddTag() = %v", err)
	}
	if err := s.AddTag(ctx, userID, last, "keep"); err != nil {
		t.Fatalf("AddTag() = %v", err)
	}
	tag := tagsOn(t, s, userID, first)[0].ID
	if _, err := s.SetStarred(ctx, userID, last, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRead(ctx, userID, last, true); err != nil {
		t.Fatal(err)
	}

	// A time of day in either end is ignored, and the day is the UTC one.
	from := time.Date(2026, 3, 10, 17, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 12, 1, 0, 0, 0, time.UTC)

	for _, c := range []struct {
		name string
		q    store.SearchQuery
		want []string
	}{
		{"none", store.SearchQuery{}, []string{"after", "before", "first", "last", "undated"}},
		{"feed", store.SearchQuery{FeedID: comics}, []string{"before", "first"}},
		{"category", store.SearchQuery{Category: "Comics", Categorized: true}, []string{"before", "first"}},
		{"no category", store.SearchQuery{Categorized: true}, []string{"after", "last", "undated"}},
		{"tag", store.SearchQuery{TagID: tag}, []string{"first", "last"}},
		{"from", store.SearchQuery{From: &from}, []string{"after", "first", "last", "undated"}},
		{"to", store.SearchQuery{To: &to}, []string{"before", "first", "last", "undated"}},
		{"both dates", store.SearchQuery{From: &from, To: &to}, []string{"first", "last", "undated"}},
		{"unread", store.SearchQuery{UnreadOnly: true}, []string{"after", "before", "first", "undated"}},
		{"unread, with what was just read", store.SearchQuery{UnreadOnly: true, ReadWithin: time.Hour},
			[]string{"after", "before", "first", "last", "undated"}},
		{"starred", store.SearchQuery{StarredOnly: true}, []string{"last"}},
		{"tag and feed", store.SearchQuery{TagID: tag, FeedID: comics}, []string{"first"}},
		{"everything at once", store.SearchQuery{
			FeedID: loose, Categorized: true, TagID: tag, StarredOnly: true, From: &from, To: &to,
		}, []string{"last"}},
		{"everything at once, and unread", store.SearchQuery{
			FeedID: loose, Categorized: true, TagID: tag, StarredOnly: true, From: &from, To: &to, UnreadOnly: true,
		}, nil},
	} {
		c.q.Text = "shared topic"
		hits, err := s.Search().Query(ctx, userID, c.q)
		if err != nil {
			t.Fatalf("%s: Query() = %v", c.name, err)
		}
		var got []string
		for _, h := range hits {
			got = append(got, names[h.ArticleID])
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: found %v, want %v", c.name, got, c.want)
		}

		c.q.Text = " "
		if hits, err := s.Search().Query(ctx, userID, c.q); err != nil || len(hits) != 0 {
			t.Errorf("%s: with no words found %d, %v, want nothing", c.name, len(hits), err)
		}
	}
}

// Alice and Bob share an article. What Bob filed it under must not find it for Alice.
func TestSearchFiltersAreScopedToTheReader(t *testing.T) {
	tr := setupTwoReaders(t)
	ctx := t.Context()

	if _, err := tr.store.Pool().Exec(ctx,
		`UPDATE article_content SET content_text = 'an axolotl' WHERE article_id = $1`, tr.shared); err != nil {
		t.Fatal(err)
	}
	if err := tr.store.AddTag(ctx, tr.bob, tr.shared, "bobs"); err != nil {
		t.Fatal(err)
	}
	category, err := tr.store.CreateCategory(ctx, tr.bob, "Bob's Folder")
	if err != nil {
		t.Fatal(err)
	}
	if err := tr.store.SetFeedCategory(ctx, tr.bob, tr.bobFeed, &category); err != nil {
		t.Fatal(err)
	}

	for name, q := range map[string]store.SearchQuery{
		"feed":     {FeedID: tr.bobFeed},
		"category": {Category: "Bob's Folder", Categorized: true},
		"tag":      {TagID: tagsOn(t, tr.store, tr.bob, tr.shared)[0].ID},
	} {
		q.Text = "axolotl"
		if hits, err := tr.store.Search().Query(ctx, tr.bob, q); err != nil || len(hits) != 1 {
			t.Errorf("%s: Bob found %d, %v, so this proves nothing", name, len(hits), err)
		}
		if hits, err := tr.store.Search().Query(ctx, tr.alice, q); err != nil || len(hits) != 0 {
			t.Errorf("%s: Alice found %d, %v, by what only Bob has", name, len(hits), err)
		}
	}
	if _, err := tr.store.CategoryName(ctx, tr.alice, category); !store.IsNotFound(err) {
		t.Errorf("CategoryName() for another reader's category = %v, want not found", err)
	}
}
