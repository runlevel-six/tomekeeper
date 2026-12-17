package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/config"
	"github.com/runlevel-six/tomekeeper/internal/dbtest"
)

func TestUserLinkNeedsIssuerAndSubjectTogether(t *testing.T) {
	for _, args := range [][]string{
		{"user", "link", "tome", "--issuer", "https://idp.example"},
		{"user", "link", "tome", "--subject", "abc"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != exitUsage {
			t.Errorf("%v = %d, want %d; stderr: %s", args, code, exitUsage, stderr.String())
		}
		if !strings.Contains(stderr.String(), "--issuer and --subject") {
			t.Errorf("%v stderr = %q", args, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"user", "unlink"}, &stdout, &stderr); code != exitUsage {
		t.Errorf("user unlink with no name = %d, want %d", code, exitUsage)
	}
}

func TestUserLinkListUnlink(t *testing.T) {
	_, s, userID := dbtest.SetupWithUser(t)
	t.Setenv("TOME_DATABASE_URL", os.Getenv(dbtest.EnvVar))

	cli := func(args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	if code, _, stderr := cli("user", "link", "tome", "--issuer", "https://idp.example", "--subject", "sub-1"); code != exitOK {
		t.Fatalf("user link = %d; stderr: %s", code, stderr)
	}
	ids, err := s.System().Identities(t.Context(), userID)
	if err != nil || len(ids) != 1 || ids[0].Issuer != "https://idp.example" || ids[0].Subject != "sub-1" {
		t.Fatalf("Identities() after user link = %+v, %v", ids, err)
	}

	code, stdout, stderr := cli("user", "list")
	if code != exitOK {
		t.Fatalf("user list = %d; stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "SSO") || !strings.Contains(stdout, "https://idp.example sub-1") {
		t.Errorf("user list does not show the identity:\n%s", stdout)
	}

	if code, _, stderr := cli("user", "link", "nobody", "--issuer", "https://idp.example", "--subject", "x"); code != exitFailure ||
		!strings.Contains(stderr, "no account named") {
		t.Errorf("user link for a missing account = %d, %q", code, stderr)
	}

	if code, _, stderr := cli("user", "unlink", "tome"); code != exitOK {
		t.Fatalf("user unlink = %d; stderr: %s", code, stderr)
	}
	ids, err = s.System().Identities(t.Context(), userID)
	if err != nil || len(ids) != 0 {
		t.Fatalf("Identities() after user unlink = %+v, %v", ids, err)
	}
	if _, stdout, _ := cli("user", "list"); strings.Contains(stdout, "sub-1") {
		t.Errorf("user list still shows the identity:\n%s", stdout)
	}
}

// An issuer that cannot be reached at startup must not stop `tome serve`: the
// credentials it builds before listening make no request to the provider.
func TestCredentialsBuildWithAnUnreachableIssuer(t *testing.T) {
	cfg, err := config.Load(func(k string) (string, bool) {
		v, ok := map[string]string{
			"TOME_DATABASE_URL":       "postgres://tome@db:5432/tome",
			"TOME_SESSION_KEY":        "a key",
			"TOME_OIDC_ISSUER":        "http://127.0.0.1:1",
			"TOME_OIDC_CLIENT_ID":     "tome",
			"TOME_OIDC_CLIENT_SECRET": "secret",
			"TOME_OIDC_REDIRECT_URL":  "https://tome.example/oidc/callback",
		}[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	sessions, signer, sso, err := newCredentials(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("newCredentials() = %v", err)
	}
	if sessions == nil || signer == nil || sso == nil {
		t.Fatalf("newCredentials() = %v, %v, %v; want all three", sessions, signer, sso)
	}

	cfg.OIDC = config.OIDC{}
	if _, _, sso, err := newCredentials(cfg, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil || sso != nil {
		t.Errorf("newCredentials() without OIDC = %v, %v; want no client", sso, err)
	}
}
