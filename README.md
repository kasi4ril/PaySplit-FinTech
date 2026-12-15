# PaySplit

PaySplit is a full-stack fintech application that turns a confirmed salary payment into an
automatic, auditable allocation across the user's savings wallets and external beneficiaries.

A user receives a dedicated salary collection account. When salary lands and is confirmed, PaySplit
runs their active split rules in priority order, moves money to each destination, and leaves any
unallocated remainder in the salary account. Every movement is recorded in a double-entry ledger.

Built as part of the Talent Nation / Learn2Earn full-stack assessment (1-week timebox).

---

## Contents

- [Architecture](#architecture)
- [Feature set](#feature-set)
- [Tech stack](#tech-stack)
- [Getting started](#getting-started)
- [Environment variables](#environment-variables)
- [Provider integrations](#provider-integrations)
- [API overview](#api-overview)
- [Testing](#testing)
- [Security notes](#security-notes)
- [Design decisions](#design-decisions)
- [Known limitations](#known-limitations)

---

## Architecture

The backend is a hexagonal (ports & adapters) Go service:

```
cmd/api/main.go          composition root: config, provider selection, router, worker
internal/
  domain/                pure logic: split engine, ledger invariants (no I/O)
  ports/                 interfaces: PaymentProvider, VerificationProvider, EmailSender
  service/               use cases: auth, OTP, KYC, destinations, split orchestration, pay cycles
  adapters/
    postgres/            repositories (pgx)
    brevo/ bytid/ monnify/ hepaid/ prembly/ resend/ zeptomail/
  transport/http/        chi router, handlers, middleware (JWT, RBAC, KYC gate, rate limit)
  worker/                background jobs (reconciliation, sweep, reminders)
migrations/              forward-only SQL, applied in lexical order
tests/                   unit + integration (real Postgres)
```

The split engine, ledger and scheduler never import a provider SDK. Swapping Monnify for another
banking provider means writing one adapter against `ports.PaymentProvider`.

### Money model

- All amounts are integer **kobo**; there are no floats in the money path.
- `journal_entries` + `ledger_lines` form the double-entry ledger; every journal must balance.
- Balances are **derived** by summing ledger lines, never stored and mutated.
- Ledger records are **immutable** — a database trigger rejects UPDATE/DELETE. Corrections are
  posted as compensating entries (e.g. `PAYOUT_REVERSAL`).

---

## Feature set

**Onboarding & auth**
- Registration, login, JWT sessions, role-based access (`CUSTOMER` / `ADMIN`).
- Email verification with real six-digit OTPs (hashed, expiring, single-use, rate-limited).
- Profile setup (country + E.164 phone) required before KYC.
- Account suspension enforced at login.

**Identity verification**
- BVN/NIN verification with facial comparison via Bytid.
- Hosted liveness sessions, plus webhook reconciliation for async results.
- Approval fails closed: a face match alone is not enough without confirmed liveness; ambiguous
  results go to `PENDING_REVIEW` rather than `APPROVED`.
- Approval provisions the user's reserved salary collection account.

**Split engine**
- Rules by fixed amount or percentage (basis points), evaluated in priority order.
- All-or-nothing per rule; deterministic ordering; one rule per destination.
- Automatic execution on confirmed pay-in, and manual "Run Now".
- Unallocated remainder stays in the salary account (never auto-swept).

**Ledger & history**
- Double-entry journal for every movement; derived balances.
- Transaction history, split executions with per-destination breakdown, CSV export, PDF receipts.

**Payments**
- Reserved collection accounts and bank-account name lookup.
- Beneficiary disbursements with idempotency keys.
- Webhook-driven pay-in: signature verification, deduplication, ledger credit, automatic split.

**Scheduling & reliability (background worker)**
- Monthly pay-cycle claim prevents splitting the same cycle twice.
- Unsplit pay-in sweep recovers crashes and missed webhooks.
- Payout reconciliation polls the provider and re-drives uncertain transfers with the same
  idempotency key; funds are never reversed while the outcome is unknown.
- Date-based upcoming-salary reminders (email only — never a financial action).

**Admin**
- Overview metrics, customer list, customer detail (KYC, salary account, wallets, rules).
- Suspend / reactivate accounts, with audited operator and reason.
- Simulated salary pay-in for testing the split pipeline.

---

## Tech stack

| Layer | Choice |
|---|---|
| Backend | Go 1.26, `chi` v5 router, `pgx` v5 |
| Auth | JWT (`golang-jwt` v5), bcrypt |
| Database | PostgreSQL with forward-only SQL migrations |
| Frontend | React 19, TypeScript, Vite 8, Tailwind CSS v4, React Router 7 |
| Email | Brevo (primary), Resend / ZeptoMail (fallbacks) |
| Identity | Bytid (primary), Prembly (fallback) |
| Payments | Monnify (primary), HePaid sandbox (fallback) |

---

## Getting started

### Prerequisites

- Go 1.26+
- Node.js 20+
- PostgreSQL 15+ (Docker or local)

### 1. Database

With Docker:

```bash
docker compose up -d db
```

Without Docker, create two databases on port `5435`:

```sql
CREATE DATABASE paysplit;
CREATE DATABASE paysplit_test;
```

### 2. Configure the backend

```bash
cd backend
cp .env.example .env
```

Fill in at minimum `DATABASE_URL`, `JWT_SECRET`, and `PII_ENCRYPTION_KEY`:

```bash
openssl rand -hex 32      # JWT_SECRET
openssl rand -base64 32   # PII_ENCRYPTION_KEY (exactly 32 bytes)
```

> `PII_ENCRYPTION_KEY` encrypts stored BVN/NIN and account numbers. **Never change it after data
> exists** or previously stored values become undecryptable.

### 3. Apply migrations

The API does not auto-migrate. Apply the files in order:

```bash
for f in migrations/0*.sql; do
  sed '/-- +goose Down/,$d' "$f" | psql "$DATABASE_URL" -v ON_ERROR_STOP=1
done
```

### 4. Run

From the repo root, start both processes:

```bash
./start.sh
```

Or run them separately:

```bash
cd backend && go run ./cmd/api          # API on :8081
cd frontend && npm install && npm run dev   # UI on :5173
```

The frontend proxies `/api` and `/health` to `localhost:8081` (see `frontend/vite.config.ts`).

### 5. Create an admin

Registration always creates a `CUSTOMER`. Promote an account manually:

```sql
UPDATE users SET role = 'ADMIN' WHERE email = 'you@example.com';
```

Then sign in at `/admin`.

### 6. Verify it is wired up

Startup logs state which providers are active:

```
"msg":"email provider configured","provider":"brevo"
"msg":"kyc provider configured","provider":"bytid"
"msg":"payments provider configured","provider":"monnify","sandbox":true
```

Warnings such as `no Monnify credentials; using HePaid sandbox fallback` mean that provider is not
configured yet. The app still runs; the corresponding calls use the fallback.

---

## Environment variables

See [`backend/.env.example`](backend/.env.example) for the full list. The important ones:

| Variable | Purpose |
|---|---|
| `APP_ENV` | `development` returns dev OTP codes in API responses; use `production` when deployed |
| `DATABASE_URL` | Postgres connection string |
| `JWT_SECRET` | Signs session tokens |
| `PII_ENCRYPTION_KEY` | AES-256 key for BVN/NIN and account numbers (32 bytes, base64) |
| `BREVO_API_KEY`, `BREVO_FROM_EMAIL` | Email sender (verified in Brevo) |
| `BYTID_API_KEY`, `BYTID_WEBHOOK_SECRET` | Identity provider (sandbox keys start `uvk_test_`) |
| `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY`, `MONNIFY_CONTRACT_CODE`, `MONNIFY_WALLET_ACCOUNT` | Banking provider |
| `FRONTEND_URL` | Allowed CORS origin and links in emails |

A provider is enabled when its key is present; otherwise the fallback (or none) is used.

---

## Provider integrations

### Email — Brevo
`POST https://api.brevo.com/v3/smtp/email` with an `api-key` header. The sender address must be
verified in the Brevo dashboard. In development the OTP is also returned in the API response.

### Identity — Bytid
Base `https://api.bytid.com/v1`, Bearer auth. Endpoints used:

- `POST /identity/bvn/face-match`, `POST /identity/nin/face-match`
- `POST /liveness/sessions`, `GET /liveness/sessions/{id}`
- Webhook signature: `t=<timestamp>,v1=<hmac>` over `<timestamp>.<body>`

### Payments — Monnify
Base `https://sandbox.monnify.com`. Auth via Basic → Bearer token (cached). Endpoints used:

- `POST /api/v2/bank-transfer/reserved-accounts`
- `POST /api/v2/disbursements/single/validate-account`
- `POST /api/v2/disbursements/single`
- Webhook signature: `monnify-signature` = HMAC-SHA512 of the raw body with the secret key

### Webhook URLs

Register these with each provider. Locally, expose the API with a tunnel
(`cloudflared tunnel --url http://localhost:8081`):

| Provider | URL |
|---|---|
| Monnify | `{PUBLIC_URL}/api/v1/webhooks/monnify` |
| Bytid | `{PUBLIC_URL}/api/v1/webhooks/bytid` |

`/api/v1/webhooks/payments` is a provider-agnostic alias. Webhook signatures are verified before
any state changes; unverified requests are rejected with `401`.

---

## API overview

All routes are under `/api/v1`. Authenticated routes require `Authorization: Bearer <token>`.

| Method | Path | Notes |
|---|---|---|
| `POST` | `/auth/register` | Returns token + user in development |
| `POST` | `/auth/verify-email` | Consumes the emailed token |
| `POST` | `/auth/resend-verification` | 60s cooldown |
| `POST` | `/auth/login` | |
| `GET` | `/me` | Current user |
| `PUT` | `/me/profile-setup` | Country + E.164 phone |
| `GET` | `/kyc/status` | |
| `POST` | `/kyc/nigeria` | BVN/NIN + selfie or liveness session |
| `POST` | `/kyc/liveness-session` | Create hosted liveness step |
| `GET` | `/kyc/liveness-session/{id}` | Poll outcome |
| `GET` | `/salary-account` | Provisioned collection account |
| `POST`/`GET` | `/wallets` | |
| `POST`/`GET` | `/beneficiaries` | |
| `POST`/`GET` | `/split-rules` | |
| `PATCH` | `/split-rules/{id}/status` | Activate / pause |
| `GET` | `/dashboard` | Balances + recent activity |
| `POST` | `/splits/run` | Manual split (requires approved KYC) |
| `GET` | `/splits/executions` | |
| `GET` | `/transactions` | |
| `POST` | `/wallets/{id}/move-to-salary` | Move funds back (requires approved KYC) |
| `GET` | `/exports/transactions.csv` | |
| `GET` | `/exports/executions/{id}/receipt.pdf` | |
| `GET` | `/admin/overview` | Admin only |
| `GET` | `/admin/users`, `/admin/users/{id}` | Admin only |
| `PATCH` | `/admin/users/{id}/status` | Suspend / reactivate |
| `POST` | `/admin/pay-ins` | Simulate a confirmed pay-in |

Errors use a consistent envelope:

```json
{ "error": { "code": "KYC_REQUIRED", "message": "..." } }
```

---

## Testing

```bash
cd backend
go test ./...            # unit + integration
go test ./tests/unit/ -v
go test ./tests/integration/ -v
```

Integration tests need a real Postgres. Override the default
(`postgres://postgres:postgres@localhost:5435/paysplit_test?sslmode=disable`) with
`TEST_DATABASE_URL`. These tests reset the `public` schema, so never point them at a database you
care about.

Coverage highlights:

- Split engine: percentage/fixed allocation, priority order, insufficient funds, duplicate
  destination rejection.
- Ledger: zero-sum invariant across the whole database after concurrent manual splits.
- Providers: adapter contract tests for Bytid and Monnify (signatures, payload shapes, fail-closed
  status mapping).
- Scheduling: duplicate pay-cycle prevention, unsplit-pay-in recovery, stale payout reconciliation,
  reminder deduplication.
- HTTP: auth/onboarding, KYC gating, admin detail + suspension.

```bash
cd frontend
npm run build     # type-check + production build
npm run lint
```

---

## Security notes

- Passwords: bcrypt. Sessions: signed JWTs with expiry.
- OTPs are stored as HMAC hashes, never plaintext, and compared in constant time.
- PII (BVN/NIN, account numbers) is encrypted at rest with AES-256-GCM.
- Webhooks are verified by HMAC before any state change; replay is prevented by unique event ids.
- Public auth routes are rate limited. All balances and permissions are enforced server-side.
- `.env` files are gitignored; only `.env.example` with placeholders is committed.

---

## Design decisions

**Why Go + hexagonal layering.** The assessment grades the split engine, ledger and scheduler as
provider-independent core. Ports keep vendor SDKs at the edge, and the domain package has no I/O so
the split rules can be unit-tested without a database.

**Why a double-entry ledger instead of balances.** Balances that are stored and mutated drift under
concurrency and retries. Deriving balances from immutable, balanced journals makes reconciliation
provable: the integration test asserts the entire database sums to zero.

**Why pay-in-triggered, not date-triggered, splitting.** The PRD is explicit that an expected salary
date must not move money. The scheduler therefore guards the *cycle* (idempotency, recovery,
reconciliation) rather than initiating payments on a calendar day.

**Why webhook + sweep + reconciliation.** Provider webhooks are best-effort. Splitting on the
webhook alone loses salaries when delivery fails; splitting on a timer alone double-processes. The
worker makes the webhook the fast path and the sweep the safety net, with database uniqueness as the
final authority.

**Why fail-closed KYC.** A face match on a photograph is not proof of a live person. Approval
requires both a score above threshold and vendor-confirmed liveness; anything ambiguous is held for
review rather than approved.

**Provider choices.** Brevo for transactional email (generous free tier, verified-sender model,
simple REST API). Bytid for BVN/NIN with facial matching and a hosted liveness flow in one vendor.
Monnify for reserved collection accounts and disbursements, which is exactly the shape this product
needs (Paystack's dedicated accounts have onboarding friction). Each sits behind a port so the
choice is reversible.

---

## Known limitations

- Splitting is monthly; weekly/fortnightly schedules are out of scope for v1.
- Only Nigerian identity and banking providers are implemented.
- In-app notifications are not built; notifications are email only.
- The admin pay-in simulation exists for demo/testing alongside real provider webhooks.
