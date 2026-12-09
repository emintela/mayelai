-- Likes and comments on activity feed items. item_id is the feed item's id
-- ("r:<request>", "l:<request>" for a repayment, "g:<kind>:<group>:<member>:<round>").
-- The server only accepts them from people who can see the item.

-- +goose Up
CREATE TABLE onsave_feed_likes (
  item_id    TEXT NOT NULL CHECK (char_length(item_id) <= 200),
  user_id    TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (item_id, user_id)
);

CREATE TABLE onsave_feed_comments (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  item_id     TEXT NOT NULL CHECK (char_length(item_id) <= 200),
  user_id     TEXT NOT NULL,
  author_name TEXT NOT NULL DEFAULT '' CHECK (char_length(author_name) <= 80),
  body        TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 300),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX onsave_feed_comments_item_idx ON onsave_feed_comments (item_id, created_at);

-- +goose Down
DROP TABLE IF EXISTS onsave_feed_comments;
DROP TABLE IF EXISTS onsave_feed_likes;
