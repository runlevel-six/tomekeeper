package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

// These cover the server's half of showing a list and an article side by side: the two
// fragments, what they may be given for, and the two sets of controls. What the script
// does with them is in testdata/split.test.mjs.

// script asks for a path the way the page's script does.
func (rd *reader) script(path string) *httptest.ResponseRecorder {
	return rd.scriptPost(http.MethodGet, path, "", nil)
}

// scriptPost is do with htmx's headers, target being the element it is about to replace.
func (rd *reader) scriptPost(method, path, target string, form url.Values) *httptest.ResponseRecorder {
	rd.t.Helper()

	req := httptest.NewRequestWithContext(rd.t.Context(), method, path, strings.NewReader(form.Encode()))
	req.Header.Set("HX-Request", "true")
	if target != "" {
		req.Header.Set("HX-Target", target)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range rd.jar {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	rd.h.ServeHTTP(rec, req)
	return rec
}

var (
	elementID    = regexp.MustCompile(`\sid="([^"]+)"`)
	documentPart = regexp.MustCompile(`(?i)<!doctype|<html|<head>|<body|<main|class="chrome"|class="sidebar"|class="tabbar"|id="shortcuts"`)
	readerPart   = regexp.MustCompile(`(?s)<article class="reader".*?</article>`)
)

func assertPane(t *testing.T, rec *httptest.ResponseRecorder, half string) string {
	t.Helper()

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200\n%s", rec.Code, body)
	}
	if got := rec.Header().Get("Tome-Pane"); got != half {
		t.Errorf("Tome-Pane = %q, want %q", got, half)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want %q", got, "private, no-store")
	}
	if found := documentPart.FindString(body); found != "" {
		t.Errorf("the fragment carries part of a document, %s:\n%s", found, firstLines(body))
	}
	return body
}

func TestAnArticleByItself(t *testing.T) {
	rd, tr := readingFixture(t)
	seedRun(t, tr)
	path := "/articles/" + idString(tr.aliceOnly) + "?from=unread"

	rec := rd.script(path + "&pane=1")
	body := assertPane(t, rec, "article")

	if want := `data-title="Alice&#39;s Article — Tomekeeper"`; !strings.Contains(body, want) {
		t.Errorf("the fragment does not carry its title, %s:\n%s", want, body)
	}
	// Three left of four: counted after opening it marked it.
	if got := rec.Header().Get("HX-Trigger"); got != `{"tome:unread":{"count":3}}` {
		t.Errorf("HX-Trigger = %q, want the unread total without this article", got)
	}
	view, err := tr.store.ArticleForUser(t.Context(), tr.alice, tr.aliceOnly)
	if err != nil {
		t.Fatalf("ArticleForUser() = %v", err)
	}
	if !view.Read {
		t.Error("opening the article beside its list did not mark it read")
	}
	row := `id="actions-` + idString(tr.aliceOnly) + `" data-article="` + idString(tr.aliceOnly) +
		`" data-read="true" hx-swap-oob="true"`
	if !strings.Contains(body, row) {
		t.Errorf("the fragment does not bring its row's controls up to date, %s:\n%s", row, body)
	}

	// The same article as a page. Reading it again changes nothing in it, so the two
	// can be compared whole.
	page := rd.body(path)
	if !strings.Contains(page, "<html") {
		t.Fatalf("the article's own URL did not answer with a document:\n%s", firstLines(page))
	}
	want, got := readerPart.FindString(page), readerPart.FindString(body)
	if want == "" || got != want {
		t.Errorf("the article differs between the page and the fragment.\npage:\n%s\nfragment:\n%s", want, got)
	}

	// The fragment's URL opened by hand is still a page.
	byHand := rd.get(path + "&pane=1")
	if !strings.Contains(byHand.Body.String(), "<html") || byHand.Header().Get("Tome-Pane") != "" {
		t.Errorf("pane=1 without HX-Request did not answer with a document:\n%s", firstLines(byHand.Body.String()))
	}
	// And htmx asking for the plain URL does not get the fragment either.
	if rec := rd.script(path); !strings.Contains(rec.Body.String(), "<html") {
		t.Error("the article's own URL answered HX-Request with a fragment")
	}
}

func TestNeitherHalfReadsTheSidebar(t *testing.T) {
	rd, tr, log := loggedFixture(t)

	for _, path := range []string{
		"/articles/" + idString(tr.aliceOnly) + "?from=unread&pane=1", "/list?from=unread", "/list?from=saved",
	} {
		if n := log.during(sidebarQuery, func() { rd.script(path) }); n != 0 {
			t.Errorf("GET %s asked for the sidebar's names %d times, want none", path, n)
		}
		if n := log.during(countingQuery, func() { rd.script(path) }); n != 0 {
			t.Errorf("GET %s sent %d per-feed aggregates, want none", path, n)
		}
	}
}

func TestSomebodyElsesArticleByItself(t *testing.T) {
	rd, tr := readingFixture(t)

	rec := rd.script("/articles/" + idString(tr.bobOnly) + "?from=unread&pane=1")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Tome-Pane") != "" {
		t.Errorf("another reader's article = %d with Tome-Pane %q, want 404 and no mark",
			rec.Code, rec.Header().Get("Tome-Pane"))
	}
}

// Every list that can stand beside an article, holding the article just opened from it.
func TestAListByItself(t *testing.T) {
	rd, tr := readingFixture(t)
	enableScrollMarking(t, rd)
	ctx := t.Context()

	filed := seedInCategory(t, tr, "Comics", "xkcd")
	if _, err := tr.store.SetStarred(ctx, tr.alice, filed, true); err != nil {
		t.Fatalf("SetStarred() = %v", err)
	}
	feed := "feed:" + strconv.FormatInt(int64(tr.aliceFeed), 10)

	for _, c := range []struct {
		from, page string
		id         store.ArticleID
	}{
		{"unread", "/", tr.aliceOnly},
		{"unread-category:Comics", "/?category=Comics", filed},
		{"all", "/all", tr.aliceOnly},
		{"starred", "/starred", filed},
		{feed, "/feeds/" + strings.TrimPrefix(feed, "feed:"), tr.aliceOnly},
		{"category:Comics", "/categories?name=Comics", filed},
		{"search:alpaca", "/search?q=alpaca", tr.aliceOnly},
	} {
		from := "?from=" + url.QueryEscape(c.from)
		before := listOf(t, rd.body(c.page))
		opened := rd.body("/articles/" + idString(c.id) + from)
		if !strings.Contains(opened, `id="list-pane"`) || !strings.Contains(opened, `split-view`) {
			t.Errorf("%s: an article opened from it has no place for its list", c.from)
		}

		body := assertPane(t, rd.script("/list"+from), "list")
		if !strings.Contains(body, `data-article="`+idString(c.id)+`"`) {
			t.Errorf("%s: the article just read is missing from its list:\n%s", c.from, body)
		}
		// The page's own markup, but for what reading the article changed: compared by
		// its opening tag, which carries everything the script is told.
		if got, want := openingTag(body), openingTag(before); got != want {
			t.Errorf("%s: the list by itself opens with\n%s\nand its page with\n%s", c.from, got, want)
		}

		if _, err := tr.store.SetRead(ctx, tr.alice, c.id, false); err != nil {
			t.Fatalf("SetRead() = %v", err)
		}
	}

	if body := assertPane(t, rd.script("/list?from=saved"), "list"); !strings.Contains(body, `action="/save"`) {
		t.Errorf("the reading list by itself is not the reading list:\n%s", body)
	}
}

func openingTag(list string) string {
	list = strings.TrimSpace(list)
	tag, _, _ := strings.Cut(list, ">")
	return tag
}

// listOf returns what a list page puts in its list's half.
func listOf(t *testing.T, doc string) string {
	t.Helper()
	_, rest, found := strings.Cut(doc, `<div class="list-pane"`)
	_, rest, closed := strings.Cut(rest, ">")
	if !found || !closed {
		t.Fatalf("the page has no list pane:\n%s", firstLines(doc))
	}
	return rest
}

func TestNoListForATokenThatIsNotOne(t *testing.T) {
	rd, tr := readingFixture(t)

	for _, from := range []string{"", "nonsense", "search:", "search-filtered:unread=1", "search-filtered:q=x&feed=0", "attention", "feed:999999", "tag:0",
		"feed:" + strconv.FormatInt(int64(tr.bobFeed), 10)} {
		rec := rd.script("/list?from=" + url.QueryEscape(from))
		if rec.Code != http.StatusNotFound {
			t.Errorf("from=%q: status = %d, want 404", from, rec.Code)
		}
		if rec.Header().Get("Tome-Pane") != "" || strings.Contains(rec.Body.String(), "Bob") {
			t.Errorf("from=%q: the refusal is marked as a list or says whose it is:\n%s", from, rec.Body.String())
		}
	}
}

func TestNeitherHalfWithoutASession(t *testing.T) {
	rd, tr := readingFixture(t)
	rd.jar = nil

	for _, path := range []string{"/list?from=unread", "/articles/" + idString(tr.aliceOnly) + "?from=unread&pane=1"} {
		rec := rd.script(path)
		if rec.Code == http.StatusOK || rec.Header().Get("Tome-Pane") != "" || strings.Contains(rec.Body.String(), "Alice") {
			t.Errorf("GET %s with no session = %d:\n%s", path, rec.Code, rec.Body.String())
		}
	}
}

// Only a list that is read beside an article has a second half, and every one says what
// the script needs. A search is one once it has been made.
func TestWhichPagesHaveTwoHalves(t *testing.T) {
	rd, tr := readingFixture(t)
	article := "/articles/" + idString(tr.aliceOnly)

	for _, path := range []string{"/", "/all", "/starred", "/saved", "/search?q=alpaca", "/search?q=zebra"} {
		body := rd.body(path)
		for _, want := range []string{` split-view"`, `id="list-pane" data-from="`, `data-path="` + path + `"`,
			`id="article-pane" hidden>`, `class="list-toggle"`, `aria-controls="list-pane"`, `class="article-slot"`,
			"Choose an article"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: no %s", path, want)
			}
		}
	}
	for _, path := range []string{"/search", "/search?unread=1", "/attention", "/settings", "/feeds", "/categories",
		article, article + "?from=nonsense", article + "?from=attention", article + "?from=search:"} {
		body := rd.body(path)
		for _, never := range []string{"split-view", "list-pane", "article-pane", "list-toggle"} {
			if strings.Contains(body, never) {
				t.Errorf("%s has %s, and no list to put beside anything", path, never)
			}
		}
	}
}

// Whichever set of controls is pressed, the answer redraws every one.
func TestAChangeIsShownInEveryPlace(t *testing.T) {
	rd, tr := readingFixture(t)
	id := idString(tr.aliceOnly)
	sets := []string{"actions-" + id, "reader-actions-" + id, "bar-actions-" + id}

	for _, what := range []string{"star", "keep", "read"} {
		for _, target := range sets {
			for _, on := range []string{"true", "false"} {
				rec := rd.scriptPost(http.MethodPost, "/articles/"+id+"/"+what, target, url.Values{"on": {on}})
				if rec.Code != http.StatusOK {
					t.Fatalf("%s from %s = %d", what, target, rec.Code)
				}
				body := rec.Body.String()

				ids := elementID.FindAllStringSubmatch(body, -1)
				if len(ids) != len(sets) || ids[0][1] != target {
					t.Fatalf("%s from %s answered with %v, want the target and then the others:\n%s", what, target, ids, body)
				}
				drawn := strings.Split(body, `<span class="actions" id="`)[1:]
				for _, set := range sets {
					i := slices.IndexFunc(drawn, func(d string) bool { return strings.HasPrefix(d, set+`"`) })
					if i < 0 {
						t.Fatalf("%s from %s: no %s:\n%s", what, target, set, body)
					}
					if oob := strings.Contains(drawn[i], `hx-swap-oob="true"`); oob != (set != target) {
						t.Errorf("%s from %s: %s out of band = %v:\n%s", what, target, set, oob, body)
					}
					if !strings.Contains(drawn[i], `hx-target="#`+set+`"`) {
						t.Errorf("%s from %s: %s does not replace itself:\n%s", what, target, set, body)
					}
					if a, b := strings.Count(drawn[0], `aria-pressed="true"`), strings.Count(drawn[i], `aria-pressed="true"`); a != b {
						t.Errorf("%s from %s: %s disagrees with it:\n%s", what, target, set, body)
					}
				}

				trigger := rec.Header().Get("HX-Trigger")
				if what != "read" {
					if trigger != "" {
						t.Errorf("%s sends HX-Trigger %q, and changes no total", what, trigger)
					}
					continue
				}
				want := map[string]string{"true": `{"tome:unread":{"count":0}}`, "false": `{"tome:unread":{"count":1}}`}[on]
				if trigger != want {
					t.Errorf("read=%s: HX-Trigger = %q, want %q", on, trigger, want)
				}
			}
		}
	}
}

func TestAScrolledBatchIsShownInEveryPlace(t *testing.T) {
	rd, tr := readingFixture(t)
	enableScrollMarking(t, rd)
	id := idString(tr.aliceOnly)

	body := scrolledPast(rd, id).Body.String()
	for _, want := range []string{`id="actions-` + id + `"`, `id="reader-actions-` + id + `"`, `id="bar-actions-` + id + `"`} {
		if strings.Count(body, want) != 1 {
			t.Errorf("no %s in the response:\n%s", want, body)
		}
	}
	if got := strings.Count(body, `hx-swap-oob="true"`); got != 3 {
		t.Errorf("%d out-of-band sets, want 3:\n%s", got, body)
	}
}

// The article put beside its list, as the script does it: one document, no id twice.
func TestAnArticleBesideItsRowSharesNoID(t *testing.T) {
	rd, tr := readingFixture(t)

	list := rd.body("/all")
	fragment := rd.script("/articles/" + idString(tr.aliceOnly) + "?from=all&pane=1").Body.String()
	// Without its row's controls, which the script takes out: they replace the list's.
	article, _, found := strings.Cut(fragment, `<span class="actions" id="actions-`)
	if !found || !strings.Contains(article, `class="reader-bar"`) {
		t.Fatalf("the fragment is not an article, its bar and then its row's controls:\n%s", fragment)
	}

	seen := map[string]bool{}
	for _, m := range elementID.FindAllStringSubmatch(list+article, -1) {
		if seen[m[1]] {
			t.Errorf("two elements have the id %s", m[1])
		}
		seen[m[1]] = true
	}
	for _, place := range []string{"", "reader-", "bar-"} {
		if !seen[place+"actions-"+idString(tr.aliceOnly)] {
			t.Errorf("no %sactions among %v", place, seen)
		}
	}
}
