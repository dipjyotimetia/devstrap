# Contributing to Devstrap

Thanks for helping make developer workstations reproducible and safe.

## Before you start

- Read [the product requirements](docs/PRD.md), [architecture](docs/architecture.md), and [security model](docs/security.md).
- Keep a change focused. Do not bundle unrelated refactors, generated files, or dependency updates with a provider change.
- Discuss broad behavior or compatibility changes in an issue before implementation.

## Development setup

Devstrap is a Go 1.26 module. Install Go, `golangci-lint`, and `govulncheck`, then run:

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

Use `make release-check` to validate release configuration without publishing anything.

## Contribution rules

- Add tests for every behavior change. Provider unit tests should use `execx` fakes; process-boundary tests must use fake executables and never mutate the host machine.
- Preserve deterministic output. Sort user-visible collections and avoid map-order-dependent output.
- Use `context.Context` for blocking work and wrap meaningful errors with `%w`.
- Providers must use `internal/execx.Runner`; do not call `os/exec` or `sh -c` from a provider.
- Mark every state-changing command as a mutation and preserve the dry-run guarantee.
- Do not add arbitrary shell execution, secret persistence/collection, remote bootstrap execution, automatic removal of unmanaged packages, telemetry, or plugins to v0.1.
- Update the configuration/provider documentation and examples whenever supported configuration changes.

## Pull requests

Describe the user-visible behavior, safety considerations, tests run, and documentation changes. Review the staged diff for unintended files and sensitive material before opening the pull request. Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md), not in a public issue.
