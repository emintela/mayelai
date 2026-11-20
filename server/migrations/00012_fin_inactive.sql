-- AI Fin: each bank connection costs a monthly Plaid fee. seen_at is when the
-- person last used Mayel'AI with banks connected; after a long absence they
-- get a notice (notice_at), then the bank is disconnected.

-- +goose Up
ALTER TABLE fin_items ADD COLUMN seen_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE fin_items ADD COLUMN notice_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE fin_items DROP COLUMN IF EXISTS notice_at;
ALTER TABLE fin_items DROP COLUMN IF EXISTS seen_at;
