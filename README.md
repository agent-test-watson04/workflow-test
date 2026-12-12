# Loanly

Local loan application demo: Spring Boot 3.5 / Java 21 API with a React 18 / Vite client. Data is stored in an H2 file database across restarts. The local `demo` profile inserts example users and products once; this is **not a production configuration**.

## Requirements and start

Java 21, Node.js 22+, npm, and an internet connection for the initial Maven/npm dependency install. The Maven wrapper is included.

```sh
cd backend
./mvnw spring-boot:run
```

In another terminal:

```sh
cd frontend
npm ci
npm run dev -- --host 0.0.0.0 --port 5173
```

Open `http://localhost:5173`. API: `http://localhost:8080/api`. The Vite dev server proxies `/api` to port 8080. No external services are needed. API data is kept at `backend/data/loanly*` (ignored by Git). To use a different location, set `LOANLY_DB_URL` to a local H2 JDBC file URL; do **not** point tests at this database.

### Example accounts (local demo profile only)

| Role | Email | Password |
| --- | --- | --- |
| Applicant | applicant@loanly.local | Applicant123! |
| Officer | officer@loanly.local | Officer123! |
| Admin | admin@loanly.local | Admin123! |

The two sample products are Personal Loan and Home Improvement. Registration always creates an applicant; admin can change a user's role. Set `SPRING_PROFILES_ACTIVE` to a non-demo profile, configure a unique `LOANLY_JWT_SECRET` (at least 32 bytes), and replace these example credentials before any non-local use. The demo profile has a known signing key and seed passwords and is **only** for local development. Disable demo profile outside local development. For standalone frontend deployment, set `VITE_API_BASE_URL` to the API's `/api` URL; CORS currently permits local development origins only.

## Workflow and rules

Visitors browse products and preview EMI; amounts and tenures must fit an active product. Applicants create or update a **DRAFT**, then explicitly submit it. Submission automatically rejects with a reason when monthly EMI exceeds 50% of monthly income, or another application is already `SUBMITTED` or `UNDER_REVIEW`. Approved and rejected loans do not count as active applications for this rule. Officers move `SUBMITTED → UNDER_REVIEW → APPROVED/REJECTED`, with a required comment. On approval, the schedule starts one month after approval (UTC date), with month-end dates clamped for shorter months; the final principal payment clears rounding remainder. Product deletion deactivates the product without removing existing loans; public product listings omit deactivated products, while admins can still see them. Applicants can only view their own loans and schedules; officers can review all; admins manage products and user roles, not applicant loan details. Errors use `application/problem+json` (RFC 7807).

Authentication uses an 8-hour signed JWT and the client stores its current session in `sessionStorage` for refreshes. This demo has no password-reset or repayment collection integration; schedule `paid` values are informational and default to false.

## API

| Access | Routes |
| --- | --- |
| Public | `POST /api/auth/register`, `POST /api/auth/login`, `GET /api/products`, `POST /api/loans/emi-preview` |
| Applicant | `GET /api/applications/me`, `POST /api/applications`, `PUT /api/applications/{id}`, `POST /api/applications/{id}/submit`, `GET /api/applications/{id}`, `GET /api/applications/{id}/schedule` |
| Officer | `GET /api/applications?status=SUBMITTED`, `GET /api/applications/{id}`, `POST /api/applications/{id}/review|approve|reject` (JSON `comment`), `GET /api/applications/{id}/schedule` |
| Admin | `GET/POST /api/products`, `PUT/DELETE /api/products/{id}`, `GET /api/users`, `PUT /api/users/{id}` |

Protected routes take `Authorization: Bearer <token>`. Auth endpoints return `{ token, user }`.

## Checks

```sh
cd backend && ./mvnw clean verify
cd backend && ./mvnw org.owasp:dependency-check-maven:12.1.9:check
cd frontend && npm ci && npm run lint && npm run format:check && npm test && npm run build && npm audit --audit-level=high
```

The OWASP Maven dependency audit needs access to NVD's vulnerability feed; supply an NVD API key through your secure environment to avoid extremely slow unauthenticated downloads. It does not run as part of the standard build.

The backend tests use an isolated in-memory H2 database and never touch the normal persistent file database. Maven migrations are forward-only: to reverse a schema change, add a new migration rather than editing an applied version. No application servers or browser tests are needed to run the checks.
