-- External identities linked to an account, for signing in with OpenID Connect.
--
-- Migrations are append-only. 00001 through 00026 have run.

-- +goose Up

-- An identity is the pair (issuer, subject) and nothing else. The OIDC spec makes
-- that pair the only stable, unique handle a provider gives out: an email address
-- or a preferred_username can be changed, reassigned, or chosen by the person
-- signing in, so matching on either would let a provider account take over an
-- archive account it merely shares a name with.
--
-- A separate table rather than columns on users, so that an account keeps its id —
-- and with it everything keyed on users.id — when it is linked, and so that a
-- second provider later is rows rather than another migration.
CREATE TABLE IF NOT EXISTS user_identities (
    id           bigserial   PRIMARY KEY,
    user_id      bigint      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    issuer       text        NOT NULL,
    subject      text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,

    -- One account per identity: the sign-in lookup must resolve to exactly one.
    UNIQUE (issuer, subject),
    -- One identity per account per provider, so "the account's link" is a
    -- well-defined thing to show and to remove.
    UNIQUE (user_id, issuer)
);

-- +goose Down

DROP TABLE IF EXISTS user_identities;
