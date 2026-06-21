CREATE TABLE payment_methods (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  name        TEXT NOT NULL UNIQUE,
  kind        TEXT NOT NULL CHECK (kind IN ('cash','debit','pix','credit')),
  closing_day INTEGER,
  due_day     INTEGER,
  active      INTEGER NOT NULL DEFAULT 1,
  created_at  INTEGER NOT NULL
);

CREATE TABLE categories (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL UNIQUE,
  kind       TEXT NOT NULL DEFAULT 'expense' CHECK (kind IN ('expense','income','both')),
  created_at INTEGER NOT NULL
);

CREATE TABLE tags (
  id   INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE
);

CREATE TABLE installments (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  total       INTEGER NOT NULL,
  n_parcels   INTEGER NOT NULL,
  category_id INTEGER NOT NULL REFERENCES categories(id),
  method_id   INTEGER NOT NULL REFERENCES payment_methods(id),
  title       TEXT NOT NULL,
  note        TEXT,
  start_date  TEXT NOT NULL,
  created_at  INTEGER NOT NULL
);

CREATE TABLE recurring (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  type              TEXT NOT NULL CHECK (type IN ('income','expense')),
  amount            INTEGER NOT NULL,
  category_id       INTEGER NOT NULL REFERENCES categories(id),
  method_id         INTEGER REFERENCES payment_methods(id),
  title             TEXT NOT NULL,
  note              TEXT,
  frequency         TEXT NOT NULL CHECK (frequency IN ('weekly','monthly','yearly')),
  day_of_month      INTEGER,
  day_of_week       INTEGER,
  month_of_year     INTEGER,
  start_date        TEXT NOT NULL,
  end_date          TEXT,
  active            INTEGER NOT NULL DEFAULT 1,
  last_materialized TEXT,
  created_at        INTEGER NOT NULL
);

CREATE TABLE transactions (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  type            TEXT NOT NULL CHECK (type IN ('income','expense')),
  amount          INTEGER NOT NULL,
  category_id     INTEGER NOT NULL REFERENCES categories(id),
  method_id       INTEGER REFERENCES payment_methods(id),
  title           TEXT NOT NULL,
  note            TEXT,
  date            TEXT NOT NULL,
  installment_id  INTEGER REFERENCES installments(id),
  parcel_no       INTEGER,
  paid_at         INTEGER,
  recurring_id    INTEGER REFERENCES recurring(id),
  occurrence_date TEXT,
  created_at      INTEGER NOT NULL,
  UNIQUE (recurring_id, occurrence_date)
);

CREATE TABLE transaction_tags (
  transaction_id INTEGER NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
  tag_id         INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (transaction_id, tag_id)
);

CREATE TABLE budgets (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  category_id INTEGER NOT NULL REFERENCES categories(id),
  amount      INTEGER NOT NULL,
  month       TEXT NOT NULL,
  UNIQUE (category_id, month)
);

CREATE TABLE config (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE INDEX idx_tx_date        ON transactions(date);
CREATE INDEX idx_tx_category    ON transactions(category_id);
CREATE INDEX idx_tx_method      ON transactions(method_id);
CREATE INDEX idx_tx_installment ON transactions(installment_id);
