# HookForge

HookForge is a webhook infrastructure platform (modular monolith) built in Go. It accepts tenant-authenticated events, persists them durably in PostgreSQL, and delivers webhook requests asynchronously with bounded workers, lease-based ownership, retries, and attempt tracking.

## Current implementation

Implemented in the backend today:

- HTTP API (Gin) with:
  - `GET /health` (liveness)
  - `GET /ready` (PostgreSQL readiness check)
  - `POST /api/v1/events` (authenticated event ingestion; supports `Idempotency-Key`)
  - `POST /api/v1/api-keys`, `GET /api/v1/api-keys`, `DELETE /api/v1/api-keys/:id` (tenant-scoped API key management)
- API key authentication (`Authorization: Bearer <raw_api_key>`). Raw keys are shown once; only prefix/hash are stored.
- Transactional event ingestion: validates input, computes a request hash, enforces idempotency (same key + same request replays result; same key + different request conflicts), creates the event and delivery rows atomically.
- Async delivery runtime: dispatcher claims due deliveries (`FOR UPDATE SKIP LOCKED`), fixed worker pool, lease renewal/recovery, signed webhook delivery (HMAC-SHA256), attempt recording, retry scheduling, and graceful shutdown.
- Webhook signing secrets encrypted at rest (AES-256-GCM; `WEBHOOK_ENCRYPTION_KEY` required).
- CLI commands for migrations and tenant/API-key provisioning.

Not implemented yet (present in docs/design, not in HTTP/runtime surface):

- Endpoint/subscription management HTTP APIs
- Delivery listing/inspection/replay HTTP APIs
- Dashboard authentication/UI features (the `web/` app is a Next.js scaffold)
- Prometheus/Grafana config and metrics wiring
- Full Docker stack for app/web/observability (only PostgreSQL compose is provided)

## Tech stack

- **Backend:** Go (`go 1.27.4`, module `github.com/ronishg27/HookForge`), Gin, pgx/v5, PostgreSQL 17, golang-migrate
- **Frontend:** Next.js 16 (App Router), React 19, TypeScript, Tailwind CSS 4, pnpm
- **Local infra:** Docker Compose (PostgreSQL service)

## Project structure

```text
HookForge/
  cmd/
    hookforge/     API + worker runtime entrypoint
    migrate/       Database migration CLI (up/down)
    provision/     Tenant + initial API key bootstrap CLI
  internal/        Application code (app wiring, config, DB, domain modules, HTTP, webhook, worker)
  migrations/      SQL migrations
  tests/           Integration test directory (currently empty; tests are mostly package-local *_test.go)
  web/             Next.js frontend scaffold
  deployments/     Docker Compose (PostgreSQL)
  configs/         Infrastructure config directory (currently empty)
  .env.example     Environment variable template
  Makefile         Common backend/frontend commands
```

## Prerequisites

- Go (version compatible with `go.mod`; module declares `go 1.27.4`)
- Node.js + pnpm (`10.17.1` for the web package)
- Docker (optional, for local PostgreSQL)
- PostgreSQL 17 (local or Docker)

## Local setup

Run commands from `HookForge/` unless noted.

1. Create an env file:

   ```bash
   cp .env.example .env
   ```

   On Windows PowerShell, copy the file manually or use `Copy-Item .env.example .env`.

2. Set `WEBHOOK_ENCRYPTION_KEY` in `.env` to a base64-encoded 32-byte key. See `generate_webhook_encryption_key.md` for a PowerShell helper.

3. Start PostgreSQL (optional Docker):

   ```bash
   docker compose -f deployments/docker-compose.yml up -d
   ```

   The compose file exposes Postgres on `localhost:5433` and uses the credentials from `.env`/defaults.

4. Apply migrations:

   ```bash
   go run ./cmd/migrate up
   ```

5. Provision a tenant and initial API key (prints the raw key once):

   ```bash
   go run ./cmd/provision -tenant "HookForge" -key "Initial Admin Key"
   ```

6. Start the backend:

   ```bash
   go run ./cmd/hookforge
   ```

## Common commands

Backend (from `HookForge/`):

```bash
go run ./cmd/hookforge
go build -o bin/hookforge ./cmd/hookforge
go test ./...
go test -race ./...
go vet ./...
gofmt -w .

go run ./cmd/migrate up
go run ./cmd/migrate down
```

Makefile shortcuts:

```bash
make run
make build
make test
make test-race
make vet
make fmt
make check
make build-all
make check-all
```

Frontend (from `HookForge/web/`):

```bash
pnpm install
pnpm dev
pnpm build
pnpm lint
pnpm typecheck
```

## Configuration

Key environment variables (see `.env.example` for defaults):

- `APP_ENV`, `APP_PORT`, `LOG_LEVEL`
- `DATABASE_URL`
- `WORKER_COUNT`, `WORKER_CHANNEL_CAPACITY`, `DISPATCHER_POLL_INTERVAL`
- `DELIVERY_LEASE_DURATION`, `LEASE_RENEWAL_INTERVAL`, `DELIVERY_HTTP_TIMEOUT`
- `MAX_DELIVERY_ATTEMPTS`, `RETRY_INITIAL_DELAY`, `RETRY_MAX_DELAY`
- `RECOVERY_BATCH_SIZE`, `RECOVERY_POLL_INTERVAL`, `SHUTDOWN_GRACE_PERIOD`
- `WEBHOOK_ENCRYPTION_KEY` (base64-encoded 32-byte key)

## Notes

- PostgreSQL is the durable source of truth. Delivery is at-least-once (duplicates are possible after crashes/timeouts).
- Integration-style DB tests use `DATABASE_URL` (loaded from `.env` by test support) and skip when the DB is unavailable.
- For architecture and implementation guidance, see the root `AGENTS.md` and `docs/`.
