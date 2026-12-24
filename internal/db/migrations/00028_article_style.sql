-- How the reader wants articles set: the typeface, the width of the column and the
-- space between the lines.
--
-- Migrations are append-only. 00001 through 00027 have run, so this adds.

-- +goose Up

-- On users and as named steps, for the reasons 00012 gives for text_scale: all three
-- change how an article is laid out, so they have to be in the first paint, and the
-- content security policy leaves a data attribute as the way to get them there. What
-- a name is worth is in the stylesheet.
--
-- Three columns rather than one value holding all of them, because they are three
-- choices: any one can be changed, or given another step, without touching the others.
--
-- The defaults are what every article looks like today, and what every existing reader
-- has and must keep having.
ALTER TABLE users
  ADD COLUMN article_font text NOT NULL DEFAULT 'literata',
  ADD COLUMN line_width   text NOT NULL DEFAULT 'normal',
  ADD COLUMN line_spacing text NOT NULL DEFAULT 'normal';

COMMENT ON COLUMN users.article_font IS
  'Named typeface for article text: literata, serif, sans. The last two are whatever the device has. Rendered into the first paint as a data attribute the stylesheet maps to a font stack; never read by script.';
COMMENT ON COLUMN users.line_width IS
  'Named step for the widest an article column may be: narrower, normal, wider. Rendered into the first paint as a data attribute the stylesheet maps to a ratio; never read by script.';
COMMENT ON COLUMN users.line_spacing IS
  'Named step for the line height of an article body: tighter, normal, looser. Rendered into the first paint as a data attribute the stylesheet maps to a line height; never read by script.';

-- +goose Down

ALTER TABLE users
  DROP COLUMN IF EXISTS line_spacing,
  DROP COLUMN IF EXISTS line_width,
  DROP COLUMN IF EXISTS article_font;
