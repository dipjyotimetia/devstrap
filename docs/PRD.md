# Devstrap product requirements and roadmap

## Product

Devstrap is a declarative developer-workstation manager: desired state is written in versioned TOML, providers detect actual state, the engine builds a deterministic plan, and `apply` reconciles approved changes and verifies them. The product deliberately orchestrates existing tools instead of replacing them.

The core lifecycle is:

```text
define -> detect -> plan -> apply -> verify -> doctor -> maintain
```

The initial release is **v0.1**, a macOS-only CLI for `darwin/arm64` and `darwin/amd64`.

## v0.1 contract

v0.1 includes:

- strict TOML configuration with required `version = 1`
- local profile layering through a root `profiles` list and `.devstrap/profiles/<name>.toml`
- deterministic text and JSON plans
- a centrally enforced dry-run command runner
- bounded execution with post-mutation verification
- diagnostic aggregation through `doctor`
- conservative export of supported, non-sensitive detected state
- Homebrew, mise, Git, GitHub CLI diagnostics, SSH and Zsh managed-block, VS Code, and typed macOS-preference providers
- the CLI commands documented in the [README](../README.md#commands)

The provider contract is intentionally narrow. Homebrew reconciles only declared formulae/casks; mise reconciles declared global tool selections; Git handles a typed safe global-settings allowlist; SSH and Zsh manage only their explicitly adopted marker blocks; GitHub CLI contributes diagnostics; VS Code installs declared extensions; and macOS has five explicit settings. Refer to [providers](providers.md) for the exact field and command mapping.

## Non-goals and safety boundaries

v0.1 does not support Linux or Windows, arbitrary shell commands from TOML, public plugins, general dotfiles management, remote configuration, package removal, credential management, SSH private keys, browser/MDM management, a GUI, a daemon, or telemetry. The SSH provider is limited to typed directives in a Devstrap-owned block and never inspects key contents.

It will not silently run a remote Homebrew installation script. It will not automatically authenticate `gh`. It will not overwrite a configuration during export. All structured provider commands go through the command-runner boundary rather than a shell.

## Product principles

- Declarative desired state, not command strings.
- Detect and plan before mutation.
- Idempotent reconciliation of resources Devstrap declares.
- Safe defaults: no unmanaged removals or secret collection.
- Deterministic plans and stable machine-readable output.
- Standard-library-first Go with small interfaces and explicit process boundaries.

## Roadmap

Future milestones may add richer profiles, safe dotfiles workflows, Homebrew taps, shell/fonts support, cloud-native tool profiles, Linux/Windows support, team policy layers, and release/distribution improvements. These are roadmap directions, not v0.1 behavior or compatibility promises.

AI, if added in a future release, will explain deterministic diagnostic evidence only. It will not be required for detection, planning, applying, verification, or doctoring, and it will not independently inspect or mutate a workstation.
