package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/runlevel-six/tomekeeper/internal/auth"
	"github.com/runlevel-six/tomekeeper/internal/server"
	"github.com/runlevel-six/tomekeeper/internal/session"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// The navigation sidebar: what it lists, whose, where it says the reader is, and
// what it costs. How it opens and closes is the browser's doing, and what the script
// adds is covered in testdata/gestures.test.mjs.

// sidebarOf returns the sidebar's markup, and fails unless there is exactly one.
func sidebarOf(t *testing.T, doc string) string {
	t.Helper()

	if n := strings.Count(doc, `<nav class="sidebar"`); n != 1 {
		t.Fatalf("the document has %d sidebars, want 1:\n%s", n, doc)
	}
	_, rest, _ := strings.Cut(doc, `<nav class="sidebar"`)
	out, _, _ := strings.Cut(rest, "</nav>")
	return out
}

// folderIn returns one category's entry in the sidebar, from its link to the end of
// its details.
func folderIn(t *testing.T, sidebar, heading string) string {
	t.Helper()

	for _, part := range strings.Split(sidebar, `<li class="sidebar-category">`)[1:] {
		if strings.Contains(part, `<span class="sidebar-name">`+escaped(heading)+`</span>`) &&
			strings.Contains(part, `aria-label="Feeds in `+escaped(heading)+`"`) {
			folder, _, _ := strings.Cut(part, "</details>")
			return folder
		}
	}
	t.Fatalf("the sidebar has no category %q:\n%s", heading, sidebar)
	return ""
}

var currentLink = regexp.MustCompile(`<a href="([^"]*)" aria-current="page"><span class="sidebar-name">`)

// currentIn returns where the sidebar says the reader is, among categories and feeds.
func currentIn(sidebar string) []string {
	var out []string
	for _, m := range currentLink.FindAllStringSubmatch(sidebar, -1) {
		out = append(out, m[1])
	}
	return out
}

func isExpanded(folder string) bool {
	return regexp.MustCompile(`<details data-category="\d+" open>`).MatchString(folder)
}

func TestTheSidebarListsSectionsCategoriesAndFeeds(t *testing.T) {
	rd, tr, _ := filedFixture(t)

	// Nothing is in it yet, and it is a folder the reader made all the same.
	if _, err := tr.store.CreateCategory(t.Context(), tr.alice, "Empty Shelf"); err != nil {
		t.Fatalf("CreateCategory() = %v", err)
	}

	for _, path := range []string{"/", "/all", "/saved", "/feeds", "/settings", "/search",
		"/articles/" + strconv.FormatInt(int64(tr.aliceOnly), 10)} {
		sidebar := sidebarOf(t, rd.body(path))

		for _, section := range []string{"/", "/categories", "/all", "/starred", "/saved", "/search",
			"/feeds", "/attention", "/domain-rules", "/users", "/settings"} {
			if !strings.Contains(sidebar, `href="`+section+`"`) {
				t.Errorf("%s: the sidebar has no link to %s", path, section)
			}
		}

		// The order, which is the order they are read out in: named folders, then the
		// feeds in none.
		at := -1
		for _, want := range []string{"Comics", "Comic Strip", "Empty Shelf", "Tech", "Kernel Notes",
			"No category", "Alice's Feed", "Loose Wire"} {
			i := strings.Index(sidebar, `<span class="sidebar-name">`+escaped(want)+`</span>`)
			if i < 0 {
				t.Fatalf("%s: the sidebar does not list %q:\n%s", path, want, sidebar)
			}
			if i < at {
				t.Errorf("%s: %q is out of order", path, want)
			}
			at = i
		}
	}

	// And it opens with no script: a button naming the element it opens.
	doc := rd.body("/")
	if !strings.Contains(doc, `popovertarget="sidebar"`) ||
		!strings.Contains(doc, `id="sidebar" popover`) {
		t.Error("the drawer has no button that opens it without JavaScript")
	}
}

// The link and the control that expands the folder are separate controls, so neither
// may be inside the other.
func TestASidebarCategoryLinkIsNotInsideItsSummary(t *testing.T) {
	rd, _, _ := filedFixture(t)

	folder := folderIn(t, sidebarOf(t, rd.body("/")), "Comics")
	link, control := strings.Index(folder, `href="/?category=Comics"`), strings.Index(folder, "<details")
	if link < 0 || control < 0 || link > control {
		t.Fatalf("the category's link is not beside its details element:\n%s", folder)
	}
	_, rest, _ := strings.Cut(folder, "<summary")
	summary, _, _ := strings.Cut(rest, "</summary>")
	if strings.Contains(summary, "<a ") {
		t.Errorf("the summary holds a link:\n%s", summary)
	}
}

func TestTheAccountsLinkInTheSidebarIsForAdministrators(t *testing.T) {
	rd, tr := readingFixture(t)

	if _, err := tr.pool.Exec(t.Context(),
		`UPDATE users SET role = $2 WHERE id = $1`, tr.alice, store.RoleReader); err != nil {
		t.Fatalf("demoting the reader: %v", err)
	}
	if strings.Contains(sidebarOf(t, rd.body("/")), `href="/users"`) {
		t.Error("the sidebar offers Accounts to a reader who is not an administrator")
	}
}

func TestTheSignInPageHasNoSidebar(t *testing.T) {
	rd, _ := readingFixture(t)
	rd.jar = nil

	doc := rd.body("/login")
	if !strings.Contains(doc, "</html>") || !strings.Contains(doc, `name="password"`) {
		t.Errorf("the sign-in page did not render whole:\n%s", doc)
	}
	if strings.Contains(doc, "sidebar") {
		t.Errorf("the sign-in page carries a sidebar:\n%s", doc)
	}
}

func TestTheSidebarWithNoFeedsAndWithOnlyUnfiledOnes(t *testing.T) {
	rd, tr := readingFixture(t)

	// The fixture's one feed is filed nowhere.
	sidebar := sidebarOf(t, rd.body("/"))
	if n := strings.Count(sidebar, "<details"); n != 1 {
		t.Errorf("a reader with only unfiled feeds has %d folders, want 1:\n%s", n, sidebar)
	}
	folder := folderIn(t, sidebar, "No category")
	if !strings.Contains(folder, escaped("Alice's Feed")) || !strings.Contains(folder, `href="/?category="`) {
		t.Errorf("the unfiled feeds are not listed under a link to them:\n%s", folder)
	}

	if _, err := tr.store.DeleteFeed(t.Context(), tr.alice, tr.aliceFeed); err != nil {
		t.Fatalf("DeleteFeed() = %v", err)
	}
	doc := rd.body("/")
	sidebar = sidebarOf(t, doc)
	if !strings.Contains(doc, "</html>") || !strings.Contains(sidebar, `href="/settings"`) {
		t.Errorf("the page with no feeds did not render whole:\n%s", doc)
	}
	if strings.Contains(sidebar, "<details") || strings.Contains(sidebar, "No category") {
		t.Errorf("a reader with no feeds is shown a folder:\n%s", sidebar)
	}
}

func TestASidebarCategoryNameThatNeedsEscaping(t *testing.T) {
	rd, tr, _ := filedFixture(t)
	const name = "News & Views"

	id, err := tr.store.CreateCategory(t.Context(), tr.alice, name)
	if err != nil {
		t.Fatalf("CreateCategory() = %v", err)
	}
	if err := tr.store.SetFeedCategory(t.Context(), tr.alice, tr.aliceFeed, &id); err != nil {
		t.Fatalf("SetFeedCategory() = %v", err)
	}

	folder := folderIn(t, sidebarOf(t, rd.body("/")), name)
	const href = "/?category=News+%26+Views"
	if !strings.Contains(folder, `href="`+href+`"`) &&
		!strings.Contains(folder, `href="`+strings.ReplaceAll(href, "+", "&#43;")+`"`) {
		t.Fatalf("the category's link is not %s:\n%s", href, folder)
	}

	// Followed, it is that category's unread list and nothing else.
	list := rd.main(href)
	if !strings.Contains(list, escaped("Unread in "+name)) || !strings.Contains(list, escaped("Alice's Article")) {
		t.Errorf("the link does not lead to the category's unread list:\n%s", list)
	}
	if strings.Contains(list, "Comic Strip unread") {
		t.Error("the link leads to a list holding another category's articles")
	}
}

// Every list that sits in the sidebar, and an article opened from each.
func TestTheSidebarShowsWhereTheReaderIs(t *testing.T) {
	rd, tr, ids := filedFixture(t)

	feed, err := tr.store.FeedByURL(t.Context(), tr.alice, "https://comics.example.com/strip.xml")
	if err != nil {
		t.Fatalf("FeedByURL() = %v", err)
	}
	feedID := strconv.FormatInt(int64(feed.ID), 10)

	for _, c := range []struct {
		name, path, token, article string
		folder, current            string
	}{
		{"a feed", "/feeds/" + feedID, "feed:" + feedID, "Comic Strip unread",
			"Comics", "/feeds/" + feedID},
		{"a category's unread list", "/?category=Comics", "unread-category:Comics", "Comic Strip unread",
			"Comics", "/?category=Comics"},
		{"a category's archive", "/categories?name=Comics", "category:Comics", "Comic Strip unread",
			"Comics", "/?category=Comics"},
		{"the feeds with no category", "/?category=", "unread-category:", "Loose Wire unread",
			"No category", "/?category="},
	} {
		t.Run(c.name, func(t *testing.T) {
			article := "/articles/" + strconv.FormatInt(int64(ids[c.article]), 10) +
				"?from=" + url.QueryEscape(c.token)

			for _, path := range []string{c.path, article} {
				sidebar := sidebarOf(t, rd.body(path))

				if got := currentIn(sidebar); len(got) != 1 || got[0] != c.current {
					t.Errorf("%s: the sidebar marks %q as current, want %q", path, got, c.current)
				}
				if !isExpanded(folderIn(t, sidebar, c.folder)) {
					t.Errorf("%s: the folder the reader is in is closed", path)
				}
				if isExpanded(folderIn(t, sidebar, "Tech")) {
					t.Errorf("%s: a folder the reader is not in is open", path)
				}
			}
		})
	}

	// A list that is not in the sidebar's tree marks nothing in it.
	for _, path := range []string{"/", "/all",
		"/articles/" + strconv.FormatInt(int64(ids["Comic Strip unread"]), 10)} {
		sidebar := sidebarOf(t, rd.body(path))
		if got := currentIn(sidebar); len(got) != 0 {
			t.Errorf("%s: the sidebar marks %q as current", path, got)
		}
		if isExpanded(sidebar) {
			t.Errorf("%s: a folder is open", path)
		}
	}
}

// countsResponse is the counts endpoint's answer as a client reads it.
type countsResponse struct {
	Total      int64            `json:"total"`
	Feeds      map[string]int64 `json:"feeds"`
	Categories map[string]int64 `json:"categories"`
}

func (rd *reader) counts() countsResponse {
	rd.t.Helper()

	rec := rd.get("/unread-counts")
	if rec.Code != http.StatusOK {
		rd.t.Fatalf("GET /unread-counts = %d, want 200\n%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		rd.t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		rd.t.Errorf("Cache-Control = %q, want %q", got, "private, no-store")
	}
	var out countsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		rd.t.Fatalf("the counts are not JSON: %v\n%s", err, rec.Body.String())
	}
	return out
}

// Two readers, each with a folder of their own, each seeing only that — in the
// sidebar and in the counts — and nobody at all getting anything without a session.
func TestTheSidebarAndCountsAreOneReadersOwn(t *testing.T) {
	alice, tr := readingFixture(t)
	ctx := t.Context()

	p := auth.DefaultParams()
	p.Memory, p.Iterations = 8*1024, 1
	hash, err := auth.HashWith(p, testPassword)
	if err != nil {
		t.Fatalf("HashWith() = %v", err)
	}
	if err := tr.store.System().SetPassword(ctx, tr.bob, hash, auth.FeverAPIKey("bob", testPassword)); err != nil {
		t.Fatalf("SetPassword() = %v", err)
	}
	bob := &reader{t: t, h: alice.h, user: tr.bob}
	login := postLogin(t, bob.h, "bob", testPassword)
	if login.Code != http.StatusSeeOther {
		t.Fatalf("signing in as bob = %d", login.Code)
	}
	bob.jar = login.Result().Cookies()

	readers := []struct {
		rd              *reader
		feed            store.FeedID
		title, category string
		id              store.CategoryID
	}{
		{rd: alice, feed: tr.aliceFeed, title: "Alice's Feed", category: "Alice's Folder"},
		{rd: bob, feed: tr.bobFeed, title: "Bob's Feed", category: "Bob's Folder"},
	}
	for i := range readers {
		own := &readers[i]
		if own.id, err = tr.store.CreateCategory(ctx, own.rd.user, own.category); err != nil {
			t.Fatalf("CreateCategory() = %v", err)
		}
		if err := tr.store.SetFeedCategory(ctx, own.rd.user, own.feed, &own.id); err != nil {
			t.Fatalf("SetFeedCategory() = %v", err)
		}
	}

	for i, own := range readers {
		other := readers[1-i]

		sidebar := sidebarOf(t, own.rd.body("/"))
		if folder := folderIn(t, sidebar, own.category); !strings.Contains(folder, escaped(own.title)) {
			t.Errorf("%s is missing from its reader's sidebar:\n%s", own.title, sidebar)
		}
		for _, private := range []string{escaped(other.title), escaped(other.category),
			fmt.Sprintf(`href="/feeds/%d"`, other.feed)} {
			if strings.Contains(sidebar, private) {
				t.Errorf("one reader's sidebar holds the other's %s:\n%s", private, sidebar)
			}
		}

		// Compared whole, so anything of the other reader's is a difference.
		got := fmt.Sprint(own.rd.counts())
		want := fmt.Sprint(countsResponse{
			Total:      1,
			Feeds:      map[string]int64{fmt.Sprint(own.feed): 1},
			Categories: map[string]int64{fmt.Sprint(own.id): 1},
		})
		if got != want {
			t.Errorf("counts = %s, want %s", got, want)
		}
	}

	// Without a session: the sign-in page for a browser, a refusal for a script, and
	// no figures for either.
	for accept, want := range map[string]int{
		"": http.StatusSeeOther, "application/json": http.StatusUnauthorized,
	} {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/unread-counts", nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		rec := httptest.NewRecorder()
		alice.h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("anonymous, Accept %q: status = %d, want %d", accept, rec.Code, want)
		}
		if body := rec.Body.String(); strings.ContainsAny(body, "{}") || strings.Contains(body, "total") {
			t.Errorf("anonymous, Accept %q: the response carries data: %s", accept, body)
		}
	}
}

func TestAnArticleInTwoFeedsCountsOnceInTheirCategory(t *testing.T) {
	rd, tr, ids := filedFixture(t)
	ctx := t.Context()

	second, _, err := tr.store.UpsertFeed(ctx, tr.alice, store.FeedParams{
		FeedURL: "https://comics.example.com/mirror.xml", Title: "Mirror", Category: "Comics",
	})
	if err != nil {
		t.Fatalf("UpsertFeed() = %v", err)
	}
	if _, err := tr.store.InsertFeedItem(ctx, tr.alice, store.FeedItemParams{
		FeedID: second, ArticleID: ids["Comic Strip unread"], GUID: "guid-mirror",
	}); err != nil {
		t.Fatalf("InsertFeedItem() = %v", err)
	}
	first, err := tr.store.FeedByURL(ctx, tr.alice, "https://comics.example.com/strip.xml")
	if err != nil {
		t.Fatalf("FeedByURL() = %v", err)
	}
	comics, err := tr.store.CategoryByName(ctx, tr.alice, "Comics")
	if err != nil {
		t.Fatalf("CategoryByName() = %v", err)
	}

	got := rd.counts()
	for _, id := range []store.FeedID{first.ID, second} {
		if n := got.Feeds[fmt.Sprint(id)]; n != 1 {
			t.Errorf("feed %d has %d unread, want 1", id, n)
		}
	}
	if n := got.Categories[fmt.Sprint(comics)]; n != 1 {
		t.Errorf("the category counts the shared article %d times, want 1", n)
	}
	// The feeds with no category are keyed by zero: the fixture's own and Loose Wire.
	if n := got.Categories["0"]; n != 2 {
		t.Errorf("the feeds with no category have %d unread, want 2", n)
	}
	// Alice's Article, Comic Strip, Kernel Notes, Loose Wire.
	if got.Total != 4 {
		t.Errorf("total = %d, want 4", got.Total)
	}
}

// queryLog records the statements a server sends, and can make some of them fail.
type queryLog struct {
	mu   sync.Mutex
	sent []string
	fail string
}

func (q *queryLog) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.sent = append(q.sent, data.SQL)
	if q.fail != "" && strings.Contains(data.SQL, q.fail) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		return canceled
	}
	return ctx
}

func (q *queryLog) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// during returns how many statements containing part were sent while f ran.
func (q *queryLog) during(part string, f func()) int {
	q.mu.Lock()
	q.sent = nil
	q.mu.Unlock()
	f()
	q.mu.Lock()
	defer q.mu.Unlock()

	n := 0
	for _, sql := range q.sent {
		if strings.Contains(sql, part) {
			n++
		}
	}
	return n
}

const (
	// Both per-feed and per-category counts, and nothing an ordinary page asks for.
	countingQuery = "count(DISTINCT a.id)"
	// The sidebar's names.
	sidebarQuery = "FULL JOIN (SELECT id, title, category_id FROM feeds"
)

// loggedFixture is filedFixture with its server's statements recorded.
func loggedFixture(t *testing.T) (*reader, twoReadersHTTP, *queryLog) {
	t.Helper()
	rd, tr, _ := filedFixture(t)

	log := &queryLog{}
	cfg := tr.pool.Config()
	cfg.ConnConfig.Tracer = log
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("opening a recorded pool: %v", err)
	}
	t.Cleanup(pool.Close)

	sessions, err := session.NewCookie([]byte("reading test secret"), session.DefaultTTL, true)
	if err != nil {
		t.Fatalf("NewCookie() = %v", err)
	}
	rd.h = server.New(testConfig(), discardLogger(),
		server.Deps{Store: store.New(pool), Sessions: sessions}).Handler()
	return rd, tr, log
}

func TestTheSidebarCostsAPageOnlyItsNames(t *testing.T) {
	rd, tr, log := loggedFixture(t)

	for _, path := range []string{"/", "/all", "/?category=Comics", "/saved", "/settings", "/search",
		"/feeds/" + strconv.FormatInt(int64(tr.aliceFeed), 10),
		"/articles/" + strconv.FormatInt(int64(tr.aliceOnly), 10) + "?from=unread"} {
		if n := log.during(countingQuery, func() { rd.body(path) }); n != 0 {
			t.Errorf("GET %s sent %d unread aggregates, want none", path, n)
		}
		if n := log.during(sidebarQuery, func() { rd.body(path) }); n != 1 {
			t.Errorf("GET %s asked for the sidebar's names %d times, want once", path, n)
		}
	}

	// The same search finds both aggregates where they do belong, so the zeros above
	// are not a search for something nobody sends.
	if n := log.during(countingQuery, func() { rd.counts() }); n != 2 {
		t.Errorf("the counts endpoint sent %d aggregates, want 2", n)
	}

	// Rows for infinite scroll have no sidebar to draw, on either page that has them.
	for _, path := range []string{"/", "/all", "/saved"} {
		scroll := func() {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
				path+"?before="+url.QueryEscape("99999999999999-1"), nil)
			req.Header.Set("HX-Request", "true")
			for _, c := range rd.jar {
				req.AddCookie(c)
			}
			rec := httptest.NewRecorder()
			rd.h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "<html") {
				t.Fatalf("%s did not answer with a fragment: %d\n%s", path, rec.Code, rec.Body.String())
			}
		}
		if n := log.during(sidebarQuery, scroll); n != 0 {
			t.Errorf("%s: a fragment asked for the sidebar's names", path)
		}
		if n := log.during(countingQuery, scroll); n != 0 {
			t.Errorf("%s: a fragment sent an unread aggregate", path)
		}
	}
}

func TestAPageSurvivesTheSidebarFailing(t *testing.T) {
	rd, _, log := loggedFixture(t)
	log.fail = sidebarQuery

	doc := rd.body("/")
	sidebar := sidebarOf(t, doc)
	if strings.Contains(sidebar, "<details") {
		t.Fatal("the lookup did not fail, so this proves nothing")
	}
	if !strings.Contains(sidebar, `href="/starred"`) || !strings.Contains(sidebar, `href="/feeds"`) {
		t.Errorf("the section links went with the feeds:\n%s", sidebar)
	}
	if !strings.Contains(mainOf(t, doc), "Comic Strip unread") {
		t.Errorf("the page lost its own content:\n%s", doc)
	}
}
