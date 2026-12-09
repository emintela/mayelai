-- Request to join with organizer approval. When a group has join_approval on,
-- joining through its link creates a request; the organizer accepts (the
-- person becomes a member, with the member token reserved for them here) or
-- declines. Existing groups keep joining directly (default off).

-- +goose Up
ALTER TABLE money_groups ADD COLUMN join_approval BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE money_group_join_requests (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  group_id     UUID NOT NULL REFERENCES money_groups(id) ON DELETE CASCADE,
  name         TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  phone        TEXT CHECK (char_length(phone) <= 32),
  user_id      TEXT,
  member_token TEXT NOT NULL UNIQUE, -- becomes the member's personal token once accepted
  status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined')),
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  decided_at   TIMESTAMPTZ
);
CREATE INDEX money_group_join_requests_group_idx ON money_group_join_requests (group_id, status, created_at);
CREATE UNIQUE INDEX money_group_join_requests_user_idx ON money_group_join_requests (group_id, user_id)
  WHERE user_id IS NOT NULL AND status = 'pending';

-- +goose Down
DROP TABLE IF EXISTS money_group_join_requests;
ALTER TABLE money_groups DROP COLUMN IF EXISTS join_approval;
