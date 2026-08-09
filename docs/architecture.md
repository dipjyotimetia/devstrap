# Architecture

Devstrap keeps its deterministic core separate from external process execution:

```text
Cobra CLI
  -> config discovery, TOML decoding, validation, profile resolution
  -> provider set
  -> detection and planning engine
  -> deterministic plan renderer (text or JSON)
  -> executor and verification
  -> command runner -> macOS tools
```

## Package boundaries

| Package | Responsibility |
| --- | --- |
| `cmd/devstrap` | Process entrypoint and signal-aware root context. |
| `internal/cli` | Cobra commands, flags, exit-code mapping, and command orchestration. |
| `internal/config` | Strict TOML schema, discovery, validation, profiles, templates. |
| `internal/core` | Provider-neutral resource, change, plan, diagnostic, and exit-code models. |
| `internal/engine` | Provider registry, plan aggregation, deterministic execution, dependency handling. |
| `internal/execx` | Structured subprocess and typed filesystem mutation boundaries, context cancellation, redaction, and dry-run enforcement. |
| `internal/providers` | Fixed v0.1 integrations, including marker-scoped SSH and Zsh configuration; providers never invoke `os/exec` directly. |
| `internal/output` | Stable terminal and JSON rendering. |

## Safety and execution

The runner receives a program plus separate argument vector; configuration is never interpolated into a shell string. Typed filesystem writes use the same central dry-run policy. In dry-run mode the boundaries simulate mutations, while ordinary read-only detection continues to run. That makes `apply --dry-run` a central invariant rather than a provider convention.

Plans sort resources by provider, type, and name. The executor bounds independent work and treats Homebrew, mise, and macOS changes as serial. Each applied create/update is detected again and compared to the expected value before being reported as successful.

Provider errors and unavailable tools are represented as diagnostics rather than silently being considered compliant. Cancellation flows from `signal.NotifyContext` through the CLI, engine, and subprocess runner.
