-- Replies in group chat: a message can answer an earlier one (quoted above it).

-- +goose Up
ALTER TABLE money_group_messages ADD COLUMN reply_to UUID REFERENCES money_group_messages(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE money_group_messages DROP COLUMN IF EXISTS reply_to;
