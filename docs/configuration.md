# Configuration reference

Devstrap reads TOML with a strict version-1 schema. Every configuration begins with:

```toml
version = 1
```

Unknown fields, unsupported versions, duplicate package/extension values, missing profiles, and profile cycles fail validation. Run `devstrap validate` to check configuration without running providers.

## Discovery

Without `--config`, Devstrap uses the first file it finds in this order:

1. `./devstrap.toml`
2. `./.devstrap.toml`
3. `~/.config/devstrap/devstrap.toml`
4. `$XDG_CONFIG_HOME/devstrap/config.toml` (legacy fallback; when `XDG_CONFIG_HOME` is unset this is `~/.config/devstrap/config.toml`)
5. `~/Library/Application Support/devstrap/config.toml` (legacy macOS fallback)

`--config <path>` selects an existing file directly.

## Schema

```toml
version = 1

[profile]
name = "personal-mac"
extends = ["base"]

[homebrew.formulae]
packages = ["git", "jq", "mise"]

[homebrew.casks]
packages = ["visual-studio-code"]

[mise.tools]
go = "1.26"
node = "stable"

# Declare mise in Homebrew when Devstrap should install it before selecting tools.
[shell.zsh]
path = ["$HOME/.local/bin", "/opt/homebrew/opt/libpq/bin"]
integrations = ["mise", "fzf", "direnv", "zoxide", "completion"]

[git]
default_branch = "main"
autocrlf = "input"
pull_rebase = true
fetch_prune = true
# These values are redacted in plans and never exported.
user_name = "Example Developer"
user_email = "developer@example.test"
excludes_file = "~/.config/git/ignore"

# Devstrap manages only its own marked block in ~/.ssh/config.
# Literal selectors and the exact wildcard "*" are supported.
[[ssh.hosts]]
host = "*"
identity_file = "~/.ssh/id_ed25519"
add_keys_to_agent = true
use_keychain = true

# Reserved configuration recognised by the schema. GitHub state is diagnostic-only in v0.1.
[github]
cli = true

[vscode]
# `install` is exported when VS Code is detected; v0.1 does not install VS Code itself.
install = true

[vscode.extensions]
packages = ["golang.Go"]

[macos]
finder_show_all_files = true
dock_autohide = true
screenshot_location = "/Users/example/Desktop"
key_repeat = 2
trackpad_tap_to_click = true
```

All sections are optional. Only declared values are observed and reconciled, except that provider availability and GitHub CLI diagnostics may appear in a plan/doctor result. The legacy `github.required` field remains accepted for existing files; both GitHub fields are diagnostic-only in v0.1.

`macos.show_hidden_files` is accepted as the PRD-facing alias for `macos.finder_show_all_files`; do not set both in the same resolved configuration.

## SSH managed block

When `ssh.hosts` is declared, Devstrap reconciles only a generated block between its own markers in `~/.ssh/config`; all unrelated content is preserved. It never reads a private key, `known_hosts`, SSH agent state, or keychain data.

For an existing SSH config, the first mutation requires `devstrap apply --adopt-ssh-config`. A desired `host = "*"` additionally requires `--allow-ssh-wildcard` during that first apply. Other wildcard, negated, and multi-host selectors are rejected. Devstrap writes its result atomically with mode `0600` and refuses symlinks or malformed marker blocks.

`mise.tools` is a map of tool name to requested selector. Devstrap passes each selector to mise as a structured `tool@selector` argument; it does not evaluate it through a shell. Selectors such as `stable` are valid mise inputs.

## Zsh managed block

`shell.zsh` declares the small, typed set of Zsh behavior Devstrap may write to `~/.zshrc`. `path` accepts absolute paths or `$HOME/`-relative paths only. `integrations` accepts only `mise`, `fzf`, `direnv`, `zoxide`, and `completion`; Devstrap renders fixed activation code for those integrations and never accepts arbitrary shell snippets.

Devstrap writes only the block between its Zsh markers. An existing `.zshrc` requires `devstrap apply --adopt-zsh-config` on its first mutation. It preserves all content outside that block, refuses symlinks and malformed markers, writes atomically with mode `0600`, and never renders or exports unowned shell configuration or environment-variable values. Missing declared integration executables produce doctor/plan warnings; declare tools such as `mise` in `homebrew.formulae` if Devstrap should install them.

## Profiles

The canonical root configuration identifies the selected profile and its parent profiles:

```toml
version = 1

[profile]
name = "go-engineer"
extends = ["base", "go"]

[git]
default_branch = "main"
```

Devstrap loads each profile from `.devstrap/profiles/<name>.toml` beside the root configuration. A profile can itself declare `profiles`.

- Scalars in later layers override earlier values.
- Maps merge recursively.
- String lists become an ordered unique union.
- The root configuration is applied after all declared profiles.

For example, a root config at `~/work/project/devstrap.toml` resolves `base` from `~/work/project/.devstrap/profiles/base.toml`. Profile files contain normal configuration fields but do not need a `version` value; the final merged configuration must contain `version = 1`. The legacy root `profiles = ["..."]` form remains accepted for existing files, but new configurations should use `[profile].extends`.

## Validation and export

`devstrap export` produces a new `devstrap.generated.toml`, unless `--output` names another path. The output path must not already exist and must not be the active configuration. Export contains only values represented by this schema; it deliberately excludes Git credentials, GitHub tokens/authentication, SSH keys, passwords, API keys, and unsupported settings.
