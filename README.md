# FitDesk

A single-studio class booking app. Django 5.2 and Django REST Framework serve a PostgreSQL API with JWT authentication; React 19, TypeScript and Vite 6 provide a role-aware interface. Email notifications use Django's console backend for local development.

## Requirements

- Python 3.10+, Node.js 20+ and npm, PostgreSQL 14+
- A local PostgreSQL database and user you control (never run seeds or tests against production)

## Quick start

1. Create a local database and user, for example using a PostgreSQL administrator:

   ```sql
   CREATE USER fitdesk WITH PASSWORD 'choose-a-local-password' CREATEDB;
   CREATE DATABASE fitdesk OWNER fitdesk;
   ```

   `CREATEDB` lets Django create and drop a separate **test** database. Use an isolated local PostgreSQL instance for tests. Do not give the app's production user `CREATEDB`.

2. Set up the backend from `backend/`:

   ```bash
   python3 -m venv .venv
   .venv/bin/pip install -r requirements.txt
   cp .env.example .env
   ```

   Edit `.env` with a unique `DJANGO_SECRET_KEY` (at least 32 random characters), your local database credentials, `DJANGO_DEBUG=1`, and the studio's IANA `STUDIO_TIME_ZONE` (e.g. `America/New_York`). Django does **not** automatically load `.env`; export its variables in your shell (e.g. `set -a; . ./.env; set +a`) before running commands. Never commit `.env`.

   ```bash
   .venv/bin/python manage.py migrate
   FITDESK_SEED_PASSWORD='choose-a-local-demo-password' .venv/bin/python manage.py seed_demo
   .venv/bin/python manage.py runserver 127.0.0.1:8000
   ```

   The seed command requires `DJANGO_DEBUG=1` and a password at least 12 characters long. It creates **studio_admin**, **trainer_1** through **trainer_3**, and **member_1** through **member_5**, all with the chosen demo password; three trainers have 08:00–18:00 weekly hours and 14 classes start at 09:00 on the next two complete calendar weeks. It is safe to repeat and refuses to run in production. Demo account emails use the fictitious `.example` domain.

3. In another terminal, from `frontend/`:

   ```bash
   npm ci
   npm run dev
   ```

   Visit `http://127.0.0.1:3000`. Vite proxies `/api` to Django at `127.0.0.1:8000`. For a frontend on another host, set `VITE_API_BASE` (see `frontend/.env.example`) and configure the reverse proxy or CORS separately; no browser secrets are required. `npm run build` produces `frontend/dist/`.

## Studio rules and roles

- **Admin:** creates classes, sets/removes studio-wide closed dates, edits any trainer's weekly schedule, reassigns trainers and cancels classes. A trainer must be available for the entire class and cannot have another active class overlapping the time. An existing future class prevents closing its date or removing its working hours until the class is cancelled or resolved.
- **Trainer:** sees classes and manages only their own weekly working hours.
- **Member:** sees classes, books an available future class (one booking per member/class, up to capacity), views their bookings and cancels their own booking. A cancelled booking can be booked again if the class remains available. Cancellation of an existing booking works even after its class is cancelled.

Times are stored as aware instants and interpreted in `STUDIO_TIME_ZONE` for weekly hours and closed days. Classes must start and finish on the same studio calendar day and within one working interval; cross-midnight classes are not supported. Closing a class retains its bookings for history and prevents new bookings. Active booked members receive **individual** console emails on class reassignment or cancellation after the change commits. Console email is not durable delivery.

## API (`/api/v1/`)

| Route | Method | Access / purpose |
| --- | --- | --- |
| `auth/token/` | POST | Username/password → access and refresh JWT |
| `auth/refresh/` | POST | Refresh JWT |
| `me/` | GET | Current account and role |
| `trainers/` | GET | Trainer directory |
| `schedules/`, `schedules/{id}/` | GET, POST, PUT/PATCH, DELETE | Weekly intervals; trainers may change only their own |
| `closed-days/`, `closed-days/{id}/` | GET, POST, DELETE | Admin changes studio closed dates |
| `classes/`, `classes/{id}/` | GET, POST | List/detail; admin creates |
| `classes/{id}/reassign/` | POST | Admin sends `{ "trainer": 2 }` |
| `classes/{id}/cancel/` | POST | Admin cancels and notifies |
| `classes/{id}/book/` | POST | Member books |
| `bookings/`, `bookings/{id}/` | GET | Member sees only their own bookings |
| `bookings/{id}/cancel/` | POST | Member cancels own booking |

Use `Authorization: Bearer <access>` for protected routes. Example class POST body: `{ "title": "Morning Flow", "trainer": 2, "starts_at": "2035-05-14T09:00:00Z", "ends_at": "2035-05-14T10:00:00Z", "capacity": 12 }`. Weekly intervals take `trainer`, `weekday` (Monday=0 through Sunday=6), `start_time` and `end_time` (`HH:MM`). Invalid availability/capacity returns HTTP 400; unauthorized role returns 403; an unauthenticated request returns 401.

## Check the project

With backend environment variables exported and **only an isolated, disposable PostgreSQL instance** configured:

```bash
cd backend
.venv/bin/python manage.py test --noinput
.venv/bin/python manage.py check
cd ../frontend
npm ci
npm run typecheck
npm test
npm run build
```

Django's test runner creates and drops its own test database. Frontend tests use Vitest. The initial migration is `backend/booking/migrations/0001_initial.py`; apply it with `manage.py migrate` to a new development database before seeding. No migrations or seeds run automatically when the servers start.
