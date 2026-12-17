package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrIdentityTaken means the (issuer, subject) pair is already linked to a
	// different account.
	ErrIdentityTaken = errors.New("that identity is already linked to another account")

	// ErrAlreadyLinked means the account already has an identity from that
	// issuer, and it is a different one.
	ErrAlreadyLinked = errors.New("this account is already linked to a different identity from that provider")
)

// Identity is one external sign-in identity linked to an account.
//
// The pair (Issuer, Subject) is the whole of it. Nothing here is matched on an
// email address or a preferred_username, which a provider may let somebody
// change or choose.
type Identity struct {
	UserID     UserID
	Issuer     string
	Subject    string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// IdentityAccount returns the account an (issuer, subject) pair is linked to.
//
// On SystemStore for the same reason as Credentials: resolving the identity is
// what decides which user there is to scope to. No row is pgx.ErrNoRows, wrapped.
func (s *SystemStore) IdentityAccount(ctx context.Context, issuer, subject string) (Account, error) {
	var a Account
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.username, u.password_hash, u.role, u.session_epoch
		 FROM user_identities i JOIN users u ON u.id = i.user_id
		 WHERE i.issuer = $1 AND i.subject = $2`, issuer, subject,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.Role, &a.SessionEpoch)
	if err != nil {
		return Account{}, fmt.Errorf("looking up the identity %q at %q: %w", subject, issuer, err)
	}
	return a, nil
}

// TouchIdentity records that an identity was just used to sign in.
func (s *SystemStore) TouchIdentity(ctx context.Context, issuer, subject string) error {
	if _, err := s.pool.Exec(ctx,
		`UPDATE user_identities SET last_used_at = now() WHERE issuer = $1 AND subject = $2`,
		issuer, subject,
	); err != nil {
		return fmt.Errorf("recording use of the identity %q at %q: %w", subject, issuer, err)
	}
	return nil
}

// LinkIdentity attaches (issuer, subject) to an account.
//
// Linking the same identity to the same account again is a no-op rather than an
// error, so a reader who presses the button twice is not told something failed.
// Linked to a different account is ErrIdentityTaken; this account already having
// another identity from the same issuer is ErrAlreadyLinked.
func (s *SystemStore) LinkIdentity(ctx context.Context, id UserID, issuer, subject string) error {
	if issuer == "" || subject == "" {
		return errors.New("an identity needs both an issuer and a subject")
	}

	var owner UserID
	err := s.pool.QueryRow(ctx,
		`SELECT user_id FROM user_identities WHERE issuer = $1 AND subject = $2`, issuer, subject,
	).Scan(&owner)
	switch {
	case err == nil && owner == id:
		return nil
	case err == nil:
		return ErrIdentityTaken
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("checking the identity %q at %q: %w", subject, issuer, err)
	}

	_, err = s.pool.Exec(ctx,
		`INSERT INTO user_identities (user_id, issuer, subject) VALUES ($1, $2, $3)`,
		id, issuer, subject)
	if err != nil {
		// The check above can race another insert; the constraints are the
		// authority and their names say which rule was broken.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "user_identities_user_id_issuer_key" {
				return ErrAlreadyLinked
			}
			return ErrIdentityTaken
		}
		return fmt.Errorf("linking the identity %q at %q to user %d: %w", subject, issuer, id, err)
	}
	return nil
}

// UnlinkIdentity removes an account's identity from one issuer, or from every
// issuer when issuer is empty. It reports how many links were removed.
func (s *SystemStore) UnlinkIdentity(ctx context.Context, id UserID, issuer string) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM user_identities WHERE user_id = $1 AND ($2::text = '' OR issuer = $2)`, id, issuer)
	if err != nil {
		return 0, fmt.Errorf("unlinking identities for user %d: %w", id, err)
	}
	return tag.RowsAffected(), nil
}

// Identities returns every identity linked to one account, or to every account
// when id is zero, ordered by account then issuer.
func (s *SystemStore) Identities(ctx context.Context, id UserID) ([]Identity, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, issuer, subject, created_at, last_used_at
		 FROM user_identities WHERE $1::bigint = 0 OR user_id = $1
		 ORDER BY user_id, issuer`, id)
	if err != nil {
		return nil, fmt.Errorf("listing identities: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Identity, error) {
		var i Identity
		err := row.Scan(&i.UserID, &i.Issuer, &i.Subject, &i.CreatedAt, &i.LastUsedAt)
		return i, err
	})
}
