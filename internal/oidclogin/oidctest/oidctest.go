// Package oidctest is a stub OpenID Connect provider for tests: discovery, a
// JWKS endpoint and a token endpoint on an httptest server, signing ID tokens
// with a throwaway RSA key.
//
// There is no login page. A test plays the person at the provider by handing
// the authorization URL it was redirected to to Authorize, which records a code
// and returns the callback URL the provider would have sent the browser to.
package oidctest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// Tamper makes the next ID token wrong in one way, for testing refusals.
type Tamper struct {
	Audience     string // replaces aud
	Nonce        string // replaces nonce
	Issuer       string // replaces iss
	BadSignature bool   // signs with a key the JWKS does not publish
	Expired      bool   // exp in the past
}

// Provider is a running stub provider.
type Provider struct {
	Server       *httptest.Server
	ClientID     string
	ClientSecret string

	key   *rsa.PrivateKey
	other *rsa.PrivateKey

	mu     sync.Mutex
	grants map[string]grant
}

type grant struct {
	subject, nonce, challenge, redirect string
	tamper                              Tamper
}

// New starts a provider, closed when the test ends.
func New(t testing.TB) *Provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generating a key: %v", err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generating a key: %v", err)
	}
	p := &Provider{
		ClientID: "tome", ClientSecret: "stub-secret",
		key: key, other: other, grants: map[string]grant{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /keys", p.keys)
	mux.HandleFunc("POST /token", p.token)
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Server.Close)
	return p
}

// Issuer is the provider's issuer URL.
func (p *Provider) Issuer() string { return p.Server.URL }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{
		"issuer":                                p.Issuer(),
		"authorization_endpoint":                p.Issuer() + "/authorize",
		"token_endpoint":                        p.Issuer() + "/token",
		"jwks_uri":                              p.Issuer() + "/keys",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
	})
}

func (p *Provider) keys(w http.ResponseWriter, _ *http.Request) {
	b64 := base64.RawURLEncoding.EncodeToString
	writeJSON(w, map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
		"n": b64(p.key.N.Bytes()),
		"e": b64(big.NewInt(int64(p.key.E)).Bytes()),
	}}})
}

// Authorize plays the person at the provider approving the request in authURL,
// as subject, and returns the callback URL with a code and the echoed state.
// It fails the test if the request is not a PKCE S256, scope=openid code flow.
func (p *Provider) Authorize(t testing.TB, authURL, subject string, tamper Tamper) string {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parsing the authorization URL: %v", err)
	}
	q := u.Query()
	for k, want := range map[string]string{
		"response_type": "code", "scope": "openid", "client_id": p.ClientID, "code_challenge_method": "S256",
	} {
		if got := q.Get(k); got != want {
			t.Fatalf("authorization request %s = %q, want %q", k, got, want)
		}
	}
	if q.Get("code_challenge") == "" || q.Get("nonce") == "" || q.Get("state") == "" {
		t.Fatalf("authorization request lacks a challenge, nonce or state: %s", authURL)
	}
	if q.Get("response_mode") != "" {
		t.Fatalf("authorization request sets response_mode %q; the default is wanted", q.Get("response_mode"))
	}

	code := randomString()
	p.mu.Lock()
	p.grants[code] = grant{
		subject: subject, nonce: q.Get("nonce"), challenge: q.Get("code_challenge"),
		redirect: q.Get("redirect_uri"), tamper: tamper,
	}
	p.mu.Unlock()

	cb, err := url.Parse(q.Get("redirect_uri"))
	if err != nil {
		t.Fatalf("parsing redirect_uri: %v", err)
	}
	cq := cb.Query()
	cq.Set("code", code)
	cq.Set("state", q.Get("state"))
	cb.RawQuery = cq.Encode()
	return cb.String()
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != p.ClientID || secret != p.ClientSecret {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
		return
	}

	p.mu.Lock()
	g, found := p.grants[r.PostForm.Get("code")]
	delete(p.grants, r.PostForm.Get("code"))
	p.mu.Unlock()

	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !found || r.PostForm.Get("grant_type") != "authorization_code" ||
		r.PostForm.Get("redirect_uri") != g.redirect ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}

	now := time.Now()
	claims := map[string]any{
		"iss": p.Issuer(), "sub": g.subject, "aud": p.ClientID, "nonce": g.nonce,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		// Present so a test can show they are never used for matching.
		"email": "someone@example.com", "preferred_username": "tome",
	}
	if g.tamper.Audience != "" {
		claims["aud"] = g.tamper.Audience
	}
	if g.tamper.Nonce != "" {
		claims["nonce"] = g.tamper.Nonce
	}
	if g.tamper.Issuer != "" {
		claims["iss"] = g.tamper.Issuer
	}
	if g.tamper.Expired {
		claims["iat"], claims["exp"] = now.Add(-time.Hour).Unix(), now.Add(-30*time.Minute).Unix()
	}
	key := p.key
	if g.tamper.BadSignature {
		key = p.other
	}

	writeJSON(w, map[string]any{
		"access_token": randomString(), "token_type": "Bearer", "expires_in": 300,
		"id_token": sign(key, claims),
	})
}

func sign(key *rsa.PrivateKey, claims map[string]any) string {
	b64 := base64.RawURLEncoding.EncodeToString
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	payload, _ := json.Marshal(claims)
	input := b64(header) + "." + b64(payload)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return input + "." + b64(sig)
}

func randomString() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
