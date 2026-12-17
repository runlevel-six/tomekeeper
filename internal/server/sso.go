package server

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/runlevel-six/tomekeeper/internal/oidclogin"
	"github.com/runlevel-six/tomekeeper/internal/session"
	"github.com/runlevel-six/tomekeeper/internal/store"
)

// signInFailed is the one message every refused sign-in shows, by password or
// by single sign-on. An SSO sign-in whose identity is linked to no account says
// exactly what a wrong password says: which of the two happened is the
// operator's log line, not the visitor's page.
const signInFailed = "Those credentials were not accepted."

// ssoStatus is the Settings section for single sign-on. Nil when it is not
// configured, which hides the section.
type ssoStatus struct {
	Label   string
	Linked  bool
	Subject string
	Notice  string
	Problem string
}

// ssoNotices maps the ?sso= code a redirect back to Settings carries onto what
// the page says. A code rather than a message in the URL, so nobody can link to
// Settings with words of their choosing on it.
var ssoNotices = map[string]struct {
	text string
	bad  bool
}{
	"linked":   {"Single sign-on is linked to this account.", false},
	"unlinked": {"Single sign-on is no longer linked to this account.", false},
	"taken":    {"That single sign-on identity is already linked to another account, so nothing changed.", true},
	"other":    {"This account is already linked to a different identity at that provider. Unlink it first.", true},
	"stale":    {"Your session changed while you were away at the provider, so nothing was linked. Try again.", true},
	"failed":   {"Single sign-on did not complete, so nothing was linked. The log will say why.", true},
}

// ssoStatusFor builds the Settings section for the signed-in reader.
func (s *Server) ssoStatusFor(r *http.Request) *ssoStatus {
	if s.oidc == nil {
		return nil
	}
	st := &ssoStatus{Label: s.cfg.OIDC.Label}
	ids, err := s.store.System().Identities(r.Context(), signedInUser(r))
	if err != nil {
		s.log.Error("listing linked identities failed", "error", err)
		st.Problem = "Whether single sign-on is linked could not be read just now; the log will say why."
		return st
	}
	for _, id := range ids {
		if id.Issuer == s.oidc.Issuer() {
			st.Linked, st.Subject = true, id.Subject
		}
	}
	if n, ok := ssoNotices[r.URL.Query().Get("sso")]; ok {
		if n.bad {
			st.Problem = n.text
		} else {
			st.Notice = n.text
		}
	}
	return st
}

// handleLoginOIDC starts a single sign-on.
//
// A provider that cannot be reached leaves the visitor on the sign-in page with
// the password form intact, which is the whole point of discovery being lazy.
func (s *Server) handleLoginOIDC(w http.ResponseWriter, r *http.Request) {
	target, err := s.oidc.Start(r.Context(), w, oidclogin.Flow{Intent: oidclogin.IntentLogin})
	if err != nil {
		s.log.Warn("starting single sign-on failed", "error", err)
		s.render(w, http.StatusServiceUnavailable, "login", s.loginPage(loginPage{
			Error: "Single sign-on is not available right now. Signing in with a password still works.",
		}))
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// handleSSOLink starts linking the signed-in account to a provider identity.
//
// The account and its epoch are sealed into the flow, and re-checked when the
// browser comes back: a session revoked while the reader was at the provider
// must not be able to finish attaching a way in.
func (s *Server) handleSSOLink(w http.ResponseWriter, r *http.Request) {
	account := signedInAccount(r)
	target, err := s.oidc.Start(r.Context(), w, oidclogin.Flow{
		Intent: oidclogin.IntentLink, UserID: int64(account.ID), Epoch: account.SessionEpoch,
	})
	if err != nil {
		s.log.Warn("starting single sign-on linking failed", "user_id", account.ID, "error", err)
		s.renderSettings(w, r, http.StatusServiceUnavailable, false,
			"The single sign-on provider could not be reached, so nothing was linked. Try again shortly.")
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// handleSSOUnlink removes the signed-in account's link to the configured provider.
func (s *Server) handleSSOUnlink(w http.ResponseWriter, r *http.Request) {
	userID := signedInUser(r)
	n, err := s.store.System().UnlinkIdentity(r.Context(), userID, s.oidc.Issuer())
	if err != nil {
		s.log.Error("unlinking single sign-on failed", "user_id", userID, "error", err)
		s.renderSettings(w, r, http.StatusInternalServerError, false,
			"Single sign-on could not be unlinked. The log will say why, and nothing changed.")
		return
	}
	s.log.Info("unlinked single sign-on", "user_id", userID, "removed", n)
	http.Redirect(w, r, "/settings?sso=unlinked", http.StatusSeeOther)
}

// handleOIDCCallback finishes both kinds of flow. Finish clears the flow cookie
// before anything else, so it is gone whatever happens below.
func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	res, err := s.oidc.Finish(r.Context(), w, r)
	if err != nil {
		s.log.Warn("single sign-on refused", "error", err)
		// Somebody already signed in was most likely linking; send them back to
		// where they started rather than to a sign-in form they do not need.
		if _, ok := s.sessions.Identify(r); ok {
			http.Redirect(w, r, "/settings?sso=failed", http.StatusSeeOther)
			return
		}
		s.render(w, http.StatusUnauthorized, "login", s.loginPage(loginPage{Error: signInFailed}))
		return
	}

	switch res.Flow.Intent {
	case oidclogin.IntentLogin:
		s.finishSSOLogin(w, r, res)
	case oidclogin.IntentLink:
		s.finishSSOLink(w, r, res)
	default:
		s.log.Warn("single sign-on flow with an unknown intent", "intent", res.Flow.Intent)
		s.render(w, http.StatusUnauthorized, "login", s.loginPage(loginPage{Error: signInFailed}))
	}
}

// finishSSOLogin signs in as the account the identity is linked to, and never
// creates one.
func (s *Server) finishSSOLogin(w http.ResponseWriter, r *http.Request, res oidclogin.Result) {
	sys := s.store.System()
	account, err := sys.IdentityAccount(r.Context(), res.Issuer, res.Subject)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		s.log.Warn("single sign-on for an identity linked to no account",
			"issuer", res.Issuer, "subject", res.Subject)
		s.render(w, http.StatusUnauthorized, "login", s.loginPage(loginPage{Error: signInFailed}))
		return
	case err != nil:
		s.log.Error("looking up a linked identity failed", "error", err)
		s.render(w, http.StatusInternalServerError, "login",
			s.loginPage(loginPage{Error: "Something went wrong. The log will say what."}))
		return
	}

	if err := s.sessions.Issue(w, session.Identity{UserID: account.ID, Epoch: account.SessionEpoch}); err != nil {
		s.log.Error("issuing a session failed", "error", err)
		s.render(w, http.StatusInternalServerError, "login",
			s.loginPage(loginPage{Error: "Signing in failed. The log will say what."}))
		return
	}
	if err := sys.TouchIdentity(r.Context(), res.Issuer, res.Subject); err != nil {
		// Bookkeeping only; the reader is signed in either way.
		s.log.Warn("recording single sign-on use failed", "error", err)
	}

	s.log.Info("signed in with single sign-on", "username", account.Username, "user_id", account.ID)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// finishSSOLink attaches the identity to the account that started the flow, if
// that account still exists with the epoch it had then.
func (s *Server) finishSSOLink(w http.ResponseWriter, r *http.Request, res oidclogin.Result) {
	sys := s.store.System()
	userID := store.UserID(res.Flow.UserID)

	account, err := sys.SessionUser(r.Context(), userID)
	switch {
	case errors.Is(err, pgx.ErrNoRows), err == nil && account.SessionEpoch != res.Flow.Epoch:
		s.log.Warn("single sign-on link refused: the account or its sessions changed mid-flow",
			"user_id", userID, "issuer", res.Issuer, "subject", res.Subject)
		http.Redirect(w, r, "/settings?sso=stale", http.StatusSeeOther)
		return
	case err != nil:
		s.log.Error("loading the linking account failed", "error", err)
		http.Redirect(w, r, "/settings?sso=failed", http.StatusSeeOther)
		return
	}

	err = sys.LinkIdentity(r.Context(), userID, res.Issuer, res.Subject)
	switch {
	case errors.Is(err, store.ErrIdentityTaken):
		s.log.Warn("single sign-on link refused: identity linked to another account",
			"user_id", userID, "issuer", res.Issuer, "subject", res.Subject)
		http.Redirect(w, r, "/settings?sso=taken", http.StatusSeeOther)
	case errors.Is(err, store.ErrAlreadyLinked):
		s.log.Warn("single sign-on link refused: account already linked at this issuer",
			"user_id", userID, "issuer", res.Issuer)
		http.Redirect(w, r, "/settings?sso=other", http.StatusSeeOther)
	case err != nil:
		s.log.Error("linking single sign-on failed", "user_id", userID, "error", err)
		http.Redirect(w, r, "/settings?sso=failed", http.StatusSeeOther)
	default:
		s.log.Info("linked single sign-on", "user_id", userID, "issuer", res.Issuer, "subject", res.Subject)
		http.Redirect(w, r, "/settings?sso=linked", http.StatusSeeOther)
	}
}
