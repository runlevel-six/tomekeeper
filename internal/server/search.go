package server

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

// Searching, and narrowing a search.
//
// A search is its address. Every filter is in the query string of /search, by the names
// below, and the token an article opened from the results carries is that same query
// string. So a bookmark, a reload, the way back and the list beside an article are one
// search and cannot come to differ.
//
// A filter that cannot be applied stops the search. Leaving it out would answer a
// question the reader did not ask, with more than they asked for, and look like an
// answer to the one they did.
const (
	paramWords    = "q"
	paramFeed     = "feed"
	paramCategory = "category"
	paramTag      = "tag"
	paramSince    = "since"
	paramUntil    = "until"
	paramUnread   = "unread"
	paramStarred  = "starred"
)

// filterParams is every parameter that narrows a search.
var filterParams = []string{
	paramFeed, paramCategory, paramTag, paramSince, paramUntil, paramUnread, paramStarred,
}

const (
	// filterOn is the value of a filter that is only on or off.
	filterOn = "1"

	// noCategory selects the feeds that have none. A word where the others are ids,
	// because the empty value is what a form sends for a choice nobody made.
	noCategory = "none"

	// filterDate is how a day is written, which is how a date field sends it.
	filterDate = "2006-01-02"
)

// searchFilters is a search as its address has it: what was typed or chosen, whether or
// not it means anything. Kept that way so the form can show it back.
type searchFilters struct {
	Text     string
	Feed     string
	Category string
	Tag      string
	Since    string
	Until    string
	Unread   string
	Starred  string

	// unreadable is the whole query string when a filter in it could not be decoded, and
	// empty otherwise. Decoding drops such a parameter, and dropping one widens the
	// search.
	unreadable string

	// blank says that a filter was named with no value, which a form does with every
	// choice left alone.
	blank bool
}

// parseSearchFilters reads a query string, from the address or from a token.
func parseSearchFilters(raw string) searchFilters {
	// What cannot be decoded is dropped here and looked for below.
	values, _ := url.ParseQuery(raw)

	f := searchFilters{Text: values.Get(paramWords)}

	// A filter given twice is not a choice between the two. Joined, they are a value
	// that none of the filters accepts.
	one := func(name string) string {
		given := values[name]
		set := slices.DeleteFunc(slices.Clone(given), func(v string) bool { return v == "" })
		f.blank = f.blank || len(set) < len(given)
		return strings.Join(set, ", ")
	}
	f.Feed, f.Category, f.Tag = one(paramFeed), one(paramCategory), one(paramTag)
	f.Since, f.Until = one(paramSince), one(paramUntil)
	f.Unread, f.Starred = one(paramUnread), one(paramStarred)

	for _, pair := range strings.Split(raw, "&") {
		name, _, _ := strings.Cut(pair, "=")
		if name, err := url.QueryUnescape(name); err == nil && !slices.Contains(filterParams, name) {
			continue
		}
		if _, err := url.ParseQuery(pair); err != nil {
			f.unreadable = raw
		}
	}
	return f
}

// query is the filters as a query string, leaving out the ones that are not set.
func (f searchFilters) query() string {
	if f.unreadable != "" {
		return f.unreadable
	}

	values := url.Values{}
	for name, value := range map[string]string{
		paramWords: f.Text, paramFeed: f.Feed, paramCategory: f.Category, paramTag: f.Tag,
		paramSince: f.Since, paramUntil: f.Until, paramUnread: f.Unread, paramStarred: f.Starred,
	} {
		if value != "" {
			values.Set(name, value)
		}
	}
	return values.Encode()
}

// path is the search's own page.
func (f searchFilters) path() string {
	if q := f.query(); q != "" {
		return "/search?" + q
	}
	return "/search"
}

// words is the same search with no filters.
func (f searchFilters) words() searchFilters { return searchFilters{Text: f.Text} }

// Narrowed reports whether there is any filter at all, whatever it says.
func (f searchFilters) Narrowed() bool {
	return f.unreadable != "" || f.query() != f.words().query()
}

// token is what an article opened from the results carries as `from`.
//
// A search with no filters keeps the token it had before there were any.
func (f searchFilters) token() string {
	if f.Narrowed() {
		return streamFilteredSearch + f.query()
	}
	return streamSearch + f.Text
}

// searchRequest is a search after its filters have been looked up.
type searchRequest struct {
	Filters searchFilters
	Query   store.SearchQuery

	// Active names each filter that is set, as the reader is shown them.
	Active []string

	// Problems says why the search cannot be run as it was asked for. Somebody else's
	// feed gets the same words as one that never existed.
	Problems []string
}

// runs reports whether there is anything to look for, and nothing in the way.
func (q searchRequest) runs() bool {
	return strings.TrimSpace(q.Filters.Text) != "" && len(q.Problems) == 0
}

// resolveSearch turns what is in the address into a query. An error is only ever the
// database's: a value that means nothing is one of the Problems.
func (s *Server) resolveSearch(ctx context.Context, userID store.UserID, f searchFilters) (searchRequest, error) {
	out := searchRequest{Filters: f, Query: store.SearchQuery{Text: f.Text}}

	refuse := func(why string) { out.Problems = append(out.Problems, why) }
	active := func(what string) { out.Active = append(out.Active, what) }

	if f.unreadable != "" {
		refuse("Part of this address could not be read.")
	}
	if !utf8.ValidString(f.Text) || strings.ContainsRune(f.Text, 0) {
		// PostgreSQL would refuse them, as a server error.
		refuse("Those words could not be read.")
	}

	// one looks up a filter that names something of the reader's by id.
	one := func(value, what string, look func(id int64) (string, error)) error {
		if value == "" {
			return nil
		}
		id, err := strconv.ParseInt(value, 10, 64)
		if err == nil && id > 0 {
			name, err := look(id)
			if err == nil {
				active(what + ": " + name)
				return nil
			}
			if !store.IsNotFound(err) {
				return err
			}
		}
		active(what + ": unknown")
		refuse("You have no such " + strings.ToLower(what) + ".")
		return nil
	}

	if err := one(f.Feed, "Feed", func(id int64) (string, error) {
		feed, err := s.store.GetFeed(ctx, userID, store.FeedID(id))
		out.Query.FeedID = feed.ID
		return feed.Title, err
	}); err != nil {
		return out, err
	}

	if f.Category == noCategory {
		out.Query.Categorized = true
		active(UncategorizedHeading)
	} else if err := one(f.Category, "Category", func(id int64) (string, error) {
		name, err := s.store.CategoryName(ctx, userID, store.CategoryID(id))
		out.Query.Category, out.Query.Categorized = name, true
		return name, err
	}); err != nil {
		return out, err
	}

	if err := one(f.Tag, "Tag", func(id int64) (string, error) {
		tag, err := s.store.GetTag(ctx, userID, store.TagID(id))
		out.Query.TagID = tag.ID
		return tag.Name, err
	}); err != nil {
		return out, err
	}

	day := func(value, what string) *time.Time {
		if value == "" {
			return nil
		}
		at, err := time.Parse(filterDate, value)
		// There is no year 0, and a date field cannot send one.
		if err != nil || at.Year() < 1 {
			active(what + ": unknown")
			refuse("“" + value + "” is not a date. Write one as 2026-03-31.")
			return nil
		}
		active(what + " " + at.Format("2 January 2006"))
		return &at
	}
	out.Query.From, out.Query.To = day(f.Since, "From"), day(f.Until, "Until")
	if from, to := out.Query.From, out.Query.To; from != nil && to != nil && from.After(*to) {
		refuse("The first day is after the last.")
	}

	only := func(value, what string) bool {
		if value != "" && value != filterOn {
			refuse("“" + value + "” does not say whether to show only " + what + " articles.")
		}
		if value != "" {
			active("Only " + what)
		}
		return value == filterOn
	}
	out.Query.UnreadOnly = only(f.Unread, "unread")
	out.Query.StarredOnly = only(f.Starred, "starred")

	return out, nil
}

// searchSpec is the results of one search as a list.
//
// Beside an article only once there are results to be there: a form by itself is a page.
func (s *Server) searchSpec(ctx context.Context, userID store.UserID, f searchFilters) (streamSpec, error) {
	request, err := s.resolveSearch(ctx, userID, f)
	if err != nil {
		return streamSpec{}, err
	}
	return streamSpec{
		Token: f.token(), Nav: "search", Heading: "Search",
		Path:   f.path(),
		Beside: request.runs(),
		Search: &request,
	}, nil
}

// searchTokenSpec is searchSpec for a token, which the list keeps as it was given.
//
// A search that cannot be run is still where the article was opened from, so it is still
// the way back, to a page that says what is wrong with it. A tag that has since been
// deleted is how a reader comes to have one.
func (s *Server) searchTokenSpec(ctx context.Context, userID store.UserID, f searchFilters, token string) (streamSpec, bool) {
	spec, err := s.searchSpec(ctx, userID, f)
	if err != nil {
		s.log.Warn("reading a search's filters failed", "error", err)
		return streamSpec{}, false
	}
	spec.Token = token
	return spec, true
}

// searchPage is the search form, and the results once there are some.
type searchPage struct {
	pageData
	searchRequest

	Results []store.SearchResult

	// Ran says a search was made, so that no results means nothing matched.
	Ran bool

	// From is the token result links carry, so that "back" from an article returns
	// to these results rather than to the empty search form. Results are ranked
	// rather than ordered, so it grants no previous/next — see streamSpec.Ordered.
	From string

	// Beside says this is drawn next to an article, which has focus and keeps it.
	Beside bool

	// Clear is this search with its words and no filters.
	Clear string

	// Feeds, Categories and Tags are what the form offers to narrow by.
	Feeds      []searchChoices
	Categories []searchChoice
	Tags       []searchChoice
}

// searchChoice is one option in the form.
type searchChoice struct {
	Value    string
	Label    string
	Selected bool
}

// searchChoices is the feeds of one category.
type searchChoices struct {
	Label   string
	Choices []searchChoice
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	f := parseSearchFilters(r.URL.RawQuery)
	f.Text = strings.TrimSpace(f.Text)

	// The form names every filter it has, set or not. Sent on to the address that has
	// only what was chosen, which is the one worth keeping, and is the same one however
	// the search was arrived at.
	if f.blank && f.unreadable == "" {
		http.Redirect(w, r, f.path(), http.StatusSeeOther) //nolint:gosec // always /search on this host
		return
	}

	spec, err := s.searchSpec(r.Context(), signedInUser(r), f)
	if err != nil {
		s.log.Error("reading a search's filters failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.drawSearch(w, r, spec, false)
}

// drawSearch renders the search page, or with pane the form and results by themselves, to
// go beside an article that is already open. See split.go.
func (s *Server) drawSearch(w http.ResponseWriter, r *http.Request, spec streamSpec, pane bool) {
	userID := signedInUser(r)

	page := searchPage{
		searchRequest: *spec.Search,
		Ran:           spec.Search.runs(),
		From:          spec.Token,
		Clear:         spec.Search.Filters.words().path(),
	}
	if page.Ran {
		q := spec.Search.Query
		if pane && q.UnreadOnly {
			// The article that is open was unread until it was opened. See besideArticle.
			q.ReadWithin = neighborReadWindow
		}
		results, err := s.search.Query(r.Context(), userID, q)
		if err != nil {
			s.log.Error("search failed", "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		page.Results = results
	}

	if pane {
		page.pageData = s.fragmentPageData(r, spec.Nav)
		page.Beside = true
		// No sidebar to draw here, but the form chooses from the same names.
		s.offerFilters(r.Context(), userID, &page, s.sidebarFor(r, userID))
		s.renderPane(w, "list", "search", "list", page)
		return
	}
	page.pageData = s.listPageData(r, spec)
	s.offerFilters(r.Context(), userID, &page, page.Sidebar)
	s.render(w, http.StatusOK, "search", page)
}

// offerFilters fills in what the form's lists have to choose from.
//
// A value the search has and the reader does not gets an entry of its own. Without one
// the list would show "Any", and pressing Search again would quietly drop the filter.
func (s *Server) offerFilters(ctx context.Context, userID store.UserID, page *searchPage, folders []sidebarCategory) {
	f := page.Filters

	var feedFound, categoryFound, tagFound bool
	choice := func(id int64, label, chosen string, found *bool) searchChoice {
		c := searchChoice{Value: strconv.FormatInt(id, 10), Label: label}
		c.Selected = c.Value == chosen
		*found = *found || c.Selected
		return c
	}

	for _, folder := range folders {
		if folder.ID != 0 {
			page.Categories = append(page.Categories,
				choice(int64(folder.ID), folder.Heading, f.Category, &categoryFound))
		}
		if len(folder.Feeds) == 0 {
			continue
		}
		group := searchChoices{Label: folder.Heading}
		for _, feed := range folder.Feeds {
			group.Choices = append(group.Choices, choice(int64(feed.ID), feed.Title, f.Feed, &feedFound))
		}
		page.Feeds = append(page.Feeds, group)
	}
	page.Categories = append(page.Categories,
		searchChoice{Value: noCategory, Label: UncategorizedHeading, Selected: f.Category == noCategory})
	categoryFound = categoryFound || f.Category == noCategory

	tags, err := s.store.ListTagNames(ctx, userID)
	if err != nil {
		// Costs the choice of a tag, not the search.
		s.log.Warn("listing tag names for the search form failed", "error", err)
	}
	for _, tag := range tags {
		page.Tags = append(page.Tags, choice(int64(tag.ID), tag.Name, f.Tag, &tagFound))
	}

	missing := func(value string) searchChoice {
		return searchChoice{Value: value, Label: "Unknown", Selected: true}
	}
	if f.Feed != "" && !feedFound {
		page.Feeds = append(page.Feeds, searchChoices{Label: "Unknown", Choices: []searchChoice{missing(f.Feed)}})
	}
	if f.Category != "" && !categoryFound {
		page.Categories = append(page.Categories, missing(f.Category))
	}
	if f.Tag != "" && !tagFound {
		page.Tags = append(page.Tags, missing(f.Tag))
	}
}
