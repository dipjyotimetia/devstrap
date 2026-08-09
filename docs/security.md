# Security model

Devstrap limits its scope to explicit, typed developer-tool state. It does not attempt to be MDM, endpoint security, a credential manager, or a general remote-execution tool.

## Command execution

Every provider command is represented as a program and argument vector and is executed through `internal/execx`. Devstrap does not use a shell to execute configuration-controlled input. Typed filesystem writes use the same central boundary, and `apply --dry-run` simulates all mutations while retaining read-only detection.

## Data and credentials

Devstrap does not read, store, log, or export passwords, Git credentials, GitHub tokens, API keys, authentication headers, or SSH private keys. GitHub authentication is only observed through `gh auth status`; Devstrap never starts `gh auth login`.

Command arguments and sensitive plan values are redacted in structured logs and JSON/text output. Logs are sent to stderr. Devstrap does not log configuration values or command output. SSH support never reads key contents and writes only a marker-scoped block after explicit adoption. Treat plans and generated exports as workstation metadata and review them before sharing.

## Mutation boundaries

- `plan`, `status`, `diff`, `doctor`, and `validate` do not mutate the workstation.
- `apply` requires an interactive Huh confirmation unless `--yes` is supplied; `--accessible` opts into Huh's form-level screen-reader mode.
- Non-interactive apply without `--yes` fails rather than guessing consent.
- Devstrap does not remove packages that are not declared.
- It does not install Homebrew remotely or run arbitrary remote scripts.
- Export uses exclusive creation and refuses to replace the active configuration.

## Reporting issues

For reporting instructions, see [SECURITY.md](../SECURITY.md).
