# Context Atlas verification map

This directory is the maintained source for verifying the user-facing behavior of Context Atlas. Read this index before driving the app, then follow the matching feature file as the recipe.

## Baseline preconditions

- Launch an isolated instance with `./.agents/skills/verify-context-atlas/scripts/control-atlas.mjs launch` (or `launch --no-seed` for first-run bootstrap journeys).
- Set `CTL=./.agents/skills/verify-context-atlas/scripts/control-atlas.mjs` in your shell, and pass `--run-id <id>` (or `CONTEXT_ATLAS_VERIFY_RUN_ID=<id>`) if running concurrently.
- Seeded baseline provides:
  - Active administrator `admin@example.com` (`Admin Ada`) signed into the `admin` browser session via CTAP2.1 virtual passkey.
  - Project `Atlas Core` (`/projects/atlas-core`).
  - Formal Markdown document `architecture-overview` (`アーキテクチャ全体像`) containing a Mermaid `stateDiagram-v2` (`Pending --> Paid`) and an `er` block defining DB table `Order` and System service `CheckoutService`.
- Run `$CTL doctor` before driving and require `healthy: true`, matching `gitHead`, readable SQLite counts, and authenticated `admin` session.
- Never drive an instance that was not started by this verification run.

## Driving conventions

- Start every recipe from the baseline state unless its preconditions explicitly call for `--no-seed` or extra setup.
- Prefer `--testid` and ARIA `--role`/`--name` handles over CSS selectors or DOM positions.
- Treat commands as literal; keep quoted labels, slugs, and flags unchanged.
- Run browser actions through `$CTL browser`, MCP calls through `$CTL mcp`, app commands through `$CTL cli -- <args>`, and side-effect checks through `$CTL db --sql "<SELECT>"`.
- Always finish with `$CTL cleanup`. Cleanup removes scratch state and processes while preserving proof artifacts in `/tmp/context-atlas-verify/evidence/<run-id>/`.

## Proof and skip reporting

- Capture both the user action and the resulting state, not only the final screen.
- UI proof includes an ARIA snapshot (`browser snapshot --aria --path ...`) and a PNG screenshot (`browser screenshot --path ...`) with the Context Atlas header and project identity visible.
- MCP and CLI proofs include the command/request, response/stdout, stderr, and status/exit code (`--save ...`).
- Mutation proofs include a read-only second view (reload or navigation) AND a read-only SQLite verification (`$CTL db --sql ... --save ...`).
- Record the feature ID and entry point used with every artifact.
- Report an unreachable path with the attempted command and the unmet precondition. Do not report a skipped entry point as verified through another path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections in this order:

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with control-atlas` starts with `Preconditions:` and uses labeled bullets that pair each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

Keep implementation details out of the map. Name only user paths, stable handles, required state, commands, and observable proof.

## Features

- [Passkey auth and invitations](./passkey-auth-and-invitations.md) covers `admin:bootstrap`, passkey sign-in/out, one-time member invitations with verification codes, and open-signup approval.
- [Workspace documents, ER layers, and comments](./workspace-documents-and-er.md) covers formal Markdown/HTML document creation, 3-pane layout, separated DB/System ER layers, sandboxed HTML mockups, and document comments/resolution.
- [Ephemeral simulations and promotion](./simulations-and-promotion.md) covers presenting temporary AI simulations apart from formal records and promoting a simulation into a formal document with evidence.
- [PAT tokens, MCP, and Follow AI](./mcp-and-follow-ai.md) covers scoped PAT issuance/revocation, Streamable HTTP & stdio MCP tools, Follow AI OFF banner + 1-click jump, and Follow AI ON live auto-switching.
- [Kanban tasks and diagram 1-click jump](./kanban-tasks-and-jump.md) covers linked task creation, board filters, drag-and-drop and quick-move persistence, GitHub repo configuration, and 1-click jump to ER tables and Statechart nodes.
