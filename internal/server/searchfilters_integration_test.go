package server_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

var (
	resultID     = regexp.MustCompile(`<li class="result[^"]*" data-article="(\d+)"`)
	resultHref   = regexp.MustCompile(`<h2><a href="([^"]+)"`)
	activeFilter = regexp.MustCompile(`<span class="active-filter">([^<]*)</span>`)
	searchForm   = regexp.MustCompile(`(?s)<form class="search-form".*?</form>`)
)

func found(body string) string {
	var ids []string
	for _, m := range resultID.FindAllStringSubmatch(body, -1) {
		ids = append(ids, m[1])
	}
	slices.Sort(ids)
	return strings.Join(ids, " ")
}

func active(body string) string {
	var names []string
	for _, m := range activeFilter.FindAllStringSubmatch(body, -1) {
		names = append(names, html.UnescapeString(m[1]))
	}
	return strings.Join(names, ", ")
}

// filterFixture is Alice with two articles that the word "passage" finds: one of the
// fixture's, filed nowhere, and one in Comics from 1 August 2026, which has the rest.
func filterFixture(t *testing.T) (rd *reader, tr twoReadersHTTP, loose, filed store.ArticleID, ids map[string]string) {
	t.Helper()
	ctx := t.Context()

	rd, tr = readingFixture(t)
	filed = seedInCategory(t, tr, "Comics", "xkcd")
	for _, err := range []error{
		tr.store.AddTag(ctx, tr.alice, filed, "Fun & games"),
		exec(t, tr, `UPDATE article_content SET content_text = 'a passage' WHERE article_id = $1`, filed),
		exec(t, tr, `UPDATE articles SET published_at = '2026-07-01' WHERE id = $1`, tr.aliceOnly),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tr.store.SetStarred(ctx, tr.alice, filed, true); err != nil {
		t.Fatal(err)
	}

	folders, err := tr.store.ListFeedNames(ctx, tr.alice)
	if err != nil {
		t.Fatal(err)
	}
	ids = map[string]string{"tag": onlyTag(t, tr, tr.alice, "Fun & games")}
	for _, folder := range folders {
		if folder.Name == "Comics" {
			ids["category"] = strconv.FormatInt(int64(folder.ID), 10)
			ids["feed"] = strconv.FormatInt(int64(folder.Feeds[0].ID), 10)
		}
	}
	return rd, tr, tr.aliceOnly, filed, ids
}

func exec(t *testing.T, tr twoReadersHTTP, sql string, id store.ArticleID) error {
	_, err := tr.pool.Exec(t.Context(), sql, id)
	return err
}

func TestSearchFiltersOnThePage(t *testing.T) {
	rd, tr, loose, filed, ids := filterFixture(t)
	a, b := idString(loose), idString(filed)
	both := a + " " + b

	if _, err := tr.store.SetRead(t.Context(), tr.alice, filed, true); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ query, want, active string }{
		{"", both, ""},
		{"&feed=" + ids["feed"], b, "Feed: XKCD"},
		{"&category=" + ids["category"], b, "Category: Comics"},
		{"&category=none", a, "No category"},
		{"&tag=" + ids["tag"], b, "Tag: Fun & games"},
		{"&since=2026-08-01", b, "From 1 August 2026"},
		{"&until=2026-07-01", a, "Until 1 July 2026"},
		{"&since=2026-07-01&until=2026-08-01", both, "From 1 July 2026, Until 1 August 2026"},
		{"&since=2026-07-02&until=2026-07-31", "", "From 2 July 2026, Until 31 July 2026"},
		{"&unread=1", a, "Only unread"},
		{"&starred=1", b, "Only starred"},
		{"&starred=1&unread=1", "", "Only unread, Only starred"},
		{"&feed=" + ids["feed"] + "&category=" + ids["category"] + "&tag=" + ids["tag"] + "&starred=1&since=2026-08-01&until=2026-08-01",
			b, "Feed: XKCD, Category: Comics, Tag: Fun & games, From 1 August 2026, Until 1 August 2026, Only starred"},
		{"&feed=" + ids["feed"] + "&category=none", "", "Feed: XKCD, No category"},
	} {
		body := rd.main("/search?q=passage" + c.query)
		if got := found(body); got != c.want {
			t.Errorf("%s: found %q, want %q", c.query, got, c.want)
		}
		if got := active(body); got != c.active {
			t.Errorf("%s: says %q is on, want %q", c.query, got, c.active)
		}
		if clears := strings.Contains(body, `<a href="/search?q=passage">Clear filters</a>`); clears != (c.query != "") {
			t.Errorf("%s: a link that clears the filters: %v", c.query, clears)
		}
		if c.want == "" && !strings.Contains(body, "with the filters above") {
			t.Errorf("%s: no results, and nothing said of the filters:\n%s", c.query, body)
		}
	}

	if body := rd.main("/search?q=zebra"); !strings.Contains(body, "Nothing matched") || strings.Contains(body, "with the filters") {
		t.Errorf("a plain search that found nothing mentions filters it does not have:\n%s", body)
	}
}

// The address is the search: read back from the form it gives the same one.
func TestAFilteredSearchIsItsAddress(t *testing.T) {
	rd, _, _, filed, ids := filterFixture(t)
	path := "/search?category=" + ids["category"] + "&feed=" + ids["feed"] + "&q=passage&since=2026-07-31&starred=1&tag=" +
		ids["tag"] + "&unread=1&until=2026-08-02"

	body := rd.main(path)
	form := searchForm.FindString(body)
	for _, want := range []string{
		`name="q" value="passage"`, `<option value="` + ids["feed"] + `" selected>XKCD`,
		`<option value="` + ids["category"] + `" selected>Comics`, `<option value="` + ids["tag"] + `" selected>Fun &amp; games`,
		`name="since" value="2026-07-31"`, `name="until" value="2026-08-02"`,
		`name="unread" value="1" checked`, `name="starred" value="1" checked`,
	} {
		if !strings.Contains(form, want) {
			t.Errorf("the form does not say %s:\n%s", want, form)
		}
	}
	if found(body) != idString(filed) {
		t.Errorf("found %q", found(body))
	}
	if !strings.Contains(body, `data-path="`+strings.ReplaceAll(path, "&", "&amp;")+`"`) {
		t.Errorf("the page's own address is not the one it was asked for by:\n%s", firstLines(body))
	}

	// What a browser sends for the form with most of it left alone.
	rec := rd.get("/search?q=passage&feed=&category=none&tag=&since=&until=&unread=1")
	if want := "/search?category=none&q=passage&unread=1"; rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Errorf("a form with empty fields = %d to %q, want %q", rec.Code, rec.Header().Get("Location"), want)
	}
	if rec := rd.get("/search?q=passage&feed=&category=&tag=&since=&until="); rec.Header().Get("Location") != "/search?q=passage" {
		t.Errorf("a form with no filter leads to %q", rec.Header().Get("Location"))
	}

	// The browser's own controls, with no script.
	for _, want := range []string{`method="get" action="/search"`, `<details class="search-filters">`, `<summary>Filters</summary>`} {
		if !strings.Contains(form, want) {
			t.Errorf("the form has no %s", want)
		}
	}
}

func TestFiltersWithoutWordsSearchNothing(t *testing.T) {
	rd, _, _, _, ids := filterFixture(t)

	for _, path := range []string{"/search?tag=" + ids["tag"], "/search?q=++&tag=" + ids["tag"]} {
		body := rd.main(path)
		if found(body) != "" || !strings.Contains(body, "Type some words to search for.") {
			t.Errorf("%s: found %q, and does not ask for words:\n%s", path, found(body), body)
		}
		if active(body) != "Tag: Fun & games" || !strings.Contains(body, `<option value="`+ids["tag"]+`" selected>`) {
			t.Errorf("%s: the filter was not kept:\n%s", path, body)
		}
		if strings.Contains(body, "list-pane") {
			t.Errorf("%s: a form with nothing found has a place for an article", path)
		}
	}
	if body := rd.main("/search"); strings.Contains(body, "Type some words") || strings.Contains(body, "list-pane") {
		t.Errorf("the empty form complains, or is a list:\n%s", body)
	}
}

// Every one a message and no results. Somebody else's gets the words of one that never was.
func TestAFilterThatCannotBeAppliedStopsTheSearch(t *testing.T) {
	rd, tr, _, _, _ := filterFixture(t)
	ctx := t.Context()

	if err := tr.store.AddTag(ctx, tr.bob, tr.bobOnly, "bobsecret"); err != nil {
		t.Fatal(err)
	}
	category, err := tr.store.CreateCategory(ctx, tr.bob, "bobsfolder")
	if err != nil {
		t.Fatal(err)
	}
	bobs := map[string]string{
		"tag":      onlyTag(t, tr, tr.bob, "bobsecret"),
		"feed":     strconv.FormatInt(int64(tr.bobFeed), 10),
		"category": strconv.FormatInt(int64(category), 10),
	}

	refused := func(query, message string) string {
		t.Helper()
		body := rd.main("/search?q=passage&" + query)
		if found(body) != "" || strings.Contains(body, "Nothing matched") {
			t.Errorf("%s: was searched, and found %q", query, found(body))
		}
		if !strings.Contains(html.UnescapeString(body), message) || !strings.Contains(body, `role="alert"`) {
			t.Errorf("%s: does not say %q:\n%s", query, message, body)
		}
		if !strings.Contains(body, "Clear filters") {
			t.Errorf("%s: no way to clear it", query)
		}
		for _, secret := range []string{"bobsecret", "bobsfolder", "Bob&#39;s"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s: names what is Bob's", query)
			}
		}
		if strings.Contains(body, "list-pane") {
			t.Errorf("%s: is a list to put beside an article", query)
		}
		return body
	}

	for name, id := range bobs {
		foreign := refused(name+"="+id, "You have no such "+name+".")
		missing := refused(name+"=999999", "You have no such "+name+".")
		if strings.ReplaceAll(foreign, id, "?") != strings.ReplaceAll(missing, "999999", "?") {
			t.Errorf("%s: Bob's answers otherwise than one that does not exist", name)
		}
		for _, value := range []string{"0", "-1", "x", "1.5", "99999999999999999999", "%00", "%ff", "1&" + name + "=2"} {
			refused(name+"="+value, "You have no such "+name+".")
		}
		refused(name+"=%zz", "could not be read")
	}
	for _, value := range []string{"yesterday", "2026-02-30", "2026-8-1", "0000-01-01", "01/02/2026", "%00"} {
		refused("since="+value, "is not a date")
		refused("until="+value, "is not a date")
	}
	refused("since=2026-08-02&until=2026-08-01", "The first day is after the last.")
	refused("unread=0", "only unread articles")
	refused("starred=maybe", "only starred articles")

	// The ends of what a date can be are dates.
	if body := rd.main("/search?q=passage&since=0001-01-01&until=9999-12-31"); len(strings.Fields(found(body))) != 2 {
		t.Errorf("the widest dates found %q", found(body))
	}
	// Words the database cannot take.
	for _, q := range []string{"%00", "%ff"} {
		if rec := rd.get("/search?q=" + q); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "could not be read") {
			t.Errorf("q=%s = %d, want a message", q, rec.Code)
		}
	}
}

// From a result to the article, its way back, and the list by itself: all one search.
func TestASearchTokenRoundTrips(t *testing.T) {
	rd, _, loose, filed, ids := filterFixture(t)

	for _, c := range []struct {
		path string
		want store.ArticleID
	}{
		{"/search?category=" + ids["category"] + "&feed=" + ids["feed"] + "&q=passage&since=2026-08-01&starred=1&tag=" +
			ids["tag"] + "&until=2026-08-01", filed},
		{"/search?category=none&q=passage", loose},
		{"/search?category=none&q=" + url.QueryEscape(`"passage that" OR "a: b & c=d;e"`), loose},
	} {
		page := rd.main(c.path)
		if found(page) != idString(c.want) {
			t.Fatalf("%s: found %q, want %d", c.path, found(page), c.want)
		}
		link := html.UnescapeString(resultHref.FindStringSubmatch(page)[1])
		at, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		from := at.Query().Get("from")

		article := rd.body(link)
		if got := html.UnescapeString(backHref.FindStringSubmatch(article)[1]); got != c.path {
			t.Errorf("%s: the way back is %q", c.path, got)
		}
		if !strings.Contains(article, `id="list-pane" data-from="`+html.EscapeString(from)+`"`) &&
			!strings.Contains(html.UnescapeString(article), `id="list-pane" data-from="`+from+`"`) {
			t.Errorf("%s: the article's page has not the token %q for its list", c.path, from)
		}

		list := assertPane(t, rd.script("/list?"+url.Values{"from": {from}}.Encode()), "list")
		if found(list) != found(page) || active(list) != active(page) || resultHref.FindString(list) != resultHref.FindString(page) {
			t.Errorf("%s: the list by itself is another search:\n%s", c.path, list)
		}
		if searchForm.FindString(list) != searchForm.FindString(page) {
			t.Errorf("%s: the list by itself has another form:\n%s\nand the page:\n%s",
				c.path, searchForm.FindString(list), searchForm.FindString(page))
		}
	}
}

func TestATokenFromBeforeThereWereFilters(t *testing.T) {
	rd, tr := readingFixture(t)

	for _, text := range []string{"alpaca", `alpaca OR "a: b" & feed=1&unread=1`, `alpaca OR search:x`, "alpaca OR 100%zz+1"} {
		token := "search:" + text
		query := url.Values{"from": {token}}.Encode()

		list := assertPane(t, rd.script("/list?"+query), "list")
		if found(list) != idString(tr.aliceOnly) || active(list) != "" {
			t.Errorf("%s: found %q with the filters %q", token, found(list), active(list))
		}
		if !strings.Contains(list, `value="`) || !strings.Contains(html.UnescapeString(list), `name="q" value="`+text+`"`) {
			t.Errorf("%s: the form has other words:\n%s", token, searchForm.FindString(list))
		}
		want := "/search?" + url.Values{"q": {text}}.Encode()
		article := rd.body("/articles/" + idString(tr.aliceOnly) + "?" + query)
		if got := html.UnescapeString(backHref.FindStringSubmatch(article)[1]); got != want {
			t.Errorf("%s: the way back is %q, want %q", token, got, want)
		}
		// And its own page makes that same token.
		link := html.UnescapeString(resultHref.FindStringSubmatch(rd.main(want))[1])
		if at, err := url.Parse(link); err != nil || at.Query().Get("from") != token {
			t.Errorf("%s: its page links with %q", token, link)
		}
	}
}

func TestTheOpenArticleStaysAmongUnreadResults(t *testing.T) {
	rd, tr := readingFixture(t)
	id := idString(tr.aliceOnly)

	rd.script("/articles/" + id + "?from=" + url.QueryEscape("search-filtered:q=alpaca&unread=1") + "&pane=1")
	list := assertPane(t, rd.script("/list?from="+url.QueryEscape("search-filtered:q=alpaca&unread=1")), "list")
	if found(list) != id || !strings.Contains(list, `class="result is-read"`) {
		t.Errorf("beside the article: %q, want it there and dimmed:\n%s", found(list), list)
	}
	// Searched for again it has been read.
	if body := rd.main("/search?q=alpaca&unread=1"); found(body) != "" {
		t.Errorf("a new search for unread articles found one that was read: %q", found(body))
	}
	// Next to an article, a list that found nothing does not take its focus.
	list = assertPane(t, rd.script("/list?from="+url.QueryEscape("search:zebra")), "list")
	if strings.Contains(list, "autofocus") {
		t.Error("the form beside an article asks for focus")
	}
}

// Shown beside an article, and still no reading order.
func TestSearchIsBesideAndNotOrdered(t *testing.T) {
	rd, tr := readingFixture(t)
	enableScrollMarking(t, rd)
	seedRun(t, tr)
	article := "/articles/" + idString(tr.aliceOnly)

	for _, token := range []string{"search:alpaca", "search-filtered:q=alpaca&starred=1&unread=1", "search-filtered:q=alpaca&since=2000-01-01"} {
		from := "from=" + url.QueryEscape(token)
		for _, body := range []string{rd.body(article + "?" + from), rd.script(article + "?pane=1&" + from).Body.String()} {
			if got := siblings(t, body); len(got) != 0 {
				t.Errorf("%s offers previous or next: %v", token, got)
			}
		}
		if rec := rd.get("/mark-read?" + from); rec.Code != http.StatusNotFound {
			t.Errorf("GET /mark-read for %s = %d, want 404", token, rec.Code)
		}
		if rec := rd.do(http.MethodPost, "/mark-read", url.Values{"from": {token}}); rec.Code != http.StatusNotFound {
			t.Errorf("POST /mark-read for %s = %d, want 404", token, rec.Code)
		}
		list := rd.script("/list?" + from).Body.String()
		for _, never := range []string{"data-mark-on-scroll", "mark-read", "stream-end", `class="actions"`} {
			if strings.Contains(list, never) {
				t.Errorf("%s: the results have %s", token, never)
			}
		}
	}
}
