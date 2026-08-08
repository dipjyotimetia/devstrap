.PHONY: test test-race vet lint vuln build

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

lint:
	golangci-lint run

vuln:
	govulncheck ./...

build:
	go build ./cmd/devstrap
