-- Gives domain rules written before 00019 the ruleset key they always should have had.
--
-- Migrations are append-only. 00001 through 00024 have run.

-- +goose Up

-- 00019 added `domain_rules.ruleset_key` with a default of '' and nothing filled it
-- in. Every write path computes the key since then, so a rule saved afterwards is
-- right; a rule nobody has re-saved still says '' — "no rule" — while the bodies it
-- produced carry its real key.
--
-- `StaleBodies` compares those two columns, so every body under such a rule looked
-- stale forever. The sweep enqueued a full batch of 100 re-extractions every minute,
-- each of which resolved the rule properly, found the body current and did nothing.
-- On the live instance that was 7 of 8 rules, 270 bodies, and about 144,000 jobs a
-- day at roughly 300 ms each, since the day 00019 ran.
--
-- The expression below is `EffectiveRule.RulesetKey` in internal/store/effectiverule.go,
-- written in SQL: the first eight bytes of SHA-256 over the content selector, a NUL,
-- and the strip selectors sorted bytewise and joined by NUL, hex-encoded; '' when the
-- rule selects nothing. bytea rather than text because text cannot hold the NUL, and
-- COLLATE "C" because Go's sort.Strings compares bytes. Checked against the live
-- archive before being written: it reproduces the key of the one rule re-saved since
-- 00019, and for each of the other six the key already stored on its bodies. The
-- integration test beside RulesetKey runs this expression against Go's for a set of
-- awkward rules.
--
-- Only rows still holding '' are touched. A rule with a real key was written by Go
-- and is right by construction; recomputing it here could only disagree.
UPDATE domain_rules
   SET ruleset_key = encode(substring(sha256(
           convert_to(COALESCE(content_selector, ''), 'UTF8')
           || '\x00'::bytea
           || COALESCE((SELECT string_agg(convert_to(s, 'UTF8'), '\x00'::bytea ORDER BY s COLLATE "C")
                          FROM unnest(strip_selectors) AS s), ''::bytea)
       ) FROM 1 FOR 8), 'hex')
 WHERE ruleset_key = ''
   AND (COALESCE(content_selector, '') <> '' OR COALESCE(cardinality(strip_selectors), 0) > 0);

-- +goose Down

-- Nothing to undo: the keys are what the application would have written, and
-- clearing them would reintroduce the loop this fixes.
SELECT 1;
