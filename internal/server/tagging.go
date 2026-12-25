package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

// Tagging, from the header of an article and nowhere else.
//
// Forms, like every other control here. With no script one is answered by going back to
// the article, and a name that will not do by the article with the reason on it. With the
// script it is answered by the control alone, which htmx puts where the old one was, so
// that neither the article nor the place in it is touched.
//
// Tags change nothing about how long an article is kept. See docs/reference/retention.md.

// tagControl is an article's tags and the means to change them.
type tagControl struct {
	ArticleID store.ArticleID
	Tags      []store.Tag

	// Suggestions are the reader's other tags. The ones already here would be no help.
	Suggestions []string

	// From is the list the article was opened from. In the address of both forms, which
	// is how the answer can lead back to the same page.
	From string

	// Open draws the part that adds a tag open, for a reader who has just used it.
	Open bool

	// Removed puts focus back on the control, whose button has just gone.
	Removed bool

	// Refused is the last name, when it would not do.
	Refused tagRefusal
}

// tagRefusal is a name that was not made a tag, and why, in the reader's terms.
type tagRefusal struct {
	Name    string
	Problem string
}

// ElementID is the id htmx finds the control by.
func (c tagControl) ElementID() string {
	return "tags-" + strconv.FormatInt(int64(c.ArticleID), 10)
}

// articlePath is the article as it was opened.
func (c tagControl) articlePath() string { return c.path("") }

// AddPath is where a new tag is sent, and RemovePath where one is taken off.
func (c tagControl) AddPath() string { return c.path("/tags") }

func (c tagControl) RemovePath(id store.TagID) string {
	return c.path("/tags/" + strconv.FormatInt(int64(id), 10) + "/remove")
}

func (c tagControl) path(rest string) string {
	path := "/articles/" + strconv.FormatInt(int64(c.ArticleID), 10) + rest
	if c.From == "" {
		return path
	}
	return path + "?" + url.Values{"from": {c.From}}.Encode()
}

// tagControlFor is the control for one article, given the tags it has.
func (s *Server) tagControlFor(ctx context.Context, userID store.UserID, id store.ArticleID,
	from string, tags []store.Tag,
) tagControl {
	c := tagControl{ArticleID: id, Tags: tags, From: from}

	names, err := s.store.ListTagNames(ctx, userID)
	if err != nil {
		// Costs the suggestions. A name can still be typed.
		s.log.Warn("listing tag names for suggestions failed", "article_id", id, "error", err)
	}
	for _, tag := range names {
		if !slices.ContainsFunc(tags, func(t store.Tag) bool { return t.ID == tag.ID }) {
			c.Suggestions = append(c.Suggestions, tag.Name)
		}
	}
	return c
}

func (s *Server) handleAddTag(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "that form could not be read", http.StatusBadRequest)
		return
	}

	name := r.PostFormValue("name")
	err := s.store.AddTag(r.Context(), signedInUser(r), store.ArticleID(id), name)

	refused := tagRefusal{Name: name}
	switch {
	case errors.Is(err, store.ErrTagNameEmpty):
		refused.Problem = "Type a name for the tag."
	case errors.Is(err, store.ErrTagNameTooLong):
		refused.Problem = fmt.Sprintf("That name is too long. A tag can have at most %d characters.", store.MaxTagName)
	case errors.Is(err, store.ErrTagNameUnusable):
		// Whatever it was, it cannot be shown back.
		refused = tagRefusal{Problem: "That name could not be read. Type it as plain text."}
	case err != nil:
		s.notFoundOrError(w, r, err, "adding a tag")
		return
	}
	s.answerTagging(w, r, store.ArticleID(id), tagControl{Open: true, Refused: refused})
}

func (s *Server) handleRemoveTag(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	tagID, tagOK := pathID(r, "tag")
	if !ok || !tagOK {
		http.NotFound(w, r)
		return
	}

	if err := s.store.UntagArticle(r.Context(), signedInUser(r), store.ArticleID(id), store.TagID(tagID)); err != nil {
		s.notFoundOrError(w, r, err, "removing a tag")
		return
	}
	s.answerTagging(w, r, store.ArticleID(id), tagControl{Removed: true})
}

// answerTagging shows the article's tags after a change, or after a name was refused.
// state is how the control is to be drawn, for the script; a page is drawn as it always is.
func (s *Server) answerTagging(w http.ResponseWriter, r *http.Request, id store.ArticleID, state tagControl) {
	from := r.URL.Query().Get("from")

	if !isHTMX(r) {
		if state.Refused.Problem != "" {
			s.serveArticle(w, r, id, articleOutcome{Tagging: state.Refused})
			return
		}
		http.Redirect(w, r, tagControl{ArticleID: id, From: from}.articlePath(), http.StatusSeeOther)
		return
	}

	userID := signedInUser(r)
	tags, err := s.store.TagsForArticle(r.Context(), userID, id)
	if err != nil {
		s.notFoundOrError(w, r, err, "reading an article's tags after changing them")
		return
	}
	control := s.tagControlFor(r.Context(), userID, id, from, tags)
	control.Open, control.Removed, control.Refused = state.Open, state.Removed, state.Refused
	// A refusal is a 200 here, because htmx puts nothing on the page for an error.
	s.renderFragment(w, http.StatusOK, "article-tags", control)
}
