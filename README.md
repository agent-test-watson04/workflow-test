# Seatly

Seatly is a small full-stack event ticket booking app. It serves HTML and CSS directly from a Go binary (no Node build), and uses SQLite for session, event, booking and exclusive seat-claim storage. Payments are simulated and always succeed on confirmation.

## Run

1. Install **Go 1.26+**. The app uses Go's standard `net/http` route patterns, `modernc.org/sqlite` (pure Go, no cgo), and `golang.org/x/crypto/bcrypt`. The current pinned dependency versions in `go.mod` require Go 1.26 (the requested minimum was 1.22+).
2. From the repository root, run `go mod download` then `go run ./cmd/seatly`.
3. Open **http://localhost:8080**. A brand-new `seatly.db` is created in the current directory (override with `SEATLY_DB=/path/to/new.db`). The numbered SQL migration in `migrations/` and seed run **only when the file does not exist**. Existing databases are opened only if they have the expected schema version; they are not migrated or reseeded automatically. Back up an existing database before any future manual migration.

Organizer login: **organizer@seatly.test** / **Organizer@123**. This is a known development password; do not put the default seed on a public server. Create customer accounts from Sign up; they always receive the CUSTOMER role. Seatly listens on localhost only. To reset local demo data, choose a *new database filename* (do not delete an existing database you want to keep).

Create an event from Organizer, entering its start in **UTC** using the date-time field. All pages show the event time in **IST**. Prices are entered as integer **paise** per tier: Premium A–C, Standard D–G, Economy H–J. Each event has rows A–J and seats 1–20 in each row. On the event page, pick up to 6 available seats and hold them; visit My bookings to confirm (fake payment) or cancel.

## Booking policy

- Each hold is for 1–6 seats within **one event**, lasts exactly 10 minutes, and cannot be confirmed after expiration or after the event starts. Expired claims are released during seat reads and booking writes. A cancelled booking also releases its seat claims.
- An exclusive `PRIMARY KEY(event_id, row_label, seat_number)` on `seat_claims`, checked inside a database transaction, allows exactly one active claimant for a seat. Competing claims return HTTP 409 `{"error":"seat_taken"}`; multi-seat claims roll back as a unit.
- Ticket total is the sum of row prices in paise. Fee is **5% of ticket total, rounded half up to the nearest paisa**. Three ₹1,200 Premium seats: tickets ₹3,600.00, fee ₹180.00, total ₹3,780.00.
- Cancellation at least 48h before event start refunds 100% of tickets; 24–48h refunds 50% of tickets (rounded half up); under 24h returns HTTP 409 `{"error":"too_late_to_cancel"}`. Booking fees are never refunded. The three-seat example cancelled 30h before the start refunds **₹1,800.00**. Organizer revenue counts confirmed totals and cancelled totals less refunds; seats sold counts currently confirmed seat claims.

## JSON API

Dates (`start_at`, `expires_at`) are Unix seconds in UTC; all money fields are integer paise. POST requests with a session cookie require `X-CSRF-Token`, returned by `/api/login`. The cookie is HttpOnly and SameSite=Lax, and marked Secure under direct HTTPS. POST requests with a cross-site `Origin` are denied. Errors have the shape `{"error":"snake_case"}`.

| Method | Path | Access / request |
| --- | --- | --- |
| POST | `/api/signup` | Public; `{"email":"...","password":"..."}`; creates CUSTOMER |
| POST | `/api/login` | Public; same body; returns user, CSRF token, sets session cookie |
| POST | `/api/logout` | Signed in; CSRF header |
| GET | `/api/events` | Public; upcoming events |
| POST | `/api/events` | ORGANIZER; CSRF; `{"title":"...","venue":"...","start_at":<unix UTC>,"premium_paise":120000,"standard_paise":80000,"economy_paise":40000}` |
| GET | `/api/events/{id}/seats` | Public; 200 seats with `FREE`, `HELD`, or `CONFIRMED` state |
| POST | `/api/events/{id}/holds` | CUSTOMER; CSRF; `{"seats":[{"row":"A","number":1}]}`; returns HELD booking |
| GET | `/api/bookings` | CUSTOMER; own bookings only |
| POST | `/api/bookings/{id}/confirm` | CUSTOMER owner; CSRF; confirms hold, fake payment |
| POST | `/api/bookings/{id}/cancel` | CUSTOMER owner; CSRF; cancels and records refund |
| GET | `/api/organizer/events/{id}/report` | Event's ORGANIZER; sold seats, revenue, booking list |

The corresponding web pages are `/`, `/signup`, `/login`, `/events/{id}`, `/my-bookings`, `/organizer`, and `/organizer/events/{id}`. HTML writes use CSRF-protected forms and redirect after success.

## Check

```sh
go fmt ./...
go vet ./...
go test ./...
go build ./...
go tool govulncheck ./...
```

Tests make brand-new SQLite databases in temporary directories; they never use the app's development database. They cover a 20-customer same-seat race, expiration, seat limits, cancellation boundaries, access control, refund and fee rounding, and the worked price example. The one-way initial migration has no destructive rollback; future schema changes should be introduced as new numbered SQL migrations with a deliberate rollout for existing databases.
