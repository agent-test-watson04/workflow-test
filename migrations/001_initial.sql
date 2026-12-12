CREATE TABLE users (
 id INTEGER PRIMARY KEY,
 email TEXT NOT NULL UNIQUE COLLATE NOCASE,
 password_hash TEXT NOT NULL,
 role TEXT NOT NULL CHECK (role IN ('CUSTOMER', 'ORGANIZER'))
);
CREATE TABLE sessions (
 token_hash TEXT PRIMARY KEY,
 user_id INTEGER NOT NULL REFERENCES users(id),
 csrf_token TEXT NOT NULL,
 expires_at INTEGER NOT NULL
);
CREATE TABLE events (
 id INTEGER PRIMARY KEY,
 organizer_id INTEGER NOT NULL REFERENCES users(id),
 title TEXT NOT NULL,
 venue TEXT NOT NULL,
 starts_at INTEGER NOT NULL,
 premium_paise INTEGER NOT NULL CHECK (premium_paise >= 0),
 standard_paise INTEGER NOT NULL CHECK (standard_paise >= 0),
 economy_paise INTEGER NOT NULL CHECK (economy_paise >= 0)
);
CREATE TABLE seats (
 id INTEGER PRIMARY KEY,
 event_id INTEGER NOT NULL REFERENCES events(id),
 row_label TEXT NOT NULL CHECK (row_label IN ('A','B','C','D','E','F','G','H','I','J')),
 seat_number INTEGER NOT NULL CHECK (seat_number BETWEEN 1 AND 20),
 price_paise INTEGER NOT NULL CHECK (price_paise >= 0),
 UNIQUE (event_id, row_label, seat_number)
);
CREATE TABLE holds (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 user_id INTEGER NOT NULL REFERENCES users(id),
 event_id INTEGER NOT NULL REFERENCES events(id),
 expires_at INTEGER NOT NULL
);
CREATE TABLE bookings (
 id INTEGER PRIMARY KEY,
 user_id INTEGER NOT NULL REFERENCES users(id),
 event_id INTEGER NOT NULL REFERENCES events(id),
 ticket_paise INTEGER NOT NULL,
 fee_paise INTEGER NOT NULL,
 created_at INTEGER NOT NULL,
 cancelled_at INTEGER,
 refund_paise INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE booking_seats (
 booking_id INTEGER NOT NULL REFERENCES bookings(id),
 seat_id INTEGER NOT NULL REFERENCES seats(id),
 price_paise INTEGER NOT NULL,
 PRIMARY KEY (booking_id, seat_id)
);
-- The primary key is the database-level exclusivity guarantee for both held and booked seats.
CREATE TABLE seat_claims (
 seat_id INTEGER PRIMARY KEY REFERENCES seats(id),
 hold_id INTEGER REFERENCES holds(id),
 booking_id INTEGER REFERENCES bookings(id),
 CHECK ((hold_id IS NULL) != (booking_id IS NULL))
);
CREATE INDEX seat_claims_hold ON seat_claims(hold_id);
CREATE INDEX seat_claims_booking ON seat_claims(booking_id);
CREATE INDEX holds_expiry ON holds(expires_at);
CREATE INDEX events_start ON events(starts_at);
CREATE INDEX bookings_user ON bookings(user_id);
CREATE INDEX sessions_expiry ON sessions(expires_at);
