# Shiftly

A staff shift scheduler with a Go/SQLite API and a React/TypeScript UI. Managers plan shifts, decide claims and see payroll costs; staff request open shifts and see their approved hours and pay.

## Requirements

- Go 1.22 or newer, Node.js 20.19+ or 22.12+, npm
- No external database server or CGO is needed: SQLite is provided by `modernc.org/sqlite`.

## Setup

```sh
cd backend && go mod download && cd ..
cd frontend && npm ci && cd ..
export JWT_SECRET="$(openssl rand -hex 32)" # use your own random secret; keep it private
cd backend && go run ./cmd/seed && cd ..
./scripts/dev.sh
```

The seed command creates `backend/shiftly.db` on the first run, applies numbered migrations and inserts demo data. It can be run again without duplicating the demo records. The app does **not** seed automatically. `DATABASE_PATH` can override the default path (relative to the backend working directory); set it to a new path before seeding if you want a separate database. An existing database with unapplied migrations must be upgraded explicitly with `cd backend && go run ./cmd/migrate` after a backup. The migration command does not drop or roll back data; schema rollbacks require restoring a backup. Do not use the demo accounts or seed command on a production database.

To start services separately: run `cd backend && go run ./cmd/shiftly` (API on **:8090**) and `cd frontend && npm run dev` (UI on **:5173**, with `/api` proxied to the API). Set `JWT_SECRET` to at least 32 characters in the backend environment. `scripts/dev.sh` requires the same environment variable and stops both services when it exits. Do not put secrets in frontend variables. See `.env.example` for variable names; the example file is not loaded automatically.

### Demo sign-ins

| Role | Email | Password |
| --- | --- | --- |
| Manager | `manager@shiftly.test` | `Manager@123` |
| Staff | `asha@shiftly.test` | `Staff@123` |
| Staff | `ravi@shiftly.test` | `Staff@123` |
| Staff | `neha@shiftly.test` | `Staff@123` |

The seed also makes 10 open, eight-hour shifts over the current and following ISO weeks. New signups always have the STAFF role.

## API

All routes have the `/api` prefix. Except login and signup, send `Authorization: Bearer <token>` (HS256 JWT, valid for 24 hours). Successful responses are JSON. Errors use `{ "error": "snake_case" }`; for example `shift_taken`, `shift_overlap` and `weekly_limit` return HTTP 409. Dates and times in request/response bodies are ISO 8601 instants; the UI converts IST form times to UTC. Shift prices use integer **paise per hour**.

| Method | Route | Role | Purpose |
| --- | --- | --- | --- |
| POST | `/api/auth/signup` | Public | Register a STAFF user with email/password |
| POST | `/api/auth/login` | Public | Get token and user |
| GET | `/api/me` | Both | Current user from token |
| GET | `/api/shifts` | Both | Manager: all nondeleted shifts; staff: future open shifts |
| POST | `/api/shifts` | Manager | Create shift (`starts_at`, `ends_at`, `role`, `rate_paise`) |
| PUT | `/api/shifts/{id}` | Manager | Edit an open shift |
| DELETE | `/api/shifts/{id}` | Manager | Soft-delete an open shift |
| POST | `/api/shifts/{id}/claim` | Staff | Exclusively reserve an open shift, pending approval |
| GET | `/api/my/shifts` | Staff | Own pending and approved shifts |
| GET | `/api/my/pay?week=YYYY-Www` | Staff | Approved minutes and pay for ISO week |
| GET | `/api/claims` | Manager | Claims and claim statuses |
| POST | `/api/claims/{id}/approve` | Manager | Approve with overlap and weekly limit checks |
| POST | `/api/claims/{id}/reject` | Manager | Reject and reopen shift |
| GET | `/api/reports/weekly?week=YYYY-Www` | Manager | Hours and cost per staff member |

A pending claim reserves the shift; only one staff member can claim it until a manager rejects it. Shifts with pending or approved claims cannot be edited or deleted (409 `shift_has_claims`) to preserve payroll history. Rejecting a claim reopens the shift. Only approved shifts count toward weekly pay or the 48-hour cap. Overlap checks compare actual instants, including shifts crossing midnight. The business day and ISO week are determined by the shift **start in IST**; the entire shift counts in that week. Approved minutes beyond 40 per staff per week are paid at 1.5×. Rates and totals use integer paise/minutes; the weekly sum is rounded half up. Example: 44h at ₹250/h = ₹11,500.00.

## Checks

```sh
cd backend && gofmt -l . && go vet ./... && go test -race ./...
cd frontend && npm run lint && npm run type-check && npm run test && npm run build
```

Backend tests use temporary SQLite databases, not the development DB. Frontend tests are Vitest unit tests; no browser or end-to-end tests are included.
