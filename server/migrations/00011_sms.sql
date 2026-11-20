-- Text message alerts (Twilio). One phone per person, confirmed with a
-- 6-digit code before any alert is texted. pending_phone holds a number
-- waiting for its code, so a confirmed number keeps working meanwhile.

-- +goose Up
CREATE TABLE sms_phones (
  user_id       TEXT PRIMARY KEY,
  phone         TEXT NOT NULL DEFAULT '',  -- confirmed number (E.164), '' = none
  lang          TEXT NOT NULL DEFAULT 'en',
  verified_at   TIMESTAMPTZ,
  pending_phone TEXT NOT NULL DEFAULT '',
  code_hash     TEXT NOT NULL DEFAULT '',
  code_expires  TIMESTAMPTZ,
  attempts      INT NOT NULL DEFAULT 0,
  last_code_at  TIMESTAMPTZ,
  codes_day     DATE,
  codes_sent    INT NOT NULL DEFAULT 0,
  texts_day     DATE,
  texts_sent    INT NOT NULL DEFAULT 0,
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS sms_phones;
