# Configuration

Tomekeeper is configured entirely by environment variables. There is no
configuration file and no command-line equivalent for any of these values.

Every variable name begins with `TOME_`. Configuration is read and validated
once, at startup, before any other work. An invalid or incomplete configuration
prevents the process from starting; it is never deferred to first use.

## Variables

| Variable | Type | Default | Required | Description |
|---|---|---|---|---|
| `TOME_DATABASE_URL` | URL | — | yes | PostgreSQL connection URL. Scheme must be `postgres` or `postgresql`, and a host must be present. |
| `TOME_HTTP_ADDR` | host:port | `:8080` | no | Listen address for `tome serve`. A port is required; the host may be empty to listen on all interfaces. |
| `TOME_LOG_LEVEL` | enum | `info` | no | Minimum level emitted. One of `debug`, `info`, `warn`, `error`. Case-insensitive. |
| `TOME_LOG_FORMAT` | enum | `json` | no | Log output format. One of `json`, `text`. |
| `TOME_SHUTDOWN_TIMEOUT` | duration | `15s` | no | Time allowed for in-flight requests to finish after a termination signal. Must be positive. Go duration syntax (`30s`, `1m`, `1m30s`). |
| `TOME_USERNAME` | string | `tome` | no | Names the operator's account **when it is created**, by `tome migrate`. Changing it afterwards does nothing: a reader owns their own name and changes it under **Settings → Your name**, and `tome migrate` runs on every deploy — so honoring this later would undo their choice, which it did until v0.17.1. The Job says so when the two differ. |
| `TOME_PASSWORD` | string | — | no | Password for the **operator's account** — the one `tome migrate` seeds, not every account. Everybody else sets their own from a single-use link, and this never touches them. Read **only by `tome migrate`**, which stores an argon2id hash and derives the Fever API key from it. `tome serve` never reads it. Unset leaves any existing password alone; unset on a first run means the web interface cannot be signed into. Setting it always rotates the Fever key, so mobile clients need reconnecting. |
| `TOME_SESSION_KEY` | string | — | no | Secret that session cookies are sealed with, **and** that the signed image URLs in a Fever response are signed with — two independent keys derived from it with different HKDF labels. Unset means one is generated at startup, so sessions work but do not survive a restart, and image URLs already synced to a mobile client stop loading; `tome serve` warns when this happens. Generate with `openssl rand -base64 32`. Any length is accepted and stretched with HKDF, which does not manufacture entropy: a short secret is a weak secret. |
| `TOME_COOKIE_SECURE` | bool | `true` | no | Sets the `Secure` attribute on the session cookie, so it is only sent over HTTPS. Leave it on. Turn it off **only** when serving plain HTTP on a trusted network — browsers treat `localhost` as secure already, so a local first run does not need it. |
| `TOME_METRICS_ADDR` | host:port | `:9090` | no | Listen address for the Prometheus endpoint, served by both `serve` and `worker`. Empty disables it. **Deliberately not on the main HTTP port:** an Ingress routing `/` would publish it, and the outbound metrics name every host the archive fetches from. See [Metrics](metrics.md). |
| `TOME_RETAIN_AFTER_READ` | duration | unset | no | How long a **read** article keeps its stored body and images before they are released. Unset or `0` keeps everything forever, which is the default. Starred, kept, and manually saved articles are never expired at any setting. Values under `1h` are rejected, because a typo here deletes an archive. See [Retention](retention.md). |
| `TOME_CONTACT_URL` | URL | — | no | Published in the outbound `User-Agent` as `tomekeeper/<version> (+<url>)`. Must be absolute if set. Strongly encouraged before pointing this at anyone else's server: it is how an operator finds out who to ask when they want it to stop. |
| `TOME_POLL_MIN_INTERVAL` | duration | `15m` | no | Floor for the poll interval. No feed is polled more often, **including one a reader has set a cadence for**: this is the promise made to other people's servers, so a shorter choice in the interface is raised to it. It is also where failure backoff starts. |
| `TOME_POLL_MAX_INTERVAL` | duration | `24h` | no | Ceiling for the *adaptive* interval — how rarely this will poll a feed on its own initiative. Must be at least the floor. A reader asking for less often than this is not refused, so a per-feed or general cadence may exceed it. |
| `TOME_FEED_FAILURE_THRESHOLD` | int | `20` | no | Consecutive failures after which a feed is disabled. At least 1. A disabled feed keeps its last error and is surfaced, never silently dropped. |
| `TOME_WORKER_CONCURRENCY` | int | `5` | no | Jobs `tome worker` runs at once. At least 1. |
| `TOME_FETCH_RPS` | float | `1` | no | Default per-host request rate. Fractional values are the useful ones: `0.5` is one request every two seconds. A domain rule's `--rate` overrides it for one host. |
| `TOME_FETCH_CONCURRENCY` | int | `10` | no | Outbound requests in flight across all hosts. Protects this machine; the per-host rate is what protects the sites. |
| `TOME_FETCH_ALLOW_PRIVATE` | list | — | no | Non-public destinations the fetcher may nevertheless reach, comma-separated: CIDR blocks (`10.0.0.0/8`), bare addresses (`192.168.4.7`), and host names (`wiki.lan`), in any mixture. **Empty by default, which refuses all of them** — loopback, RFC1918, IPv6 unique-local, link-local (including the `169.254.169.254` metadata address), carrier-grade NAT, and the reserved ranges. Set this only to archive something on your own network, and name that network rather than opening every private range. A misspelled entry is a startup failure, because a setting that silently matches nothing looks exactly like a broken guard. Host names are matched exactly and are trust in whatever the name resolves to; a CIDR is checked against the address the resolver actually returned, so it holds against DNS rebinding. |
| `TOME_IMAGE_CONCURRENCY` | int | `1` | no | How many images are transcoded at once. **The setting to change if the worker is being OOM-killed.** One transcode allocates a large contiguous WASM arena — the AVIF encoder instantiates a module per call, so the cost is the call rather than the pixels, and a 3 megapixel photograph costs about as much as a 27 megapixel one. Measured high-water marks over repeated transcodes: 519MB at 1, 792MB at 2, 1100MB at 2 without the explicit release. Raise it only alongside the container's memory limit. |
| `TOME_RENDER_BROWSER_URL` | URL | — | no | CDP endpoint of a headless browser, used **only** for domains a domain rule flags `requires_js`. Empty disables rendering, which is the ordinary case: those articles stay pending rather than failing, so pointing this at a Service scaled to zero is a valid resting state. A host and port is enough — the browser's real websocket address carries a GUID that changes on every restart and is resolved at connect time. See [Enable headless rendering](../how-to/enable-headless-rendering.md). |
| `TOME_RENDER_CONCURRENCY` | int | `1` | no | How many pages may be rendered at once, capped at 4. Its own setting rather than sharing `TOME_WORKER_CONCURRENCY` for the reason `TOME_IMAGE_CONCURRENCY` has one: the cost is per page — a browser tab holding a document and its scripts — not per byte. Raise the render pod's memory limit alongside it. |
| `TOME_OIDC_ISSUER` | URL | — | no | Issuer URL of an OpenID Connect provider, for signing in with single sign-on. Must be an absolute `http` or `https` URL, and must match the `iss` claim the provider puts in its ID tokens exactly. The four `TOME_OIDC_*` settings without a default are set **together or not at all**; a partial set is a startup error. Unset, nothing changes: the sign-in page has no SSO button and its routes do not exist. See [Sign in with single sign-on](../how-to/sign-in-with-single-sign-on.md). |
| `TOME_OIDC_CLIENT_ID` | string | — | with the issuer | The client id registered for this archive at the provider. Checked against the ID token's `aud`. |
| `TOME_OIDC_CLIENT_SECRET` | string | — | with the issuer | The client's secret, sent with `client_secret_basic`. Never logged, like `TOME_PASSWORD`. |
| `TOME_OIDC_REDIRECT_URL` | URL | — | with the issuer | The absolute URL of `/oidc/callback` as the browser sees it, for example `https://tome.example.com/oidc/callback`. Register exactly this at the provider. |
| `TOME_OIDC_LABEL` | string | `Sign in with single sign-on` | no | Text of the sign-in button. |
| `TOME_BLOB_ROOT` | path | `/var/lib/tomekeeper` | no | Filesystem root of the archive. Must be absolute — a relative path would resolve against whatever directory the process started in, and the archive would move between deployments. |

### Value handling

- A variable set to the empty string, or to whitespace only, is treated as
  unset and takes its default. `TOME_DATABASE_URL` set to `""` is therefore a
  missing required value, not an empty one.
- Values are not expanded, interpolated, or read from files. `TOME_X_FILE`
  conventions are not supported.

### Validation

All problems are reported together, on stderr, in a single run:

```
tome: invalid configuration:
  - TOME_DATABASE_URL is required: a PostgreSQL connection URL, for example postgres://tome:password@localhost:5432/tome?sslmode=disable
  - TOME_LOG_FORMAT "logfmt" is not valid, want one of: json, text

See docs/reference/configuration.md for every setting.
```

The process then exits with code `2`. See [CLI](cli.md#exit-codes).

### Credential handling

`TOME_DATABASE_URL` normally contains a password. Any password in it is
replaced with `xxxxx` before the URL reaches a log line, including the
configuration summary logged at startup. The username, host, database name, and
query parameters are preserved, so the log still answers "is it pointed at the
right database".

`TOME_PASSWORD` is never logged at all. It is absent from the configuration
summary by construction rather than by redaction — the summary lists its fields
explicitly, so a secret that is not in that list cannot be printed by any future
caller, however careless.

`TOME_SESSION_KEY` is likewise absent from the log. The summary reports only
whether one was configured, which is the operationally useful fact.

`TOME_OIDC_CLIENT_SECRET` is absent from the log too. The summary names the
issuer, client id and redirect URL, and whether single sign-on is enabled.
The single sign-on flow cookie is sealed with a third key derived from
`TOME_SESSION_KEY` under its own HKDF label, so rotating that secret also
abandons any sign-in that is half-way through at the provider.

Rotating it signs everybody out **and** invalidates the image URLs outstanding in any
mobile client's cache. Those recover on their own — a client re-fetching a body gets
freshly signed ones — but it is worth knowing before rotating the key to fix something
else. See [the Fever API](fever-api.md#bodies-and-images).

It is also deliberately scoped to one command. `tome serve` authenticates against
the stored hash and has no use for the cleartext, so the secret belongs to the
migration step alone. In Kubernetes that means the Secret is mounted on the
migration Job, not on the long-running Deployment.

## Example

```sh
export TOME_DATABASE_URL='postgres://tome:password@localhost:5432/tome?sslmode=disable'
export TOME_HTTP_ADDR='127.0.0.1:8080'
export TOME_LOG_LEVEL='debug'
export TOME_LOG_FORMAT='text'
export TOME_CONTACT_URL='https://example.com/about'

tome migrate
tome worker
```

## Which commands read what

All settings are read by every subcommand, because configuration is validated
as a whole. Only some affect a given command's behavior:

| Setting | `serve` | `worker` | `migrate` | `import-opml` | `reextract` | `domain-rule` | `archive` |
|---|---|---|---|---|---|---|---|
| `TOME_DATABASE_URL` | yes | yes | yes | yes (not for `--dry-run`) | yes | yes | yes |
| `TOME_HTTP_ADDR`, `TOME_SHUTDOWN_TIMEOUT` | yes | — | — | — | — | — | — |
| `TOME_LOG_LEVEL`, `TOME_LOG_FORMAT` | yes | yes | yes | yes | yes | yes | yes |
| `TOME_USERNAME` | — | — | creates the user | selects the user | — | — | — |
| `TOME_PASSWORD` | — | — | sets the password | — | — | — | — |
| `TOME_SESSION_KEY`, `TOME_COOKIE_SECURE` | yes | — | — | — | — | — | — |
| `TOME_OIDC_*` | yes | — | — | — | — | — | — |
| `TOME_METRICS_ADDR` | yes | yes | — | — | — | — | — |
| `TOME_RETAIN_AFTER_READ` | — | yes | — | — | — | — | — |
| `TOME_CONTACT_URL` | testing a feed | yes | — | — | — | — | — |
| `TOME_POLL_*`, `TOME_FEED_FAILURE_THRESHOLD`, `TOME_WORKER_CONCURRENCY` | — | yes | — | — | — | — | — |
| `TOME_FETCH_RPS` | testing a feed | yes | — | — | — | — | — |
| `TOME_FETCH_CONCURRENCY` | — | yes | — | — | — | — | — |
| `TOME_FETCH_ALLOW_PRIVATE` | testing a feed | yes | — | — | — | — | — |
| `TOME_IMAGE_CONCURRENCY` | — | yes | — | — | — | — | — |
| `TOME_BLOB_ROOT` | serves images | writes the archive | — | — | — | — | — |

**`tome serve` makes exactly one kind of outbound request**, and only when somebody
presses **Test** on the add-a-feed form: it fetches that one feed URL and reports
what is there. That is why the two rows above name it. Polling, article fetches and
images all remain the worker's, and the reader-facing process has no job client —
so `TOME_FETCH_CONCURRENCY` is deliberately not read there.

`tome archive stats` is absent from that last row on purpose: it reports the
archive's size from the database's own byte totals rather than by walking the tree,
so it answers the same question from a machine that cannot see the volume. Use
`du -sh "$TOME_BLOB_ROOT"` when you want what the filesystem thinks.

`serve` reads `TOME_BLOB_ROOT` because archived images are served from it: a
stored body references them as root-relative `/assets/…` paths, and those are
requests this process answers. It is the one setting both long-running workloads
need, which is why the deployment has to keep them on the same copy of it — see
[Install on Kubernetes](../how-to/install-kubernetes.md).

Unlike the worker, `serve` treats an unopenable blob root as survivable: images
404 and the log says why, rather than the interface refusing to start over a
directory the worker may create on its next run.

## Storage

`TOME_BLOB_ROOT` must be writable by the worker and readable by the server, and
it must be on persistent storage — it holds the archive, and the database is an
index over it rather than the other way round.

It contains an article directory per article and a shared, content-addressed
tree of images:

```
<root>/articles/2026/08/the-article-slug-a1b2c3/index.html
<root>/articles/2026/08/the-article-slug-a1b2c3/meta.json
<root>/articles/2026/08/the-article-slug-a1b2c3/raw.html.gz
<root>/assets/sha256/a1/b2/a1b2c3….avif
```

See [Storage layout](storage-layout.md) for what each file is and how much it
costs. Size it with `tome archive stats` and `du -sh "$TOME_BLOB_ROOT"`.
