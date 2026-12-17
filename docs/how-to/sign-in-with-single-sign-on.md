# Sign in with single sign-on

Let readers sign in with an OpenID Connect provider you already run — Authelia,
Authentik, Keycloak, or anything else that speaks OIDC — as well as with their
password.

Single sign-on is a **second way into an existing account**, never a way to create
one. Each account is linked once to one identity at the provider, and from then on
either the password or the provider signs in to the same account, with all of its
feeds, articles and reading state. Password sign-in is unchanged and keeps working.

## What it does and does not do

- An identity is the provider's `iss` and `sub` claims, and nothing else. Email
  addresses and `preferred_username` are **never** used to match an account:
  either can be changed, or chosen, by whoever signs in at the provider.
- Signing in with an identity that is linked to no account is refused with the same
  message as a wrong password. The log says which identity it was, at `warn`.
- The provider's tokens are used once and thrown away; nothing from the provider is
  stored except the issuer and subject.
- Signing out of Tomekeeper does not sign you out of the provider, and the other
  way round.

## 1. Register a client at the provider

Tomekeeper uses the authorization code flow with PKCE (`S256`), asks only for the
`openid` scope, and authenticates to the token endpoint with `client_secret_basic`.
The redirect URI is your archive's public URL followed by `/oidc/callback`.

For **Authelia**, add a client to `identity_providers.oidc.clients`:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: 'tomekeeper'
        client_name: 'Tomekeeper'
        # A hash of the secret, generated with:
        #   authelia crypto hash generate pbkdf2 --random --random.length 64
        client_secret: '$pbkdf2-sha512$310000$...'
        public: false
        authorization_policy: 'two_factor'
        redirect_uris:
          - 'https://tome.example.com/oidc/callback'
        scopes:
          - 'openid'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        require_pkce: true
        pkce_challenge_method: 'S256'
        token_endpoint_auth_method: 'client_secret_basic'
```

Keep the cleartext secret that command printed; Tomekeeper needs it. Other
providers ask for the same things under their own names: a confidential client,
the redirect URI, the `openid` scope, PKCE with `S256`, and client secret basic
authentication.

## 2. Configure Tomekeeper

Set four variables on `tome serve` — all of them, or it refuses to start and says
which are missing:

```sh
TOME_OIDC_ISSUER=https://auth.example.com
TOME_OIDC_CLIENT_ID=tomekeeper
TOME_OIDC_CLIENT_SECRET=the-cleartext-secret
TOME_OIDC_REDIRECT_URL=https://tome.example.com/oidc/callback
# Optional: the button's text.
TOME_OIDC_LABEL=Sign in with Authelia
```

`TOME_OIDC_ISSUER` must be exactly the `issuer` in the provider's
`/.well-known/openid-configuration` — for Authelia, its public URL with no
trailing slash. `TOME_OIDC_REDIRECT_URL` must be exactly what you registered.
Put the client secret in the same Secret as `TOME_SESSION_KEY`; it is never
logged. Set `TOME_SESSION_KEY` if you have not: a generated one changes on every
restart, which abandons any sign-in that is half-way through.

Restart `tome serve`. The sign-in page now has a second button. If the provider is
down, `tome serve` still starts and the password still works; the button says single
sign-on is unavailable until the provider answers again.

## 3. Link an existing account

Each reader does this once, for their own account:

1. Sign in **with your password** as usual.
2. Open **Settings → Single sign-on** and press **Link single sign-on**.
3. Sign in at the provider. You come back to Settings, which says the account is
   linked.

From then on, the button on the sign-in page signs you in to this account. Your
password keeps working too.

Linking is refused if that provider identity is already linked to a different
account, and if your session changed while you were at the provider — after a
password change or **Sign out everywhere**, for example. Start again from
Settings in that case.

An administrator can link an account without the reader present, given the
subject the provider uses for them (Authelia shows it in the ID token's `sub`; it
is an opaque identifier, not the username):

```console
$ tome user link jane --issuer https://auth.example.com --subject 0b4e...
linked "jane" to subject "0b4e..." at https://auth.example.com
```

`tome user list` shows which accounts are linked.

## Unlinking

**Settings → Single sign-on → Unlink single sign-on** removes the link for your own
account, or `tome user unlink jane` from the command line. Single sign-on then stops
signing in to that account; the password is unaffected. Deleting an account removes
its link with it.

## If it does not work

- **"Those credentials were not accepted." after the provider** — the identity is
  not linked to any account, or the response failed verification. The `tome serve`
  log has a `warn` line naming the issuer and subject, or the reason it was refused.
- **The provider says the redirect URI is invalid** — `TOME_OIDC_REDIRECT_URL` and
  the registered redirect URI differ, often by a trailing slash or `http`/`https`.
- **Every sign-in fails behind plain HTTP** — the short-lived `tome_oidc` cookie
  honors `TOME_COOKIE_SECURE` like the session cookie does.

## See also

- [Configuration](../reference/configuration.md) — every `TOME_OIDC_*` setting
- [CLI](../reference/cli.md#tome-user) — `tome user link` and `unlink`
- [Data model](../reference/data-model.md#user_identities) — the `user_identities` table
- [Scoping and access control](../explanation/scoping-and-access-control.md)
