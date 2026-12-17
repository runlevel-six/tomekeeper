package oidclogin_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/runlevel-six/tomekeeper/internal/oidclogin"
	"github.com/runlevel-six/tomekeeper/internal/oidclogin/oidctest"
)

const redirect = "https://tome.example/oidc/callback"

func newClient(t *testing.T, p *oidctest.Provider, secure bool) *oidclogin.Client {
	t.Helper()
	c, err := oidclogin.New(oidclogin.Config{
		Issuer: p.Issuer(), ClientID: p.ClientID, ClientSecret: p.ClientSecret,
		RedirectURL: redirect, SessionKey: []byte("a session key for tests"), Secure: secure,
	})
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	return c
}

// start begins a flow and returns the flow cookie and the authorization URL.
func start(t *testing.T, c *oidclogin.Client, flow oidclogin.Flow) (*http.Cookie, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	authURL, err := c.Start(t.Context(), rec, flow)
	if err != nil {
		t.Fatalf("Start() = %v", err)
	}
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == oidclogin.CookieName {
			return ck, authURL
		}
	}
	t.Fatal("Start() set no flow cookie")
	return nil, ""
}

// finish presents callbackURL with cookie (if any) and checks the cookie is cleared.
func finish(t *testing.T, c *oidclogin.Client, callbackURL string, cookie *http.Cookie) (oidclogin.Result, error) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, callbackURL, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	res, err := c.Finish(t.Context(), rec, req)
	cleared := false
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == oidclogin.CookieName && ck.MaxAge < 0 && ck.Value == "" {
			cleared = true
		}
	}
	if !cleared {
		t.Error("Finish() did not clear the flow cookie")
	}
	return res, err
}

func TestASuccessfulFlowYieldsIssuerAndSubject(t *testing.T) {
	p := oidctest.New(t)
	c := newClient(t, p, true)

	cookie, authURL := start(t, c, oidclogin.Flow{Intent: oidclogin.IntentLink, UserID: 7, Epoch: 3})
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || !cookie.Secure {
		t.Errorf("flow cookie HttpOnly=%v SameSite=%v Secure=%v; want true, Lax, true",
			cookie.HttpOnly, cookie.SameSite, cookie.Secure)
	}
	if cookie.MaxAge != int(oidclogin.FlowTTL.Seconds()) {
		t.Errorf("flow cookie MaxAge = %d", cookie.MaxAge)
	}
	if strings.Contains(cookie.Value, "7") && strings.Contains(cookie.Value, "link") {
		t.Error("the flow cookie looks readable")
	}

	res, err := finish(t, c, p.Authorize(t, authURL, "alice", oidctest.Tamper{}), cookie)
	if err != nil {
		t.Fatalf("Finish() = %v", err)
	}
	want := oidclogin.Result{Issuer: p.Issuer(), Subject: "alice",
		Flow: oidclogin.Flow{Intent: oidclogin.IntentLink, UserID: 7, Epoch: 3}}
	if res != want {
		t.Errorf("Finish() = %+v, want %+v", res, want)
	}
}

func TestTheFlowCookieHonorsCookieSecure(t *testing.T) {
	p := oidctest.New(t)
	cookie, _ := start(t, newClient(t, p, false), oidclogin.Flow{Intent: oidclogin.IntentLogin})
	if cookie.Secure {
		t.Error("flow cookie is Secure with TOME_COOKIE_SECURE off")
	}
}

func TestRefusals(t *testing.T) {
	p := oidctest.New(t)

	tests := []struct {
		name string
		// mutate returns the callback URL and cookie to present.
		mutate func(t *testing.T, c *oidclogin.Client, cookie *http.Cookie, authURL string) (string, *http.Cookie)
		want   error
	}{
		{
			name: "wrong state",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				u, _ := url.Parse(p.Authorize(t, authURL, "alice", oidctest.Tamper{}))
				q := u.Query()
				q.Set("state", "not-the-state")
				u.RawQuery = q.Encode()
				return u.String(), ck
			},
			want: oidclogin.ErrStateMismatch,
		},
		{
			name: "missing flow cookie",
			mutate: func(t *testing.T, _ *oidclogin.Client, _ *http.Cookie, authURL string) (string, *http.Cookie) {
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{}), nil
			},
			want: oidclogin.ErrNoFlow,
		},
		{
			name: "tampered flow cookie",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				bad := *ck
				bad.Value = "A" + ck.Value[1:]
				if bad.Value == ck.Value {
					bad.Value = "B" + ck.Value[1:]
				}
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{}), &bad
			},
			want: oidclogin.ErrNoFlow,
		},
		{
			name: "expired flow cookie",
			mutate: func(t *testing.T, c *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				c.SetClock(func() time.Time { return time.Now().Add(oidclogin.FlowTTL + time.Second) })
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{}), ck
			},
			want: oidclogin.ErrFlowExpired,
		},
		{
			name: "wrong nonce",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{Nonce: "replayed"}), ck
			},
			want: oidclogin.ErrNonceMismatch,
		},
		{
			name: "wrong audience",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{Audience: "someone-else"}), ck
			},
		},
		{
			name: "bad signature",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{BadSignature: true}), ck
			},
		},
		{
			name: "wrong issuer",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{Issuer: "https://evil.example"}), ck
			},
		},
		{
			name: "expired ID token",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				return p.Authorize(t, authURL, "alice", oidctest.Tamper{Expired: true}), ck
			},
		},
		{
			name: "provider error",
			mutate: func(t *testing.T, _ *oidclogin.Client, ck *http.Cookie, authURL string) (string, *http.Cookie) {
				u, _ := url.Parse(authURL)
				return redirect + "?error=access_denied&state=" + url.QueryEscape(u.Query().Get("state")), ck
			},
			want: oidclogin.ErrProvider,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newClient(t, p, true)
			cookie, authURL := start(t, c, oidclogin.Flow{Intent: oidclogin.IntentLogin})
			cb, ck := tt.mutate(t, c, cookie, authURL)
			res, err := finish(t, c, cb, ck)
			if err == nil {
				t.Fatalf("Finish() = %+v, want a refusal", res)
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("Finish() = %v, want %v", err, tt.want)
			}
		})
	}
}

// flaky fails every request while down is set.
type flaky struct{ down *bool }

func (f flaky) RoundTrip(r *http.Request) (*http.Response, error) {
	if *f.down {
		return nil, errors.New("connection refused")
	}
	return http.DefaultTransport.RoundTrip(r)
}

// A provider that is down must not make the Client fail to build, and a
// provider that comes back must be usable without a restart.
func TestDiscoveryIsLazyAndRetried(t *testing.T) {
	p := oidctest.New(t)
	down := true
	c, err := oidclogin.New(oidclogin.Config{
		Issuer: p.Issuer(), ClientID: p.ClientID, ClientSecret: p.ClientSecret,
		RedirectURL: redirect, SessionKey: []byte("k"),
		HTTPClient: &http.Client{Transport: flaky{&down}},
	})
	if err != nil {
		t.Fatalf("New() with an unreachable issuer = %v", err)
	}
	now := time.Now()
	c.SetClock(func() time.Time { return now })

	rec := httptest.NewRecorder()
	if _, err := c.Start(t.Context(), rec, oidclogin.Flow{Intent: oidclogin.IntentLogin}); err == nil {
		t.Fatal("Start() against an unreachable issuer succeeded")
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Error("a failed Start() still set a cookie")
	}

	// Back up, but within the retry window: the failure is remembered briefly.
	down = false
	if _, err := c.Start(t.Context(), httptest.NewRecorder(), oidclogin.Flow{Intent: oidclogin.IntentLogin}); err == nil {
		t.Fatal("Start() retried discovery immediately; want a short back-off")
	}

	now = now.Add(time.Minute)
	if _, err := c.Start(t.Context(), httptest.NewRecorder(), oidclogin.Flow{Intent: oidclogin.IntentLogin}); err != nil {
		t.Fatalf("Start() after the provider came back = %v", err)
	}
}
