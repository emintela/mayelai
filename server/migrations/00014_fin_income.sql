-- Income Boost: how much extra income the person wants to earn per month.

-- +goose Up
CREATE TABLE fin_income_goals (
  user_id    TEXT PRIMARY KEY,
  goal_cents BIGINT NOT NULL CHECK (goal_cents > 0 AND goal_cents <= 100000000),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS fin_income_goals;
