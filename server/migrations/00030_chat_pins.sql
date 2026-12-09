-- Pinned messages in group chat (the organizer pins up to 3).

-- +goose Up
ALTER TABLE money_group_messages ADD COLUMN pinned_at TIMESTAMPTZ;
CREATE INDEX money_group_messages_pinned_idx ON money_group_messages (group_id, pinned_at DESC) WHERE pinned_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS money_group_messages_pinned_idx;
ALTER TABLE money_group_messages DROP COLUMN IF EXISTS pinned_at;
