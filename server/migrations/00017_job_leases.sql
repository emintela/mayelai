-- Background jobs (bank sync, cache cleanup) take a lease so that only one
-- server runs each job at a time when several are running.

-- +goose Up
CREATE TABLE job_leases (
  name         TEXT PRIMARY KEY,
  holder       TEXT NOT NULL,
  locked_until TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS job_leases;
