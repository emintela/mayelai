-- Reminders sent for likelemba rounds (so each goes out once): to members who
-- haven't paid ("due tomorrow", "due today") and to the round's recipient
-- ("your turn").

-- +goose Up
CREATE TABLE onsave_round_reminders (
  group_id  UUID NOT NULL REFERENCES money_groups(id) ON DELETE CASCADE,
  round     INT NOT NULL CHECK (round >= 1),
  member_id UUID NOT NULL REFERENCES money_group_members(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL CHECK (kind IN ('pay_tomorrow', 'pay_today', 'receive_tomorrow', 'receive_today')),
  sent_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, round, member_id, kind)
);

-- +goose Down
DROP TABLE IF EXISTS onsave_round_reminders;
