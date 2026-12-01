-- Send money home: which transfer service people open, and for which
-- country. Shows partners where the demand is, and counts referrals.

-- +goose Up
CREATE TABLE remit_clicks (
  id         BIGSERIAL PRIMARY KEY,
  user_id    TEXT NOT NULL,
  provider   TEXT NOT NULL CHECK (char_length(provider) <= 30),
  country    TEXT NOT NULL DEFAULT '' CHECK (char_length(country) <= 3),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX remit_clicks_created_idx ON remit_clicks (created_at);

-- +goose Down
DROP TABLE IF EXISTS remit_clicks;
