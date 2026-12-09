-- Activity feed privacy. The feed shows money moments (requests, loans,
-- gifts, help, likelemba rounds) to the people you're connected with: members
-- of your groups and people you've exchanged requests with.
--
-- Each person chooses how they appear to others:
--   everyone   their name is shown
--   hide_name  the activity is shown, their name is replaced by "Someone"
--   private    nobody but the people involved sees it
-- and whether others see amounts. People involved always see everything.
-- A request can override the setting for one side ('' = use the setting).

-- +goose Up
CREATE TABLE onsave_feed_settings (
  user_id      TEXT PRIMARY KEY,
  visibility   TEXT NOT NULL DEFAULT 'hide_name' CHECK (visibility IN ('everyone', 'hide_name', 'private')),
  show_amounts BOOLEAN NOT NULL DEFAULT false,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE money_requests
  ADD COLUMN owner_feed TEXT NOT NULL DEFAULT '' CHECK (owner_feed IN ('', 'everyone', 'hide_name', 'private')),
  ADD COLUMN counterparty_feed TEXT NOT NULL DEFAULT '' CHECK (counterparty_feed IN ('', 'everyone', 'hide_name', 'private'));

-- +goose Down
ALTER TABLE money_requests DROP COLUMN IF EXISTS counterparty_feed, DROP COLUMN IF EXISTS owner_feed;
DROP TABLE IF EXISTS onsave_feed_settings;
