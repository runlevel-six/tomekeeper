# Changelog

Notable changes, newest first. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Every release is a git tag `vX.Y.Z`, and the container image published for it
carries **the same string**: `ghcr.io/runlevel-six/tomekeeper:v1.0.1` is the tag
`v1.0.1`, and `tome version` inside it says `v1.0.1`. One identifier, everywhere,
so "what is running" has a single answer. See
[Cut a release](docs/how-to/cut-a-release.md).

## What the numbers promise

The public interface is the HTTP routes, the CLI, the environment variables, and the
archive on disk — not the Go packages, which are internal.

| Bump | Means | Upgrading |
|---|---|---|
| **Patch** (`1.0.0` → `1.0.1`) | Fixes only. **Never a database migration.** | Change the tag and apply. Nothing else to do. |
| **Minor** (`1.0.0` → `1.1.0`) | Features, and any release that adds a migration. Nothing named above is removed or renamed. | Run the migration Job, then apply. |
| **Major** (`1.0.0` → `2.0.0`) | Something named above changed in a way that can break a running deployment: a route, a flag, an environment variable, or the on-disk layout. Every such change is listed under **Removed** or **Changed** here, with what to do instead. | Read the notes first. |

Before 1.0 this table carried a caveat — a minor release was allowed to remove a flag
or change a default, because the shape of the thing was still being settled. It no
longer is. `--since-version` and `article_content.fs_path` went in v0.16.0 for exactly
that reason: it was the last chance to take them out cheaply.

"A patch release never migrates" is the load-bearing half, and it is enforced by
`scripts/check-release.sh` rather than remembered: it means a patch upgrade cannot
require anything but changing the tag.

An **extraction version bump** is called out under its own heading whenever it
happens, because it is the one change that wants a follow-up command
(`tome reextract`) to reach articles already in the archive.

## [Unreleased]

## [v1.10.0] — 2026-12-25

A minor release because it adds features: no migration, no extractor change. Change
the tag and apply.

### Added

- **Tag an article from its header.** Each tag has a button that takes it off, and **Add
  tag** suggests the tags you have and accepts a new name. It works without JavaScript.
  A tag goes when the last article carrying it loses it. Tags do not change how long an
  article is kept. See [Tagging an article](docs/reference/cli.md#tagging-an-article).
- **Search filters**: feed, category, tag, a range of dates, unread and starred, in any
  combination. They are in the address, so a filtered search can be bookmarked. See
  [Search filters](docs/reference/cli.md#search-filters).
- **Search results beside the open article**, from about 1050px, as the other lists
  already were. The arrows, `j`, `k` and `Enter` move among them and open them.

### Changed

- The list of a tag is headed with the tag's name, and one that is missing or somebody
  else's is not found rather than an empty list.
- A search that found something no longer puts the cursor in the search box, so that the
  keys work on the results. `/` and a search that found nothing still do.

### Fixed

- The address of each page, with the words of a search in it, was left in the browser's
  session storage by htmx until the tab was closed. It is taken out as the page loads.

## [v1.9.0] — 2026-12-24

A minor release because it adds features: no migration, no extractor change. Change
the tag and apply.

### Added

- **A bar at the foot of the window while reading** on phones and portrait tablets,
  below about 1050px: Back, Star, Keep, Read or Unread, and Next, in reach wherever the
  article has been scrolled to. On a phone it takes the place of the tab bar while an
  article is open. It works without JavaScript.
- **Swipe a row of a list** right to star it or left to mark it read, and the same way
  again to undo it. The row shows what letting go will do, and changes once it has gone
  far enough. It works in every list with those buttons, including the one beside an
  article, and the buttons stay. See the
  [gesture reference](docs/reference/cli.md#touch-gestures).

### Changed

- Where the new bar shows, it has the only star, keep and read controls. The set above
  the headline is on wider windows, as before.

### Fixed

- A row marked unread by hand in the moment after it was scrolled past is no longer
  marked read again by the report of that scrolling.
- At the largest text on the narrowest phones, a row's three buttons wrap instead of
  running past its edge.

## [v1.8.0] — 2026-12-24

**Adds migration 00028**, so this is a minor release: run the migration Job, then
apply. No extractor change. The migration adds three columns with defaults to `users`:
`article_font`, `line_width` and `line_spacing`. Existing accounts get the defaults.

### Added

- **The list and the open article side by side** on screens with room for both. From
  about 1050px a list keeps its place as a column that scrolls by itself, and an
  article opens next to it; from about 1400px the sidebar stands beside both. It covers
  Unread, Everything, Starred, Saved, and every feed, category and tag. Each article
  keeps its own URL, and Back, Forward, bookmarks and new tabs work as before. Nothing
  opens until you choose it. Narrower screens, Search, Attention, and browsers without
  JavaScript keep the single column.
- **Hide list**, above the article, and the `l` key give the article the whole width.
  This browser remembers it.
- `GET /list?from=`, one list without the page around it, for the signed-in reader. An
  article opened as a page of its own asks for its list there, only on a wide screen
  and only while the list is showing.
- **Article font, line width and line spacing** on the settings page, beside the text
  size: Literata or the device's own serif or sans; narrower, normal or wider; tighter,
  normal or looser. They apply to articles only, on their own page and beside the list,
  and follow the account from one device to another. The page shows a sample with the
  saved choices. The defaults are how articles have always looked.
- **A panel of every keyboard shortcut**, opened by `?` or by a **Keyboard shortcuts**
  button in the sidebar and on the settings page. The buttons work without JavaScript.

### Changed

- With an article open beside its list, `j`, `k`, `n`, `p`, `o`, `u`, `Escape`, `s` and
  `m` work on both without leaving the page. See the
  [keyboard reference](docs/reference/cli.md#keyboard).
- Marking an article read or unread by hand now updates the unread count at once,
  rather than on the next page.

### Fixed

- The up and down arrow keys scroll an article again. On an article's page they were
  taken for moving through a list that was not there.
- A row marked unread by hand is no longer marked read again by scrolling past it, until
  the page is reloaded.

## [v1.7.0] — 2026-12-23

A minor release because it adds a feature: no migration, no extractor change. Change
the tag and apply.

### Added

- **A navigation sidebar on screens wider than a phone**: the sections, then your
  categories with the feeds in each, and the number unread beside each category and
  feed that has any. From about 1400px it stays beside the page, and the header's
  section links give way to it. Below that it is a drawer behind a **Menu** button in
  the header. A phone keeps the header and tab bar it had. A category's name opens its
  unread articles, the arrow beside it shows its feeds, and this browser remembers
  which categories you left open. It opens and every link works without JavaScript;
  the counts for each category and feed, and remembering what you left open, need it.
- `GET /unread-counts`, the unread count of each feed and category as JSON, for the
  signed-in reader. The sidebar asks for it only while it is showing, and drawing a
  page does not wait for it.

### Fixed

- The unread badge in the header and tab bar now disappears when marking on scroll
  takes it to zero. The script hid it, and the stylesheet was showing it again.

## [v1.6.1] — 2026-12-17

A patch: no migration, no extractor change. Change the tag and apply.

### Fixed

- **"Sign in with …" and "Link single sign-on" did nothing in the browser.** Both
  are forms whose answer redirects to the provider, and the pages' Content Security
  Policy allowed forms to go to this origin only (`form-action 'self'`). Browsers
  hold a form's redirects to that too, so they silently stayed on the page. With
  single sign-on configured, `form-action` now also allows the issuer's origin;
  without it, the policy is unchanged.

## [v1.6.0] — 2026-12-17

**Adds migration 00027**, so this is a minor release: run the migration Job, then
apply. No extractor change. The migration creates one empty table, `user_identities`.

### Added

- **Sign in with OpenID Connect**, alongside the password. Set `TOME_OIDC_ISSUER`,
  `TOME_OIDC_CLIENT_ID`, `TOME_OIDC_CLIENT_SECRET` and `TOME_OIDC_REDIRECT_URL`
  (all four or none; `TOME_OIDC_LABEL` names the button) and the sign-in page offers
  single sign-on with Authelia, Authentik, Keycloak or any other provider.
  Authorization code flow with PKCE (`S256`), scope `openid` only.
- **Linking an existing account in place**, from **Settings → Single sign-on** or
  with `tome user link <name> --issuer <iss> --subject <sub>`. The account keeps
  its id and everything in it. Identities are matched by `(issuer, subject)` only —
  never by email or username — and an identity linked to no account is refused with
  the same message as a wrong password; no account is ever created by signing in.
  `tome user unlink <name>` and **Unlink** in Settings remove the link, and
  `tome user list` shows it.
- A provider that cannot be reached never stops `tome serve` from starting or
  blocks password sign-in: it is contacted when somebody first presses the button,
  and retried after a failure.

See [Sign in with single sign-on](docs/how-to/sign-in-with-single-sign-on.md).
With no `TOME_OIDC_*` set, nothing changes.

## [v1.5.0] — 2026-11-28

**Adds migration 00026**, so this is a minor release: run the migration Job, then
apply. No extractor change. The migration creates one empty table and backfills
nothing.

### Fixed

- **The rule-change sweep stops offering what it has already tried.** A page no
  extractor can read stays bodyless, and a re-extraction that finds nothing keeps
  the old body. Either way the slot still looked stale, so the sweep queued it again
  every minute, forever: three articles on the instance where v1.4.0 was measured,
  and the same would have happened per reader for anybody whose rule left a page
  unreadable. Each extraction now records the rules it ran under, per article and
  per reader (migration `00026`, `extraction_attempts`), and the sweep skips a slot
  already tried under the rules now in force. A slot is still retried when its rules
  change. Articles affected today are tried once more after upgrading, which records
  them, and are then left alone.
- **A rollout no longer waits for every stored file to be re-owned.** The server,
  the worker and the nightly backup mount the blobs volume with `fsGroup`, and by
  default the kubelet walks every file on it to set that group before the pod may
  start. On the instance this was measured on that was 60,000-odd files on Ceph and
  about six minutes of the v1.4.0 rollout, all of it with no server, because the
  server is `Recreate`. They now set `fsGroupChangePolicy: OnRootMismatch`, so the
  walk happens only when the volume's root has the wrong group — which a volume this
  archive has run on before does not. The first rollout with this change pays the
  walk once more if the root is wrong, and never again after that.

## [v1.4.0] — 2026-11-28

**Adds migrations 00024 and 00025**, so this is a minor release: run the migration
Job, then apply. No extractor change. Both migrations are quick: one index, and an
update of the domain rules written before 00019.

### Fixed

- **Lists load in time proportional to the page, not the archive.** Every list was
  drawn by reading every article the reader could see, joining each one's body,
  picture and feed title, sorting them all and keeping fifty. Migration `00024`
  indexes the reading order, and the stream now chooses its page from articles and
  reading state alone before fetching bodies, pictures and feed titles for those
  rows only. Measured against a copy of a live archive of 10,778 articles: Everything
  from 408 ms to 19 ms, a feed from 87 ms to 20 ms, Unread from 82 ms to 18 ms, and
  each further page of infinite scroll from 411 ms to 22 ms. The difference was
  worst after the server had sat idle for a few hours: those first loads took
  1.3–7 seconds on the live instance, most of it reading from disk the parts of
  the archive these queries no longer touch.
- **The rule-change sweep stopped re-extracting the same articles every minute.**
  Rules written before migration `00019` kept the empty default for
  `ruleset_key`, so every body they had produced looked stale. Each minute the sweep
  queued a full batch of 100 re-extractions that found nothing to do — about 144,000
  jobs a day on the instance where this was found. Migration `00025` computes the
  key those rules always should have had. It matches the key already stored on their
  bodies, so nothing is actually re-extracted.
- **JIT compilation is off for the application's connections.** Postgres was
  compiling every reader query to machine code, because the access-scoping
  predicate inflates their cost estimates, and compiling took longer than running —
  44 of the unread list's 104 ms. Set it back with `?jit=on` in
  `TOME_DATABASE_URL` if you have a reason to.
- **Infinite scroll no longer recounts the whole unread total on every page**, which
  it then never drew. Ordinary pages also no longer count unread per feed when they
  only show the total.

### Changed

- **The bundled Postgres gets 256 MB of `shared_buffers`** (it had the image's
  128 MB) and requests 512 Mi rather than 256 Mi, in both `deploy/base` and
  `compose.yaml`. The part of an archive every page reads no longer fits in 128 MB
  at around ten thousand articles. Applying the change restarts the database pod.

## [v1.3.3] — 2026-11-16

A fix only: no migration, so upgrading is a tag change and an apply — but **the
extractor version changed**, so run `tome reextract` once afterwards.

### Extraction version 9

**A caption a domain rule selects is stored as a caption.** The reader styles a
`<figcaption>` smaller and set apart from the prose, but many sites mark a caption
only with a class, and the sanitizer drops every class — so gallery and lead-image
captions were stored as bare blocks and read at body size. The domain-rule rung now
stores an element as a `figcaption` when an image names it with `aria-labelledby` or
`aria-describedby`, or when a caption class (`wp-caption-text`, a lightbox's
`pswp-caption-content`) sits beside an image. An element holding a picture is never
renamed, and neither is one inside a paragraph.

Only that rung: the extractor libraries discard `figcaption` text when they rebuild a
body, so marking captions ahead of them deleted the captions instead.

Measured over every re-extractable body in a real archive (9,197): **918 change, all
on the one site whose rule this reaches, and no text changes anywhere.**

Run `tome reextract` once after upgrading.

## [v1.3.2] — 2026-11-16

Fixes only: no migration, so upgrading is a tag change and an apply — but **the
extractor version changed**, so run `tome reextract` once afterwards to reach the
articles already in the archive.

### Extraction version 8

**What a reader never sees is removed from the page before any rung reads it.** Two
real shapes stored the same words over and over:

- An author-box plugin ships, inside an inline `display: none`, a list of every post
  its author has written. The extractor kept the author's name from each entry, and
  articles ended with the byline up to a thousand times.
- A lightbox keeps a second copy of each figure's caption beside the image for its
  zoomed view, hidden by the site's stylesheet, so every caption appeared twice.

Elements hidden by an inline `display: none` or `visibility: hidden` now come out,
and so does any element inside a `<figure>` that repeats its `<figcaption>` word for
word. Both act on whole elements, so an image's alt and hover text survive whenever
the image does, and an element holding an image is never taken as a caption's copy.
The `hidden` *attribute* is deliberately left alone: streaming server rendering sends
the finished article inside one and swaps it in from script.

Measured over every re-extractable body in a real archive (9,185): **328 change**,
and none loses an image or a caption.

Run `tome reextract` once after upgrading.

### Fixed

- **A serve error that races shutdown is reported rather than discarded**, by both
  the web server and the metrics listener. After a clean shutdown it is nil, as
  before.

## [v1.3.1] — 2026-10-03

A fix only: no migration and no extractor change, so upgrading is a tag change and
an apply.

### Fixed

- **Marking a list read now goes straight to the unread list.** The confirmation
  used to render its result in place, leaving `/mark-read` in the address bar, so
  the next reload or restored session passed through a redirect before reaching a
  list. A successful mark now redirects to `/` immediately, which also keeps the
  POST out of the history where a reload would offer to resend it. The "Marked N
  articles read" line went with it; the list you land on shows the result. A mark
  that fails still says so in place rather than landing somewhere that looks like
  success.

## [v1.3.0] — 2026-09-08

**Adds migration 00023**, so this is a minor release: run the migration Job, then
apply. No extractor change — nothing stored is re-derived, and the migration
backfills the new column from the bodies already on disk. On an archive of 12,304
stored bodies that backfill writes 7,587 rows and takes a few seconds.

### Added

- **Every list of articles shows the picture the article leads with.** Unread,
  Everything, a feed, a tag, a category, Saved, Starred and the search results, all
  from the row's left edge. The picture is the one this archive already holds: the
  first image in the reader's own body, recorded by migration `00023` as
  `article_content.lead_image_sha` when the body's images are localized, and
  backfilled for the archive that exists. An article whose images are not archived
  yet has no thumbnail and gets one when the worker reaches it.

  Nothing is loaded from the site the article came from — the whole point of
  localizing images is that reading tells no publisher anything, and a list that
  hotlinked would say so on every scroll. Thumbnails are lazy and served from the
  content-addressed, `immutable`-cached `/assets/`, so each one is fetched once
  ever, and a row without a picture uses the full width rather than leaving a
  reserved column: two of every five articles have no image.

  Derived once and stored rather than read out of the body at render time. On the
  live archive, taking it from `content_html` with a regular expression cost 460ms
  against the unread list's 114ms — `content_html` is stored out of line, so it
  drags every body of the page off disk to read its first hundred bytes.
  Reference: [Thumbnails](docs/reference/cli.md#thumbnails).

### Fixed

- **Coming back to `/mark-read` no longer lands on a 404.** Marking a list read
  renders the result in place, which is what puts the count in front of the reader
  who earned it — and leaves `/mark-read` in the address bar. A browser restoring
  that session, or a reader reloading the next morning, asks for it again with no
  list named, and that was a wall in front of somebody whose last action had
  succeeded; installed as a web app, a wall with no back button. It now sends them
  to Unread. A `POST` naming no list is still refused: "mark nothing read" has no
  honest answer.

## [v1.2.2] — 2026-09-01

**No migration and no extractor change**, so this is a tag change and an apply.
Every fix here is in the interface; nothing touches what is stored.

### Fixed

- **The attention queue and the feed list were held to a reading measure.** Their
  tables — six columns and five — were capped at the same width as a paragraph of
  prose, so they scrolled sideways inside a narrow column on a window with room to
  spare. Both now get a width suited to a table, while the prose on them keeps the
  measure the table gives up: the queue's explanatory paragraph, and the feed
  page's import banner. The forms on the feed page were already bounded and do not
  move. The horizontal-scroll rule stays as the safety net for a phone.

  An article's **explanation** and the **accounts** list had it too, through the
  shared `.page` width. Both are named individually rather than widening `.page`,
  since the rest of its pages — Settings above all — are prose and controls that
  the measure is right for. The explanation gets the most room of any page here:
  its ladder is seven columns ending in a sentence per row, and it is the page
  somebody opens when something is already wrong, which is a bad moment to be
  scrolling sideways to read the reason.
- **"Edit" on a domain rule now lands on the form.** The form sits below the table,
  and the link carried no anchor — so pressing Edit reloaded the page, moved
  nothing, and looked like a dead control unless you knew to scroll. Every route to
  it carries the anchor now: the rules table, both links on an article's
  explanation, and the per-row link from the attention queue and the audit.

### Documentation

- **Install on Kubernetes** now says what the `field is immutable` error on
  `tomekeeper-migrate` means — that it is Kubernetes refusing to change an existing
  Job's pod template, that the rest of the apply succeeded and the Deployments did
  roll, and that the remedy is the documented delete-then-apply. The correct
  sequence was already there; what it looks like when you skip it was not.

## [v1.2.1] — 2026-09-01

**No migration and no extractor change**, so this is a tag change and an apply.

### Fixed

- **Editing a domain rule no longer forks it.** "Apply this for everyone" was
  never ticked — not on a blank form, not when opening an existing rule — despite
  its own description promising it is on for an administrator. So the ordinary way
  to change the household's rule (press edit, change something, save) did not
  change that rule: a selector edit silently saved a private copy and left
  everybody on the old one, and a fetch setting was refused with a message that
  did not name the control that would have allowed it. Now on by default for an
  administrator, reapplied when a rule is loaded for editing, and the refusal says
  which control to tick. A POST still carries whatever was actually chosen, so
  turning it off deliberately works as before.

## [v1.2.0] — 2026-09-01

**The extractor version is unchanged at 7 and there is no migration**, so nothing
here needs `tome reextract`. A rule saved through the new field still takes effect
at the next worker start, the same as one written by the CLI.

### Added

- A **User agent** field on the domain rules page, beside the rate and the
  needs-JavaScript flag, and a marker in the rules table when one is set. v1.1.0
  made the setting real but left it reachable only from the CLI or raw SQL, which
  is not somewhere most people will look. Like the other two fetch settings it is
  the household's — a reader's own rule may still set selectors only, since the
  page is fetched once.

### Documentation

- **How to add a domain rule** gained *When a site refuses the default identity* —
  how to tell a User-Agent shape filter from a real robots refusal before writing a
  rule for it, and why the value should carry no version number.
- The same page's *Apply it to what is already stored* covered `tome reextract`
  only, which makes no requests and so can do nothing for an article whose page
  never arrived. It now says how to re-fetch those, which is the step a rule about
  *fetching* actually needs.
- `user_agent` in the data model reference said "Reserved; not yet read". It has
  been read since v1.1.0.

## [v1.1.0] — 2026-09-01

**The extractor version is unchanged at 7, and there is no migration**, so nothing
here needs `tome reextract` and the upgrade is the migration Job plus an apply.

Articles that already failed to fetch are the exception, and they need asking for
by hand: a recorded fetch failure is never retried, so neither a new User-Agent nor
the feed-body fallback reaches one on its own. `tome refetch --yes <ids>` runs both
for them.

### Added

- A domain rule's `user_agent` is now sent to that domain. The column has existed
  since the table did and was never applied to a request, nor settable outside raw
  SQL. It now reaches both the polite HTTP client and the headless renderer, so a
  flagged domain is told the same thing however it is fetched, and `robots.txt` for
  that host is requested under the same identity it is tested against.
- `tome domain-rule set --user-agent <string>`, and the value in `list` and `show`.
  Without the flag the command's replace-in-place upsert silently cleared any value
  already stored.

### Fixed

- A fetch that fails now falls back to the feed's own body. The extraction ladder
  has always had a rung for a page that never arrived — `viaFeedBody` runs when
  there is no stored HTML — but nothing enqueued an extraction for a failed fetch,
  and neither the re-extraction sweep nor `tome reextract --domain` will look at an
  article with no stored page. The feed's copy was therefore unreachable by every
  route. Applies to a robots.txt refusal too: that body came from a feed the reader
  subscribed to, not from crawling the page.

  The failure is still recorded, so the article still appears in the attention queue
  with the reason it could not be fetched. Nothing overwrites a body that already
  exists.

### Why you would use it

Some origins filter on the *shape* of the User-Agent rather than on conduct. Measured
against arstechnica.com on 2026-08-31: `tomekeeper/1.0.1 (+url)` was refused at the
edge with a bare 403 while `Mozilla/5.0 (compatible; SomeBot/1.0; +url)` was served —
the filter rejects honesty, not bots. The remedy is the long-standing
`Mozilla/5.0 (compatible; name; +url)` convention Googlebot and bingbot use, where the
Mozilla token is vestigial and the parenthetical still names the fetcher and how to
reach its operator. The default identity is unchanged, and a rule that claims to be a
person at a browser is still the wrong answer.

## [v1.0.1] — 2026-08-24

### Fixed

- **Backup verification compared the wrong hashes, and said so loudly about healthy
  files.** v1.0.0's manifest recorded what the *database* holds — `articles.raw_blob_sha`
  and `assets.sha256` — and compared stored files against those. But a page is stored
  gzipped while that column is the hash of the page as fetched, and an image is stored
  transcoded while that column identifies the original download. So on the first real
  archive it was pointed at, **5,790 of 6,208 files were reported corrupt and the archive
  was called unusable.** The files were fine; the comparison was meaningless.

  The manifest now records the SHA-256 of every entry as it is written, hashed in the
  same pass that copies it. Verification therefore compares what arrived against what was
  read — which is the failure it exists for — and **every entry is checkable** rather
  than a third of them: 10,789 of 10,789 on the archive that exposed this.

  The database's hashes are still read, for the one question they can answer: which files
  the rows point at, and so which are missing.

  **Archive format 2.** A v1.0.0 archive is refused by `--verify` rather than reported as
  corrupt, since its hashes cannot be compared against anything; `tome restore --force`
  will still load one, because its files and tables were always intact. Take a fresh
  backup.

  Found by running the thing on 10,774 real files, which no fixture had done — every
  fixture wrote bytes the test itself had hashed. There is now one that stores a page
  gzipped while recording the plaintext hash, exactly as the fetcher does, and it fails
  if the old behavior comes back.


## [v1.0.0] — 2026-08-24

### Added

- **`tome backup` writes both halves of the archive as one file, and can prove it is
  whole.** Every table, every stored page and image, and a manifest recording a hash
  for each file the database records one for — so `tome backup --verify` compares the
  copy against what the archive claimed about itself before the copy was made. That
  check needs no database and no configuration, only the file, because "is this backup
  any good" has to be answerable on whatever machine it ended up on.

  **This closes the last gap that could lose the archive.** Until now the automated
  half was a database dump on Kubernetes and nothing else: the blob tree — the fetched
  pages and images, the part that cannot be rebuilt once a site changes or goes — was a
  paragraph in a how-to that a person ran by hand, and had been run once. Worse, the
  documented way of running it silently produced a short copy: a `kubectl run --rm -i`
  streaming a tar delivered 73.9 MB of 307 MB, 37 files of 8,946, and exit code 0.

  It is a command in the binary rather than a recipe per platform, because an archive
  runs under Kubernetes, under Compose, or from a systemd unit, and because the image is
  distroless — no shell, no `tar` — so every recipe necessarily ran outside the
  application in whatever the platform provided. **`--to` naming a directory means the
  command picks the rotating filename itself**, which is how a scheduled job rotates
  with no shell to expand `date` in. With no `--to` it streams to standard output, so
  piping it into `restic` never lands a local copy at all.

  **The order it works in is load-bearing.** The database snapshot is taken first, in a
  repeatable-read transaction, and the tree is walked after it — so every row in the
  archive refers to a file that existed when the snapshot was taken, and anything
  written during the walk is extra bytes rather than a row without its file. The obvious
  order produces exactly that inconsistency for every article fetched while the backup
  runs.

  Two things are deliberately left out, each for a stated reason. The job queue, because
  a restored queue chases articles that may since have been pruned and the schedulers
  rebuild it within a minute; and `goose_db_version`, because a restore migrates before
  it loads. **A table added to the schema without being added to the backup fails the
  backup, by name** — a backup missing a table is otherwise discovered only by the
  restore that needed it.

- **`tome restore`** loads one: it migrates the schema, replaces every table in one
  transaction, resets the id sequences, and unpacks the tree. It refuses a database that
  already holds articles unless `--force`, refuses an archive from a schema it cannot
  reach, and refuses a format from a newer build — all before anything has changed.
  Restoring stays a command and never becomes a route, because it needs the writers
  stopped and nothing inside a running application can arrange that.

- **A backup can be downloaded from the interface**, on the accounts page, for
  administrators only. It is not the export, and the page says so: an export is your
  reading, portable into another reader; a backup is the household's bytes. It streams,
  so it costs the server constant memory whatever the archive weighs.

- **Scheduled everywhere, not just on Kubernetes.** The nightly CronJob now runs
  `tome backup` from the application's own image with the blob volume mounted
  **read-only**; Compose gains a `backup` profile for `docker compose run --rm backup`;
  and the how-to carries a systemd timer whose `ExecStartPost` verifies what it just
  wrote, because a scheduled backup that is never verified is a scheduled hope.

  The Kubernetes backups volume is **20Gi** in the manifests now, up from 5Gi: seven
  rotating archives hold the whole archive rather than just the database. Do the
  arithmetic for your own archive before assuming that is enough — it scales with the
  images.

- **The restore drill runs in CI**, which is what §8 has always asked for and what
  nothing has ever done: back up a real database, restore it into an empty one, diff the
  tree byte for byte, and assert that a truncated archive is refused. The round-trip test
  covers the format; this covers the commands, which is where the last two bugs lived.

**Off-host copies are still yours to arrange, and that is a limit rather than an
omission.** One copy on the same disk as the archive protects against a mistake, not
against the disk. `restic` and `rclone` do that job properly and the how-to shows both;
where the second copy lives is a decision about somebody's own network.


## [v0.17.2] — 2026-08-23

### Fixed

- **A deploy no longer signs you out and breaks your mobile clients either.** The other
  half of the same mistake, found in v0.17.1's own deploy log by the notice v0.17.1
  added: right after saying it would not overrule the reader's name, `tome migrate`
  printed `password set for "tome"` on an account called `jason`.

  Setting a password is guarded by a check that it actually changed, precisely so a
  deploy does not revoke sessions every time. That check looked the account up by
  `TOME_USERNAME` — and after a rename there is no such account, which reads as "no
  password stored", which reads as changed. So every deploy rewrote the password,
  **revoked every browser session**, and rewrote the Fever API key. Worse, it derived
  that key from the configured name: `md5("tome:…")` stored on an account called
  `jason`, a credential for a username that no longer existed, so every mobile client
  was refused with nothing anywhere to explain it.

  The password path now uses the name the account actually has — for the lookup, for
  the key, and in what it prints. Two tests invoke `tome migrate` itself against a
  renamed account, which is what neither bug had: the command was awkward to call, so
  the wiring was never covered while the pieces it wires were.

  **If a deploy has already rewritten your key**, one command repairs it, and it is the
  only way to: the fix above makes migrate correctly leave an unchanged password alone,
  so nothing will rewrite the key on its own. Set the password again explicitly, which
  recomputes the key from the right name — `kubectl exec -i deploy/tomekeeper-server --
  tome user passwd <name>` and type it, rather than passing `--password` and leaving it
  in a shell history.


## [v0.17.1] — 2026-08-23

### Fixed

- **A deploy no longer undoes a rename.** `tome migrate` runs on every deployment and
  wrote `TOME_USERNAME` over the account's name each time, so a reader who renamed
  themselves under **Settings → Your name** — which worked, and survived a sign-out —
  had the old name put back by the next release. Reported from production immediately
  after v0.17.0.

  It was worse than losing the name. Renaming rewrites the Fever API key, because that
  key is `md5(username:password)` and is computed by the client; the reset touched only
  the name, so the stored key still belonged to the *old* username. Mobile clients kept
  working under a name the web interface no longer knew, and a client configured afresh
  with the reset name would have been refused.

  `TOME_USERNAME` now names the account **when it is created** and is ignored
  afterwards, with `tome migrate` saying so when the two differ. Configuration seeds an
  archive; it does not overrule what the people using it have since chosen. The same
  lesson was already learned one field over — setting the password here unconditionally
  used to revoke every session on every deploy, and the fix was to verify first and
  write nothing when nothing had changed.

  **If your account was renamed before v0.17.2**, rename it again under Settings once
  this release is deployed: that rewrites the Fever key to match, which is the half a
  mobile client cannot be told about.


## [v0.17.0] — 2026-08-23

### Added

- **Search finds titles**, not only bodies. An article whose distinctive words appear
  only in its title was unfindable — discovered while running the multi-user
  acceptance drill, where searching "Desktop" for an article titled *An Atari Desktop
  On A Sega* returned nothing, which looked for a moment like a scoping failure. A
  title is the string a reader actually saw in a list, and a body legitimately need
  not repeat it.

  **An article that failed extraction is now findable too**, by the title it does
  have. The body join was an inner join, so the pages this archive could not read were
  also the pages it could not find — and those are exactly the ones somebody goes
  looking for by name.

  A title match ranks above every body-only match. Body ranks are normalized into
  `[0,1)` and a title match adds 1, which is a statement rather than a weighting: if
  the words are in the title, that is the article you meant. Found while writing the
  test — bare `ts_rank_cd` is unbounded, so a body repeating a word forty times had
  been beating the article named after it.

  Migration `00022` adds `articles.title_tsv` and its index. Titles are short, so it
  is a fraction of the size of the index over the bodies.

### Fixed

- **Four pages were unstyled, Accounts most visibly.** `class="page"` was written into
  the markup of Accounts, the extraction explanation, the audit, the reprocess page and
  the set-a-password page — and there was no rule behind it, so they rendered
  full-width with body-font headings and no separation between sections, while Settings
  looked like the rest of the application because it spelled the same intentions out
  under its own class. The pattern now exists once and those pages share it, along with
  the account list's table, the setup link, and the row controls.

  The extraction ladder was worse: its table had no rule at all, and `.won` — the
  class marking the rung that produced the stored body — drew nothing. The winning
  rung is now marked.

  **A test now fails when a template uses a class the stylesheet does not define**,
  with an allowlist naming the classes that are deliberately unstyled and why. Section
  names are hooks that take their appearance from the page; the point of the list is
  that the question gets answered in writing rather than discovered by somebody
  looking at a page that seems unfinished.


## [v0.16.0] — 2026-08-23

### Added

- **A body belongs to a reader.** The first half of tenancy: `article_content` and
  `domain_rules` gained an owner, so two readers can extract one shared page
  differently. Copy-on-write — `NULL` is the household's extraction, which is what
  everybody reads until their own diverges, so a household where nobody writes a
  domain rule stores exactly one body per article as before.

  **The expensive half stays shared.** One poll, one raw page, and one copy of each
  image however many readers hold it — images are 63% of this archive and are
  content-addressed, so they dedupe regardless of who extracted what. Every current
  body is about 10% of the bytes, which is what a reader forking the entire archive
  would cost.

  This is the schema and the read path: the stream, the article, search, the Fever
  API, the export, the saved list and the body chooser all now show a reader their
  own body, falling back to the household's. What *creates* a reader's body is the
  next piece of work; today only promoting does.

  **A domain rule's two halves have different owners.** The content and strip
  selectors decide how a stored page becomes a body, so a reader may hold their own
  and get their own extraction. Whether a page needs a browser, what user agent
  fetches it, and how fast — those decide how it is *retrieved*, and it is retrieved
  once, so they stay the household's. A reader can decide what their copy of a page
  says; not that the archive fetches it twice.

  A reader's rule wins over the household's for that reader **even when the
  household's names a more specific domain**, because specificity orders your own
  rules against each other rather than against somebody else's.

  **Writing a rule now extracts the articles it covers**, and says how many. On the
  domain-rules page an administrator chooses whether a rule is theirs or everybody's;
  a reader always writes their own. The page lists your rules and the household's and
  never another reader's — showing you that somebody has a rule for a host would tell
  you they read it.

  **A sweep re-derives that work every minute as a backstop.** The eager enqueue
  happens in the request that saved the rule and does not happen at all if the worker
  is down — which, with the server and worker as separate Deployments, is every
  rollout, every migration wait and every OOM. Without the sweep a rule saved in one
  of those windows would appear to have been accepted and never be applied to a single
  article. Every other stage of the pipeline already pairs eager enqueueing with a
  sweep for the same reason.

  **`tome reextract --user NAME`** brings one reader's own bodies forward instead of
  the household's. It reaches only bodies they already have — a reader without one
  reads the household's, and giving them a private copy of every article in the
  archive is the opposite of what copy-on-write is for. Applying a reader's rules to
  a host they have no bodies from is a different question, and **Reprocess** on their
  rule's row asks it.

  A reader's extraction writes only their body: not the article's title, not its
  attempt version, not its images' status, not the failure recorded against it, and
  not `index.html` on disk. One reader's selector must not rename an article in
  everybody's list, and their success does not mean the archive managed the page.

- **Accounts have a role, and sessions can be revoked.** The first half of
  multi-user, and on its own it closes a hole that was live: `requireUser` trusted the
  user id sealed in the session cookie without checking that the account still existed,
  so deleting a reader left them signed in until their cookie expired. Nothing leaked —
  every query is scoped to a user id with no rows — but the archive could not actually
  turn anybody out.

  `users.session_epoch` is sealed into the cookie when it is issued and compared on
  every request, so bumping it signs that reader out everywhere at once. That is what
  deleting an account, changing a password, and an explicit sign-out-everywhere all
  need. It buys revocation per reader rather than per device, which is the trade taken
  instead of a sessions table — and the session interface still allows one later.

  `users.role` is `admin` or `reader`, and admin is about changing what everyone
  shares rather than about what anybody may read. The account `tome migrate` seeds is
  an admin, because it is the operator. **An admin-only page answers 404 rather than
  403** to a reader, on the same reasoning that makes another reader's article
  not-found: a 403 confirms the route is there.

  **Everybody is signed out once on upgrade.** The session payload gained a field, so
  credentials issued before it no longer parse. Accepting the old shape would have
  meant assuming an epoch for exactly the cookies the epoch exists to revoke.

- **Accounts, for more than one reader.** An administrator can create accounts, issue
  a link that sets a password, and delete an account — from **Accounts** in the
  interface, or with `tome user` when nobody can sign in to reach it.

  A new account has **no password and cannot be signed in to**, and there is no
  sign-up page. The way it gets one is a **single-use link**: whoever opens it chooses
  the password, so nobody else ever learns it. The link works once, expires after a
  week, and issuing another supersedes it — only a hash is stored, so it is shown once
  and cannot be looked up again. The same link is how a forgotten password is reset.

  **Deleting a reader keeps the archive.** Their subscriptions, tags, highlights and
  reading state go; every article and image stays, because nothing an article is made
  of belongs to a reader. What is left is articles nothing references, which is what
  `tome prune` reports. **The last administrator cannot be deleted or demoted** — an
  archive without one cannot make another through the interface.

- **Forgetting**, under Settings. How long your reading stays yours: after your
  window, articles you have read drop off your lists and the record of having read
  them goes. Anything starred, saved, kept or **highlighted** is never forgotten —
  annotations are the one thing a reader may value more than the article, and deleting
  them on a timer is not a trade anybody asked for.

  **The archive keeps the articles until everybody has forgotten them**, so your
  choice never costs anybody else anything. Forgetting is what releases your claim,
  and the stored copy goes only when no claim is left.

  **`TOME_RETAIN_AFTER_READ` is now the default window rather than a global
  deadline**, and that is a correctness fix as much as a feature: expiry used to
  compare every reader's read time against one archive-wide cutoff, so once windows
  could differ, somebody asking to keep things for a year would have had their claim
  released after the archive's thirty days and lost articles they had said they
  wanted.

  Engaging with an article un-forgets it. Reading, starring, keeping or saving one
  restores the claim — otherwise the archive would be saying "nobody wants this" about
  something you are looking at.

- **Why this article looks like this**, at `/articles/{id}/explain` and from **Why?**
  on any attention-queue row. It runs the extraction over the page already on disk and
  reports which rules applied — yours or the household's — what each step produced,
  and whether what is stored is stale.

  This existed as `tome explain`, which needed a terminal and, on Kubernetes,
  permission to exec into a pod. Once a reader can write their own rules, the person
  who most needs to know why a selector produced nothing is the one least likely to
  have either. The command and the page now call the same function, because two
  implementations of "what would the ladder do" would drift, and an explanation that
  no longer describes the extraction is worse than none. `tome explain --user NAME`
  explains what one reader sees.

- **Change your own name**, under Settings. It asks for your password, and not only
  because a rename changes how you sign in: the Fever API key is derived from your
  name *and* your password and is computed by the client, so renaming without
  rewriting it would leave every mobile client authenticating against a key nobody
  can compute — silently, since the client has no way to be told. It cannot be
  recomputed from the stored hash, which is why the form asks.

- **Delete your own account**, under Settings. Leaving no longer requires asking an
  administrator. Your subscriptions, tags, highlights and reading state go; every
  article and image stays, so nobody else loses anything. It asks first, and asks for
  your password. The last administrator is refused — an archive without one cannot
  make another.

- **Change your own password**, under Settings. It asks for the current one, then
  signs out your *other* browsers and keeps the one you are using: a password change
  that threw you out of your own session would be a poor way to secure an account.

- **Reprocess your archive**, at `/reprocess`, from Settings and from the foot of the
  rules page. Extraction runs again over the pages already stored, with your rules as
  they now stand — nothing is fetched, so it costs nobody's server anything and works
  for sites that no longer exist.

  It counts before it acts, and counts two things separately because they answer
  different questions: the bodies from an older extractor version, which is the
  follow-up to an upgrade, and *all* of yours whatever version they came from, which is
  what a spell of editing rules wants — a rule is data rather than a version, so a body
  it would now change is not out of date by any number.

  **Whose bodies move is the other axis, and the page keeps them apart.** Yours affect
  nobody else. The household's are what every reader sees unless they hold their own, so
  that half is offered to administrators only and **refused** to anybody else rather
  than quietly downgraded to their own bodies. Holding none of your own is the ordinary
  state and the page says so rather than offering a button over a count of zero: copy-on-write
  gives you a body only where your rules produce something different.

- **Bodies worth a look**, at `/attention/audit`, linked from the foot of the attention
  queue and from Settings. The attention queue lists what did not arrive; this asks the
  harder question underneath it — what arrived and is *wrong* — which is the failure
  that removes itself from that queue by succeeding. Three lenses, scoped to the
  articles you can see and to the body each of them shows *you*.

  This existed as `tome audit`, which needed a terminal, and its queries are
  archive-wide — right for an operator maintaining an archive and wrong for a page. The
  command keeps that view; the page answers the reader's question.

  **A page of its own rather than a section of the queue, and that was measured**: the
  three lenses cost about 1.1 seconds over 2,264 bodies, almost all of it the title
  lens. Inlining them would have charged that to every visit to the attention queue,
  including the visits where they find nothing and nothing is shown. So the link is
  always there and the work happens when you ask for it.

  Nothing here is a gate and some of it is meant to be a false alarm — measured over a
  real archive, the title lens flagged seven bodies and not one was a body extraction
  had got wrong. The page says so above the findings, because a list of complaints with
  no stated precision reads as a list of faults.

- **Sign out everywhere**, under Settings. Ends every session signed in as you,
  including the one you are using, for the case where you signed in on a machine you
  no longer control. It asks first, like the bulk mark and unsubscribe do, because the
  content security policy leaves no room for a JavaScript dialog and most of the effect
  is on devices you are not looking at. Mobile clients are unaffected — they hold a key
  derived from your password, not a session, and it says so on the page.

### Removed

- **`tome reextract --since-version`**, the deprecated alias for
  `--target-version`. The name read as an ordering — "everything from version 2
  onwards" — and the selection is "any version other than this", so passing the
  version your bodies were already at selected nothing and reported success. That
  cost an hour once. It goes before 1.0 freezes the CLI rather than being kept
  permanently: a name whose natural reading is a trap is a worse promise to keep than
  a written-down command is to break.

- **`article_content.fs_path`** (migration `00021`), a column nothing ever wrote and
  nothing read. It was meant to record where a body's standalone page went in the
  archive tree; on the live archive it was `NULL` on all 10,161 rows, because the path
  is derived from the article identically at each call site. Dropped rather than
  populated for what 1.0 means: the schema is part of the interface, and a documented
  column that always lies by omission is the same shape as `assets_status = 'pending'`
  being a terminal state wearing a transient label. `assets.fs_path` is a different
  column on a different table and stays.

### Changed

- **Promoting a stored copy is now your choice alone.** It copies the body you picked
  into your own slot instead of changing the shared one, so it decides what you read
  and nothing about what anybody else does.

  Two concrete reasons rather than a preference: an imported body has an importer, so
  one reader's library should not become another reader's article text — possibly of
  a paywalled page they never had access to; and highlights anchor by quoted text
  rather than by body id, so changing a body under somebody could silently strand
  their annotations.

  A promoted copy **stops receiving extraction improvements** until reader-scoped
  reprocessing exists: `tome reextract` brings the household's extraction forward and
  a promoted copy has left that lineage. That is right — one reader's choice should
  not make work for everybody — and it is the one thing the change costs.

- **Changing a password signs out existing browser sessions.** It always disconnected
  Fever clients, because that key is derived from the cleartext; leaving browsers signed
  in meant a password change was no change at all to whoever already had a session.

  **`tome migrate` no longer rewrites a password that has not changed**, which is what
  keeps this from signing you out on every deploy: `TOME_PASSWORD` is a Secret key, so
  the migration Job has it in hand every time it runs, and it used to store it
  unconditionally. It now verifies against the stored hash first and says "nothing
  changed" — and the "mobile clients will need reconnecting" line is finally printed
  only when that is true. Comparing hashes would not work: argon2id salts randomly, so
  the same password never hashes to the same string twice.

- **Every page now shows the signed-in reader's own name.** It read `TOME_USERNAME`,
  which names the account `tome migrate` seeds and nothing else — invisible while
  there was one account and wrong the moment there were two.

- **The sign-in page no longer prefills a username.** It was a kindness on a
  single-user first run and is a disclosure once there is more than one account: it
  names a reader to anyone who loads the page. The "no password is set" hint stayed by
  asking a better question — whether *any* account in the archive can be signed in to,
  rather than whether a named one can — which is the condition it was always about.

### Fixed

- **The fetcher followed redirects into this machine's own network, and no longer
  reaches it at all.** A subscribed feed redirected a poll to `http://127.0.0.1` and
  the fetcher dialed it — found live on 2026-08-23, five attempts over an hour and
  three quarters, with the failure backoff working perfectly around a destination it
  should never have tried. That one hit a closed port. The same path could have
  reached this deployment's Kubernetes API or its Postgres, and a body fetched from
  either would have been stored as an article and rendered in the reading interface.

  **Nothing outside the public internet is fetched now**: loopback, RFC1918 and IPv6
  unique-local, link-local — which is where the `169.254.169.254` metadata address
  lives — carrier-grade NAT, NAT64, the unspecified and broadcast addresses, and the
  reserved ranges. A refusal is not retried, because the address will still be
  internal in twenty minutes.

  Two layers, because they see different things. The redirect check names the hop, so
  a misconfigured feed is diagnosable from the attention queue instead of reading as
  "connection refused" against an address nobody typed. The dial hook judges every
  address the resolver returned, whoever asked and however they got there — which is
  what also closes a reader pasting an internal address into **Save a page** or
  **Add a feed**, and DNS rebinding, where the URL is honest and the answer is not.

  `TOME_FETCH_ALLOW_PRIVATE` opens named networks, addresses or host names, for
  somebody archiving something on their own network, and is empty by default. A
  misspelled entry fails at startup rather than silently matching nothing.

  **The headless browser is not covered**, and that is stated rather than assumed: a
  rendered page is fetched by Chrome in its own Deployment, so restricting where
  *that* can reach is a NetworkPolicy rather than anything this code can express.

- **`tome domain-rule set example.com --selector .post` now saves the rule** instead
  of printing usage. Go's flag parsing stops at the first non-flag word, so anything
  after the domain was a stray argument — and the same trap silently dropped
  `--base-url` from `tome user link jane --base-url …`. Both take their argument from
  wherever it appears now. It was documented as "flags first" for two releases, which
  is a way of asking every reader to remember something the program can simply
  accept.


- **A fetch that ran out of time could not record that it had.** Every job gets a
  context with a one-minute deadline, and the failure was written through that same
  context — so the one outcome that could never be stored was the one where the time
  ran out. The article stayed `pending` with no reason against it, which is a state the
  attention queue does not list, and the fetch scheduler enqueues every `pending`
  article it finds. Found on this archive as one article whose host had stopped
  answering: four days, seventeen attempts, each one failing at the write rather than
  at the fetch, and nothing anywhere saying so.

  Outcomes are now written on a context detached from the job's own deadline. A page
  that does not arrive in the time allowed lands in the attention queue like any other
  failed fetch, with "the fetch ran out of time" against it rather than the name of a
  Go value, and `tome refetch` is the way back.

  **A worker shutting down mid-fetch is still not the page's failure.** That case is
  told apart from running out of time and left alone, because River hands an
  interrupted job to the next worker that starts — recording it would have permanently
  failed whatever was in flight during every rolling restart.

- **The audit lenses judged an article rather than a body**, which was right until an
  article could have two current bodies and wrong from the moment one could. With a
  reader's fork beside the household's extraction, the title lens counted the title's
  words twice, treated "some body mentions the title" as good enough — so one sound body
  hid a broken one — and reported the same finding once per body. Each lens now judges
  one body, and "a body more than one article shares" counts distinct *articles*, so a
  fork that happens to match the household's byte for byte is no longer reported as an
  article sharing a body with itself.

- **Fetching a page again now comes back to the page you were on.** The button posted
  where it came from and nothing read it, so every one of them landed on the attention
  queue — which threw a reader off the audit page after the first of four fixes. The
  destination is matched against a fixed set rather than followed, because a redirect
  built from what a form posted is an open redirect.

- **A precision figure in v0.15.0's notes was wrong.** They said the title lens flags
  seven bodies on this archive and "about three are real". That was inferred from word
  counts and domains rather than read; reading all seven refuted it — not one is a body
  extraction got wrong. Two are artifacts of the URL-title bug fixed in the same release,
  and the rest are two podcast episode pages, a link roundup, a digest in Russian, and a
  store homepage with no article in it. The corrected numbers argue the same conclusion
  harder: as a rejection rung the lens would have discarded a 16,249-word body and five
  legitimate ones to catch nothing.

## [v0.15.0] — 2026-08-22

### Added

- **`tome audit`** reports stored bodies that may not be what they claim to be. The
  failed-fetch queue answers *what did not arrive*; this answers *what arrived and is
  wrong*, which nothing asked until a re-fetch stored a site's cookie consent dialog as
  a 410-word article and, by succeeding, removed it from the queue.

  Three lenses: bodies sharing no distinctive word with their title, bodies that more
  than one article shares, and titles that are URLs.

  **None of them is a gate, deliberately.** Measured over this archive's 2,211 bodies,
  the title lens flags seven and about three are real — as a rejection rung it would
  have thrown away a 16,249-word body because that article's title was percent-encoded.
  A check with a third of the precision it needs is worse than no check when its action
  is to discard an article. So it prints and changes nothing.

  It looks only at the `trafilatura` and `readability` rungs, which choose a block of a
  page and can therefore choose the wrong one. A `domain_rule` body was 217 for 217
  here — a hand-written selector cannot wander — and a `page_images` body is a picture
  with no prose to match, so flagging comics would bury the list.

### Fixed

- **Titles that are URLs are no longer permanent.** `UpdateArticleMetadata` fills gaps
  only, which is right — a feed's title is a choice somebody made — but a URL is not a
  choice anybody made, and treating it as one left twelve articles titled with their own
  address, one of them 16,249 words under `eBPF%20and%20the%20Cilium%20Datapath.pdf`. A
  placeholder title now counts as a gap, so the page gets to replace it and a
  `tome reextract` repairs the existing ones with no new command. The importer also
  decodes an escaped filename rather than storing the escapes.

- **CI failed the DCO check on a commit that was correctly signed.** The check compares
  against `github.event.before`, which a force-push leaves naming a commit that was
  rewritten away — absent from a fresh clone, so the range would not resolve and the
  step failed. Amending a signed commit is not a missing sign-off, and the message
  pointed at the sign-off rather than at the range, sending the maintainer looking for a
  mistake he had not made. An unresolvable base now falls back to the pushed tip, the
  same way a branch's first push already did, and says which commit it settled for.

- `tome refetch` reported "Queued 8 fetchs". `plural` appended a bare `-s`, which is
  wrong after a sibilant, so the helper now takes `-es` after ch, sh, s, x and z.

### Changed

- **stackoverflow.blog is no longer marked as needing a headless render.** The flag was
  true of the posts that motivated it — a direct fetch of them measures 2,432 and 2,745
  visible characters against posts thousands of words long — but the browser cannot
  reach them either: rendering lands on the site's cookie consent gate, so the captured
  DOM carries the consent dialog and readability lifts *that* as the body. The result
  was a confident 410-word article that was a cookie notice, which also took the
  article out of the failed-fetch queue. A visibly bodyless article is the better
  failure. The rule's notes carry the measurements and what would let it be turned back
  on: a renderer that dismisses the consent gate, or waits for the article to hydrate.

## [v0.14.0] — 2026-08-21

### Fixed

- A test proved the wrong thing intermittently, failing about half of CI's runs on
  master. `TestAPageIsFetchedAgainOnlyWhenAsked` asserted that an ordinary enqueue
  does not re-fetch a page the archive already has — through the job queue, where
  fetches are unique per article across every non-terminal state. Proving the worker
  declined therefore required the previous fetch to be finished first, and a stored
  body does not show that: extraction is enqueued by the last statement of the fetch's
  own work, before it returns, so the extract job can run to completion while the
  fetch job is still `running`. The insert was refused as a duplicate and the test
  said so rather than passing on it. The refusal is now proved by calling the worker
  directly, which needs no timing at all; the queue keeps the half it is good for.

### Added

- **`tome refetch <id>...`** does from a command what the failed-fetch queue's button
  does per row. A repair is rarely one article: a site whose image URLs expired takes
  every article from that site with it, and a domain flagged for a browser after the
  fact takes everything fetched before the flag. Reports by default and queues only
  with `--yes`, because every article costs one request to somebody else's server.

- **`tome prune`** collects the residue unsubscribing leaves: articles no feed
  references and nobody has acted on. Retention cannot reach them — it only ever
  expires articles that were *read*, so one that arrived, was never opened, and then
  lost its feed is never expirable at any setting — and unsubscribing deliberately
  deletes no articles, because re-subscribing relinks them by canonical URL. So
  nothing had ever collected them.

  It **releases bodies**, exactly as retention does, rather than deleting article
  rows: the archive keeps knowing the article existed. Anything read, starred, saved,
  or imported is never a candidate, and an imported body is refused for the reason
  retention refuses it — it may be the only surviving copy of a page that is gone.

  **Reports by default and acts only with `--yes`** — the opposite convention to
  `reextract --dry-run`, deliberately: re-extracting is free and reversible, while
  this releases bytes that would have to be fetched again. It reports the bytes rather
  than only the count, because "prune 812 articles" is not a decision anybody can take
  and "recover 140 MB" is.


## [v0.13.0] — 2026-08-21

**Adds a migration.**

### Added

- **Fetch a page again**, from the row in the failed-fetch queue where the problem is
  noticed. Extraction runs over stored bytes, so when the bytes themselves are wrong
  no amount of re-extracting helps and only the origin can — two live cases: a site
  whose images sit behind URLs that expired before a rule existed, and a page that
  needed a browser before anybody flagged the domain. A flagged domain is handed to
  the browser on the way through, which is what makes it the fix for the second.

  Never automatic. The fetch worker still refuses a page it already has unless asked,
  because a re-fetch is a request the origin did not need to serve, and nothing in
  the pipeline asks. A POST rather than a link, so no crawler or prefetcher can spend
  the request for you.

  The page is **overwritten in place**, at whatever path the article already points
  at. Recomputing it would usually agree, but a directory is named after the article's
  title and extraction fills that in after the first fetch — so a re-fetch would put
  the new page in one directory and leave the `index.html` and localized images in
  another.

### Migrations

- **00014** drops `feeds.category`, which `00013` superseded and deliberately left
  behind. It was kept because the schema guard treats a newer database as safe on the
  grounds that an older binary works against a superset schema — true only while
  migrations are additive. It is safe to drop now that no deployable binary reads it.

## [v0.12.1] — 2026-08-21

### Fixed

- **The unread count no longer drifts while you read.** It is shown in four places —
  the document title, the nav badge, the tab bar badge and the installed app's icon —
  and every one of them was rendered at page load and then left alone, so marking
  articles read by scrolling silently made all four wrong until the next navigation.
  The response now carries the fresh total and the page applies it everywhere.

  Fixing only the app icon was the obvious small change and would have been worse:
  two numbers on one screen that disagree read as a broken count, where four equally
  stale ones read as a page that needs reloading.

  The count also re-asserts itself on the app icon when the app returns to the
  foreground, since the platform may have cleared it while away.

## [v0.12.0] — 2026-08-21

**Adds a migration.**

### Added

- **Categories can be created, renamed and deleted from the interface.** A category
  used to be free text on a subscription, existing exactly as long as some feed
  claimed it — so there was no object to create, an empty folder was impossible, and
  renaming one meant rewriting every feed in it.

  **Deleting asks what happens to the feeds** — leave them filed under nothing, move
  them to another category, or unsubscribe them — and **no answer touches an
  article.** Nothing in this project deletes one, and an article has no category of
  its own to lose: it is derived through `feed_items` to the feed that carried it, so
  refiling a feed moves everything it ever brought in. The unsubscribe option says
  plainly that the archive is kept *and* that anything never opened stops being
  listed, which is the same consequence unsubscribing one feed has always had.

  The nameless bucket is deliberately not manageable. It is the absence of a category
  rather than one named for absence, so there is nothing there to rename or delete.

- **The feed form offers the categories that exist, and an explicit "no category".**
  It was a free-text field with suggestions, on the grounds that a category existed
  only because some feed claimed one — there is a list now. The old arrangement also
  had a real gap: filing a feed under nothing meant *emptying* the field, which
  worked and which nobody discovered. A companion field still names a new category,
  and a typed name wins over the picker, which the form says out loud.

### Fixed

- **Renaming a category no longer reshuffles a synced client's folders.** The Fever
  group id was a hash of the category's *name*, because the protocol requires an id
  and there was no row to take one from — so a rename made the old folder vanish from
  a client and a new one appear holding the same feeds. Clients cache folder
  membership against those ids. The id now belongs to the category, and 57 lines of
  hashing and collision-rehandling are gone.

### Migrations

- **00013** adds `categories` and `feeds.category_id`, backfilling from the old
  column. `feeds.category` is deliberately **not** dropped: `internal/db`'s schema
  guard treats a database newer than the binary as safe on the stated grounds that
  "the old binary's queries still work against a superset schema", which is true only
  while migrations are additive. Dropping it would leave an older binary passing the
  guard and then failing on every query naming it — the outage that guard exists to
  prevent, from the other direction. It is frozen at the backfill and droppable once
  no deployable binary reads it.

## [v0.11.0] — 2026-08-21

### Added

- **Pull down from the top to reload**, on any page. It follows the reload control,
  which is the same thing `r` does — installed on a phone there is nothing else that
  can ask for newer articles: no address bar, no reload button, and no
  pull-to-refresh of the platform's own in a standalone window. The comment on that
  control has said so since it was written.

  It reloads the page and does **not** poll the feeds. That control is on the Feeds
  page and labeled, because it costs every subscribed site a request, and a gesture
  this easy to perform must not be the one that spends them.

  Where the browser has its own pull-to-refresh — Android's does — it is now
  suppressed, so the two cannot both fire and reload twice. In a standalone window
  there was never one to suppress, which is the case this exists for.

  The header follows the finger and the reload glyph turns as the pull completes;
  past the threshold the control highlights, the same way the mark-read control does
  at the end of a list. Which gesture fires is decided by direction while the drag is
  happening, so a long diagonal cannot satisfy both the swipe and the refresh and
  navigate twice.

## [v0.10.1] — 2026-08-21

### Fixed

- **A text size no longer changes the layout width.** Every step now gets the column
  the largest step produced, which is what it was asked for after use. The widths are
  pinned to that step's value and divided back out by whatever scale is in force, so a
  column follows the reader's *browser* font size but not their chosen text size —
  changing the text size changes the text and nothing else.

  This reverses the reasoning the preference shipped with, which grew the column with
  the type to hold roughly 68 characters per line. It no longer holds: the largest step
  gives nearer 71 characters and the smallest nearer 97. A stable layout was preferred
  to a stable measure, deliberately, and it is written down so nobody restores the old
  behavior thinking it was an oversight.

  The sign-in box still hugs its content — nobody is signed in there, so there is no
  chosen size to honor. Breakpoints needed no change: `rem` inside a media query
  resolves against the browser's initial font size rather than the root element's, so a
  text size cannot move one.

## [v0.10.0] — 2026-08-21

**Adds a migration.**

### Added

- **A text size preference in Settings**, four named steps. Like the palette it is a
  column on `users` rendered into the first paint rather than a cookie read by
  script — and for a sharper reason: a size applied after layout reflows the whole
  page under somebody who has started reading it.

  It scales the **root** font size as a percentage, so one number moves every view
  and it multiplies whatever font size the browser is already set to instead of
  replacing it. **Layout widths stay put** — they are pinned to the widest step's
  value, so changing the text size changes the text and nothing else. Archived
  standalone pages keep their own typography, as they must: they have to open with
  none of this running.

### Fixed

- **The interface overrode the browser's own font-size setting.** `body` was pinned
  at `16px`, so everything inheriting from it ignored a reader who had already asked
  their browser for larger text. It is `1rem` now. This changes rendering for anyone
  whose browser font size was not the default — in their favour.
- **The article had four supporting type sizes pretending to be distinct.** The
  byline at 12.8px, the outbound link at 13.6, the image notice at 13.6 and captions
  at 14.2 — 1.4px apart on a phone, which reads as one size with rounding errors —
  and none of them moved when the body did. Now one supporting tier derived from the
  body, so the article holds its proportions at every width and every size step.
  Three levels rather than four is deliberate: four do not fit in the range a phone
  has available.

## [v0.9.0] — 2026-08-21

### Fixed

- **The README generated an unusable Postgres password about 40% of the time.** It
  still said `openssl rand -base64 24`, which was corrected in
  [Install on Kubernetes](docs/how-to/install-kubernetes.md) and nowhere else:
  base64 contains `/`, and a `/` ends the authority section of
  `postgres://tome:PASSWORD@host/db`. 32 base64 characters carry one with
  probability 1 − (63/64)³². The other two secrets on that line are not put in a
  URL and stay base64. `scripts/check-release.sh` reads `deploy/` and
  `compose.yaml` only, so nothing was ever going to catch this but reading it.

### Added

- **Swipe left-to-right on an article to go back to the list.** Follows the same
  link `u` does, so there is one way back rather than a second implementation of
  one. Left-to-right because that is the direction the whole device uses for this;
  right-to-left deliberately does nothing, since previous and next are buttons and
  the article nav sits at both ends of every article.

  It gives up if the drag turns into a scroll — judged on the way, not at the end,
  because reading is mostly vertical scrolling — and a drag that begins inside
  something scrollable sideways is left alone, so the wide code blocks and tables in
  archived bodies stay usable. The article follows the finger while you drag, which
  is the only feedback available: the nav it would otherwise highlight is off screen
  from the middle of an article.

- **`task test:js`** — the touch gestures, run against a stub DOM by node and
  nothing else. No package.json, no framework, no build step. It earned its place
  immediately: two of the six guards it now covers turned out to be untested by the
  sequences written first, which the neuters found and hand testing could not.

## [v0.8.0] — 2026-08-21

### Fixed

- **`scripts/check-release.sh` could silently stop checking an overlay.** It read
  the version pin through a two-line window after the image name, so a comment
  written in between pushed the pin out of view — and an unparsed override was
  *skipped*, not failed. A half-finished version bump would have passed, with no
  trace but a count in a pass message dropping from 3 to 2. It now reads the whole
  image entry, and recognizes a `digest:` pin as the other legitimate way to name
  an image rather than as an absence.

### Added

- **A list can be marked read from its end, and on a touch screen by pulling past
  the bottom.** The control beside the heading is the wrong one to reach for after
  reading forty pages — it is forty pages up — and marking read as you scroll can
  never reach the last screenful, because those rows never leave over the top edge.
  So the bottom of a list was exactly where a reader had finished and had nothing to
  say it with.

  Both controls are the same request and the same two-step confirmation; there is no
  second path to the write. The pull gesture follows the link rather than posting,
  so an accidental pull costs a page you navigate away from. With no JavaScript the
  control is still there to tap.

  The end-of-list control is drawn by whichever render reaches the end — the
  document for a short list, the last appended fragment for a long one — because
  rows are appended as they are revealed and nothing fixed in the document is ever
  at the bottom. Its unread count is counted on that final page only, not once per
  page on the way down.

## [v0.7.0] — 2026-08-21

Two corrections to v0.6.0, both found by running it against a real archive rather
than by reading it. **Adds a migration.**

### Extraction version 7

**Version 6 reached one of the ten strips it was written for.** It matched a short
slug against an image's whole file name, which was generalized from a single
example: the site in question names its files `171-err.png`, and only one strip
happened to be `10x.png`. The signal it missed was the folder —
`/2020/err/171-err.png` — so a short slug is now matched against any complete
**path component**, which is what "strong enough a claim to trust" actually meant.

Measured over every article in a real archive whose slug is under four characters,
which is the only set this branch can affect: **7 gained their strip, nothing else
changed.**

Run `tome reextract` once after upgrading.

### Fixed

- **A reprocess that produces nothing no longer files an article that already has a
  body as a failure.** A version bump runs the current ladder over every stored
  page, and a body produced by older behavior may simply not extract again — the
  reader still has the article and nobody can act on it. The version 6 catch-up run
  put eight such articles into the attention queue in one pass, hours after
  `00010` cleared out the last set. Same emptiness as that fix, arriving from the
  other direction.
- `store.Article` now carries `extract_attempt_version`, which until now was
  written and read only by the query that selects articles to reprocess. A column
  nothing reads is a shape of bug this archive has already found twice.

### Migrations

- **00011** repeats `00010`'s correction for the rows the version 6 run left
  behind. Same conditions, same reasoning: a stored page proves the fetch worked,
  and an imported body over a genuinely failed fetch keeps its failure.

## [v0.6.0] — 2026-08-21

Draining the extraction tail: seven domain rules, one rung that could not see short
slugs, and a queue that would not empty when you fixed it. **Adds a migration**, so
upgrading is the migration Job and then the apply.

The rules themselves are data rather than code — they live in the `domain_rules`
table and are set with `tome domain-rule set`, so nothing here ships them. What
shipped is the two things the rules could not fix by themselves.

### Extraction version 6

A slug too short to match as a substring is now matched against an image's whole
file name rather than discarded. The four-character floor was standing in for "is
this claim strong enough to trust", and an exact file name is a strong claim at any
length — so the rung written for image-only pages could not reach a strip at
`/2025/10x` named `10x.png`. Ten of them on a real archive, on a site where the
file name is always the slug.

Run `tome reextract` once after upgrading.

### Fixed

- **An article rescued from a page already on disk no longer stays in the attention
  queue forever.** An extraction that produces nothing is recorded as a *fetch*
  failure, and nothing ever took that back once a domain rule found the body. On a
  real archive, 409 articles with a good current body were still listed as failed,
  314 of them extracted by a rule. A queue that does not empty when you fix things
  is a queue people stop reading. The failure is now retired whenever an extraction
  becomes an article's current body and a stored page proves the fetch itself
  worked; an imported body whose page fetch genuinely failed keeps its failure,
  because the archive really is missing that page. Migration `00010` does the same
  correction once for everything extracted before this.
- **`tome explain` no longer reports a rule that matched something too short as a
  rule that matched nothing.** Those want opposite remedies — the page's markup
  versus the length floor — and the explanation sent every rejection to the first.

## [v0.5.0] — 2026-08-21

One fix, and it is the one worth upgrading for: extraction improvements can finally reach
the articles they were written for. **Adds a migration**, so upgrading is the migration Job
and then an apply — and then one `tome reextract` to collect the backlog.

### Fixed

- **`tome reextract` could not reach an article that produced no body**, which is the most
  expensive bug found in this project so far. Candidates were selected by comparing the
  extractor version that produced an article's *body* — so an article with no body was
  never a candidate, and **every extraction improvement since the second milestone
  silently skipped exactly the articles improvements are written for.**

  Measured when it was found: **343 articles with a stored page and no body, 280 of them
  webcomics from a single host** — and the image rung added three versions earlier
  archives them today. Their pages had been on disk since the first poll with nothing able
  to point at them.

  Failures now record the version that attempted them, so the same "other than this
  version" comparison works for both outcomes. **A one-off `tome reextract` after taking
  this release picks up the backlog**; it touches no origin server, as ever.

### Migrations

- **00009** adds `articles.extract_attempt_version`. Nullable, and compared with
  `IS DISTINCT FROM` rather than `<>` — `NULL <> '5'` is NULL, not true, so a plain
  inequality would have excluded every article the column was added to reach. That is the
  same shape of silent-exclusion bug it fixes, which is why it is called out here.

## [v0.4.0] — 2026-08-21

Headless rendering explains itself. Everything here came out of walking through what a
user actually sees when they add a site that turns out to need a browser — and finding
that the answer was mostly "nothing". **Adds a migration**, so upgrading is the migration
Job and then an apply.

### Added

- **The failed-fetch queue now says which remedy a page wants.** Each row reports how much
  visible text the *served* page carried: a few hundred characters is a JavaScript shell
  that wants a browser, thousands is a page whose structure defeated the extractors and
  wants a CSS selector. Those have opposite fixes and both used to read as "extraction
  produced no content", so telling them apart meant running `tome explain` against a pod.
- **"Waiting" is a state.** An article whose domain is flagged for rendering when no
  browser is reachable stays retryable *and* says so — in the queue, and as a `waiting`
  badge in the reading list. It previously sat pending forever, retried every minute,
  invisible to the queue, and badged `queued` with the tooltip "the worker has not reached
  this page yet". It had.
- The domain-rules page explains what flagging a host for JavaScript actually does, and
  what happens when no browser is deployed. It used to say rendering did not exist.

### Changed

- **The headless browser now runs by default** (one replica, ~256Mi idle) instead of
  scaled to zero. Deliberately spending memory on a feature most archives never use,
  because the alternative is a checkbox that silently does nothing: the reader who flags a
  domain and the administrator who can scale a Deployment are not the same person, and
  multi-user widens that gap. Scale it to zero to turn it off — flagged articles then wait
  visibly rather than failing.

### Migrations

- **00008** adds `articles.page_visible_chars`. Nullable, because NULL means "not measured
  since this existed" and a default of zero would have claimed every article in the archive
  served an empty page.

## [v0.3.0] — 2026-08-20

Sites that build their pages in JavaScript can be archived. **This release adds a
migration**, so upgrading is the migration Job and then an apply — not a tag change.

### Added

- **Headless rendering**, for the sites that send an empty shell and build the article
  in JavaScript. A stock `chromedp/headless-shell` Deployment ships **scaled to zero**;
  the worker renders a page only when a domain rule flags the host `requires_js` *and* a
  browser is reachable, so either alone does nothing. `requires_js` has been a column an
  operator could set and nothing could read since the schema was written; it now works.
  See [Enable headless rendering](docs/how-to/enable-headless-rendering.md).
  - **Rendering happens at fetch time, not as a rung of the extraction ladder.** What
    gets stored is the DOM the browser built, so extraction stays offline and
    `tome reextract` improves rendered articles without re-fetching anything — which a
    rendering rung would have made impossible.
  - Renders run on their own River queue at `TOME_RENDER_CONCURRENCY` (default 1), so a
    page whose script never finishes cannot consume the pool that polls feeds.
  - Images, media and fonts are refused **by resource type**, the archive's own
    User-Agent is sent, and robots.txt is checked before the browser starts. The
    unavoidable residue — the page's own JavaScript runs — is documented rather than
    glossed over.
- `TOME_RENDER_BROWSER_URL` and `TOME_RENDER_CONCURRENCY`.

### Changed

- `tome explain` reports whether a page came through a browser, and labels the feed
  body's size as markup — the ladder measures its *text*, and two unlabelled counts on
  adjacent lines read as a contradiction.

### Fixed

- **A rejected feed body reported "0 characters" whatever its length.** The rung zeroed
  its result before the explanation was built, so a body that missed the 200-character
  floor by one looked identical to one with no text at all. It now reports what it
  measured — 134 characters, on the article that exposed it. Extraction output is
  unchanged, so no `extract.Version` bump.
- `tome explain` announced any lookup failure as "no article N", including a schema
  older than the binary. A missing column now says so.

### Migrations

- **00007** adds `articles.browser_rendered`. Recorded at fetch time rather than
  inferred from the domain rules in force when somebody asks, because rules change.

## [v0.2.0] — 2026-08-20

Mobile clients can read the archive. No migration, so upgrading is a tag change and
an apply — but see the note under Changed about `TOME_SESSION_KEY`.

### Added

- **The Fever API**, so mobile RSS clients can read the archive. `POST /fever/`,
  authenticated with `api_key` — MD5 of `username:password`, the credential the
  protocol specifies and the reason `users.api_key` has existed since the schema was
  written. Groups, feeds, items, the two id-list sync calls, and marking an item, a
  feed or a group read. What a client gets in the `html` field is the **extracted
  body**, not the summary the feed shipped, which is the entire point.
  See [Fever API](docs/reference/fever-api.md) and
  [Connect a mobile client](docs/how-to/connect-a-mobile-client.md).
- **Signed asset URLs.** `GET /assets/…` now accepts either a session, as before, or a
  `sig=` this service issued. A Fever client renders a body in its own view with no
  cookie, and an `<img>` tag cannot carry a POSTed credential, so without this every
  picture in every client is a broken image icon. The signing key is derived from
  `TOME_SESSION_KEY` with its own HKDF label, so there is nothing new to configure —
  but rotating that secret now invalidates outstanding image URLs along with every
  session, and clients recover by re-fetching bodies. URLs last 30 days.

No migration. `users.api_key` was already there.

### Changed

- `TOME_SESSION_KEY` now derives two independent keys rather than one. Generating one
  at startup, which happens when the variable is unset, therefore also invalidates
  synced image URLs on every restart — the startup warning says so.

### Fixed

- **An import of a truncated export could run forever.** Running out of input was
  treated as a recoverable per-record problem, and since a decoder at the end of its
  input cannot advance, the adapter reported `record N: unexpected EOF` with `N`
  climbing until the process was killed. Both adapters, both the CLI and the upload.
  It was latent rather than new: the standard library reports a truncation as one of
  two unrelated error values depending on where the cut falls, and which one it uses
  moved in Go 1.27, so the shape the fixtures held was the one that stayed fatal.
  Running out of input is now fatal in either shape, which is what the two-pass import
  has always promised.
- **A truncated export now says the file is incomplete rather than naming a record.**
  A file cut between records has no bad record to point at, and the number it landed
  on was one past the end — "record 3" of a two-record file, which sends whoever is
  holding a half-downloaded library looking for something that is not there.

## [v0.1.0] — 2026-08-20

First tagged release. Everything below has been running against a real archive of
about 2,100 articles from 66 feeds (2,131 at the time of writing).

### Added

- **Feeds.** RSS, Atom and JSON Feed polling with conditional GET, per-feed
  adaptive intervals between 15 minutes and a day, exponential backoff, and
  auto-disable after 20 consecutive failures. OPML import from the CLI or by
  upload. Add a feed by pasting a site address — it follows the page to the feed
  it advertises and reports what it carries before you subscribe. Edit, unsubscribe,
  sort and filter the list; check every feed now rather than waiting.
- **Choosing how often feeds are checked.** A general cadence in Settings and an
  override on any one feed, with the feed's own setting winning. Neither can poll
  more often than `TOME_POLL_MIN_INTERVAL`.
- **Archiving.** Every article's page is fetched, the readable body extracted
  through a five-rung ladder, images localized and transcoded, and the result
  written to disk as a standalone page that opens in a browser with nothing
  running. Bodies are immutable and versioned; `tome reextract` re-runs extraction
  over stored pages without touching any site.
- **Reading.** Unread, everything, per-feed, per-category and per-tag lists with
  keyset pagination, full-text search across the archive, starring, saving,
  highlights, an attention queue for what did not come through cleanly, and
  mark-as-read on scroll. Six palettes plus a neutral default. Installs to a home
  screen and draws its own navigation there.
- **Typography.** Literata for prose and Inter for the interface, both shipped with
  the binary rather than named in a stack.
- **Politeness.** Per-host rate limiting, `robots.txt` honored for article and
  asset fetches (and deliberately not for feed polls), an honest `User-Agent`, and
  `Retry-After` obeyed inline up to five seconds.
- **Import and export.** A Wallabag library reads in; the whole archive writes out
  as one file the importer reads back.
- **Operations.** Kubernetes manifests including PostgreSQL, a migration Job, a
  nightly `pg_dump` CronJob and an `await-schema` initContainer; Docker Compose for
  a single machine; Prometheus metrics on a port that is deliberately not routed;
  `/healthz` and `/readyz` that distinguish liveness from readiness; and a schema
  check that refuses to serve against a database older than the binary.

### Known gaps

- **No Fever API yet**, so mobile clients cannot connect. Planned for 0.2.
- **Single user.** The schema is user-scoped throughout, but nothing creates a
  second account.
- **Blob replication is manual.** The nightly dump covers the database; the archive
  directory is yours to replicate. See
  [Back up and restore](docs/how-to/back-up-and-restore.md).
- **JavaScript-rendered sites are not archived.** No headless browser, by choice.

[Unreleased]: https://github.com/runlevel-six/tomekeeper/compare/v1.10.0...HEAD
[v1.10.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.9.0...v1.10.0
[v1.9.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.8.0...v1.9.0
[v1.8.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.7.0...v1.8.0
[v1.7.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.6.1...v1.7.0
[v1.6.1]: https://github.com/runlevel-six/tomekeeper/compare/v1.6.0...v1.6.1
[v1.6.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.5.0...v1.6.0
[v1.5.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.4.0...v1.5.0
[v1.4.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.3.3...v1.4.0
[v1.3.3]: https://github.com/runlevel-six/tomekeeper/compare/v1.3.2...v1.3.3
[v1.3.2]: https://github.com/runlevel-six/tomekeeper/compare/v1.3.1...v1.3.2
[v1.3.1]: https://github.com/runlevel-six/tomekeeper/compare/v1.3.0...v1.3.1
[v1.3.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.2.2...v1.3.0
[v1.2.2]: https://github.com/runlevel-six/tomekeeper/compare/v1.2.1...v1.2.2
[v1.2.1]: https://github.com/runlevel-six/tomekeeper/compare/v1.2.0...v1.2.1
[v1.2.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.1.0...v1.2.0
[v1.1.0]: https://github.com/runlevel-six/tomekeeper/compare/v1.0.1...v1.1.0
[v1.0.1]: https://github.com/runlevel-six/tomekeeper/compare/v1.0.0...v1.0.1
[v1.0.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.17.2...v1.0.0
[v0.17.2]: https://github.com/runlevel-six/tomekeeper/compare/v0.17.1...v0.17.2
[v0.17.1]: https://github.com/runlevel-six/tomekeeper/compare/v0.17.0...v0.17.1
[v0.17.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.16.0...v0.17.0
[v0.16.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.15.0...v0.16.0
[v0.15.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.14.0...v0.15.0
[v0.14.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.13.0...v0.14.0
[v0.13.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.12.1...v0.13.0
[v0.12.1]: https://github.com/runlevel-six/tomekeeper/compare/v0.12.0...v0.12.1
[v0.12.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.11.0...v0.12.0
[v0.11.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.10.1...v0.11.0
[v0.10.1]: https://github.com/runlevel-six/tomekeeper/compare/v0.10.0...v0.10.1
[v0.10.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.9.0...v0.10.0
[v0.9.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.8.0...v0.9.0
[v0.8.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.7.0...v0.8.0
[v0.7.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.6.0...v0.7.0
[v0.6.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.5.0...v0.6.0
[v0.5.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.4.0...v0.5.0
[v0.4.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.3.0...v0.4.0
[v0.3.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.2.0...v0.3.0
[v0.2.0]: https://github.com/runlevel-six/tomekeeper/compare/v0.1.0...v0.2.0
[v0.1.0]: https://github.com/runlevel-six/tomekeeper/releases/tag/v0.1.0
