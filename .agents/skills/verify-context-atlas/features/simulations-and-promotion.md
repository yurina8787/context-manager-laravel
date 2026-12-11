# Ephemeral simulations and promotion

Ephemeral simulations let AI agents or editors present undecided proposals apart from the formal atlas and ER graphs, then let a human promote an approved proposal into a formal document with explicit evidence.

## Sub-features

- `sim-present` creates a temporary simulation via MCP (`context_present_simulation`) that stays isolated from `documents` and ER canvases.
- `sim-banner` displays the expiration warning banner (`simulation-banner`) when a user opens a simulation in the workspace.
- `sim-promote` opens the promotion modal (`promote-modal`), enforces required Evidence, creates the formal document, and removes the simulation.

## How to get to it (user POV)

- Issue a PAT with `simulations:write` under `PAT / MCP` (`/settings/tokens`) and call MCP tool `context_present_simulation`.
- Open `/projects/<slug>` and click the proposal under `一時シミュレーション` (`simulations-section`) in the left index pane.
- Click `意思決定して正式ドキュメントへ昇格` (`open-promote-modal`) inside the simulation banner.

## Driving it with control-atlas

Preconditions:

- Seeded baseline instance is healthy (`$CTL doctor` returns `healthy: true`).
- Project `atlas-core` exists and has no document or simulation with slug `proposed-flow`.

- **Issue a PAT with `simulations:write`.** Open token settings and create a scoped token. Run `$CTL browser goto /settings/tokens`, `$CTL browser fill --testid pat-name --value "sim-verifier"`, `$CTL browser check --testid pat-scope-simulations:write`, `$CTL browser click --testid pat-create`, and `$CTL browser wait --testid pat-disclosure`. Read the plaintext PAT via `$CTL browser value --testid pat-plaintext`.
- **Present a simulation via MCP.** Send a proposal containing an ER block to verify isolation before promotion. Run `$CTL mcp --token "$PAT" --tool context_present_simulation --args '{"project":"atlas-core","slug":"proposed-flow","title":"承認フロー改善案 (仮)","summary":"検討中の仮案","format":"markdown","body":"## 改善案\n\n一時シミュレーション本文です。"}' --save simulations/mcp-present.json`. Response has `httpStatus: 200` and `toolResult.isError: false`.
- **Confirm isolation before promotion.** Check SQLite counts and open the simulation in the workspace. Run `$CTL db --sql "SELECT slug, title, expires_at FROM ephemeral_simulations WHERE slug = 'proposed-flow'" --save simulations/before-promote-db.json` (1 row) and `$CTL db --sql "SELECT count(*) AS c FROM documents WHERE slug = 'proposed-flow'"` (`0`). Then run `$CTL browser goto /projects/atlas-core`, `$CTL browser wait --testid sim-item-proposed-flow`, `$CTL browser click --testid sim-item-proposed-flow`, and `$CTL browser wait --testid simulation-banner`.
- **Capture pre-promotion state.** Run `$CTL browser snapshot --aria --path simulations/before-promote.aria.txt` and `$CTL browser screenshot --path simulations/before-promote.png`. Both show the yellow expiration banner and `意思決定して正式ドキュメントへ昇格`.
- **Promote to a formal document.** Open the promote modal, enter evidence, and submit. Run `$CTL browser click --testid open-promote-modal`, `$CTL browser wait --testid promote-modal`, `$CTL browser fill --testid promote-evidence --value "decision:ADR-2026-01"`, `$CTL browser click --testid promote-submit`, and `$CTL browser wait --testid doc-item-proposed-flow`. `active-doc-title` reads `承認フロー改善案 (仮)` and `sim-item-proposed-flow` count is `0`.
- **Verify persistence and DB cleanup.** Reload the workspace and query SQLite. Run `$CTL browser reload`, `$CTL browser wait --testid doc-item-proposed-flow`, `$CTL db --sql "SELECT slug, title, evidence FROM documents WHERE slug = 'proposed-flow'" --save simulations/after-promote-db.json`, and `$CTL db --sql "SELECT count(*) AS c FROM ephemeral_simulations WHERE slug = 'proposed-flow'"`. `documents` has 1 row with `decision:ADR-2026-01`, and `ephemeral_simulations` has `0` rows for `proposed-flow`.
- **Proof.** Capture post-promotion ARIA snapshot and screenshot. Run `$CTL browser click --testid doc-item-proposed-flow`, `$CTL browser snapshot --aria --path simulations/after-promote.aria.txt`, and `$CTL browser screenshot --path simulations/after-promote.png`.

## Gotchas

- Simulations expire automatically after 24 hours; never rely on an old run's simulation.
- Promoting a simulation whose slug already exists in `documents` requires checking `promote-confirm-replace` before `promote-submit` succeeds.
- Only project editors and owners see `open-promote-modal`; viewers can read simulations but cannot promote them.
