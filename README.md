# Seatly

A local event ticket booking app built with Go's `net/http` and `html/template`, plain CSS, and pure-Go SQLite (`modernc.org/sqlite`). No Node, CGO, payment account, or external service is required.

## Run

1. Install Go 1.27.5 or newer (the module's Go version), then run `go mod download`.
2. From the repository root, run `go run ./cmd/seatly`.
3. Visit **http://localhost:8080**. The server binds to localhost only.

On first launch a **new** SQLite database `seatly.db` is created from the numbered SQL files in `migrations/` and the organizer account is seeded: **organizer@seatly.test / Organizer@123**. Change this demonstration password before deploying anywhere reachable by others. The seed is created only for a new database. Existing databases are never migrated or seeded automatically; apply future migrations manually after a backup, then restart. The optional environment variable `SEATLY_DB_PATH` changes the database file path (see `.env.example`); no `.env` file is loaded automatically. Do not point it at a shared or production database for development or tests. Local database files are gitignored.

The organizer enters prices in **integer paise**, creates a future event with a start time in **IST**, and gets a 10-row × 20-seat map. All timestamps are stored in UTC. Customers create accounts, choose up to six seats, hold them for 10 minutes and confirm with simulated payment. A hold is freed on expiry; a booked seat is freed on cancellation. A seat is unique in `seat_claims` at the database level, across both holds and bookings. Transactions serialize competing writers on this local SQLite connection; losers receive `409 {"error":"seat_taken"}`.

Bookings pay a 5% fee on ticket prices, rounded half-up to the paisa. Cancellation refunds ticket prices only: 100% if at least 48 hours before start, 50% from 24 to under 48 hours, and is unavailable within 24 hours. The 50% refund is rounded half-up to the paisa. Organizer revenue is gross paid (tickets plus fees) minus ticket refunds, and seats sold excludes cancelled seats.

## API

All API responses are JSON. Failures are `{"error":"snake_case"}`. Authenticated mutating endpoints require the `X-CSRF-Token` header (returned on login/signup and by `GET /api/me`) and the `seatly_session` cookie; the customer ID is **never** taken from the request body. Sessions are HttpOnly, SameSite=Lax, and Secure on HTTPS. Browser forms use the same endpoints through HTML routes and hidden CSRF fields. Times sent to the API are RFC3339 with an explicit offset, converted to UTC; page times appear in IST.

| Method | Path | Purpose / JSON request |
| --- | --- | --- |
| POST | `/api/signup` | `{ "email": "...", "password": "..." }` (customer) |
| POST | `/api/login` | `{ "email": "...", "password": "..." }` |
| POST | `/api/logout` | End the session |
| GET | `/api/me` | Session email, role and CSRF token |
| GET | `/api/events` | Upcoming events |
| GET | `/api/events/{id}` | Event information |
| GET | `/api/events/{id}/seats` | Seats with `free`, `held` or `booked` state and paise prices |
| POST | `/api/events` | Organizer: `{ "title": "...", "venue": "...", "starts_at": "2027-06-01T19:00:00+05:30", "premium_paise": 120000, "standard_paise": 80000, "economy_paise": 50000 }` |
| POST | `/api/events/{id}/holds` | Customer: `{ "seats": ["A1", "A2"] }`; returns `hold_id`, expires in 600 seconds |
| POST | `/api/holds/{id}/confirm` | Customer: confirm their hold; fake payment always succeeds |
| GET | `/api/bookings` | Customer's bookings |
| POST | `/api/bookings/{id}/cancel` | Customer: cancel their booking; returns `refund_paise` |
| GET | `/api/organizer/events/{id}` | Owner-only seat sales, net revenue and booking list |

HTML routes: `/`, `/signup`, `/login`, `/events/{id}`, `/checkout/{hold_id}`, `/bookings`, `/organizer`, `/organizer/events/{id}`. Forms POST to the corresponding HTML paths.

## Checks

```sh
gofmt -l db.go service.go http.go cmd/seatly/main.go
go vet ./...
go test ./...
go build ./...
```

Tests use their own fresh temporary SQLite databases and never access `seatly.db`.
