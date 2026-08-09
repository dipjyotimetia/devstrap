# Provider reference

Providers inspect only the fields they own. A missing provider executable produces a diagnostic; Devstrap does not bootstrap it remotely.

| Provider | Config | Detection | Apply behavior |
| --- | --- | --- | --- |
| Homebrew | `homebrew.formulae.packages`, `homebrew.casks.packages` | `brew list --formula --full-name`, `brew list --cask --full-name` | `brew install <formula>` or `brew install --cask <cask>` |
| mise | `mise.tools` | `mise ls --installed --json`, `mise ls --global --json` | `mise install <tool>@<selector>`, then `mise use --global <tool>@<selector>` |
| Git | typed global settings in `[git]` | `git config --global --get <key>` | `git config --global <key> <value>` |
| GitHub CLI | diagnostic-only | `gh auth status` | none; Devstrap never invokes login |
| SSH | typed `ssh.hosts` entries | inspect only Devstrap markers in `~/.ssh/config` | atomically update the Devstrap-managed block only |
| Zsh | typed `shell.zsh` entries | inspect only Devstrap markers in `~/.zshrc`; check declared integration availability | atomically update the Devstrap-managed block only |
| VS Code | `vscode.extensions.packages` | `code --list-extensions` | `code --install-extension <id>` |
| macOS | fields in `[macos]` | `defaults read` for each declared setting | `defaults write`, then restart Finder/Dock when needed |

## Homebrew

Only explicitly listed formulae and casks are managed. Devstrap does not uninstall packages that are missing from configuration, does not manage taps, and does not run Homebrew's remote installer. If `brew` is unavailable, install it through your own approved process and rerun Devstrap.

## mise

Devstrap verifies that the requested selector is both installed and selected globally. Declare `mise` in Homebrew formulae when Devstrap should install it. Zsh activation is opt-in through `shell.zsh.integrations = ["mise"]`; it does not manage projects, plugins, or arbitrary mise configuration.

## Zsh

Devstrap supports declared PATH entries and fixed activation blocks for mise, fzf, direnv, zoxide, and completion. It reads `.zshrc` locally only to locate its markers and fixed conflict signatures, but never renders or exports unowned aliases, functions, themes, plugins, or environment-variable values. An unmanaged fnm or asdf activation blocks a declared mise integration until you retire it manually; SDKMAN remains advisory because it commonly manages independent JVM tooling. Existing Zsh configuration requires explicit `--adopt-zsh-config`; the provider never removes unowned configuration.

## Git and GitHub CLI

Git settings are restricted to `init.defaultBranch`, `core.autocrlf`, `pull.rebase`, `user.name`, `user.email`, `fetch.prune`, and `core.excludesFile`; credentials are outside Devstrap’s scope. Name, email, and excludes-file values are redacted in output and never exported. GitHub CLI is diagnostic-only in v0.1. Its configuration table is accepted for forward compatibility, but `required` does not change v0.1 reconciliation behavior.

## SSH

Devstrap supports only `Host`, `HostName`, `User`, `Port`, `IdentityFile`, `IdentitiesOnly`, `AddKeysToAgent`, and `UseKeychain` in its own marked block. It never reads private-key content and refuses arbitrary directives such as `ProxyCommand`. Existing unmarked SSH configuration requires `--adopt-ssh-config`; an explicit `Host *` policy also requires `--allow-ssh-wildcard` on that first write.

## VS Code

Devstrap manages extension IDs only. `vscode.install` is a detected/exported field; it does not make Devstrap install VS Code or alter `settings.json`.

## macOS

The supported typed settings are:

- `finder_show_all_files`
- `dock_autohide`
- `screenshot_location`
- `key_repeat`
- `trackpad_tap_to_click`

No arbitrary `defaults` command can be supplied through configuration.
