-- AI Fin debt planner: card and loan details from Plaid Liabilities (asked
-- for only when the person opens the planner), plus rates and minimums the
-- person types in when the bank doesn't share them.

-- +goose Up
ALTER TABLE fin_items ADD COLUMN liabilities TEXT NOT NULL DEFAULT ''
  CHECK (liabilities IN ('', 'on', 'consent', 'unsupported'));
ALTER TABLE fin_items ADD COLUMN liabilities_at TIMESTAMPTZ;

CREATE TABLE fin_debts (
  account_id     UUID PRIMARY KEY REFERENCES fin_accounts (id) ON DELETE CASCADE,
  user_id        TEXT NOT NULL,
  apr            DOUBLE PRECISION,  -- from the bank (purchase APR for cards)
  min_cents      BIGINT,
  due_date       DATE,
  overdue        BOOLEAN NOT NULL DEFAULT false,
  user_apr       DOUBLE PRECISION CHECK (user_apr BETWEEN 0 AND 100),  -- typed by the person: wins
  user_min_cents BIGINT CHECK (user_min_cents >= 0),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fin_debts_user_idx ON fin_debts (user_id);

-- +goose Down
DROP TABLE IF EXISTS fin_debts;
ALTER TABLE fin_items DROP COLUMN IF EXISTS liabilities_at;
ALTER TABLE fin_items DROP COLUMN IF EXISTS liabilities;
