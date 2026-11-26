-- Interest on loans between people: a percent of the amount or a fixed
-- amount, added once. Requests carry the terms the asker proposes and the
-- terms the other person offers back (including "help, as a loan").

-- +goose Up
ALTER TABLE money_loans ADD COLUMN interest_cents BIGINT NOT NULL DEFAULT 0
  CHECK (interest_cents >= 0 AND interest_cents <= 100000000);

ALTER TABLE money_requests
  ADD COLUMN interest_kind TEXT NOT NULL DEFAULT '' CHECK (interest_kind IN ('', 'percent', 'fixed')),
  ADD COLUMN interest_value BIGINT NOT NULL DEFAULT 0 CHECK (interest_value >= 0 AND interest_value <= 100000000),
  ADD COLUMN counter_interest_kind TEXT NOT NULL DEFAULT '' CHECK (counter_interest_kind IN ('', 'percent', 'fixed')),
  ADD COLUMN counter_interest_value BIGINT NOT NULL DEFAULT 0 CHECK (counter_interest_value >= 0 AND counter_interest_value <= 100000000),
  ADD COLUMN counter_as_loan BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE money_requests DROP COLUMN IF EXISTS counter_as_loan, DROP COLUMN IF EXISTS counter_interest_value,
  DROP COLUMN IF EXISTS counter_interest_kind, DROP COLUMN IF EXISTS interest_value, DROP COLUMN IF EXISTS interest_kind;
ALTER TABLE money_loans DROP COLUMN IF EXISTS interest_cents;
