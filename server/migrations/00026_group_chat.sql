-- Group chat: the organizer and members with an account talk in their group.
-- Reads track what each person has seen (for unread counts); mutes stop the
-- new-message alerts for one person in one group.

-- +goose Up
CREATE TABLE money_group_messages (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  group_id    UUID NOT NULL REFERENCES money_groups(id) ON DELETE CASCADE,
  user_id     TEXT NOT NULL,
  author_name TEXT NOT NULL CHECK (char_length(author_name) BETWEEN 1 AND 80),
  body        TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 1000),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX money_group_messages_group_idx ON money_group_messages (group_id, created_at DESC);

CREATE TABLE money_group_chat_reads (
  group_id     UUID NOT NULL REFERENCES money_groups(id) ON DELETE CASCADE,
  user_id      TEXT NOT NULL,
  last_read_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  muted        BOOLEAN NOT NULL DEFAULT false,
  PRIMARY KEY (group_id, user_id)
);

-- +goose Down
DROP TABLE IF EXISTS money_group_chat_reads;
DROP TABLE IF EXISTS money_group_messages;
