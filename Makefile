.PHONY: format-check test test-race vet lint vuln build release-check

format-check:
	test -z "$$(gofmt -l .)"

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

release-check:
	goreleaser check
