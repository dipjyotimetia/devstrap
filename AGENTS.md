# Personal Codex guidance

- Treat project `AGENTS.md` files and direct user instructions as the source of truth for repository-specific workflows.
- Prefer least-privilege access. Request approval before destructive commands, external writes, broad permission changes, or exposing sensitive data.
- Do not read, display, commit, or transmit secrets unless the user explicitly authorizes the precise action.
- Prefer focused, built-in tools and trusted integrations; use external MCP servers only when they are relevant and their scope is understood.
- For code changes, inspect existing conventions, make the smallest useful change, and run proportionate validation before reporting completion.
- Use `rg` for repository searches when available. Keep command output concise and communicate assumptions or blockers clearly.
- Do not amend commits, force-push protected branches, or bypass hooks without explicit user approval.
