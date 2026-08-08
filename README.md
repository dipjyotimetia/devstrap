# Devstrap

Devstrap is a declarative, macOS-only workstation setup tool. It detects the current machine, shows a deterministic reconciliation plan, and only mutates state when you explicitly run `apply`.

## Install

Download the matching macOS archive from the releases page, put `devstrap` on your `PATH`, then run:

```sh
devstrap init
devstrap validate
devstrap plan
devstrap apply
```

`apply` prompts before changes. In scripts, use `devstrap apply --yes`; use `--dry-run` to simulate every mutation while still performing read-only detection.

## Configuration

Devstrap first looks for `devstrap.toml` in the current directory, then `$XDG_CONFIG_HOME/devstrap/config.toml`, then `~/Library/Application Support/devstrap/config.toml`. Use `--config` to select a specific file.

```toml
version = 1

[homebrew]
formulae = ["git", "jq"]
casks = ["visual-studio-code"]

[mise.tools]
go = "1.26"
node = "stable"

[git]
default_branch = "main"
pull_rebase = true

[vscode]
extensions = ["golang.Go"]

[macos]
finder_show_all_files = true
dock_autohide = true
```

Profiles live beside the root config in `.devstrap/profiles/<name>.toml`. Root `profiles` are merged in order: scalar child values override parents, maps merge deeply, and lists are an ordered unique union.

## Providers and boundaries

v0.1 manages only declared Homebrew formulae/casks, mise global tool versions, three Git settings, VS Code extensions, and five explicit macOS settings. It detects GitHub CLI authentication for `doctor`, but never starts a login. It never installs Homebrew remotely, removes unmanaged packages, reads credentials, manages SSH keys/tokens, or runs arbitrary shell commands.

`devstrap export` writes a sorted, safe `devstrap.generated.toml` and refuses to overwrite existing or active configuration. It exports only supported, non-secret configuration.

## Logging

Devstrap uses Go's standard `log/slog` package. Structured logs are written to stderr, so stdout remains safe for plans and JSON consumers. Logging defaults to JSON at `warn` level; enable operational detail with:

```sh
devstrap --log-level=info plan
devstrap --log-level=debug --log-format=text apply --yes
```

Each invocation has a generated `run_id`. Events cover plan/execution summaries and subprocess lifecycle, with stable names such as `plan_finished`, `execution_finished`, and `command_failed`. Command arguments marked sensitive are logged as `[REDACTED]`; Devstrap never logs configuration values, command output, credentials, tokens, or passwords.

## Development

```sh
go test ./...
go test -race ./...
go vet ./...
golangci-lint run
govulncheck ./...
```

The project targets `darwin/arm64` and `darwin/amd64`. Other platforms exit with code 6.
