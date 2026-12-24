package server

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/config"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// These need no database, so they hold wherever `go test ./...` runs. What is stored
// and drawn for a signed-in reader is in articlestyle_integration_test.go.

func readAsset(t *testing.T, name string) string {
	t.Helper()

	b, err := assets.ReadFile(name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return string(b)
}

// cssRule is one rule of the stylesheet, without the media query it may be in.
type cssRule struct {
	selectors []string
	body      string
}

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

func cssRules(t *testing.T) []cssRule {
	t.Helper()

	css := cssComment.ReplaceAllString(readAsset(t, "static/tome.css"), "")
	var rules []cssRule
	for _, m := range regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		r := cssRule{body: strings.Join(strings.Fields(m[2]), " ")}
		for _, s := range strings.Split(m[1], ",") {
			r.selectors = append(r.selectors, strings.Join(strings.Fields(s), " "))
		}
		rules = append(rules, r)
	}
	if len(rules) < 100 {
		t.Fatalf("found %d rules in the stylesheet, which cannot be all of them", len(rules))
	}
	return rules
}

// The three choices reach article text and nothing else. Asserted from both ends: an
// attribute may only set a property of the reader's, and only the reader's own rules
// may read one. The sample on the settings page needs no rule of its own, because it
// carries the article's classes.
func TestTheArticleChoicesReachOnlyArticleText(t *testing.T) {
	readers := map[string][]string{
		"--reader-font":    {".reader h1", ".reader .body"},
		"--reader-width":   {".reader"},
		"--reader-leading": {".reader .body"},
	}
	attribute := regexp.MustCompile(`^:root\[data-(article-font|line-width|line-spacing)="([a-z]+)"\]$`)
	property := map[string]string{
		"article-font": "--reader-font", "line-width": "--reader-width", "line-spacing": "--reader-leading",
	}

	steps := make(map[string]string)
	got := make(map[string][]string)
	for _, rule := range cssRules(t) {
		for _, selector := range rule.selectors {
			for name := range readers {
				if strings.Contains(rule.body, "var("+name) {
					got[name] = append(got[name], selector)
				}
			}
			if !regexp.MustCompile(`data-(article|line)-`).MatchString(selector) {
				continue
			}
			m := attribute.FindStringSubmatch(selector)
			if m == nil {
				t.Errorf("%s styles something directly; a choice may only set a property on the root", selector)
				continue
			}
			name, value, _ := strings.Cut(strings.TrimSuffix(rule.body, ";"), ": ")
			if name != property[m[1]] || strings.Contains(value, ";") {
				t.Errorf("%s sets %q, want %s and nothing else", selector, rule.body, property[m[1]])
			}
			steps[m[1]+" "+m[2]] = value
		}
	}
	for name, want := range readers {
		if !slices.Equal(got[name], want) {
			t.Errorf("%s is read by %q, want only %q", name, got[name], want)
		}
	}

	// Every step there is has a value, except the defaults, which have no attribute.
	want := map[string]string{
		"article-font " + store.ArticleFontSerif:   `ui-serif, Georgia, "Times New Roman", serif`,
		"article-font " + store.ArticleFontSans:    "ui-sans-serif, system-ui, sans-serif",
		"line-width " + store.LineWidthNarrower:    "0.85",
		"line-width " + store.LineWidthWider:       "1.2",
		"line-spacing " + store.LineSpacingTighter: "1.5",
		"line-spacing " + store.LineSpacingLooser:  "1.85",
	}
	for step, value := range want {
		if steps[step] != value {
			t.Errorf("%s is %q, want %q", step, steps[step], value)
		}
	}
	offered := len(store.ArticleFonts()) + len(store.LineWidths()) + len(store.LineSpacings()) - 3
	if len(steps) != len(want) || offered != len(want) {
		t.Errorf("the stylesheet maps %d steps and the store offers %d, want %d", len(steps), offered, len(want))
	}
}

// Somebody who has chosen nothing sees what they always saw: the properties resolve to
// the values that were written into the reader's rules before there was a choice.
func TestTheArticleDefaultsAreWhatTheyWere(t *testing.T) {
	css := cssComment.ReplaceAllString(readAsset(t, "static/tome.css"), "")

	for _, want := range []string{
		"--reader-font: var(--font-body);",
		"--reader-width: 1;",
		"--reader-leading: 1.65;",
		// Used well beyond articles, and so not the choices' to change.
		`--font-body: "Literata", ui-serif, Georgia, "Times New Roman", serif;`,
		"--measure: calc(34rem * var(--layout));",
		// Still through --layout, so the text size does not move the column. A maximum,
		// so no step can be wider than the room there is.
		"max-width: calc(44rem * var(--reader-width) * var(--layout));",
	} {
		if strings.Count(css, want) != 1 {
			t.Errorf("%q is in the stylesheet %d times, want once", want, strings.Count(css, want))
		}
	}
	for _, once := range []string{"--font-body:", "--measure:"} {
		if n := strings.Count(css, once); n != 1 {
			t.Errorf("%s is declared %d times, want once", once, n)
		}
	}

	// The spacing is for prose: headings, code and tables keep the line height they had.
	keeps := make(map[string]string)
	for _, rule := range cssRules(t) {
		for _, selector := range rule.selectors {
			if m := regexp.MustCompile(`(?:^| )line-height: ([^;]+)`).FindStringSubmatch(rule.body); m != nil {
				keeps[selector] = m[1]
			}
		}
	}
	for selector, want := range map[string]string{
		".reader h1": "1.2", "h2": "1.35",
		".reader .body h3": "1.65", ".reader .body h4": "1.65", ".reader .body h5": "1.65", ".reader .body h6": "1.65",
		".reader .body pre": "1.65", ".reader .body table": "1.65",
	} {
		if keeps[selector] != want {
			t.Errorf("%s has line height %q, want %s of its own", selector, keeps[selector], want)
		}
	}
	// And code keeps its font, which it names for itself.
	if !slices.ContainsFunc(cssRules(t), func(r cssRule) bool {
		return slices.Contains(r.selectors, "code") && strings.Contains(r.body, "font-family: var(--font-mono);")
	}) {
		t.Error("code no longer names the monospace font, so it would follow the article's")
	}
}

// base.html is shared with two pages that have data of their own. A field it reads and
// they lack is an execution error, which is a sign-in page nobody can sign in at.
func TestThePagesWithoutAReaderRender(t *testing.T) {
	u, err := newUI()
	if err != nil {
		t.Fatalf("newUI() = %v", err)
	}
	s := New(&config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Deps{})

	for _, c := range []struct {
		page string
		data any
	}{
		{"login", s.loginPage(loginPage{})},
		{"login", s.loginPage(loginPage{NoPassword: true, Error: "No."})},
		{"setpassword", setPasswordPage{}},
		{"setpassword", setPasswordPage{Usable: true, Token: "t", Username: "jane"}},
	} {
		var buf bytes.Buffer
		if err := u.pages[c.page].ExecuteTemplate(&buf, "base", c.data); err != nil {
			t.Errorf("rendering %s: %v", c.page, err)
			continue
		}
		doc := buf.String()
		if !strings.Contains(doc, `<html lang="en">`) || !strings.Contains(doc, "</html>") {
			t.Errorf("%s is not a whole document with a plain root element:\n%s", c.page, doc)
		}
		if strings.Contains(doc, "shortcuts") {
			t.Errorf("%s carries the keyboard shortcuts:\n%s", c.page, doc)
		}
	}
}

// The panel says what the script does. Both lists are read from the source, so a key
// added to one of them and not to the other fails here.
func TestThePanelListsTheKeysTheScriptHandles(t *testing.T) {
	js := readAsset(t, "static/tome.js")
	_, handler, found := strings.Cut(js, `document.addEventListener("keydown"`)
	handler, _, closed := strings.Cut(handler, "\n  });")
	if !found || !closed {
		t.Fatal("tome.js has no keydown handler where this expects one")
	}
	if strings.Count(js, `"keydown"`) != 1 {
		t.Error("tome.js listens for keys in more than one place, and this reads only one")
	}

	names := map[string]string{"ArrowDown": "↓", "ArrowUp": "↑", "Escape": "Esc"}
	handled := make(map[string]bool)
	for _, m := range regexp.MustCompile(`case "([^"]+)":`).FindAllStringSubmatch(handler, -1) {
		if name, ok := names[m[1]]; ok {
			handled[name] = true
		} else {
			handled[m[1]] = true
		}
	}
	// The second key of each g pair, with where it goes.
	table := regexp.MustCompile(`(?s)destinations = \{(.*?)\}`).FindStringSubmatch(handler)
	if table == nil {
		t.Fatal("the handler has no table of destinations")
	}
	goes := make(map[string]bool)
	for _, m := range regexp.MustCompile(`(\w): "`).FindAllStringSubmatch(table[1], -1) {
		goes[m[1]] = true
	}
	if len(handled) < 15 || len(goes) < 5 {
		t.Fatalf("read %d keys and %d destinations from the handler, which cannot be all of them", len(handled), len(goes))
	}

	_, panel, found := strings.Cut(readAsset(t, "templates/base.html"), `{{define "shortcuts"}}`)
	if !found {
		t.Fatal("base.html does not define the shortcuts")
	}
	pair := regexp.MustCompile(`<kbd>g</kbd> then <kbd>(.)</kbd>`)
	listedPairs := make(map[string]bool)
	for _, m := range pair.FindAllStringSubmatch(panel, -1) {
		listedPairs[m[1]] = true
	}
	listed := make(map[string]bool)
	for _, m := range regexp.MustCompile(`<kbd>([^<]+)</kbd>`).FindAllStringSubmatch(pair.ReplaceAllString(panel, "<kbd>g</kbd>"), -1) {
		listed[m[1]] = true
	}

	for _, c := range []struct {
		what            string
		handled, listed map[string]bool
	}{{"key", handled, listed}, {"key after g", goes, listedPairs}} {
		for k := range c.handled {
			if !c.listed[k] {
				t.Errorf("tome.js handles the %s %q and the panel does not list it", c.what, k)
			}
		}
		for k := range c.listed {
			if !c.handled[k] {
				t.Errorf("the panel lists the %s %q and tome.js does not handle it", c.what, k)
			}
		}
	}
}

// The policy is what keeps all of this to attributes and markup. Written out whole, so
// that widening it for a preference or a panel cannot pass unnoticed.
func TestTheContentSecurityPolicyIsUnchanged(t *testing.T) {
	u, err := newUI()
	if err != nil {
		t.Fatalf("newUI() = %v", err)
	}
	s := New(&config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Deps{})
	s.ui = u
	rec := httptest.NewRecorder()
	s.render(rec, http.StatusOK, "login", s.loginPage(loginPage{}))

	const want = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
		"font-src 'self'; connect-src 'self'; manifest-src 'self'; form-action 'self'; " +
		"base-uri 'none'; frame-ancestors 'none'"
	if got := rec.Header().Get("Content-Security-Policy"); got != want {
		t.Errorf("Content-Security-Policy =\n  %s\nwant\n  %s", got, want)
	}
	for _, name := range pageNames {
		if m := regexp.MustCompile(`(?i)<style|\sstyle=|\son[a-z]+="|<script[^>]*>[^<]`).
			FindString(readAsset(t, "templates/"+name+".html") + readAsset(t, "templates/base.html")); m != "" {
			t.Errorf("%s.html or base.html has an inline script or style: %s", name, m)
		}
	}
}
