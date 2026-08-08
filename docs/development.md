# Development

Devstrap is a Go module targeting Go 1.26. Keep the declarative safety model intact: providers detect and plan before they mutate, and all subprocess calls go through `internal/execx` without a shell.

## Local checks

Install Go 1.26, `golangci-lint`, and `govulncheck`, then run the same quality gates used in CI:

```sh
go mod verify
make format-check
make vet
make test
make test-race
make build
make lint
make vuln
```

`make build` produces a local binary for the host. `make release-check` validates the GoReleaser configuration without publishing artifacts. Release archives target only `darwin/arm64` and `darwin/amd64`.

## Contribution expectations

- Keep configuration strict and versioned; add tests for validation or profile-resolution changes.
- Keep plans deterministic. Sort externally visible resources and avoid unordered map output.
- Mark every state-changing subprocess as a mutation, preserve dry-run behavior, and never pass shell text to a runner.
- Test providers with fake executables or the fake runner. Tests must not mutate the host machine.
- Do not add credential handling, remote bootstrap installers, package removal, arbitrary commands, telemetry, or plugin execution to v0.1.

Before opening a pull request, run the local checks above and inspect the staged diff for unintended files or sensitive material.
