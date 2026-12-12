CREATE TABLE users (
 id INTEGER PRIMARY KEY, email TEXT NOT NULL UNIQUE COLLATE NOCASE,
 password_hash TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('CUSTOMER','ORGANIZER'))
);
CREATE TABLE sessions (
 token_hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id),
 csrf TEXT NOT NULL, expires_at INTEGER NOT NULL
);
CREATE TABLE events (
 id INTEGER PRIMARY KEY, organizer_id INTEGER NOT NULL REFERENCES users(id),
 title TEXT NOT NULL, venue TEXT NOT NULL, start_at INTEGER NOT NULL,
 premium_paise INTEGER NOT NULL CHECK(premium_paise > 0),
 standard_paise INTEGER NOT NULL CHECK(standard_paise > 0),
 economy_paise INTEGER NOT NULL CHECK(economy_paise > 0)
);
CREATE TABLE bookings (
 id INTEGER PRIMARY KEY, event_id INTEGER NOT NULL REFERENCES events(id),
 customer_id INTEGER NOT NULL REFERENCES users(id),
 status TEXT NOT NULL CHECK(status IN ('HELD','CONFIRMED','CANCELLED','EXPIRED')),
 expires_at INTEGER NOT NULL, ticket_paise INTEGER NOT NULL, fee_paise INTEGER NOT NULL,
 total_paise INTEGER NOT NULL, refund_paise INTEGER NOT NULL DEFAULT 0,
 created_at INTEGER NOT NULL
);
CREATE TABLE booking_seats (
 booking_id INTEGER NOT NULL REFERENCES bookings(id), row_label TEXT NOT NULL,
 seat_number INTEGER NOT NULL, price_paise INTEGER NOT NULL,
 PRIMARY KEY(booking_id,row_label,seat_number),
 CHECK(row_label IN ('A','B','C','D','E','F','G','H','I','J')),
 CHECK(seat_number BETWEEN 1 AND 20)
);
CREATE TABLE seat_claims (
 event_id INTEGER NOT NULL REFERENCES events(id), row_label TEXT NOT NULL,
 seat_number INTEGER NOT NULL, booking_id INTEGER NOT NULL REFERENCES bookings(id),
 PRIMARY KEY(event_id,row_label,seat_number),
 CHECK(row_label IN ('A','B','C','D','E','F','G','H','I','J')),
 CHECK(seat_number BETWEEN 1 AND 20)
);
CREATE INDEX bookings_customer ON bookings(customer_id,created_at DESC);
CREATE INDEX bookings_event ON bookings(event_id,status);
CREATE INDEX sessions_expiry ON sessions(expires_at);
