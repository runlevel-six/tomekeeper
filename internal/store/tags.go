package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// MaxTagName is how many characters a tag typed by a reader may have. Characters and not
// bytes, because the reader is told the number and can only count the first.
//
// Not a rule about the table. An import keeps the names another reader allowed.
const MaxTagName = 100

// Why AddTag refused a name.
var (
	ErrTagNameEmpty    = errors.New("a tag needs a name")
	ErrTagNameTooLong  = fmt.Errorf("a tag name has at most %d characters", MaxTagName)
	ErrTagNameUnusable = errors.New("a tag name has to be plain text")
)

// TagID identifies a tag. A distinct type for the same reason UserID is one: a
// bare int64 passed to the wrong parameter compiles.
type TagID int64

// Tag is one of a user's labels.
type Tag struct {
	ID    TagID
	Name  string
	Count int64
}

// EnsureTag returns the id of a user's tag, creating it if necessary.
//
// Names are trimmed and compared case-insensitively on the way in, so "Rust" and
// "rust" are one tag rather than two that look identical in a list. The first
// spelling wins, because it is the one the reader chose.
func (s *Store) EnsureTag(ctx context.Context, userID UserID, name string) (TagID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, fmt.Errorf("tag name must not be empty")
	}

	return ensureTag(ctx, s.pool, userID, name)
}

// rowQuerier is what the pool and a transaction have in common, as far as finding or
// making a tag needs.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ensureTag is EnsureTag for a name already trimmed, in or out of a transaction.
func ensureTag(ctx context.Context, q rowQuerier, userID UserID, name string) (TagID, error) {
	var id TagID

	// Case-insensitive lookup first, then insert. The unique index is on the exact
	// name, so this cannot be a single upsert without either a functional index or
	// accepting two casings of one tag.
	err := q.QueryRow(ctx,
		`SELECT id FROM tags WHERE user_id = $1 AND lower(name) = lower($2)`,
		userID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !IsNotFound(err) {
		return 0, fmt.Errorf("looking up tag %q for user %d: %w", name, userID, err)
	}

	if err := q.QueryRow(ctx, `
		INSERT INTO tags (user_id, name) VALUES ($1, $2)
		ON CONFLICT (user_id, name) DO UPDATE SET name = tags.name
		RETURNING id`, userID, name).Scan(&id); err != nil {
		return 0, fmt.Errorf("creating tag %q for user %d: %w", name, userID, err)
	}
	return id, nil
}

// ListTags returns a user's tags with how many of their articles carry each.
//
// The count joins through the article's visibility, not just article_tags, so a
// tag cannot report articles the reader can no longer see.
func (s *Store) ListTags(ctx context.Context, userID UserID) ([]Tag, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.name, count(a.id)
		FROM tags t
		LEFT JOIN article_tags at ON at.tag_id = t.id
		LEFT JOIN articles a ON a.id = at.article_id AND `+visibleArticles+`
		WHERE t.user_id = $1
		GROUP BY t.id, t.name
		ORDER BY t.name`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing tags for user %d: %w", userID, err)
	}
	defer rows.Close()

	var out []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Count); err != nil {
			return nil, fmt.Errorf("scanning a tag: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListTagNames returns a user's tags without their counts, in name order.
//
// For choosing among them: the suggestions on an article and the search filters. Both are
// drawn far more often than the counts are looked at, and the counts cost what the
// archive does. See ListCategoryNames, which is separate from its counts for that reason.
func (s *Store) ListTagNames(ctx context.Context, userID UserID) ([]Tag, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name FROM tags WHERE user_id = $1 ORDER BY name`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing tag names for user %d: %w", userID, err)
	}
	defer rows.Close()

	var out []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, fmt.Errorf("scanning a tag name: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTag returns one of the user's tags, without its count.
//
// Somebody else's is reported as not found, for the reason ArticleForUser gives.
func (s *Store) GetTag(ctx context.Context, userID UserID, id TagID) (Tag, error) {
	var t Tag
	if err := s.pool.QueryRow(ctx,
		`SELECT id, name FROM tags WHERE id = $2 AND user_id = $1`, userID, id,
	).Scan(&t.ID, &t.Name); err != nil {
		return Tag{}, fmt.Errorf("reading tag %d for user %d: %w", id, userID, err)
	}
	return t, nil
}

// TagsForArticle returns the user's tags on one article.
func (s *Store) TagsForArticle(ctx context.Context, userID UserID, id ArticleID) ([]Tag, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.name
		FROM article_tags at
		  JOIN tags t ON t.id = at.tag_id
		WHERE at.article_id = $2 AND t.user_id = $1
		ORDER BY t.name`, userID, id)
	if err != nil {
		return nil, fmt.Errorf("listing tags on article %d for user %d: %w", id, userID, err)
	}
	defer rows.Close()

	var out []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, fmt.Errorf("scanning an article tag: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TagArticle attaches one of the user's tags to an article they can see.
//
// Reports whether anything was written. False means the article is not visible or
// the tag is not theirs — `article_tags` has no user column, so the scoping has to
// come from both sides, and getting it from only one would let a reader label
// somebody else's article or borrow somebody else's tag.
func (s *Store) TagArticle(ctx context.Context, userID UserID, id ArticleID, tagID TagID) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO article_tags (article_id, tag_id)
		SELECT a.id, t.id
		FROM articles a, tags t
		WHERE a.id = $2 AND t.id = $3 AND t.user_id = $1 AND `+visibleArticles+`
		ON CONFLICT DO NOTHING`,
		userID, id, tagID)
	if err != nil {
		return false, fmt.Errorf("tagging article %d for user %d: %w", id, userID, err)
	}
	return tag.RowsAffected() > 0, nil
}

// AddTag puts a tag on an article by name, making the tag if the reader has none like it.
//
// The article is looked for first, so that asking about one the reader cannot see leaves
// no tag behind, and is answered as not found. A name that will not do is one of the
// ErrTagName errors. A tag that is already there is a success, and nothing is written.
func (s *Store) AddTag(ctx context.Context, userID UserID, id ArticleID, name string) error {
	return s.changeTags(ctx, userID, id, func(tx pgx.Tx) error {
		name, err := cleanTagName(name)
		if err != nil {
			return err
		}
		tagID, err := ensureTag(ctx, tx, userID, name)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO article_tags (article_id, tag_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING`, id, tagID); err != nil {
			return fmt.Errorf("tagging article %d for user %d: %w", id, userID, err)
		}
		return nil
	})
}

// cleanTagName is a name as a reader typed it, trimmed, or why it will not do.
func cleanTagName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", ErrTagNameEmpty
	case !utf8.ValidString(name) || strings.ContainsRune(name, 0):
		// PostgreSQL stores neither, and would say so as a server error.
		return "", ErrTagNameUnusable
	case utf8.RuneCountInString(name) > MaxTagName:
		return "", ErrTagNameTooLong
	}
	return name, nil
}

// UntagArticle removes one of the user's tags from an article, and the tag with it when
// no article carries it any more: a typing mistake would otherwise be suggested for good.
//
// Not found for an article the reader cannot see and for a tag that is not theirs. A tag
// of theirs that was not on the article is left as it is, and is a success.
func (s *Store) UntagArticle(ctx context.Context, userID UserID, id ArticleID, tagID TagID) error {
	return s.changeTags(ctx, userID, id, func(tx pgx.Tx) error {
		// Locked, so that whoever is putting this tag on another article has either
		// finished, and is counted below, or waits and finds it gone. An import does
		// that without the lock changeTags takes.
		var held TagID
		if err := tx.QueryRow(ctx,
			`SELECT id FROM tags WHERE id = $2 AND user_id = $1 FOR UPDATE`,
			userID, tagID).Scan(&held); err != nil {
			return fmt.Errorf("finding tag %d for user %d: %w", tagID, userID, err)
		}

		removed, err := tx.Exec(ctx,
			`DELETE FROM article_tags WHERE article_id = $1 AND tag_id = $2`, id, tagID)
		if err != nil {
			return fmt.Errorf("untagging article %d for user %d: %w", id, userID, err)
		}
		if removed.RowsAffected() == 0 {
			return nil
		}

		// Any article and not only a visible one. A tag on something out of reach comes
		// back with it when the reader subscribes again.
		if _, err := tx.Exec(ctx, `
			DELETE FROM tags t
			WHERE t.id = $2 AND t.user_id = $1
			  AND NOT EXISTS (SELECT 1 FROM article_tags at WHERE at.tag_id = t.id)`,
			userID, tagID); err != nil {
			return fmt.Errorf("deleting unused tag %d for user %d: %w", tagID, userID, err)
		}
		return nil
	})
}

// changeTags runs one change to an article's tags, once it is known that the reader can
// see the article, and all of it or nothing.
//
// One reader's changes go one at a time. The unique index is on the exact name, so two
// spellings of a new tag arriving together would otherwise each find nothing and both be
// made. The lock is one that inserting rows owned by the reader does not wait for.
func (s *Store) changeTags(ctx context.Context, userID UserID, id ArticleID, change func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting a change to the tags of article %d: %w", id, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
		return fmt.Errorf("locking the tags of user %d: %w", userID, err)
	}

	var seen ArticleID
	if err := tx.QueryRow(ctx,
		`SELECT a.id FROM articles a WHERE a.id = $2 AND `+visibleArticles,
		userID, id).Scan(&seen); err != nil {
		return fmt.Errorf("finding article %d for user %d: %w", id, userID, err)
	}

	if err := change(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("changing the tags of article %d: %w", id, err)
	}
	return nil
}
