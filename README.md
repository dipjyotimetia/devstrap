# Devstrap

Devstrap is infrastructure-as-code for a macOS developer workstation. Describe the tools and supported preferences you want in TOML; Devstrap detects the current state, presents a deterministic plan, and applies only the declared changes after confirmation.

Devstrap is an early v0.1 project. It supports macOS on Apple Silicon and Intel Macs only.

## Quick start

Install a macOS release binary, place `devstrap` on your `PATH`, then create and review a configuration:

```sh
devstrap init
devstrap validate
devstrap plan
devstrap apply
```

`apply` asks for confirmation through the interactive form. For automation, pass `--yes`; an apply without `--yes` fails closed when input is non-interactive. Use `--accessible` to switch interactive profile selection and confirmation into Huh's screen-reader-friendly prompt mode. To fully detect, validate, and render a plan without executing a mutation, use:

```sh
devstrap apply --dry-run
```

Start from one of the examples in [examples](examples): [minimal](examples/minimal.toml), [Go developer](examples/go-developer.toml), [platform engineer](examples/platform-engineer.toml), [frontend developer](examples/frontend-developer.toml), or [AI engineer](examples/ai-engineer.toml).

## What v0.1 manages

- Homebrew formulae and casks that are explicitly declared
- mise global tool selections
- Git global `init.defaultBranch`, `core.autocrlf`, and `pull.rebase`
- Safe typed Git identity and hygiene settings (`user.name`, `user.email`, `fetch.prune`, `core.excludesFile`)
- An opt-in, marker-scoped SSH client configuration block
- VS Code extensions
- Five typed macOS preferences: Finder hidden files, Dock autohide, screenshot location, key repeat, and trackpad tap-to-click
- An opt-in, marker-scoped Zsh block for declared PATH entries and mise, fzf, direnv, zoxide, and completion activation
- GitHub CLI availability/authentication diagnostics

See [configuration](docs/configuration.md), [provider reference](docs/providers.md), and [architecture](docs/architecture.md) for the precise contract.

## Safety boundaries

Devstrap plans before it applies and verifies each completed mutation. It does not install Homebrew with a remote script, remove unmanaged packages, run configuration-controlled shell commands, handle credentials or SSH private keys, start GitHub authentication, collect telemetry, or load plugins. SSH and Zsh support only write their own explicitly adopted blocks in `~/.ssh/config` and `~/.zshrc`.

`devstrap export` writes only supported non-sensitive state to `devstrap.generated.toml`; it never overwrites an existing file or the active configuration.

## Commands

| Command | Purpose |
| --- | --- |
| `init` | Create a starter configuration from a built-in template. |
| `validate` | Parse and validate configuration without contacting providers. |
| `plan` | Detect declared resources and display the reconciliation plan. |
| `apply` | Apply planned creates and updates after confirmation. |
| `status` | Summarize provider health, managed resources, and drift. |
| `diff` | Show complete desired-versus-actual resource values and exit 4 when drift exists. |
| `doctor` | Render provider diagnostics; use `--provider <name>` to filter. |
| `export` | Generate a safe configuration from supported detected state. |
| `providers` | List built-in providers. |
| `completion` | Generate Bash, Zsh, or Fish shell completion. |
| `version` | Print the Devstrap version. |

Global flags include `--config`, `--profile`, `--json`, `--no-color`, `--quiet`, `--accessible`, `--log-level`, `--log-format`, `--dry-run`, `--yes`, and `--parallelism`. `--accessible` affects only interactive forms. `--no-color` disables ANSI styling in human output and forms, while `--quiet` suppresses human plan output. In v0.1, `--profile` selects a starter template for `init`; state-command profile overrides intentionally await a defined merge precedence. `plan --check` exits 4 when it finds declared-state drift.

## Machine-readable output and exits

`plan`, `status`, `diff`, and `doctor` accept `--json`. JSON output remains unstyled, versioned, deterministically ordered, and redacted; combine it with `--quiet` or `--no-color` safely in automation.

| Exit code | Meaning |
| --- | --- |
| 0 | Successful command with no requested drift check failure. |
| 2 | Invalid configuration, arguments, or non-interactive confirmation requirement. |
| 3 | Apply failed. |
| 4 | Declared state differs when using `plan --check` or `diff`. |
| 5 | Apply was cancelled. |
| 6 | Unsupported platform. |

## Development

See [development](docs/development.md) and [contributing](CONTRIBUTING.md). The full product scope and roadmap are in [docs/PRD.md](docs/PRD.md); the security model is in [docs/security.md](docs/security.md) and [SECURITY.md](SECURITY.md).
