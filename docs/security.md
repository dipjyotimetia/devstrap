# Security model

Devstrap manages a deliberately small, declarative set of workstation state. It detects actual state, creates a plan, and requires confirmation before applying changes. In non-interactive use, `apply` requires `--yes`; `--dry-run` simulates mutations while still performing read-only detection.

## Boundaries

- Every subprocess uses a structured program and argument list. Devstrap never invokes a shell.
- Homebrew is never installed remotely and unmanaged packages are never removed.
- Devstrap does not initiate GitHub authentication and does not inspect Git credentials.
- It does not manage credentials, tokens, passwords, SSH keys, arbitrary dotfiles, arbitrary Git settings, plugins, telemetry, or daemon processes.
- Export writes only supported, safe state to `devstrap.generated.toml`; it does not overwrite the active configuration or export secrets.

## Logs

Logs use `log/slog` and go to stderr. Sensitive command arguments are redacted. Devstrap does not log configuration values, subprocess output, credentials, tokens, or passwords. Treat generated plans and exports as workstation metadata and review them before sharing.

## Reporting a vulnerability

Do not open a public issue for a suspected vulnerability. Contact the repository maintainers privately with a minimal reproduction, affected version or commit, impact, and suggested mitigation. Avoid including credentials or sensitive workstation data in the report.
