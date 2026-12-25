package store_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

// tagNames returns what a reader's tags are called, which is what an article suggests.
func tagNames(t *testing.T, s *store.Store, userID store.UserID) string {
	t.Helper()

	tags, err := s.ListTagNames(t.Context(), userID)
	if err != nil {
		t.Fatalf("ListTagNames() = %v", err)
	}
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	return strings.Join(names, ",")
}

func tagsOn(t *testing.T, s *store.Store, userID store.UserID, id store.ArticleID) []store.Tag {
	t.Helper()

	tags, err := s.TagsForArticle(t.Context(), userID, id)
	if err != nil {
		t.Fatalf("TagsForArticle() = %v", err)
	}
	return tags
}

func TestAddTagIsOneTagWhateverTheCase(t *testing.T) {
	tr := setupTwoReaders(t)
	ctx := t.Context()

	for _, name := range []string{"Rust", "Rust", "  rust ", "RUST"} {
		if err := tr.store.AddTag(ctx, tr.alice, tr.aliceOnly, name); err != nil {
			t.Fatalf("AddTag(%q) = %v", name, err)
		}
	}
	if err := tr.store.AddTag(ctx, tr.alice, tr.shared, "rusT"); err != nil {
		t.Fatalf("AddTag() on a second article = %v", err)
	}

	if got := tagNames(t, tr.store, tr.alice); got != "Rust" {
		t.Errorf("tags = %q, want the first spelling alone", got)
	}
	if a, b := tagsOn(t, tr.store, tr.alice, tr.aliceOnly), tagsOn(t, tr.store, tr.alice, tr.shared); len(a) != 1 ||
		len(b) != 1 || a[0].ID != b[0].ID {
		t.Errorf("the two articles carry %v and %v, want one and the same tag", a, b)
	}
}

// Two spellings of a new tag at once. Without the lock each finds nothing and makes its own.
func TestAddTagAtOnceIsStillOneTag(t *testing.T) {
	tr := setupTwoReaders(t)

	names := []string{"Rust", "rust", "RUST", "rUST", "ruST", "RusT"}
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Go(func() {
			if err := tr.store.AddTag(t.Context(), tr.alice, tr.aliceOnly, name); err != nil {
				t.Errorf("AddTag(%q) = %v", name, err)
			}
		})
	}
	wg.Wait()

	if got := tagNames(t, tr.store, tr.alice); !strings.EqualFold(got, "rust") {
		t.Errorf("tags = %q, want one", got)
	}
}

func TestAddTagRefusesANameThatWillNotDo(t *testing.T) {
	tr := setupTwoReaders(t)
	ctx := t.Context()

	for _, c := range []struct {
		name string
		want error
	}{
		{"", store.ErrTagNameEmpty},
		{" \t ", store.ErrTagNameEmpty},
		{strings.Repeat("é", store.MaxTagName+1), store.ErrTagNameTooLong},
		{"a\x00b", store.ErrTagNameUnusable},
		{"a\xffb", store.ErrTagNameUnusable},
	} {
		if err := tr.store.AddTag(ctx, tr.alice, tr.aliceOnly, c.name); !errors.Is(err, c.want) {
			t.Errorf("AddTag(%q) = %v, want %v", c.name, err, c.want)
		}
	}
	if got := tagNames(t, tr.store, tr.alice); got != "" {
		t.Errorf("a refused name left the tags %q", got)
	}

	// Characters, not bytes, and counted after the trim.
	longest := strings.Repeat("é", store.MaxTagName)
	if err := tr.store.AddTag(ctx, tr.alice, tr.aliceOnly, " "+longest+" "); err != nil {
		t.Errorf("AddTag() with %d characters = %v", store.MaxTagName, err)
	}
}

func TestUntagArticleDeletesTheTagWithItsLastArticle(t *testing.T) {
	tr := setupTwoReaders(t)
	ctx := t.Context()

	for _, id := range []store.ArticleID{tr.aliceOnly, tr.shared} {
		if err := tr.store.AddTag(ctx, tr.alice, id, "Rsut"); err != nil {
			t.Fatalf("AddTag() = %v", err)
		}
	}
	tag := tagsOn(t, tr.store, tr.alice, tr.shared)[0].ID

	if err := tr.store.UntagArticle(ctx, tr.alice, tr.aliceOnly, tag); err != nil {
		t.Fatalf("UntagArticle() = %v", err)
	}
	if got := tagNames(t, tr.store, tr.alice); got != "Rsut" {
		t.Fatalf("tags = %q, but an article still carries it", got)
	}
	// Taking it off an article that no longer has it is nothing, and deletes nothing.
	if err := tr.store.UntagArticle(ctx, tr.alice, tr.aliceOnly, tag); err != nil {
		t.Errorf("UntagArticle() again = %v", err)
	}
	if len(tagsOn(t, tr.store, tr.alice, tr.shared)) != 1 {
		t.Error("the other article lost its tag")
	}

	if err := tr.store.UntagArticle(ctx, tr.alice, tr.shared, tag); err != nil {
		t.Fatalf("UntagArticle() = %v", err)
	}
	if got := tagNames(t, tr.store, tr.alice); got != "" {
		t.Errorf("tags = %q after the last article lost it", got)
	}
}

// A tag on an article that has gone out of reach is still carried by it.
func TestUntagArticleKeepsATagOnAnArticleOutOfReach(t *testing.T) {
	tr := setupTwoReaders(t)
	ctx := t.Context()

	if err := tr.store.AddTag(ctx, tr.alice, tr.aliceOnly, "keep"); err != nil {
		t.Fatalf("AddTag() = %v", err)
	}
	tag := tagsOn(t, tr.store, tr.alice, tr.aliceOnly)[0].ID
	if _, err := tr.store.Pool().Exec(ctx,
		`INSERT INTO article_tags (article_id, tag_id) VALUES ($1, $2)`, tr.bobOnly, tag); err != nil {
		t.Fatalf("tagging an article out of reach: %v", err)
	}

	if err := tr.store.UntagArticle(ctx, tr.alice, tr.aliceOnly, tag); err != nil {
		t.Fatalf("UntagArticle() = %v", err)
	}
	if got := tagNames(t, tr.store, tr.alice); got != "keep" {
		t.Errorf("tags = %q, want the tag kept for the article that still has it", got)
	}
}

func TestTaggingIsScopedToTheReader(t *testing.T) {
	tr := setupTwoReaders(t)
	ctx := t.Context()

	if err := tr.store.AddTag(ctx, tr.alice, tr.bobOnly, "stray"); !store.IsNotFound(err) {
		t.Errorf("tagging an article out of sight = %v, want not found", err)
	}
	// The article comes first: a bad name must not say that it exists.
	if err := tr.store.AddTag(ctx, tr.alice, tr.bobOnly, ""); !store.IsNotFound(err) {
		t.Errorf("an empty name on an article out of sight = %v, want not found", err)
	}
	if got := tagNames(t, tr.store, tr.alice); got != "" {
		t.Errorf("a refused request made the tags %q", got)
	}

	if err := tr.store.AddTag(ctx, tr.bob, tr.shared, "bobs"); err != nil {
		t.Fatalf("AddTag(bob) = %v", err)
	}
	bobs := tagsOn(t, tr.store, tr.bob, tr.shared)[0].ID

	if err := tr.store.UntagArticle(ctx, tr.alice, tr.shared, bobs); !store.IsNotFound(err) {
		t.Errorf("removing another reader's tag = %v, want not found", err)
	}
	if err := tr.store.UntagArticle(ctx, tr.bob, tr.aliceOnly, bobs); !store.IsNotFound(err) {
		t.Errorf("untagging an article out of sight = %v, want not found", err)
	}
	if _, err := tr.store.GetTag(ctx, tr.alice, bobs); !store.IsNotFound(err) {
		t.Errorf("GetTag() for another reader's tag = %v, want not found", err)
	}
	if got := tagNames(t, tr.store, tr.alice); got != "" {
		t.Errorf("Alice is offered %q", got)
	}
	if len(tagsOn(t, tr.store, tr.bob, tr.shared)) != 1 {
		t.Error("Bob's tag did not survive Alice")
	}
}
