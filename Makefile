
.PHONY: run build test test-race vet fmt check

run:
	go run ./cmd/hookforge

build:
	go build -o bin/hookforge ./cmd/hookforge

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

check: fmt vet test build
