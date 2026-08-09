# Security policy

## Supported security model

Devstrap v0.1 is a macOS-only local CLI. It uses structured subprocess arguments, requires a plan before mutations, simulates marked mutation commands in dry-run mode, and verifies successful changes. See [docs/security.md](docs/security.md) for the operational boundaries.

Devstrap does not accept arbitrary shell commands from configuration, collect or persist credentials, read SSH private keys, initiate GitHub login, execute remote Homebrew bootstrap scripts, remove unmanaged packages, load plugins, or send telemetry.

## Reporting a vulnerability

Please do not file public issues for suspected vulnerabilities. Contact the repository maintainers privately through the security contact listed in the repository's GitHub settings or the owner profile. Include:

- affected version or commit
- minimal reproduction steps
- impact and affected component
- any proposed mitigation

Do not include credentials, tokens, private keys, or sensitive workstation data. We will acknowledge reports, investigate them privately, and coordinate a fix and disclosure where appropriate.
