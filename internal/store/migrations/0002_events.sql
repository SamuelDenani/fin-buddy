-- One row per change, written in the same transaction as the change itself.
CREATE TABLE events (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  at     INTEGER NOT NULL,
  actor  TEXT NOT NULL,
  tool   TEXT NOT NULL,
  target TEXT NOT NULL,
  before TEXT,
  after  TEXT
);
