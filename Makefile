
.PHONY: run build test test-race vet fmt check \
        web-install web-dev web-build web-start web-lint web-typecheck \
        dev build-all check-all

# -------------------------
# Backend (Go)
# -------------------------

run:
	go run ./cmd/hookforge

build:
	go build -o bin/hookforge ./cmd/hookforge

build-go: 
	go build -o bin/hookforge ./cmd/hookforge
	go build -o bin/hookforge ./cmd/migrate
	go build -o bin/hookforge ./cmd/provision

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

check: fmt vet test build

# -------------------------
# Frontend (Next.js)
# -------------------------

web-install:
	cd web && pnpm install

web-dev:
	cd web && pnpm dev

web-build:
	cd web && pnpm build

web-start:
	cd web && pnpm start

web-lint:
	cd web && pnpm lint

web-typecheck:
	cd web && pnpm typecheck

# -------------------------
# Combined workflows
# -------------------------

dev:
	@echo "Start backend and frontend in separate terminals:"
	@echo "Terminal 1: make run"
	@echo "Terminal 2: make web-dev"

build-all: build web-build

check-all: fmt vet test web-lint web-typecheck
