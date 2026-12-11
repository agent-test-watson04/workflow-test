CREATE TABLE IF NOT EXISTS users (
 id INTEGER PRIMARY KEY,
 email TEXT NOT NULL UNIQUE COLLATE NOCASE,
 password_hash TEXT NOT NULL,
 role TEXT NOT NULL CHECK (role IN ('MANAGER','STAFF'))
);
CREATE TABLE IF NOT EXISTS shifts (
 id INTEGER PRIMARY KEY,
 starts_at TEXT NOT NULL,
 ends_at TEXT NOT NULL,
 role TEXT NOT NULL,
 rate_paise INTEGER NOT NULL CHECK(rate_paise > 0),
 deleted_at TEXT,
 CHECK (ends_at > starts_at)
);
CREATE TABLE IF NOT EXISTS claims (
 id INTEGER PRIMARY KEY,
 shift_id INTEGER NOT NULL REFERENCES shifts(id),
 staff_id INTEGER NOT NULL REFERENCES users(id),
 status TEXT NOT NULL CHECK(status IN ('PENDING','APPROVED','REJECTED')),
 created_at TEXT NOT NULL,
 decided_at TEXT
);
CREATE UNIQUE INDEX one_active_claim ON claims(shift_id) WHERE status IN ('PENDING','APPROVED');
CREATE INDEX staff_claims ON claims(staff_id,status);
CREATE INDEX shift_starts ON shifts(starts_at);
