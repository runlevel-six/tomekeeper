-- Indexes the order every reading list is drawn in.
--
-- Migrations are append-only. 00001 through 00023 have run.

-- +goose Up

-- Every list — Unread, Everything, a feed, a category, a tag — is
-- `ORDER BY COALESCE(published_at, first_seen_at) DESC, id DESC LIMIT 51`, and
-- nothing indexed that expression. So a page of fifty headlines was answered by
-- reading every article the reader can see, joining each one's body, picture and
-- feed title, sorting the lot and keeping fifty. The cost of a page grew with the
-- archive rather than with the page.
--
-- Measured on 2026-11-28 against a copy of a live archive of 10,778 articles,
-- warm cache, JIT off. Pages touched is the number that matters, because it is
-- what a cold cache has to read off disk:
--
--   Everything   85,848 pages, 308 ms  ->  2,155 pages, 6 ms
--   One feed     51,574 pages, 124 ms  ->  3,056 pages, 9 ms
--
-- On the live instance, the first list opened after a few idle hours took 1.3–7
-- seconds while the same page inside a session took about 130 ms.
--
-- The expression is written exactly as `streamSortKey` in internal/store/reading.go
-- writes it. A planner only matches an expression index to the identical
-- expression, so the two must change together — see the test beside Stream that
-- asserts the plan uses this index.
--
-- Not CONCURRENTLY: goose runs each migration in a transaction, which CONCURRENTLY
-- refuses, and an archive of this size builds the index in well under a second.
CREATE INDEX IF NOT EXISTS articles_stream_order_idx
    ON articles ((COALESCE(published_at, first_seen_at)) DESC, id DESC);

-- +goose Down

DROP INDEX IF EXISTS articles_stream_order_idx;
