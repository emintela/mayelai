-- Late payment reminders: members who haven't paid a round get one the day
-- after it was due and one a week later; the organizer gets one summary per
-- round of who hasn't paid.

-- +goose Up
ALTER TABLE onsave_round_reminders DROP CONSTRAINT onsave_round_reminders_kind_check;
ALTER TABLE onsave_round_reminders ADD CONSTRAINT onsave_round_reminders_kind_check
  CHECK (kind IN ('pay_tomorrow', 'pay_today', 'receive_tomorrow', 'receive_today', 'pay_late', 'pay_late_week'));

CREATE TABLE onsave_late_summaries (
  group_id UUID NOT NULL REFERENCES money_groups(id) ON DELETE CASCADE,
  round    INT NOT NULL CHECK (round >= 1),
  sent_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, round)
);

-- +goose Down
DROP TABLE IF EXISTS onsave_late_summaries;
DELETE FROM onsave_round_reminders WHERE kind IN ('pay_late', 'pay_late_week');
ALTER TABLE onsave_round_reminders DROP CONSTRAINT onsave_round_reminders_kind_check;
ALTER TABLE onsave_round_reminders ADD CONSTRAINT onsave_round_reminders_kind_check
  CHECK (kind IN ('pay_tomorrow', 'pay_today', 'receive_tomorrow', 'receive_today'));
