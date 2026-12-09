-- Help requests to friends: someone asks everyone they're connected with for
-- help with an amount. It shows in their friends' feeds; a friend who taps
-- "Help" gets their own help request (money_requests.help_post_id) and answers
-- it like any other: give, offer another amount, or lend with interest.
--
-- Alert choices: friends asking for help (on by default) and friends' other
-- new activity (off by default).

-- +goose Up
CREATE TABLE onsave_help_posts (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id     TEXT NOT NULL,
  owner_name   TEXT NOT NULL CHECK (char_length(owner_name) BETWEEN 1 AND 80),
  amount_cents BIGINT NOT NULL CHECK (amount_cents > 0 AND amount_cents <= 100000000),
  currency     TEXT NOT NULL CHECK (currency IN ('USD', 'EUR', 'CAD')),
  note         TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
  status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  closed_at    TIMESTAMPTZ
);
CREATE INDEX onsave_help_posts_owner_idx ON onsave_help_posts (owner_id, created_at DESC);

ALTER TABLE money_requests ADD COLUMN help_post_id UUID REFERENCES onsave_help_posts(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX money_requests_help_post_idx ON money_requests (help_post_id, counterparty_user_id)
  WHERE help_post_id IS NOT NULL;

ALTER TABLE onsave_feed_settings
  ADD COLUMN alert_friend_help BOOLEAN NOT NULL DEFAULT true,
  ADD COLUMN alert_friend_activity BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE onsave_feed_settings DROP COLUMN IF EXISTS alert_friend_activity, DROP COLUMN IF EXISTS alert_friend_help;
DROP INDEX IF EXISTS money_requests_help_post_idx;
ALTER TABLE money_requests DROP COLUMN IF EXISTS help_post_id;
DROP TABLE IF EXISTS onsave_help_posts;
