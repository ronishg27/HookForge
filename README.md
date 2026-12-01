
# HookForge

A developer-focused webhook infrastructure platform built with Go.

HookForge helps developers manage webhook endpoints, publish events, deliver webhook requests reliably, monitor delivery attempts, and replay failed deliveries.

## Tech Stack

### Backend
- Go
- Gin
- PostgreSQL
- pgx

### Frontend
- Next.js
- TypeScript
- Tailwind CSS

### Infrastructure
- Docker
- Prometheus
- Grafana

## Architecture

HookForge follows a modular monolith architecture.

The Go application handles API requests and asynchronous webhook delivery through a bounded worker pool. PostgreSQL acts as the durable source of truth.

The frontend is maintained in the same repository but runs as a separate application.

## Project Structure

```text
cmd/          Application entry points
internal/     Backend application modules
migrations/   Database migrations
tests/        Integration tests
web/          Next.js frontend
deployments/  Docker and deployment configuration
configs/      Infrastructure configuration
```

## Development

Prerequisites:
- Go
- Node.js
- pnpm
- Docker

Backend:

```bash
go run ./cmd/hookforge
```

Frontend:

```bash
cd web
pnpm dev
```

## Project Status

Currently in initial project setup and backend foundation development.
