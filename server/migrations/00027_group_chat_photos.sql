-- Photos in group chat. Stored re-encoded as JPEG (no camera metadata such as
-- location), one per message; a photo message may have no text.

-- +goose Up
ALTER TABLE money_group_messages DROP CONSTRAINT money_group_messages_body_check;
ALTER TABLE money_group_messages ADD CONSTRAINT money_group_messages_body_check CHECK (char_length(body) <= 1000);

CREATE TABLE money_group_photos (
  message_id UUID PRIMARY KEY REFERENCES money_group_messages(id) ON DELETE CASCADE,
  group_id   UUID NOT NULL REFERENCES money_groups(id) ON DELETE CASCADE,
  data       BYTEA NOT NULL,
  width      INT NOT NULL CHECK (width > 0),
  height     INT NOT NULL CHECK (height > 0)
);

-- +goose Down
DROP TABLE IF EXISTS money_group_photos;
DELETE FROM money_group_messages WHERE body = '';
ALTER TABLE money_group_messages DROP CONSTRAINT money_group_messages_body_check;
ALTER TABLE money_group_messages ADD CONSTRAINT money_group_messages_body_check CHECK (char_length(body) BETWEEN 1 AND 1000);
