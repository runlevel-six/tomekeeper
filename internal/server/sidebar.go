package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

// The navigation sidebar: the reader's categories and feeds, beside every page on a
// wide screen and behind a button on a narrower one.
//
// Split in two on cost. The names are drawn into the page, because a link has to be
// there without JavaScript and naming seventy feeds is one small query. The unread
// counts are not: per feed and per category they are aggregates over the whole
// archive, and most pages are drawn on screens that never show them. They have an
// endpoint of their own, which the page's script asks only while a sidebar is
// actually on screen.

// sidebarCategory is one folder in the sidebar.
type sidebarCategory struct {
	// ID is zero for the feeds with no category. It names the folder in the counts
	// and in what the browser remembers about which folders are open; the name
	// itself never goes into the browser's storage.
	ID      store.CategoryID
	Name    string
	Heading string
	Path    string

	// Current marks the list the reader is in, and Open draws the folder expanded.
	// Separate because being in one feed opens its folder without making the folder
	// the place the reader is.
	Current bool
	Open    bool

	Feeds []sidebarFeed
}

// sidebarFeed is one subscription in the sidebar.
type sidebarFeed struct {
	ID      store.FeedID
	Title   string
	Path    string
	Current bool
}

// sidebarFor lists what the sidebar links to, or nothing when that cannot be read.
//
// Nothing rather than an error: the section links are in the template and do not
// depend on this, so a failure costs the reader some shortcuts and not the page.
func (s *Server) sidebarFor(r *http.Request, userID store.UserID) []sidebarCategory {
	folders, err := s.store.ListFeedNames(r.Context(), userID)
	if err != nil {
		s.log.Warn("listing feeds for the sidebar failed", "error", err)
		return nil
	}

	out := make([]sidebarCategory, 0, len(folders))
	for _, folder := range folders {
		row := sidebarCategory{
			ID:      folder.ID,
			Name:    folder.Name,
			Heading: categoryHeading(folder.Name),
			Path:    unreadCategoryPath(folder.Name),
			Feeds:   make([]sidebarFeed, 0, len(folder.Feeds)),
		}
		for _, feed := range folder.Feeds {
			row.Feeds = append(row.Feeds, sidebarFeed{
				ID: feed.ID, Title: feed.Title, Path: feedPath(feed.ID),
			})
		}
		out = append(out, row)
	}
	return out
}

// markSidebar marks where one list sits in the sidebar, and opens its folder.
//
// Taken from the list's own query rather than from the request, so a list page and
// an article opened from that list — which reach their streamSpec by different
// routes — cannot disagree about where the reader is.
func markSidebar(categories []sidebarCategory, q store.StreamQuery) {
	for i := range categories {
		category := &categories[i]
		if q.Categorized && q.Category == category.Name {
			category.Current, category.Open = true, true
		}
		for j := range category.Feeds {
			if q.FeedID != 0 && q.FeedID == category.Feeds[j].ID {
				category.Feeds[j].Current, category.Open = true, true
			}
		}
	}
}

// unreadCountsResponse is what the sidebar's counts endpoint answers with.
//
// Ids and numbers, no names: the page already has the names. Anything with nothing
// unread is left out, so absent means zero.
type unreadCountsResponse struct {
	// Total is every unread article once, which is not the sum of either map: an
	// article carried by two feeds is in both.
	Total int64            `json:"total"`
	Feeds map[string]int64 `json:"feeds"`

	// Categories is keyed by category id, with "0" for the feeds that have none.
	Categories map[string]int64 `json:"categories"`
}

// handleUnreadCounts reports how much is unread in each feed and category.
//
// A GET that writes nothing. The category figures come from ListCategories rather
// than from adding up the feeds, because a story two feeds in one folder both
// carried is one unread article there.
func (s *Server) handleUnreadCounts(w http.ResponseWriter, r *http.Request) {
	// One reader's numbers, true only until they read something. Set before anything
	// can fail, so an error is not kept either.
	w.Header().Set("Cache-Control", "private, no-store")

	userID := signedInUser(r)

	counts, err := s.store.UnreadCountsFor(r.Context(), userID)
	if err != nil {
		s.log.Error("counting unread for the sidebar failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	categories, err := s.store.ListCategories(r.Context(), userID)
	if err != nil {
		s.log.Error("counting unread by category for the sidebar failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	out := unreadCountsResponse{
		Total:      counts.Total,
		Feeds:      make(map[string]int64, len(counts.ByFeed)),
		Categories: make(map[string]int64, len(categories)),
	}
	for id, n := range counts.ByFeed {
		if n > 0 {
			out.Feeds[strconv.FormatInt(int64(id), 10)] = n
		}
	}
	for _, c := range categories {
		if c.Unread > 0 {
			out.Categories[strconv.FormatInt(int64(c.ID), 10)] = c.Unread
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if err := json.NewEncoder(w).Encode(out); err != nil {
		// The client hung up mid-write.
		s.log.Debug("writing the unread counts failed", "error", err)
	}
}
