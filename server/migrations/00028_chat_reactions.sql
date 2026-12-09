-- Reactions on group chat messages (a small fixed set of emoji).

-- +goose Up
CREATE TABLE money_group_message_reactions (
  message_id UUID NOT NULL REFERENCES money_group_messages(id) ON DELETE CASCADE,
  user_id    TEXT NOT NULL,
  emoji      TEXT NOT NULL CHECK (emoji IN ('👍', '❤️', '😂', '🙏', '🎉', '😮')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (message_id, user_id, emoji)
);

-- +goose Down
DROP TABLE IF EXISTS money_group_message_reactions;
