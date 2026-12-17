// Package oidclogin is the OpenID Connect half of signing in.
//
// It does the protocol and nothing else: start an authorization-code flow, and
// turn the callback into a verified (issuer, subject) pair. Which account that
// pair belongs to, and whether anyone may sign in as it, is the server's
// decision and the store's data — this package never sees a users row.
//
// Three choices are worth stating because each one is a decision:
//
//   - Discovery is lazy and retried. The provider is fetched the first time
//     somebody presses the button, and a failure is remembered for a few seconds
//     only. An identity provider that is down when `tome serve` starts must not
//     stop it from starting, and must never stand between anybody and the
//     password form.
//   - The flow's state lives in a sealed cookie rather than a table. State,
//     nonce, PKCE verifier and intent are AES-GCM encrypted under a key derived
//     from TOME_SESSION_KEY with its own HKDF label, so it is independent of the
//     session key and the image-URL key even though the secret is shared. The
//     cookie lasts ten minutes and every callback clears it, whatever happens.
//   - The provider's tokens are used once and dropped. Nothing here persists an
//     access, refresh or ID token: the archive needs to know who somebody is at
//     the moment they sign in, and then issues its own session.
package oidclogin

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/crypto/hkdf"
	"golang.org/x/oauth2"
)

// CookieName is the name of the short-lived flow cookie.
const CookieName = "tome_oidc"

// FlowTTL is how long somebody has between pressing the button and coming back.
const FlowTTL = 10 * time.Minute

// cookiePath scopes the flow cookie to the callback. It is set by /login/oidc
// and /settings/sso/link, but only ever needs to be sent back to /oidc/callback.
const cookiePath = "/oidc/"

// hkdfLabel is distinct from the session ("tomekeeper session v1") and
// asset-URL labels, so the derived key is independent of both.
const hkdfLabel = "tomekeeper oidc flow v1"

// discoveryRetry is how long a failed discovery is remembered before the next
// press of the button tries again.
const discoveryRetry = 5 * time.Second

// Intent says what a completed flow is for.
type Intent string

const (
	// IntentLogin signs somebody in as the account the identity is linked to.
	IntentLogin Intent = "login"
	// IntentLink attaches the identity to the account that started the flow.
	IntentLink Intent = "link"
)

// Flow is what the server wants carried through the provider and back.
type Flow struct {
	Intent Intent `json:"intent"`

	// UserID and Epoch are set for IntentLink: the account that started the
	// flow and its session_epoch at the time, re-checked on the way back.
	UserID int64 `json:"uid,omitempty"`
	Epoch  int64 `json:"epoch,omitempty"`
}

// Result is a completed, verified flow.
type Result struct {
	Issuer  string
	Subject string
	Flow    Flow
}

// Config configures a Client.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string

	// SessionKey is TOME_SESSION_KEY (or the generated one). The flow cookie's
	// key is derived from it.
	SessionKey []byte

	// Secure sets the flow cookie's Secure attribute, like TOME_COOKIE_SECURE
	// does for the session cookie.
	Secure bool

	// HTTPClient talks to the provider. Nil uses a client with a timeout.
	HTTPClient *http.Client
}

// Client runs OpenID Connect flows against one provider.
type Client struct {
	cfg  Config
	aead cipher.AEAD
	http *http.Client
	now  func() time.Time

	mu         sync.Mutex
	provider   *oidc.Provider
	failedAt   time.Time
	failedWith error
}

// New returns a Client. It makes no network requests.
func New(cfg Config) (*Client, error) {
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.RedirectURL == "" {
		return nil, errors.New("oidc: issuer, client id and redirect URL are required")
	}
	if len(cfg.SessionKey) == 0 {
		return nil, errors.New("oidc: the session key must not be empty")
	}

	key := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, cfg.SessionKey, nil, []byte(hkdfLabel)), key); err != nil {
		return nil, fmt.Errorf("oidc: deriving the flow key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("oidc: creating the flow cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("oidc: creating the flow AEAD: %w", err)
	}

	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{cfg: cfg, aead: aead, http: hc, now: time.Now}, nil
}

// Issuer is the configured issuer URL.
func (c *Client) Issuer() string { return c.cfg.Issuer }

// SetClock replaces the clock, for tests of expiry.
func (c *Client) SetClock(now func() time.Time) { c.now = now }

// discover returns the provider, fetching its discovery document if it has not
// been fetched yet. Success is kept for the life of the process; failure for
// discoveryRetry only.
func (c *Client) discover(ctx context.Context) (*oidc.Provider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.provider != nil {
		return c.provider, nil
	}
	if c.failedWith != nil && c.now().Sub(c.failedAt) < discoveryRetry {
		return nil, c.failedWith
	}

	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, c.http), 10*time.Second)
	defer cancel()
	p, err := oidc.NewProvider(ctx, c.cfg.Issuer)
	if err != nil {
		c.failedAt, c.failedWith = c.now(), fmt.Errorf("oidc: discovering %s: %w", c.cfg.Issuer, err)
		return nil, c.failedWith
	}
	c.provider, c.failedWith = p, nil
	return p, nil
}

func (c *Client) oauth2Config(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     c.cfg.ClientID,
		ClientSecret: c.cfg.ClientSecret,
		RedirectURL:  c.cfg.RedirectURL,
		Endpoint:     p.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID},
	}
}

// sealed is the flow cookie's plaintext.
type sealed struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Expires  int64  `json:"e"`
	Flow     Flow   `json:"f"`
}

// Start begins a flow: it sets the flow cookie and returns the provider URL to
// redirect the browser to.
func (c *Client) Start(ctx context.Context, w http.ResponseWriter, flow Flow) (string, error) {
	p, err := c.discover(ctx)
	if err != nil {
		return "", err
	}

	s := sealed{
		State:    randomToken(),
		Nonce:    randomToken(),
		Verifier: oauth2.GenerateVerifier(),
		Expires:  c.now().Add(FlowTTL).Unix(),
		Flow:     flow,
	}
	value, err := c.seal(s)
	if err != nil {
		return "", err
	}

	// G124 wants a literal Secure: true; it is configured here on purpose, as it
	// is for the session cookie.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure is configurable by design
		Name:     CookieName,
		Value:    value,
		Path:     cookiePath,
		MaxAge:   int(FlowTTL.Seconds()),
		Expires:  c.now().Add(FlowTTL),
		HttpOnly: true,
		Secure:   c.cfg.Secure,
		// Lax, not Strict: the callback is a top-level navigation *from the
		// provider*, which is cross-site, and Strict would withhold the cookie on
		// exactly the request that needs it.
		SameSite: http.SameSiteLaxMode,
	})

	return c.oauth2Config(p).AuthCodeURL(s.State,
		oidc.Nonce(s.Nonce),
		oauth2.S256ChallengeOption(s.Verifier),
	), nil
}

// Clear removes the flow cookie.
func (c *Client) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure is configurable by design
		Name:     CookieName,
		Value:    "",
		Path:     cookiePath,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   c.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// Errors Finish returns. The server logs them; the browser is told none of them.
var (
	ErrNoFlow        = errors.New("oidc: no usable flow cookie")
	ErrFlowExpired   = errors.New("oidc: the flow cookie has expired")
	ErrStateMismatch = errors.New("oidc: state does not match")
	ErrProvider      = errors.New("oidc: the provider returned an error")
	ErrNonceMismatch = errors.New("oidc: nonce does not match")
)

// Finish completes a flow from the callback request. The flow cookie is
// cleared first, so it is gone whatever the outcome.
func (c *Client) Finish(ctx context.Context, w http.ResponseWriter, r *http.Request) (Result, error) {
	c.Clear(w)

	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return Result{}, ErrNoFlow
	}
	s, err := c.open(cookie.Value)
	if err != nil {
		return Result{}, ErrNoFlow
	}
	if c.now().Unix() >= s.Expires {
		return Result{}, ErrFlowExpired
	}

	q := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(s.State)) != 1 {
		return Result{}, ErrStateMismatch
	}
	if e := q.Get("error"); e != "" {
		return Result{}, fmt.Errorf("%w: %s", ErrProvider, e)
	}
	code := q.Get("code")
	if code == "" {
		return Result{}, fmt.Errorf("%w: no code", ErrProvider)
	}

	p, err := c.discover(ctx)
	if err != nil {
		return Result{}, err
	}

	hctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, c.http), 15*time.Second)
	defer cancel()
	token, err := c.oauth2Config(p).Exchange(hctx, code, oauth2.VerifierOption(s.Verifier))
	if err != nil {
		return Result{}, fmt.Errorf("oidc: exchanging the code: %w", err)
	}
	rawID, ok := token.Extra("id_token").(string)
	if !ok || rawID == "" {
		return Result{}, errors.New("oidc: the token response has no id_token")
	}

	// Signature, iss, aud and exp. The nonce is compared below, because the
	// verifier does not know which one this flow sent.
	idToken, err := p.Verifier(&oidc.Config{ClientID: c.cfg.ClientID, Now: c.now}).Verify(hctx, rawID)
	if err != nil {
		return Result{}, fmt.Errorf("oidc: verifying the ID token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(s.Nonce)) != 1 {
		return Result{}, ErrNonceMismatch
	}
	if idToken.Subject == "" {
		return Result{}, errors.New("oidc: the ID token has no subject")
	}

	return Result{Issuer: idToken.Issuer, Subject: idToken.Subject, Flow: s.Flow}, nil
}

func (c *Client) seal(s sealed) (string, error) {
	plain, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("oidc: encoding the flow: %w", err)
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("oidc: generating a nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(c.aead.Seal(nonce, nonce, plain, []byte(CookieName))), nil
}

func (c *Client) open(value string) (sealed, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) < c.aead.NonceSize()+c.aead.Overhead() {
		return sealed{}, ErrNoFlow
	}
	n := c.aead.NonceSize()
	plain, err := c.aead.Open(nil, raw[:n], raw[n:], []byte(CookieName))
	if err != nil {
		return sealed{}, ErrNoFlow
	}
	var s sealed
	if err := json.Unmarshal(plain, &s); err != nil || s.State == "" || s.Nonce == "" || s.Verifier == "" {
		return sealed{}, ErrNoFlow
	}
	return s, nil
}

// randomToken is 256 bits from crypto/rand, base64url-encoded.
func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error
	return base64.RawURLEncoding.EncodeToString(b)
}
