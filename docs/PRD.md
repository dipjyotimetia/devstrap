# Devstrap v0.1 PRD

Devstrap gives macOS developers a deterministic, declarative way to bootstrap a workstation. The primary invariant is **detect and plan before mutation**.

It accepts strict version-1 TOML, resolves local profiles, detects declared state through structured subprocess calls, produces sorted text or JSON plans, and reconciles only the supported, declared resources after confirmation. v0.1 supports Homebrew formulae/casks, mise tools, selected Git settings, GitHub CLI diagnostics, VS Code extensions, and five typed macOS preferences.

The product is macOS-only and fails clearly on other platforms. It does not remotely bootstrap prerequisites, remove packages, execute shell text, handle credentials, change arbitrary dotfiles, or include telemetry/plugins.
