// Package config loads and validates process configuration from the
// environment.
//
// Every setting comes from an environment variable prefixed TOME_. There is
// deliberately no config file and no command-line equivalent for these values:
// one source of truth means no precedence rules to reason about, and it is the
// shape container orchestrators want anyway.
//
// Configuration is validated once, at startup, before anything else happens. A
// process that starts with bad configuration and discovers it an hour later
// during a feed poll is worse than one that refuses to start.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	// The one internal dependency this package has, and it buys the thing the
	// package comment promises: TOME_FETCH_ALLOW_PRIVATE is parsed by the code that
	// enforces it, once, at startup, alongside every other setting's complaint —
	// rather than by a second parser here that could disagree with the first.
	"github.com/runlevel-six/tomekeeper/internal/httpclient"
)

// Prefix is prepended to every environment variable name.
const Prefix = "TOME_"

// Config is the validated configuration for every subcommand. Fields are
// populated only by Load, which guarantees they are usable.
type Config struct {
	// DatabaseURL is the PostgreSQL connection URL. Required.
	DatabaseURL string

	// HTTPAddr is the listen address for `tome serve`.
	HTTPAddr string

	// LogLevel is the minimum level emitted by the structured logger.
	LogLevel slog.Level

	// LogFormat is "json" or "text".
	LogFormat string

	// ShutdownTimeout bounds graceful shutdown before in-flight requests are
	// dropped.
	ShutdownTimeout time.Duration

	// Username is the single v1 user, seeded by `tome migrate`.
	Username string

	// SessionKey is the secret that session cookies are sealed with.
	//
	// Optional. When it is empty, `tome serve` generates one at startup and says
	// so: sessions then work but do not survive a restart. Absent from LogValue,
	// like Password.
	SessionKey string

	// MetricsAddr is the listen address for the Prometheus endpoint.
	//
	// Its own listener, not a route on the main server, because the Ingress in
	// front of this routes everything and the metrics name the hosts being
	// fetched from — a published list of what someone reads. Empty disables it.
	MetricsAddr string

	// CookieSecure sets the Secure attribute on the session cookie, so it is
	// only ever sent over HTTPS. On by default.
	//
	// Browsers treat localhost as a secure context, so a local first run is
	// unaffected. It exists as a setting because serving plain HTTP on a LAN
	// address is a real self-hosted deployment, and there the default would look
	// like a successful login followed by silently not being logged in — the
	// cookie is set and then never sent back.
	CookieSecure bool

	// Password is the cleartext password for that user, read only by
	// `tome migrate`, which hashes it and derives the Fever API key from it.
	//
	// Deliberately absent from LogValue, so logging a Config cannot leak it
	// however carelessly that is called. `tome serve` never needs this value —
	// it verifies against the stored hash — so the secret belongs only to the
	// migration step and not to the long-running process.
	Password string

	// OIDC configures signing in with an OpenID Connect provider. The zero value
	// means it is not configured, and the sign-in page is exactly what it was.
	OIDC OIDC

	// ContactURL is embedded in the outbound User-Agent so that an operator
	// who wants this archiver to stop can find out who to ask. Optional, but
	// strongly encouraged before pointing it at anyone else's server.
	ContactURL string

	// PollMinInterval and PollMaxInterval bound how often a feed is polled.
	PollMinInterval time.Duration
	PollMaxInterval time.Duration

	// RetainAfterRead is how long a read article keeps its stored body and
	// images before they are released. Zero, the default, means forever.
	//
	// Off unless asked for, because the difference between the two settings is
	// the difference between an archive and a cache, and nobody should discover
	// which one they are running by noticing something is missing. Starred, kept,
	// and manually saved articles are never expired at any setting.
	RetainAfterRead time.Duration

	// FeedFailureThreshold is the number of consecutive failures after which a
	// feed is disabled and surfaced for attention.
	FeedFailureThreshold int

	// WorkerConcurrency is how many jobs `tome worker` runs at once.
	WorkerConcurrency int

	// FetchRPS is the default per-host request rate. A domain rule may raise
	// or lower it for one host.
	FetchRPS float64

	// FetchConcurrency caps outbound requests in flight across all hosts.
	FetchConcurrency int

	// FetchAllowPrivate names the non-public destinations the fetcher may reach.
	//
	// Empty by default, which refuses every one of them: loopback, RFC1918, the
	// link-local metadata address, and the rest. An operator archiving something on
	// their own network opens that network and nothing else.
	FetchAllowPrivate httpclient.PrivateAllowance

	// ImageConcurrency caps how many images are transcoded at once.
	//
	// Its own setting rather than sharing WorkerConcurrency because the two
	// bound completely different things. Most jobs are network-bound and cost
	// almost nothing to hold open; transcoding one image costs roughly 600MB,
	// near enough regardless of the image's size, because the AVIF encoder
	// instantiates a WASM module per call. Five of those at once is 3GB.
	//
	// This is the number to change if the worker is being OOM-killed, and the
	// one to raise if it has memory to spare and images are the bottleneck.
	ImageConcurrency int

	// BlobRoot is the filesystem root of the archive. Raw fetched pages are
	// stored under it, along with the extracted articles and their images.
	BlobRoot string

	// RenderBrowserURL is the CDP endpoint of a headless browser, used only for the
	// domains an operator has flagged as needing JavaScript.
	//
	// Empty is the ordinary case and means no rendering: nothing is flagged on most
	// installations, and a browser nobody needs is 150MB of image and a pod to watch.
	// A Kubernetes Service name is enough — the client resolves the browser's own
	// websocket address, which carries a GUID that changes on every restart and could
	// never be configured.
	RenderBrowserURL string

	// RenderConcurrency is how many pages may be rendered at once.
	//
	// Its own setting rather than sharing WorkerConcurrency, for the reason
	// ImageConcurrency has one: a render holds a browser tab, a document and its
	// scripts, so the cost is per call and the useful number is small. One by default,
	// capped low.
	RenderConcurrency int
}

// Defaults for every optional setting. Kept in one block so the reference
// documentation and the code cannot disagree by accident.
const (
	defaultHTTPAddr        = ":8080"
	defaultLogLevel        = "info"
	defaultLogFormat       = "json"
	defaultShutdownTimeout = 15 * time.Second
	defaultMetricsAddr     = ":9090"

	defaultUsername             = "tome"
	defaultPollMinInterval      = 15 * time.Minute
	defaultPollMaxInterval      = 24 * time.Hour
	defaultFeedFailureThreshold = 20
	defaultWorkerConcurrency    = 5
	defaultFetchRPS             = 1.0
	defaultFetchConcurrency     = 10
	// One, measured. Repeated transcodes of a 6 megapixel photograph reach a
	// high-water mark of roughly 1100MB of memory held from the OS at
	// concurrency 2, against 575MB at concurrency 1 — and with the explicit
	// release after each transcode, 519MB. Concurrency is the dominant term,
	// because each call allocates a large contiguous WASM arena and the
	// fragmentation between them is what accumulates.
	//
	// Two survived eighty seconds in production rather than ten, which is the
	// shape of a limit that was raised rather than removed. One does not
	// meaningfully slow the archive: transcoding is not on any reader's critical
	// path, and a backlog of a few hundred images drains in minutes.
	defaultImageConcurrency  = 1
	defaultRenderConcurrency = 1
	defaultBlobRoot          = "/var/lib/tomekeeper"
)

// LookupFunc matches os.LookupEnv. Taking it as a parameter keeps Load a pure
// function, which is what makes the validation table-testable.
type LookupFunc func(key string) (string, bool)

// Load reads configuration via lookup and validates it.
//
// All validation problems are reported together, not one per run. Someone
// bringing this up for the first time should learn everything that is wrong in
// a single attempt.
func Load(lookup LookupFunc) (*Config, error) {
	get := func(name, def string) string {
		if v, ok := lookup(Prefix + name); ok {
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		}
		return def
	}

	cfg := &Config{
		HTTPAddr:    get("HTTP_ADDR", defaultHTTPAddr),
		LogFormat:   get("LOG_FORMAT", defaultLogFormat),
		Username:    get("USERNAME", defaultUsername),
		Password:    get("PASSWORD", ""),
		SessionKey:  get("SESSION_KEY", ""),
		MetricsAddr: get("METRICS_ADDR", defaultMetricsAddr),
		ContactURL:  get("CONTACT_URL", ""),
		BlobRoot:    get("BLOB_ROOT", defaultBlobRoot),

		// No validation beyond being a URL if present: a browser that is not there is a
		// runtime condition the render job reports rather than a reason to refuse to
		// start, because the archive works without one.
		RenderBrowserURL: get("RENDER_BROWSER_URL", ""),
	}
	var problems []error

	// Collected here so that each setting below can add a problem and move on
	// rather than returning early.
	duration := func(name string, def time.Duration) time.Duration {
		raw := get(name, def.String())
		d, err := time.ParseDuration(raw)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf(
				"%s%s %q is not a duration, for example 15m or 24h: %w", Prefix, name, raw, err))
			return def
		case d <= 0:
			problems = append(problems, fmt.Errorf(
				"%s%s must be positive, got %s", Prefix, name, d))
			return def
		default:
			return d
		}
	}

	boolean := func(name string, def bool) bool {
		raw := get(name, strconv.FormatBool(def))
		b, err := strconv.ParseBool(raw)
		if err != nil {
			problems = append(problems, fmt.Errorf(
				"%s%s %q is not a boolean; use true or false", Prefix, name, raw))
			return def
		}
		return b
	}

	positiveInt := func(name string, def int) int {
		raw := get(name, strconv.Itoa(def))
		n, err := strconv.Atoi(raw)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf(
				"%s%s %q is not a whole number", Prefix, name, raw))
			return def
		case n < 1:
			problems = append(problems, fmt.Errorf(
				"%s%s must be at least 1, got %d", Prefix, name, n))
			return def
		default:
			return n
		}
	}

	// TOME_DATABASE_URL — required.
	raw := get("DATABASE_URL", "")
	switch raw {
	case "":
		problems = append(problems, fmt.Errorf(
			"%sDATABASE_URL is required: a PostgreSQL connection URL, "+
				"for example postgres://tome:password@localhost:5432/tome?sslmode=disable", Prefix))
	default:
		u, err := url.Parse(raw)
		switch {
		case err != nil:
			// The parse error is deliberately not wrapped, and neither is the value.
			// url.Parse embeds the whole URL in its error — password included — and
			// even its reason quotes the fragment it choked on, which for the common
			// failure *is* the password. This message goes to stderr in every pod that
			// cannot start, so wrapping it would print a credential into the container
			// log of a service that is otherwise careful never to (see LogValue).
			//
			// The named characters are the whole practical cause. A password containing
			// `/` ends the authority section and the URL stops parsing there; this was
			// found by following this project's own installation instructions, which
			// generated the password with base64 and so produced one containing a slash
			// about 40% of the time.
			problems = append(problems, fmt.Errorf(
				"%sDATABASE_URL is not a valid URL. If the password contains any of "+
					"/ @ ? # it must be percent-encoded, or the URL stops parsing at that "+
					"character. The value is not repeated here because it holds a password",
				Prefix))
		case u.Scheme != "postgres" && u.Scheme != "postgresql":
			problems = append(problems, fmt.Errorf(
				"%sDATABASE_URL has scheme %q, want \"postgres\" or \"postgresql\"", Prefix, u.Scheme))
		case u.Host == "":
			problems = append(problems, fmt.Errorf("%sDATABASE_URL has no host", Prefix))
		default:
			cfg.DatabaseURL = raw
		}
	}

	// TOME_HTTP_ADDR — must be a host:port that net.Listen would accept.
	if _, port, err := net.SplitHostPort(cfg.HTTPAddr); err != nil {
		problems = append(problems, fmt.Errorf(
			"%sHTTP_ADDR %q is not a host:port address: %w", Prefix, cfg.HTTPAddr, err))
	} else if port == "" {
		problems = append(problems, fmt.Errorf(
			"%sHTTP_ADDR %q has no port", Prefix, cfg.HTTPAddr))
	}

	// TOME_METRICS_ADDR — same rules, but empty is meaningful: it turns the
	// endpoint off rather than being a mistake.
	if cfg.MetricsAddr != "" {
		if _, port, err := net.SplitHostPort(cfg.MetricsAddr); err != nil {
			problems = append(problems, fmt.Errorf(
				"%sMETRICS_ADDR %q is not a host:port address (leave it empty to disable metrics): %w",
				Prefix, cfg.MetricsAddr, err))
		} else if port == "" {
			problems = append(problems, fmt.Errorf(
				"%sMETRICS_ADDR %q has no port", Prefix, cfg.MetricsAddr))
		}
	}

	// TOME_LOG_LEVEL
	levelName := get("LOG_LEVEL", defaultLogLevel)
	if err := cfg.LogLevel.UnmarshalText([]byte(levelName)); err != nil {
		problems = append(problems, fmt.Errorf(
			"%sLOG_LEVEL %q is not valid, want one of: debug, info, warn, error", Prefix, levelName))
	}

	// TOME_LOG_FORMAT
	if cfg.LogFormat != "json" && cfg.LogFormat != "text" {
		problems = append(problems, fmt.Errorf(
			"%sLOG_FORMAT %q is not valid, want one of: json, text", Prefix, cfg.LogFormat))
	}

	// TOME_SHUTDOWN_TIMEOUT
	timeoutName := get("SHUTDOWN_TIMEOUT", defaultShutdownTimeout.String())
	d, err := time.ParseDuration(timeoutName)
	switch {
	case err != nil:
		problems = append(problems, fmt.Errorf(
			"%sSHUTDOWN_TIMEOUT %q is not a duration, for example 15s or 1m: %w", Prefix, timeoutName, err))
	case d <= 0:
		problems = append(problems, fmt.Errorf(
			"%sSHUTDOWN_TIMEOUT must be positive, got %s", Prefix, d))
	default:
		cfg.ShutdownTimeout = d
	}

	// TOME_CONTACT_URL — optional, but must be usable if given, since it is
	// published to every server this service contacts.
	if cfg.ContactURL != "" {
		u, err := url.Parse(cfg.ContactURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			problems = append(problems, fmt.Errorf(
				"%sCONTACT_URL %q is not an absolute URL, for example https://example.com/about",
				Prefix, cfg.ContactURL))
		}
	}

	cfg.PollMinInterval = duration("POLL_MIN_INTERVAL", defaultPollMinInterval)
	cfg.PollMaxInterval = duration("POLL_MAX_INTERVAL", defaultPollMaxInterval)
	if cfg.PollMinInterval > cfg.PollMaxInterval {
		problems = append(problems, fmt.Errorf(
			"%sPOLL_MIN_INTERVAL (%s) is longer than %sPOLL_MAX_INTERVAL (%s)",
			Prefix, cfg.PollMinInterval, Prefix, cfg.PollMaxInterval))
	}

	// Deliberately not the `duration` helper above, which rejects zero: zero is
	// the meaningful default here, and it means "keep everything".
	if raw := get("RETAIN_AFTER_READ", ""); raw != "" {
		d, err := time.ParseDuration(raw)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf(
				"%sRETAIN_AFTER_READ %q is not a duration, for example 168h for a week: %w",
				Prefix, raw, err))
		case d < 0:
			problems = append(problems, fmt.Errorf(
				"%sRETAIN_AFTER_READ must not be negative, got %s", Prefix, d))
		case d > 0 && d < time.Hour:
			// A typo here deletes an archive. "7" parses as 7 nanoseconds in some
			// hands and 7 of whatever-you-meant in others; either way, anything
			// under an hour is a mistake rather than a policy.
			problems = append(problems, fmt.Errorf(
				"%sRETAIN_AFTER_READ is %s, which would expire articles almost immediately; "+
					"use at least 1h, or leave it unset to keep everything", Prefix, d))
		default:
			cfg.RetainAfterRead = d
		}
	}

	cfg.CookieSecure = boolean("COOKIE_SECURE", true)
	cfg.FeedFailureThreshold = positiveInt("FEED_FAILURE_THRESHOLD", defaultFeedFailureThreshold)
	cfg.WorkerConcurrency = positiveInt("WORKER_CONCURRENCY", defaultWorkerConcurrency)
	cfg.FetchConcurrency = positiveInt("FETCH_CONCURRENCY", defaultFetchConcurrency)
	cfg.ImageConcurrency = positiveInt("IMAGE_CONCURRENCY", defaultImageConcurrency)
	cfg.RenderConcurrency = positiveInt("RENDER_CONCURRENCY", defaultRenderConcurrency)

	// TOME_FETCH_RPS — the per-host politeness budget. Fractional rates are
	// the useful ones: 0.5 is one request every two seconds.
	rawRPS := get("FETCH_RPS", strconv.FormatFloat(defaultFetchRPS, 'g', -1, 64))
	rps, err := strconv.ParseFloat(rawRPS, 64)
	switch {
	case err != nil:
		problems = append(problems, fmt.Errorf(
			"%sFETCH_RPS %q is not a number", Prefix, rawRPS))
	case rps <= 0:
		problems = append(problems, fmt.Errorf(
			"%sFETCH_RPS must be greater than zero, got %v", Prefix, rps))
	default:
		cfg.FetchRPS = rps
	}

	// TOME_FETCH_ALLOW_PRIVATE — the destinations inside this machine's own
	// neighborhood that may nevertheless be fetched. Empty by default, which
	// refuses all of them.
	//
	// Validated at startup rather than at the first fetch, because the failure it
	// prevents is silent: a misspelled network is a setting that appears to be in
	// force and never matches, and the symptom is a site that cannot be archived
	// for reasons nothing explains.
	rawAllow := get("FETCH_ALLOW_PRIVATE", "")
	allow, err := httpclient.ParsePrivateAllowance(rawAllow)
	if err != nil {
		problems = append(problems, fmt.Errorf("%sFETCH_ALLOW_PRIVATE: %w", Prefix, err))
	} else {
		cfg.FetchAllowPrivate = allow
	}

	// TOME_BLOB_ROOT — an absolute path, because a relative one would resolve
	// against whatever directory the process happened to start in, and the
	// archive would end up somewhere different on every deployment.
	if !filepath.IsAbs(cfg.BlobRoot) {
		problems = append(problems, fmt.Errorf(
			"%sBLOB_ROOT %q must be an absolute path", Prefix, cfg.BlobRoot))
	}

	// TOME_OIDC_* — single sign-on. All four required settings or none: a partial
	// set is almost always a typo, and silently leaving the button off would turn
	// it into a mystery rather than a startup error.
	cfg.OIDC = OIDC{
		Issuer:       get("OIDC_ISSUER", ""),
		ClientID:     get("OIDC_CLIENT_ID", ""),
		ClientSecret: get("OIDC_CLIENT_SECRET", ""),
		RedirectURL:  get("OIDC_REDIRECT_URL", ""),
		Label:        get("OIDC_LABEL", defaultOIDCLabel),
	}
	problems = append(problems, cfg.OIDC.validate()...)

	if len(problems) > 0 {
		return nil, &Error{Problems: problems}
	}
	return cfg, nil
}

// Error is the aggregate of every configuration problem found by Load.
type Error struct {
	Problems []error
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("invalid configuration:")
	for _, p := range e.Problems {
		b.WriteString("\n  - ")
		b.WriteString(p.Error())
	}
	return b.String()
}

func (e *Error) Unwrap() []error { return e.Problems }

// RedactedDatabaseURL returns the database URL with any password replaced.
//
// Use this anywhere the URL might be logged. Connection strings carry
// credentials, and a log line is a wide, long-lived, frequently-shipped-
// somewhere-else surface.
func (c *Config) RedactedDatabaseURL() string {
	u, err := url.Parse(c.DatabaseURL)
	if err != nil {
		return "<unparseable>"
	}
	if _, hasPassword := u.User.Password(); hasPassword {
		u.User = url.UserPassword(u.User.Username(), "xxxxx")
	}
	return u.String()
}

// LogValue implements slog.LogValuer so that logging a Config can never leak
// the database password, however carelessly it is called.
func (c *Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("database_url", c.RedactedDatabaseURL()),
		slog.String("http_addr", c.HTTPAddr),
		slog.String("log_level", c.LogLevel.String()),
		slog.String("log_format", c.LogFormat),
		slog.Duration("shutdown_timeout", c.ShutdownTimeout),
		slog.String("username", c.Username),
		// Password and SessionKey are deliberately absent. This list is the only
		// thing that gets logged, so a secret omitted here cannot leak through a
		// future careless call.
		slog.String("metrics_addr", c.MetricsAddr),
		slog.Bool("cookie_secure", c.CookieSecure),
		slog.Bool("session_key_configured", c.SessionKey != ""),
		slog.String("contact_url", c.ContactURL),
		slog.Duration("poll_min_interval", c.PollMinInterval),
		slog.Duration("poll_max_interval", c.PollMaxInterval),
		slog.Int("feed_failure_threshold", c.FeedFailureThreshold),
		slog.Int("worker_concurrency", c.WorkerConcurrency),
		slog.Float64("fetch_rps", c.FetchRPS),
		slog.Int("fetch_concurrency", c.FetchConcurrency),
		// Said at startup because its default is a refusal: an operator wondering why
		// their LAN wiki will not archive should find the answer in the first log
		// lines rather than in a fetch error an hour later.
		slog.String("fetch_allow_private", c.FetchAllowPrivate.String()),
		slog.Int("image_concurrency", c.ImageConcurrency),
		// The endpoint, not a secret: it is a hostname on the cluster network, and
		// knowing whether rendering is configured at all is the first question when an
		// article that needs it stays pending.
		slog.String("render_browser_url", c.RenderBrowserURL),
		slog.Int("render_concurrency", c.RenderConcurrency),
		slog.String("blob_root", c.BlobRoot),
		slog.Duration("retain_after_read", c.RetainAfterRead),
		// The OIDC client credential is deliberately absent, like Password.
		slog.String("oidc_issuer", c.OIDC.Issuer),
		slog.String("oidc_client_id", c.OIDC.ClientID),
		slog.String("oidc_redirect_url", c.OIDC.RedirectURL),
		slog.Bool("oidc_enabled", c.OIDC.Enabled()),
	)
}

// defaultOIDCLabel is the sign-in button's text when TOME_OIDC_LABEL is unset.
const defaultOIDCLabel = "Sign in with single sign-on"

// OIDC is the OpenID Connect client configuration.
type OIDC struct {
	// Issuer is the provider's issuer URL, used for discovery and checked
	// against the iss claim of every ID token.
	Issuer string

	// ClientID and ClientSecret are this service's registration with the
	// provider. ClientSecret is absent from LogValue, like Password.
	ClientID     string
	ClientSecret string

	// RedirectURL is the absolute URL of /oidc/callback as the browser sees it.
	RedirectURL string

	// Label is the text of the sign-in button.
	Label string
}

// Enabled reports whether single sign-on is configured.
func (o OIDC) Enabled() bool { return o.Issuer != "" }

// validate reports a partial set of the four required settings, and a
// redirect URL a provider could not compare exactly.
func (o OIDC) validate() []error {
	set := map[string]bool{
		"OIDC_ISSUER":        o.Issuer != "",
		"OIDC_CLIENT_ID":     o.ClientID != "",
		"OIDC_CLIENT_SECRET": o.ClientSecret != "",
		"OIDC_REDIRECT_URL":  o.RedirectURL != "",
	}
	var missing []string
	for _, name := range []string{"OIDC_ISSUER", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_REDIRECT_URL"} {
		if !set[name] {
			missing = append(missing, Prefix+name)
		}
	}
	if len(missing) == 4 {
		return nil
	}
	var problems []error
	if len(missing) > 0 {
		problems = append(problems, fmt.Errorf(
			"single sign-on is partly configured: %s must be set together with the other TOME_OIDC_ settings, or none of them",
			strings.Join(missing, ", ")))
	}
	for name, raw := range map[string]string{"OIDC_ISSUER": o.Issuer, "OIDC_REDIRECT_URL": o.RedirectURL} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || !u.IsAbs() || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			problems = append(problems, fmt.Errorf(
				"%s%s %q must be an absolute http or https URL", Prefix, name, raw))
		}
	}
	return problems
}

var _ error = (*Error)(nil)
var _ slog.LogValuer = (*Config)(nil)
