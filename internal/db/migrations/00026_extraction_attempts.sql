-- Records which rules each body slot's last extraction ran under, successful or not.
--
-- Migrations are append-only. 00001 through 00025 have run.

-- +goose Up

-- The rule-change sweep (`StaleBodies`) offers a slot for re-extraction when its
-- body was produced under different rules from the ones now in force — or when it
-- has no body at all. That second case could never be settled. A page the extractors
-- cannot read stays bodyless however many times it is tried, so the sweep offered it
-- again on every pass: on the live instance, three stackoverflow.blog articles whose
-- extraction "produced no content", re-extracted every minute, indefinitely.
--
-- The same holds for a slot that *has* a body from older rules, when the new rule
-- produces nothing: the extraction job keeps the old body rather than lose it, the
-- body's ruleset key stays the old one, and the sweep offers it again forever.
--
-- What was missing is the fact a body records and a failure did not: *which rules
-- the attempt ran under*. `articles.extract_attempt_version` (00009) records the
-- extractor version of an attempt, but it is one column for the whole article —
-- deliberately the household's only, since a reader's attempt written there would
-- tell the household's sweep something false — and it says nothing about rules.
--
-- **Per slot, like the bodies.** A reader whose rule leaves nothing extractable gets
-- no body of their own and keeps reading the household's, which is intended — and is
-- the same endless loop for that reader, since their slot stays empty. One row per
-- (article, owner) covers both, with NULL as the household exactly as on
-- `article_content` and `domain_rules`.
--
-- **Only the latest attempt per slot.** The sweep asks one question — has this slot
-- been tried under the rules in force now — and the previous attempt's rules are
-- never part of the answer. Upserted, so the table is at most one row per body slot.
--
-- No backfill. An existing bodyless slot has no row, so the sweep offers it once
-- more; that attempt writes the row and the sweep stops. The alternative is
-- resolving every article's effective rule in SQL to guess what its last attempt
-- ran under, which is more code to get wrong than one extra extraction per article.
CREATE TABLE extraction_attempts (
    article_id   bigint      NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    user_id      bigint      REFERENCES users(id) ON DELETE CASCADE,
    ruleset_key  text        NOT NULL,
    attempted_at timestamptz NOT NULL DEFAULT now()
);

-- One row per slot. COALESCE for the same reason as article_content_current_idx:
-- NULL is not distinct from NULL in a unique index, so without it the household
-- could accumulate a row per attempt.
CREATE UNIQUE INDEX extraction_attempts_slot_idx
    ON extraction_attempts (article_id, COALESCE(user_id, 0));

-- +goose Down

DROP TABLE IF EXISTS extraction_attempts;
