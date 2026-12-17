package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/runlevel-six/tomekeeper/internal/auth"
	"github.com/runlevel-six/tomekeeper/internal/config"
	"github.com/runlevel-six/tomekeeper/internal/dbtest"
	"github.com/runlevel-six/tomekeeper/internal/oidclogin"
	"github.com/runlevel-six/tomekeeper/internal/oidclogin/oidctest"
	"github.com/runlevel-six/tomekeeper/internal/server"
	"github.com/runlevel-six/tomekeeper/internal/session"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// These require a live PostgreSQL and skip without TOME_TEST_DATABASE_URL. The
// provider is a stub on an httptest server; see internal/oidclogin/oidctest.

const ssoCallback = "http://tome.test/oidc/callback"

type ssoFixture struct {
	h        http.Handler
	sessions *session.Cookie
	store    *store.Store
	userID   store.UserID
	provider *oidctest.Provider
	client   *oidclogin.Client
}

// newSSOFixture is signedInServer with single sign-on configured against a stub
// provider. issuer overrides the provider's URL, to point at one that is down.
func newSSOFixture(t *testing.T, issuer string) ssoFixture {
	t.Helper()

	_, s, userID := dbtest.SetupWithUser(t)
	p := auth.DefaultParams()
	p.Memory, p.Iterations = 8*1024, 1
	hash, err := auth.HashWith(p, testPassword)
	if err != nil {
		t.Fatalf("HashWith() = %v", err)
	}
	if err := s.System().SetPassword(t.Context(), userID, hash, auth.FeverAPIKey("tome", testPassword)); err != nil {
		t.Fatalf("SetPassword() = %v", err)
	}

	provider := oidctest.New(t)
	if issuer == "" {
		issuer = provider.Issuer()
	}
	cfg := testConfig()
	cfg.OIDC = config.OIDC{
		Issuer: issuer, ClientID: provider.ClientID, ClientSecret: provider.ClientSecret,
		RedirectURL: ssoCallback, Label: "Sign in with Stub",
	}

	secret := []byte("a test session secret")
	sessions, err := session.NewCookie(secret, session.DefaultTTL, true)
	if err != nil {
		t.Fatalf("NewCookie() = %v", err)
	}
	client, err := oidclogin.New(oidclogin.Config{
		Issuer: issuer, ClientID: provider.ClientID, ClientSecret: provider.ClientSecret,
		RedirectURL: ssoCallback, SessionKey: secret, Secure: true,
	})
	if err != nil {
		t.Fatalf("oidclogin.New() = %v", err)
	}

	srv := server.New(cfg, discardLogger(), server.Deps{Store: s, Sessions: sessions, OIDC: client})
	return ssoFixture{h: srv.Handler(), sessions: sessions, store: s, userID: userID, provider: provider, client: client}
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name && c.Value != "" {
			return c
		}
	}
	return nil
}

func flowCleared(rec *httptest.ResponseRecorder) bool {
	for _, c := range rec.Result().Cookies() {
		if c.Name == oidclogin.CookieName && c.Value == "" && c.MaxAge < 0 {
			return true
		}
	}
	return false
}

func (f ssoFixture) serve(t *testing.T, method, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

// sessionFor issues a session cookie for the user at their current epoch.
func (f ssoFixture) sessionFor(t *testing.T, id store.UserID) *http.Cookie {
	t.Helper()
	account, err := f.store.System().SessionUser(t.Context(), id)
	if err != nil {
		t.Fatalf("SessionUser() = %v", err)
	}
	rec := httptest.NewRecorder()
	if err := f.sessions.Issue(rec, session.Identity{UserID: id, Epoch: account.SessionEpoch}); err != nil {
		t.Fatalf("Issue() = %v", err)
	}
	return cookieNamed(rec, session.CookieName)
}

// begin starts a flow at path and returns the flow cookie and provider URL.
func (f ssoFixture) begin(t *testing.T, method, path string, cookies ...*http.Cookie) (*http.Cookie, string) {
	t.Helper()
	rec := f.serve(t, method, path, cookies...)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("%s %s = %d, want 303\n%s", method, path, rec.Code, rec.Body.String())
	}
	flow := cookieNamed(rec, oidclogin.CookieName)
	if flow == nil {
		t.Fatalf("%s %s set no flow cookie", method, path)
	}
	return flow, rec.Header().Get("Location")
}

// callback presents a provider redirect and checks the flow cookie is cleared.
func (f ssoFixture) callback(t *testing.T, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	rec := f.serve(t, http.MethodGet, target, cookies...)
	if !flowCleared(rec) {
		t.Errorf("GET /oidc/callback = %d without clearing the flow cookie", rec.Code)
	}
	return rec
}

func (f ssoFixture) userCount(t *testing.T) int {
	t.Helper()
	accounts, err := f.store.System().ListAccounts(t.Context())
	if err != nil {
		t.Fatalf("ListAccounts() = %v", err)
	}
	return len(accounts)
}

func (f ssoFixture) badPasswordMessage(t *testing.T) string {
	t.Helper()
	msg := errorMessage(t, postLogin(t, f.h, "tome", "wrong").Body.String())
	if msg == "" {
		t.Fatal("a bad password showed no message")
	}
	return msg
}

func TestNoOIDCConfigurationChangesNothing(t *testing.T) {
	h, _ := signedInServer(t, true)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "/login/oidc") {
		t.Errorf("GET /login = %d, and shows an SSO button: %v", rec.Code, strings.Contains(rec.Body.String(), "/login/oidc"))
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self';") {
		t.Errorf("without SSO, form-action should be this origin alone: %q", csp)
	}
	for _, path := range []string{"/login/oidc", "/oidc/callback?code=x&state=y"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}

	// Settings has no single sign-on section, and its routes do not exist.
	signedIn := cookieNamed(postLogin(t, h, "tome", testPassword), session.CookieName)
	if signedIn == nil {
		t.Fatal("password sign-in issued no session")
	}
	for _, path := range []string{"/settings/sso/link", "/settings/sso/unlink"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, nil)
		req.AddCookie(signedIn)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/settings", nil)
	req.AddCookie(signedIn)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /settings = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "/settings/sso/") {
		t.Error("Settings offers single sign-on without it being configured")
	}
}

func TestALinkedIdentitySignsInAsTheExistingAccount(t *testing.T) {
	f := newSSOFixture(t, "")
	ctx := t.Context()

	if _, _, err := f.store.UpsertFeed(ctx, f.userID, store.FeedParams{
		FeedURL: "https://example.com/feed.xml", Title: "A feed kept through linking",
	}); err != nil {
		t.Fatalf("UpsertFeed() = %v", err)
	}
	if err := f.store.System().LinkIdentity(ctx, f.userID, f.provider.Issuer(), "alice"); err != nil {
		t.Fatalf("LinkIdentity() = %v", err)
	}

	login := f.serve(t, http.MethodGet, "/login")
	if !strings.Contains(login.Body.String(), "Sign in with Stub") {
		t.Error("the sign-in page shows no SSO button")
	}
	// The button is a form whose answer redirects to the provider: the policy
	// must let a form go there, or the browser silently stays put.
	iss, err := url.Parse(f.provider.Issuer())
	if err != nil {
		t.Fatal(err)
	}
	if csp, want := login.Header().Get("Content-Security-Policy"), "form-action 'self' "+iss.Scheme+"://"+iss.Host+";"; !strings.Contains(csp, want) {
		t.Errorf("Content-Security-Policy = %q, want it to contain %q", csp, want)
	}

	flow, authURL := f.begin(t, http.MethodGet, "/login/oidc")
	if !flow.HttpOnly || flow.SameSite != http.SameSiteLaxMode || !flow.Secure {
		t.Errorf("flow cookie HttpOnly=%v SameSite=%v Secure=%v", flow.HttpOnly, flow.SameSite, flow.Secure)
	}
	if !strings.HasPrefix(authURL, f.provider.Issuer()+"/authorize?") {
		t.Fatalf("GET /login/oidc redirected to %q", authURL)
	}

	rec := f.callback(t, f.provider.Authorize(t, authURL, "alice", oidctest.Tamper{}), flow)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("callback = %d to %q, want 303 to /\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	sess := cookieNamed(rec, session.CookieName)
	if sess == nil {
		t.Fatal("callback issued no session")
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	req.AddCookie(sess)
	if id, ok := f.sessions.Identify(req); !ok || id.UserID != f.userID {
		t.Fatalf("session identifies %+v, %v; want user %d", id, ok, f.userID)
	}

	feeds := f.serve(t, http.MethodGet, "/feeds", sess)
	if feeds.Code != http.StatusOK || !strings.Contains(feeds.Body.String(), "A feed kept through linking") {
		t.Errorf("GET /feeds with the SSO session = %d, without the existing feed", feeds.Code)
	}

	ids, err := f.store.System().Identities(ctx, f.userID)
	if err != nil || len(ids) != 1 || ids[0].LastUsedAt == nil {
		t.Errorf("last_used_at not recorded: %+v, %v", ids, err)
	}
}

func TestAnUnlinkedIdentityIsRefusedLikeABadPassword(t *testing.T) {
	f := newSSOFixture(t, "")
	want := f.badPasswordMessage(t)
	before := f.userCount(t)

	flow, authURL := f.begin(t, http.MethodGet, "/login/oidc")
	// The stub's tokens carry preferred_username "tome", the seeded account's
	// name: it must not be matched on.
	rec := f.callback(t, f.provider.Authorize(t, authURL, "stranger", oidctest.Tamper{}), flow)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("callback = %d, want 401", rec.Code)
	}
	if got := errorMessage(t, rec.Body.String()); got != want {
		t.Errorf("message = %q, want the bad-password message %q", got, want)
	}
	if cookieNamed(rec, session.CookieName) != nil {
		t.Error("an unlinked identity got a session")
	}
	if after := f.userCount(t); after != before {
		t.Errorf("%d accounts after, %d before: one was created", after, before)
	}
}

func TestBrokenFlowsAreRefused(t *testing.T) {
	cases := []struct {
		name   string
		tamper oidctest.Tamper
		edit   func(f ssoFixture, cb string, flow *http.Cookie) (string, *http.Cookie)
	}{
		{name: "wrong state", edit: func(_ ssoFixture, cb string, flow *http.Cookie) (string, *http.Cookie) {
			return strings.Replace(cb, "state=", "state=x", 1), flow
		}},
		{name: "missing flow cookie", edit: func(_ ssoFixture, cb string, _ *http.Cookie) (string, *http.Cookie) {
			return cb, nil
		}},
		{name: "expired flow cookie", edit: func(f ssoFixture, cb string, flow *http.Cookie) (string, *http.Cookie) {
			f.client.SetClock(func() time.Time { return time.Now().Add(oidclogin.FlowTTL + time.Minute) })
			return cb, flow
		}},
		{name: "wrong nonce", tamper: oidctest.Tamper{Nonce: "another"}},
		{name: "wrong audience", tamper: oidctest.Tamper{Audience: "not-tome"}},
		{name: "bad signature", tamper: oidctest.Tamper{BadSignature: true}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSSOFixture(t, "")
			if err := f.store.System().LinkIdentity(t.Context(), f.userID, f.provider.Issuer(), "alice"); err != nil {
				t.Fatalf("LinkIdentity() = %v", err)
			}
			want := f.badPasswordMessage(t)

			flow, authURL := f.begin(t, http.MethodGet, "/login/oidc")
			cb := f.provider.Authorize(t, authURL, "alice", tc.tamper)
			if tc.edit != nil {
				cb, flow = tc.edit(f, cb, flow)
			}
			rec := f.callback(t, cb, flow)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("callback = %d, want 401", rec.Code)
			}
			if cookieNamed(rec, session.CookieName) != nil {
				t.Error("a broken flow got a session")
			}
			if got := errorMessage(t, rec.Body.String()); got != want {
				t.Errorf("message = %q, want %q", got, want)
			}
		})
	}
}

// link runs a whole link flow from Settings as user, approving it as subject,
// and returns the callback's response.
func (f ssoFixture) link(t *testing.T, user store.UserID, subject string) *httptest.ResponseRecorder {
	t.Helper()
	sess := f.sessionFor(t, user)
	flow, authURL := f.begin(t, http.MethodPost, "/settings/sso/link", sess)
	return f.callback(t, f.provider.Authorize(t, authURL, subject, oidctest.Tamper{}), flow, sess)
}

func wantSettingsRedirect(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if want := "/settings?sso=" + code; rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Errorf("callback = %d to %q, want 303 to %s\n%s", rec.Code, rec.Header().Get("Location"), want, rec.Body.String())
	}
}

func TestLinkingFromSettingsAttachesTheIdentity(t *testing.T) {
	f := newSSOFixture(t, "")
	ctx := t.Context()

	sess := f.sessionFor(t, f.userID)
	page := f.serve(t, http.MethodGet, "/settings", sess)
	if !strings.Contains(page.Body.String(), `action="/settings/sso/link"`) {
		t.Error("Settings offers no link control")
	}

	wantSettingsRedirect(t, f.link(t, f.userID, "alice"), "linked")
	account, err := f.store.System().IdentityAccount(ctx, f.provider.Issuer(), "alice")
	if err != nil || account.ID != f.userID {
		t.Fatalf("IdentityAccount() = %d, %v; want user %d", account.ID, err, f.userID)
	}

	page = f.serve(t, http.MethodGet, "/settings?sso=linked", sess)
	body := page.Body.String()
	if !strings.Contains(body, "Single sign-on is linked to this account.") ||
		!strings.Contains(body, `action="/settings/sso/unlink"`) {
		t.Error("Settings does not show the link and an unlink control")
	}
}

func TestLinkingAnIdentityLinkedElsewhereIsRefused(t *testing.T) {
	f := newSSOFixture(t, "")
	ctx := t.Context()

	other, err := f.store.System().CreateUser(ctx, "other", store.RoleReader)
	if err != nil {
		t.Fatalf("CreateUser() = %v", err)
	}
	if err := f.store.System().LinkIdentity(ctx, other, f.provider.Issuer(), "alice"); err != nil {
		t.Fatalf("LinkIdentity() = %v", err)
	}

	wantSettingsRedirect(t, f.link(t, f.userID, "alice"), "taken")
	account, err := f.store.System().IdentityAccount(ctx, f.provider.Issuer(), "alice")
	if err != nil || account.ID != other {
		t.Errorf("the identity moved: now user %d, %v; want %d", account.ID, err, other)
	}
}

func TestALinkFlowWhoseSessionsWereRevokedIsRefused(t *testing.T) {
	f := newSSOFixture(t, "")
	ctx := t.Context()

	sess := f.sessionFor(t, f.userID)
	flow, authURL := f.begin(t, http.MethodPost, "/settings/sso/link", sess)
	if _, err := f.store.System().BumpSessionEpoch(ctx, f.userID); err != nil {
		t.Fatalf("BumpSessionEpoch() = %v", err)
	}
	rec := f.callback(t, f.provider.Authorize(t, authURL, "alice", oidctest.Tamper{}), flow)

	wantSettingsRedirect(t, rec, "stale")
	if ids, err := f.store.System().Identities(ctx, f.userID); err != nil || len(ids) != 0 {
		t.Errorf("Identities() = %+v, %v; want none", ids, err)
	}
}

func TestUnlinkingStopsSingleSignOn(t *testing.T) {
	f := newSSOFixture(t, "")
	ctx := t.Context()
	if err := f.store.System().LinkIdentity(ctx, f.userID, f.provider.Issuer(), "alice"); err != nil {
		t.Fatalf("LinkIdentity() = %v", err)
	}

	rec := f.serve(t, http.MethodPost, "/settings/sso/unlink", f.sessionFor(t, f.userID))
	wantSettingsRedirect(t, rec, "unlinked")
	if ids, err := f.store.System().Identities(ctx, f.userID); err != nil || len(ids) != 0 {
		t.Fatalf("Identities() after unlinking = %+v, %v", ids, err)
	}

	flow, authURL := f.begin(t, http.MethodGet, "/login/oidc")
	rec = f.callback(t, f.provider.Authorize(t, authURL, "alice", oidctest.Tamper{}), flow)
	if rec.Code != http.StatusUnauthorized || cookieNamed(rec, session.CookieName) != nil {
		t.Errorf("SSO after unlinking = %d, session %v; want 401 and none", rec.Code, cookieNamed(rec, session.CookieName) != nil)
	}
}

// An issuer that is down: the server is built, the button is shown, pressing it
// says so, and the password still signs in.
func TestAnUnreachableIssuerLeavesPasswordSignInWorking(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	issuer := down.URL
	down.Close()

	f := newSSOFixture(t, issuer)

	rec := f.serve(t, http.MethodGet, "/login/oidc")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /login/oidc = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `action="/login"`) {
		t.Error("the password form is gone when the provider is down")
	}
	if cookieNamed(rec, oidclogin.CookieName) != nil {
		t.Error("a flow cookie was set for a flow that never started")
	}

	login := postLogin(t, f.h, "tome", testPassword)
	if login.Code != http.StatusSeeOther || cookieNamed(login, session.CookieName) == nil {
		t.Errorf("password sign-in with the provider down = %d", login.Code)
	}
}
