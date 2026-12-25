package server_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/auth"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// signInBob is the other reader's browser on the same server.
func signInBob(t *testing.T, rd *reader, tr twoReadersHTTP) *reader {
	t.Helper()

	p := auth.DefaultParams()
	p.Memory, p.Iterations = 8*1024, 1
	hash, err := auth.HashWith(p, testPassword)
	if err != nil {
		t.Fatalf("HashWith() = %v", err)
	}
	if err := tr.store.System().SetPassword(t.Context(), tr.bob, hash,
		auth.FeverAPIKey("bob", testPassword)); err != nil {
		t.Fatalf("SetPassword() = %v", err)
	}
	login := postLogin(t, rd.h, "bob", testPassword)
	if login.Code != http.StatusSeeOther {
		t.Fatalf("signing Bob in = %d", login.Code)
	}
	return &reader{t: t, h: rd.h, user: tr.bob, jar: login.Result().Cookies()}
}

// onlyTag is the id of the one tag a reader has.
func onlyTag(t *testing.T, tr twoReadersHTTP, userID store.UserID, name string) string {
	t.Helper()

	tags, err := tr.store.ListTagNames(t.Context(), userID)
	if err != nil {
		t.Fatalf("ListTagNames() = %v", err)
	}
	if len(tags) != 1 || tags[0].Name != name {
		t.Fatalf("tags = %v, want just %q", tags, name)
	}
	return strconv.FormatInt(int64(tags[0].ID), 10)
}

func noTags(t *testing.T, tr twoReadersHTTP, userID store.UserID) {
	t.Helper()
	if tags, err := tr.store.ListTagNames(t.Context(), userID); err != nil || len(tags) != 0 {
		t.Errorf("tags = %v, %v, want none", tags, err)
	}
}

func TestTaggingWithoutAScript(t *testing.T) {
	rd, tr := readingFixture(t)
	path := "/articles/" + idString(tr.aliceOnly)

	// A token with everything in it that an address has to escape.
	const from = `search:a: "b" & c`
	query := "?" + url.Values{"from": {from}}.Encode()
	page := rd.body(path + query)
	action := `action="` + strings.ReplaceAll(path+"/tags"+query, "+", "&#43;") + `"`
	if !strings.Contains(page, action) {
		t.Fatalf("the form does not keep where the article was opened from, %s:\n%s", action, mainOf(t, page))
	}

	// A new one, and the same one again.
	for _, name := range []string{" Rust ", "rust"} {
		rec := rd.do(http.MethodPost, path+"/tags"+query, url.Values{"name": {name}})
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path+query {
			t.Fatalf("adding %q = %d to %q, want 303 to %q", name, rec.Code, rec.Header().Get("Location"), path+query)
		}
	}
	tag := onlyTag(t, tr, tr.alice, "Rust")
	page = rd.body(path + query)
	for _, want := range []string{`<a class="tag" href="/tags/` + tag + `">Rust</a>`, `aria-label="Remove tag Rust"`} {
		if strings.Count(page, want) != 1 {
			t.Errorf("the article has %d of %s, want 1", strings.Count(page, want), want)
		}
	}
	if strings.Contains(page, `<option value="Rust">`) {
		t.Error("the article suggests a tag it has")
	}

	// An existing one, on another article, which is where it is suggested.
	other := "/articles/" + idString(seedInCategory(t, tr, "Comics", "xkcd"))
	if !strings.Contains(rd.body(other), `<option value="Rust">`) {
		t.Error("another article does not suggest the tag")
	}
	rd.do(http.MethodPost, other+"/tags", url.Values{"name": {"RUST"}})
	onlyTag(t, tr, tr.alice, "Rust")

	// Off the first it stays; off the last it goes. Without a from there is none to keep.
	rec := rd.do(http.MethodPost, path+"/tags/"+tag+"/remove"+query, url.Values{})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path+query {
		t.Fatalf("removing = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	onlyTag(t, tr, tr.alice, "Rust")
	rec = rd.do(http.MethodPost, other+"/tags/"+tag+"/remove", url.Values{})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != other {
		t.Fatalf("removing = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	noTags(t, tr, tr.alice)
}

var tagControl = regexp.MustCompile(`(?s)^\s*<div class="article-tags" id="tags-\d+".*</div>\s*$`)

func TestTaggingInPlace(t *testing.T) {
	rd, tr := readingFixture(t)
	path := "/articles/" + idString(tr.aliceOnly)
	id := "tags-" + idString(tr.aliceOnly)

	post := func(rest string, form url.Values) string {
		t.Helper()
		rec := rd.scriptPost(http.MethodPost, path+rest+"?from=all", id, form)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !tagControl.MatchString(body) || !strings.Contains(body, `id="`+id+`"`) {
			t.Fatalf("%s = %d, want the control alone:\n%s", rest, rec.Code, body)
		}
		if strings.Contains(body, "hx-swap-oob") || strings.Contains(body, `class="body"`) {
			t.Errorf("%s redraws more than the control:\n%s", rest, body)
		}
		if !strings.Contains(body, "/tags?from=all") {
			t.Errorf("%s loses where the article was opened from:\n%s", rest, body)
		}
		return body
	}

	body := post("/tags", url.Values{"name": {"Go"}})
	tag := onlyTag(t, tr, tr.alice, "Go")
	if !strings.Contains(body, `href="/tags/`+tag+`"`) || !strings.Contains(body, `<details class="tag-add" open>`) {
		t.Errorf("the control has not the tag, or closed on a reader adding several:\n%s", body)
	}

	// Both halves of the page: the control in the pane is the same one, in the header.
	pane := rd.script(path + "?from=all&pane=1").Body.String()
	head, _, _ := strings.Cut(pane, `</header>`)
	if !strings.Contains(head, `id="`+id+`"`) || !strings.Contains(head, `hx-target="#`+id+`"`) {
		t.Errorf("the article in the pane has no tag control in its header:\n%s", head)
	}

	if body = post("/tags/"+tag+"/remove", url.Values{}); strings.Contains(body, "tag-remove") {
		t.Errorf("the tag is still there:\n%s", body)
	}
	noTags(t, tr, tr.alice)

	// Said in the control, with what was typed.
	body = post("/tags", url.Values{"name": {"  "}})
	if !strings.Contains(body, "Type a name for the tag.") || !strings.Contains(body, `role="alert"`) {
		t.Errorf("an empty name is not explained:\n%s", body)
	}
	long := strings.Repeat("x", store.MaxTagName+1)
	body = post("/tags", url.Values{"name": {long}})
	if !strings.Contains(body, "at most 100 characters") || !strings.Contains(body, `value="`+long+`"`) {
		t.Errorf("a long name is not explained, or lost:\n%s", body)
	}
	noTags(t, tr, tr.alice)
}

func TestARefusedTagNameIsExplainedOnThePage(t *testing.T) {
	rd, tr := readingFixture(t)
	path := "/articles/" + idString(tr.aliceOnly)

	for name, want := range map[string]string{
		"": "Type a name for the tag.", strings.Repeat("x", 101): "at most 100 characters", "a\x00": "could not be read",
	} {
		rec := rd.do(http.MethodPost, path+"/tags?from=all", url.Values{"name": {name}})
		body := rec.Body.String()
		if rec.Code != http.StatusBadRequest || !strings.Contains(body, want) || !strings.Contains(body, `class="reader"`) {
			t.Errorf("%q = %d, want the article saying %q:\n%s", name, rec.Code, want, body)
		}
		if !strings.Contains(body, `href="/all" rel="up"`) {
			t.Errorf("%q: the page lost the way back", name)
		}
	}
	noTags(t, tr, tr.alice)
}

func TestTaggingChangesNothingOnGet(t *testing.T) {
	rd, tr := readingFixture(t)
	path := "/articles/" + idString(tr.aliceOnly)
	if err := tr.store.AddTag(t.Context(), tr.alice, tr.aliceOnly, "keep"); err != nil {
		t.Fatal(err)
	}
	tag := onlyTag(t, tr, tr.alice, "keep")

	for _, p := range []string{path + "/tags?name=stray", path + "/tags/" + tag + "/remove"} {
		if rec := rd.get(p); rec.Code < 400 {
			t.Errorf("GET %s = %d", p, rec.Code)
		}
	}
	onlyTag(t, tr, tr.alice, "keep")

	// Nor without a session.
	rd.jar = nil
	rd.do(http.MethodPost, path+"/tags", url.Values{"name": {"stray"}})
	rd.do(http.MethodPost, path+"/tags/"+tag+"/remove", url.Values{})
	onlyTag(t, tr, tr.alice, "keep")
}

func TestTaggingBetweenReaders(t *testing.T) {
	rd, tr := readingFixture(t)
	bob := signInBob(t, rd, tr)
	alices, bobs := "/articles/"+idString(tr.aliceOnly), "/articles/"+idString(tr.bobOnly)

	// Neither can tag what they cannot see, and trying makes no tag. Nor does a bad name
	// get another answer than a good one.
	for _, c := range []struct {
		who  *reader
		path string
	}{{rd, bobs}, {bob, alices}, {rd, "/articles/999999"}, {rd, "/articles/0"}} {
		for _, name := range []string{"stray", ""} {
			for _, rec := range []int{
				c.who.do(http.MethodPost, c.path+"/tags", url.Values{"name": {name}}).Code,
				c.who.scriptPost(http.MethodPost, c.path+"/tags", "", url.Values{"name": {name}}).Code,
			} {
				if rec != http.StatusNotFound {
					t.Errorf("tagging %s with %q = %d, want 404", c.path, name, rec)
				}
			}
		}
	}
	noTags(t, tr, tr.alice)
	noTags(t, tr, tr.bob)

	bob.do(http.MethodPost, bobs+"/tags", url.Values{"name": {"bobsecret"}})
	tag := onlyTag(t, tr, tr.bob, "bobsecret")

	for _, path := range []string{alices + "/tags/" + tag + "/remove", bobs + "/tags/" + tag + "/remove",
		alices + "/tags/999999/remove", alices + "/tags/x/remove"} {
		if rec := rd.do(http.MethodPost, path, url.Values{}); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
	onlyTag(t, tr, tr.bob, "bobsecret")

	// Nor see it: in suggestions, in the filters, on a page or in a refusal.
	for _, path := range []string{alices, "/search?q=alpaca", "/search?q=alpaca&tag=" + tag, "/feeds",
		alices + "?from=tag:" + tag} {
		if strings.Contains(rd.body(path), "bobsecret") {
			t.Errorf("%s names Bob's tag to Alice", path)
		}
	}
	for _, path := range []string{"/tags/" + tag, "/tags/999999", "/list?from=tag:" + tag, "/mark-read?from=tag:" + tag} {
		if rec := rd.get(path); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "bobsecret") {
			t.Errorf("GET %s = %d, want 404 and no name:\n%s", path, rec.Code, rec.Body.String())
		}
	}
	if rec := rd.do(http.MethodPost, "/mark-read", url.Values{"from": {"tag:" + tag}}); rec.Code != http.StatusNotFound {
		t.Errorf("marking Bob's tag read = %d, want 404", rec.Code)
	}

	// Alice's own tag of that name is another tag.
	rd.do(http.MethodPost, alices+"/tags", url.Values{"name": {"bobsecret"}})
	if own := onlyTag(t, tr, tr.alice, "bobsecret"); own == tag {
		t.Error("Alice was given Bob's tag")
	}
}

func TestTheTagListNamesItsTag(t *testing.T) {
	rd, tr := readingFixture(t)
	if err := tr.store.AddTag(t.Context(), tr.alice, tr.aliceOnly, "R&D"); err != nil {
		t.Fatal(err)
	}
	tag := onlyTag(t, tr, tr.alice, "R&D")

	if body := rd.main("/tags/" + tag); !strings.Contains(body, "<h1>Tagged R&amp;D</h1>") {
		t.Errorf("the heading does not name the tag:\n%s", body)
	}
	if body := rd.body("/articles/" + idString(tr.aliceOnly) + "?from=tag:" + tag); !strings.Contains(body, "Back to Tagged R&amp;D (u)") {
		t.Error("the way back does not name the tag")
	}
}

// On the article, and nowhere else.
func TestWhereTheTagControlsAre(t *testing.T) {
	rd, tr := readingFixture(t)
	if err := tr.store.AddTag(t.Context(), tr.alice, tr.aliceOnly, "keep"); err != nil {
		t.Fatal(err)
	}
	article := "/articles/" + idString(tr.aliceOnly)

	for _, path := range []string{"/", "/all", "/tags/" + onlyTag(t, tr, tr.alice, "keep"), "/search?q=alpaca"} {
		if body := rd.body(path); strings.Contains(body, "article-tags") || strings.Contains(body, "tag-remove") {
			t.Errorf("%s has tag controls on its rows", path)
		}
	}
	for _, body := range []string{rd.body(article), rd.body(article + "?from=all"),
		rd.script(article + "?from=all&pane=1").Body.String()} {
		if strings.Count(body, `class="article-tags"`) != 1 {
			t.Errorf("the article has %d tag controls, want 1", strings.Count(body, `class="article-tags"`))
		}
		_, bar, found := strings.Cut(body, `class="reader-bar"`)
		if !found || strings.Contains(bar, "tag-remove") || strings.Contains(bar, "article-tags") {
			t.Error("the bar is missing or has tag controls")
		}
	}
}
