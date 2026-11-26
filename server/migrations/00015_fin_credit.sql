-- Newcomer credit builder: steps the person marked done, and credit scores
-- they saw (typed in by hand; we don't pull credit reports).

-- +goose Up
CREATE TABLE fin_credit_steps (
  user_id TEXT NOT NULL,
  step    TEXT NOT NULL CHECK (char_length(step) <= 20),
  done_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, step)
);

CREATE TABLE fin_credit_scores (
  id         UUID PRIMARY KEY,
  user_id    TEXT NOT NULL,
  score      INT NOT NULL CHECK (score BETWEEN 300 AND 850),
  on_date    DATE NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fin_credit_scores_user_idx ON fin_credit_scores (user_id, on_date);

-- +goose Down
DROP TABLE IF EXISTS fin_credit_scores;
DROP TABLE IF EXISTS fin_credit_steps;
