package server_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

var (
	rootTag     = regexp.MustCompile(`<html[^>]*>`)
	articleAttr = regexp.MustCompile(`data-(?:article-font|line-width|line-spacing)="[^"]*"`)
	checked     = regexp.MustCompile(`name="(article_font|line_width|line_spacing)" value="([a-z]+)"\s+checked`)
)

// saveStyle posts the settings form with these three choices in it.
func (rd *reader) saveStyle(style url.Values) string {
	rd.t.Helper()

	form := url.Values{"palette": {"auto"}, "mode": {"auto"}, "text_size": {"normal"}, "poll_every": {""}}
	for k, v := range style {
		form[k] = v
	}
	rec := rd.do(http.MethodPost, "/settings", form)
	if rec.Code != http.StatusOK {
		rd.t.Fatalf("POST /settings with %v = %d, want 200\n%s", style, rec.Code, firstLines(rec.Body.String()))
	}
	return rec.Body.String()
}

// styleOf is what the root element says about articles, in the order it says it.
func styleOf(doc string) string {
	return strings.Join(articleAttr.FindAllString(rootTag.FindString(doc), -1), " ")
}

// chosen is which steps the settings form shows as selected.
func chosen(doc string) string {
	var out []string
	for _, m := range checked.FindAllStringSubmatch(doc, -1) {
		out = append(out, m[1]+"="+m[2])
	}
	return strings.Join(out, " ")
}

const defaultsChosen = "article_font=literata line_width=normal line_spacing=normal"

func TestTheArticleChoicesAreInTheFirstPaint(t *testing.T) {
	rd, tr := readingFixture(t)
	const (
		attributes = `data-article-font="serif" data-line-width="wider" data-line-spacing="tighter"`
		selected   = "article_font=serif line_width=wider line_spacing=tighter"
	)

	saved := rd.saveStyle(url.Values{
		"article_font": {"serif"}, "line_width": {"wider"}, "line_spacing": {"tighter"},
	})
	if got := chosen(saved); got != selected {
		t.Errorf("after saving, the form has %q selected, want %q", got, selected)
	}

	article := "/articles/" + idString(tr.aliceOnly)
	for _, path := range []string{"/", "/all", article, article + "?from=unread", "/settings"} {
		if got := styleOf(rd.body(path)); got != attributes {
			t.Errorf("%s says %q on its root element, want %q", path, got, attributes)
		}
	}
	if got := chosen(rd.body("/settings")); got != selected {
		t.Errorf("coming back, the form has %q selected, want %q", got, selected)
	}
}

func TestTheDefaultArticleChoicesAreNotWrittenOut(t *testing.T) {
	rd, tr := readingFixture(t)

	for _, path := range []string{"/", "/articles/" + idString(tr.aliceOnly), "/settings"} {
		if got := rootTag.FindString(rd.body(path)); got != `<html lang="en">` {
			t.Errorf("%s has the root element %s for a reader who has chosen nothing", path, got)
		}
	}
	if got := chosen(rd.body("/settings")); got != defaultsChosen {
		t.Errorf("the form has %q selected, want the defaults", got)
	}

	// Choosing the defaults is the same as not choosing.
	doc := rd.saveStyle(url.Values{
		"article_font": {"literata"}, "line_width": {"normal"}, "line_spacing": {"normal"},
	})
	if got := styleOf(doc); got != "" {
		t.Errorf("the defaults, chosen, are written out as %q", got)
	}
}

// Every step the store knows is offered, by the name the form is read by.
func TestTheSettingsPageOffersEveryArticleChoice(t *testing.T) {
	rd, _ := readingFixture(t)
	page := rd.main("/settings")

	form, _, _ := strings.Cut(page, "</form>")
	for field, steps := range map[string][]string{
		"article_font": store.ArticleFonts(), "line_width": store.LineWidths(), "line_spacing": store.LineSpacings(),
	} {
		if n := strings.Count(form, `name="`+field+`"`); n != len(steps) {
			t.Errorf("the settings form has %d choices of %s, want %d", n, field, len(steps))
		}
		for _, step := range steps {
			if !strings.Contains(form, `name="`+field+`" value="`+step+`"`) {
				t.Errorf("the settings form does not offer %s=%s", field, step)
			}
		}
	}

	// The sample is set by the article's own rules, which means by its classes.
	_, sample, found := strings.Cut(form, `<div class="article-sample">`)
	if !found || !regexp.MustCompile(`(?s)<div class="reader">\s*<div class="body">.*<em>`).MatchString(sample) {
		t.Errorf("the settings form has no sample with an article's classes and italics:\n%s", sample)
	}
}

func TestAMissingOrUnknownArticleChoiceBecomesTheDefault(t *testing.T) {
	rd, _ := readingFixture(t)
	unusual := url.Values{"article_font": {"sans"}, "line_width": {"narrower"}, "line_spacing": {"looser"}}

	for what, form := range map[string]url.Values{
		"nothing": {},
		"empty":   {"article_font": {""}, "line_width": {""}, "line_spacing": {""}},
		"unknown": {"article_font": {`inter"><script>`}, "line_width": {"enormous"}, "line_spacing": {"'; drop table users; --"}},
	} {
		if styleOf(rd.saveStyle(unusual)) == "" {
			t.Fatal("the choices were not stored to begin with")
		}
		doc := rd.saveStyle(form)
		if got := styleOf(doc) + chosen(doc); got != defaultsChosen {
			t.Errorf("sending %s left %q, want the defaults", what, got)
		}
		if strings.Contains(doc, "enormous") || strings.Contains(doc, "drop table") {
			t.Errorf("sending %s echoed the value back", what)
		}
	}

	// One bad value costs only itself.
	doc := rd.saveStyle(url.Values{"article_font": {"comic"}, "line_width": {"wider"}})
	if got := styleOf(doc); got != `data-line-width="wider"` {
		t.Errorf("one good value among bad ones left %q", got)
	}
}

func TestOneReadersArticleChoicesAreTheirOwn(t *testing.T) {
	rd, tr := readingFixture(t)
	rd.saveStyle(url.Values{"article_font": {"sans"}, "line_width": {"wider"}, "line_spacing": {"looser"}})

	ctx := t.Context()
	bob, err := tr.store.GetPreferences(ctx, tr.bob)
	if err != nil {
		t.Fatalf("GetPreferences() = %v", err)
	}
	if bob.Article != store.DefaultArticleStyle() {
		t.Errorf("saving one reader's choices gave another %+v", bob.Article)
	}

	// And the other way, all the way to the page.
	theirs := store.ArticleStyle{Font: store.ArticleFontSerif, Width: store.LineWidthNarrower, Spacing: store.LineSpacingTighter}
	if err := tr.store.SetArticleStyle(ctx, tr.bob, theirs); err != nil {
		t.Fatalf("SetArticleStyle() = %v", err)
	}
	const want = `data-article-font="sans" data-line-width="wider" data-line-spacing="looser"`
	if got := styleOf(rd.body("/")); got != want {
		t.Errorf("another reader's choices changed this one's page to %q, want %q", got, want)
	}
}

// An account whose row cannot be read still gets a page, set as articles always were.
func TestPreferencesThatCannotBeReadAreTheDefaults(t *testing.T) {
	_, tr := readingFixture(t)

	prefs, err := tr.store.GetPreferences(t.Context(), 999999)
	if err == nil {
		t.Fatal("reading the preferences of nobody succeeded")
	}
	if prefs.Article != store.DefaultArticleStyle() || prefs.TextScale != store.TextScaleNormal || prefs.Theme != "auto" {
		t.Errorf("the fallback preferences are %+v, want the defaults", prefs)
	}
}

// Every page type goes through base.html, so every one is asked for: whole, with the
// reader's choices, and with one shortcuts panel and a button for it in the sidebar.
func TestEveryPageCarriesTheChoicesAndOnePanel(t *testing.T) {
	rd, tr := readingFixture(t)
	rd.saveStyle(url.Values{"line_width": {"narrower"}})
	article := "/articles/" + idString(tr.aliceOnly)

	for _, path := range []string{
		"/", "/all", "/starred", "/feeds/" + strconv.FormatInt(int64(tr.aliceFeed), 10), "/categories", "/categories?name=",
		article, article + "?from=unread", article + "/explain", "/search", "/search?q=alpaca", "/feeds",
		"/attention", "/attention/audit", "/saved", "/settings", "/domain-rules", "/users", "/reprocess",
	} {
		doc := rd.body(path)
		if !strings.Contains(doc, "</html>") {
			t.Errorf("%s did not render whole", path)
		}
		if got := styleOf(doc); got != `data-line-width="narrower"` {
			t.Errorf("%s says %q on its root element", path, got)
		}
		if n := strings.Count(doc, `id="shortcuts"`); n != 1 {
			t.Errorf("%s has %d shortcuts panels, want one", path, n)
		}
		if !strings.Contains(sidebarOf(t, doc), openShortcuts) {
			t.Errorf("%s has no button for the shortcuts in its sidebar", path)
		}
		want := 0
		if path == "/settings" {
			want = 1
		}
		if n := strings.Count(mainOf(t, doc), openShortcuts); n != want {
			t.Errorf("%s has %d buttons for the shortcuts in the page, want %d", path, n, want)
		}
	}

	doc := rd.body("/")
	// What opens and closes it without a script.
	if !regexp.MustCompile(`<div class="shortcuts" id="shortcuts" popover [^>]*aria-labelledby="shortcuts-title"`).MatchString(doc) ||
		!strings.Contains(doc, `popovertarget="shortcuts" popovertargetaction="hide">Close</button>`) {
		t.Error("the shortcuts are not a popover with a name and a way to close it")
	}
	// A phone's header and tab bar are as they were.
	_, header, _ := strings.Cut(doc, `<header class="chrome">`)
	header, _, _ = strings.Cut(header, "</header>")
	_, tabs, _ := strings.Cut(doc, `<nav class="tabbar"`)
	tabs, _, _ = strings.Cut(tabs, "</nav>")
	if header == "" || tabs == "" || strings.Contains(header+tabs, "shortcuts") {
		t.Error("the header or the tab bar has something for the shortcuts")
	}
}

const openShortcuts = `<button class="shortcuts-open" type="button" popovertarget="shortcuts">Keyboard shortcuts</button>`

// What is put into a page that is already open must not bring a second panel, and has no
// use for the choices: the root element it goes under has them.
func TestFragmentsHaveNoPanelAndNoChoices(t *testing.T) {
	rd, tr := readingFixture(t)
	rd.saveStyle(url.Values{"article_font": {"sans"}})
	article := "/articles/" + idString(tr.aliceOnly)

	pane := assertPane(t, rd.script(article+"?from=unread&pane=1"), "article")
	list := assertPane(t, rd.script("/list?from=unread"), "list")
	toggle := rd.scriptPost(http.MethodPost, article+"/star", "", url.Values{"on": {"true"}}).Body.String()
	for what, body := range map[string]string{"the article": pane, "the list": list, "a control": toggle} {
		if body == "" || strings.Contains(body, "shortcuts") || articleAttr.MatchString(body) {
			t.Errorf("%s by itself is empty, or carries the shortcuts or the choices:\n%s", what, firstLines(body))
		}
	}

	// The stylesheet reaches an article through these two classes, and they are the same
	// on its own page and beside its list.
	for what, body := range map[string]string{"the pane": pane, "the page": rd.body(article)} {
		if !strings.Contains(body, `<article class="reader"`) || !strings.Contains(body, `<div class="body">`) {
			t.Errorf("%s has not got the classes the choices are applied to", what)
		}
	}
}

func TestThePagesWithoutASessionHaveNeither(t *testing.T) {
	rd, tr := readingFixture(t)
	rd.saveStyle(url.Values{"article_font": {"sans"}})
	link, err := tr.store.System().IssueSetupLink(t.Context(), tr.bob)
	if err != nil {
		t.Fatalf("IssueSetupLink() = %v", err)
	}
	rd.jar = nil

	for path, status := range map[string]int{
		"/login": http.StatusOK, "/set-password?token=" + link.Token: http.StatusOK,
		"/set-password?token=spent": http.StatusNotFound,
	} {
		rec := rd.get(path)
		doc := rec.Body.String()
		if rec.Code != status || !strings.Contains(doc, "</html>") {
			t.Errorf("GET %s = %d, want %d and a whole page:\n%s", path, rec.Code, status, firstLines(doc))
		}
		if rootTag.FindString(doc) != `<html lang="en">` || strings.Contains(doc, "shortcuts") {
			t.Errorf("%s carries a reader's choices or the shortcuts", path)
		}
	}
}
