package server_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// The bar at the foot of an article. Where it shows is the stylesheet's to say, and
// ui_test.go's to check; that it follows the article about is in testdata/split.test.mjs.

var barPart = regexp.MustCompile(`(?s)<section class="reader-bar".*?</section>`)

// barOf returns the one bar of an article, having checked that it is outside it.
func barOf(t *testing.T, body string) string {
	t.Helper()
	bars := barPart.FindAllString(body, -1)
	if len(bars) != 1 || strings.Count(body, "reader-bar") != 1 {
		t.Fatalf("%d bars, want 1:\n%s", len(bars), body)
	}
	if strings.Contains(readerPart.FindString(body), "reader-bar") {
		t.Error("the bar is inside article.reader, which a swipe transforms")
	}
	return bars[0]
}

func TestAnArticleHasOneBar(t *testing.T) {
	rd, tr := readingFixture(t)
	seedRun(t, tr)
	path := "/articles/" + idString(tr.aliceOnly)

	for _, from := range []string{"", "?from=unread", "?from=all", "?from=search:alpaca", "?from=nonsense"} {
		bar := barOf(t, rd.body(path+from))

		at := -1
		for _, word := range []string{">Back<", ">Star<", ">Keep<", ">Read<", ">Next<"} {
			i := strings.Index(bar, word)
			if i <= at {
				t.Errorf("%q: %s is missing or out of order:\n%s", from, word, bar)
			}
			at = i
		}
		if got := strings.Count(bar, `class="glyph" aria-hidden="true"`); got != 5 {
			t.Errorf("%q: %d glyphs, want one for each control:\n%s", from, got, bar)
		}
		if got := strings.Count(bar, "aria-pressed="); got != 3 {
			t.Errorf("%q: %d pressed states, want 3:\n%s", from, got, bar)
		}
	}

	page := barOf(t, rd.body(path+"?from=unread"))
	if pane := barOf(t, rd.script(path+"?from=unread&pane=1").Body.String()); pane != page {
		t.Errorf("the bar differs between the page and the fragment.\npage:\n%s\nfragment:\n%s", page, pane)
	}
}

func TestNothingElseHasABar(t *testing.T) {
	rd, _ := readingFixture(t)

	for _, path := range []string{"/", "/all", "/starred", "/saved", "/search?q=alpaca", "/attention",
		"/categories", "/feeds", "/domain-rules", "/settings"} {
		if strings.Contains(rd.body(path), "reader-bar") {
			t.Errorf("%s has a bar, and no article open", path)
		}
	}
	if strings.Contains(rd.script("/list?from=unread").Body.String(), "reader-bar") {
		t.Error("a list by itself has a bar")
	}
}

// Everything in the bar is a link or a form with an address of its own, and the links
// are reader-nav's.
func TestTheBarWorksWithoutAScript(t *testing.T) {
	rd, tr := readingFixture(t)
	seedRun(t, tr)

	hrefs := func(part, rel string) []string {
		var out []string
		for _, tag := range regexp.MustCompile(`(?s)<a [^>]*>`).FindAllString(part, -1) {
			if strings.Contains(tag, `rel="`+rel+`"`) {
				out = append(out, regexp.MustCompile(`href="[^"]*"`).FindString(tag))
			}
		}
		return out
	}

	// Along the list to its end, by the bar.
	path, last := "/articles/"+idString(tr.aliceOnly)+"?from=all", false
	for steps := 0; !last; steps++ {
		if steps > 20 {
			t.Fatal("the bar's Next never comes to an end")
		}
		body := rd.body(path)
		bar, article := barOf(t, body), readerPart.FindString(body)
		for _, rel := range []string{"up", "next"} {
			inBar, inNav := hrefs(bar, rel), hrefs(article, rel)
			if len(inNav) != 2*len(inBar) || (len(inBar) == 1 && inBar[0] != inNav[0]) {
				t.Errorf("%s: %s is %v in the bar and %v in reader-nav", path, rel, inBar, inNav)
			}
		}

		next := hrefs(bar, "next")
		if len(next) == 0 {
			last = true
			spent := strings.Index(bar, `<span class="spent" aria-disabled="true">`)
			if spent < 0 || spent > strings.Index(bar, ">Next<") || strings.Count(bar, "<a ") != 1 {
				t.Errorf("with no next article, Next is not inert text:\n%s", bar)
			}
			continue
		}
		path = strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(next[0], `href="`), `"`), "&amp;", "&")
	}

	id := idString(tr.aliceOnly)
	bar := barOf(t, rd.body("/articles/"+id))
	for _, what := range []string{"star", "keep", "read"} {
		form := regexp.MustCompile(`(?s)<form method="post" action="/articles/` + id + `/` + what + `".*?</form>`).FindString(bar)
		on := regexp.MustCompile(`name="on" value="(true|false)"`).FindStringSubmatch(form)
		if on == nil || !strings.Contains(form, `<button type="submit"`) {
			t.Fatalf("the bar's %s is not a form:\n%s", what, bar)
		}
		if rec := rd.do(http.MethodPost, "/articles/"+id+"/"+what, url.Values{"on": {on[1]}}); rec.Code != http.StatusOK {
			t.Errorf("posting the bar's %s = %d", what, rec.Code)
		}
	}
	view, err := tr.store.ArticleForUser(t.Context(), tr.alice, tr.aliceOnly)
	if err != nil {
		t.Fatalf("ArticleForUser() = %v", err)
	}
	if !view.Starred || !view.Kept || view.Read {
		t.Errorf("after pressing all three: starred %v, kept %v, read %v; want true, true, false",
			view.Starred, view.Kept, view.Read)
	}
}
