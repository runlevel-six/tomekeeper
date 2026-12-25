package server

import (
	"bytes"
	"net/http"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

// A list and the article opened from it, side by side on a screen with room for
// both.
//
// Everything here is an addition to pages that work without it. A list and an article
// are still documents with URLs of their own, and that is what a narrow screen, a
// browser with no script, a bookmark and a new tab all get. What this adds is the two
// halves by themselves, so that the page's script can put one beside the other: the
// article through its own URL with pane=1, and the list through GET /list.

// splitList is the list half of such a page, for the template.
type splitList struct {
	// From is the list's token, which is how the script asks for the list. Path is
	// the list's own page, which is where closing the article leads.
	From string
	Path string
}

// splitFor is that list for one spec, or nil when the list is not one to read down
// the side of an article. See streamSpec.Beside, which is false for the empty spec of an
// article opened from a bare link.
func splitFor(spec streamSpec) *splitList {
	if !spec.Beside {
		return nil
	}
	return &splitList{From: spec.Token, Path: spec.Path}
}

// besideArticle is a list's query as it should be drawn beside an open article.
//
// Opening the article marked it read, so an unread list drawn strictly would be
// missing the one row the reader is looking at. The window is the one its previous and
// next were found with, so the list and those two links agree.
//
// A search is not a StreamQuery and does the same for itself; see drawSearch.
func besideArticle(q store.StreamQuery) store.StreamQuery {
	if q.UnreadOnly {
		q.ReadWithin = neighborReadWindow
	}
	return q
}

// paneHeader marks a response as half of a split page.
//
// The script inserts nothing that lacks it. A session that has ended answers any
// request with the sign-in page and a 200, which is a whole document and no error.
const paneHeader = "Tome-Pane"

// wantsPane reports whether a request is the script asking for an article alone.
//
// Both halves are needed. The parameter gives the fragment a URL no document has, so
// that nothing between here and the reader can answer for one with the other. The
// header is what a browser never sends by itself, so that URL opened by hand is still
// a page.
func wantsPane(r *http.Request) bool {
	return isHTMX(r) && r.URL.Query().Get("pane") == "1"
}

// neverStored forbids keeping a response. It is one reader's archive, and true only
// until they read something.
func neverStored(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
}

// handleListPane renders the list a token names, without the page around it.
//
// Not found for a token that means nothing, for somebody else's feed or tag, and for a
// list that is not shown beside an article: the attention queue, and a search that has
// nothing to show. All the same nothing, for the reason markableSpec gives.
func (s *Server) handleListPane(w http.ResponseWriter, r *http.Request) {
	neverStored(w)

	spec, ok := s.streamSpecFor(r.Context(), signedInUser(r), r.URL.Query().Get("from"))
	if !ok || !spec.Beside {
		http.NotFound(w, r)
		return
	}

	if spec.Search != nil {
		s.drawSearch(w, r, spec, true)
		return
	}

	// The reading list has a page of its own, with the box that saves to it.
	if spec.Query.SavedOnly {
		s.drawSaved(w, r, http.StatusOK, nil, nil, true)
		return
	}
	s.drawStream(w, r, spec, http.StatusOK, markControl{}, true)
}

// renderPane writes one named part of a page's own template, marked as that half.
//
// From the page's template set and not a set of its own, so that the part and the page
// are the same markup. Buffered for the reason render gives.
func (s *Server) renderPane(w http.ResponseWriter, half, page, part string, data any) {
	var buf bytes.Buffer
	if err := s.ui.pages[page].ExecuteTemplate(&buf, part, data); err != nil {
		s.log.Error("rendering part of a page failed", "page", page, "part", part, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set(paneHeader, half)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	if _, err := buf.WriteTo(w); err != nil {
		s.log.Debug("writing part of a page failed", "page", page, "error", err)
	}
}
