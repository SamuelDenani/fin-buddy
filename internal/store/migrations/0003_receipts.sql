-- A write repeated with the same key returns the first reply instead of
-- happening again.
CREATE TABLE receipts (
  key     TEXT PRIMARY KEY,
  at      INTEGER NOT NULL,
  request TEXT NOT NULL,
  reply   TEXT NOT NULL
);
