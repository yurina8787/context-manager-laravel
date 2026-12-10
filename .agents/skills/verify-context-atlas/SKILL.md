---
name: verify-context-atlas
description: "Launch an isolated Context Atlas instance (Laravel for Go web UI, WebAuthn passkeys, Streamable HTTP/stdio MCP, and CLI), drive real user journeys in headless Chromium, and capture durable proof artifacts. Reach for this skill whenever you need to verify UI, passkey auth, ER/Mermaid workspace, simulations, Kanban tasks, or MCP/Follow-AI behavior end to end."
---

# Verify Context Atlas

Context Atlas is a Laravel for Go + Inertia v3 + React application whose primary surface is a passwordless (WebAuthn passkey) web workspace at `http://localhost:<port>`, paired with secondary surfaces for Streamable HTTP MCP (`POST /api/mcp`), stdio MCP (`./app mcp --token-env CONTEXT_ATLAS_TOKEN`), REST API (`/api/v1/*`), and console CLI commands (`admin:bootstrap`, `admin:recover`, `migrate`).

Read [`features/README.md`](./features/README.md) before driving a journey so you cover every mapped entry point and precondition.

## Isolation

Every verification run is fully isolated from your local dev server (`npm run dev` on port `8000` + Postgres from `.env`) and from concurrent verification runs:

- **Port:** dynamically chosen free port bound to `127.0.0.1` and accessed via `http://localhost:<port>` (WebAuthn requires the `localhost` origin; never use `127.0.0.1` as `APP_URL` or `WEBAUTHN_RP_ORIGINS`).
- **Database:** throwaway SQLite file at `/tmp/context-atlas-verify/runs/<run-id>/verify.sqlite` migrated cleanly from empty state (`migrate --force -n`).
- **Scratch state:** `/tmp/context-atlas-verify/runs/<run-id>/` (compiled Go binary, SQLite DB, daemon socket, logs, isolated git export root). Removed by `cleanup`.
- **Evidence:** `/tmp/context-atlas-verify/evidence/<run-id>/`. Preserved across `cleanup`.
- **Parallel runs:** pass `--run-id <id>` (or set `CONTEXT_ATLAS_VERIFY_RUN_ID=<id>`) on every command to run multiple instances side by side. Never drive an instance you did not start.

## Launch

Start an isolated, ready-to-use Context Atlas instance and Chromium browser with CDP Virtual Authenticators:

```bash
./.agents/skills/verify-context-atlas/scripts/control-atlas.mjs launch
```

What `launch` does from an empty data directory:
1. Builds `public/build/manifest.json` via `npm run build` if missing (pass `--rebuild-assets` after editing frontend files).
2. Compiles the Go binary into `/tmp/context-atlas-verify/runs/<run-id>/app` (pass `--bin <path>` to reuse a prebuilt binary).
3. Runs `<bin> migrate --force -n` against the empty SQLite database.
4. Starts the Context Atlas server and waits until both `GET /up` (`200`) and `GET /api/version` (`200` JSON) succeed.
5. Launches headless Chromium (resolving `CHROME_BIN`, `~/.cache/ms-playwright/chromium-*`, or `/usr/bin/google-chrome`) with a CTAP2.1 virtual authenticator attached to the `admin` session.
6. Unless `--no-seed` is passed, drives the real app end to end to reach a usable baseline:
   - `admin:bootstrap --email admin@example.com` -> registers `Admin Ada` via passkey -> `/projects`
   - Creates project `Atlas Core` (`atlas-core`) via the `/projects` form
   - Creates formal Markdown document `architecture-overview` (`アーキテクチャ全体像`) via the `new-doc-button` modal containing a Mermaid `stateDiagram-v2` (`Pending --> Paid`) and an `er` block with DB table `Order` and System service `CheckoutService`

Use `--no-seed` when verifying first-run bootstrap (`admin:bootstrap`) from a completely empty user table.

`launch` prints JSON with `runId`, `baseUrl`, `daemonPid`, `serverPid`, `dbPath`, `evidenceDir`, and `seed` details, and writes `runId` to `/tmp/context-atlas-verify/current-run-id` so subsequent commands target it automatically.

## Doctor

Run this read-only check before driving a feature and immediately whenever anything looks off:

```bash
./.agents/skills/verify-context-atlas/scripts/control-atlas.mjs doctor
```

`doctor` verifies without mutating state:
- Both `daemonPid` and `serverPid` are alive and owned by this run.
- `GET <baseUrl>/up` returns `200` and `GET <baseUrl>/api/version` returns JSON.
- Binary `gitHead` matches the current repository `HEAD` (flags stale binaries).
- The SQLite database is readable (`PRAGMA query_only = ON`) and reports row counts (`users`, `projects`, `documents`, `ephemeral_simulations`, `tasks`, `personal_access_tokens`).
- Every active Chromium session responds and, when seeded, the `admin` session's same-origin `GET /projects` returns `200` (session cookie valid).

Exits `0` when healthy and `1` with an explicit `errors` array otherwise. Never drive an unhealthy instance—relaunch or inspect `/tmp/context-atlas-verify/runs/<run-id>/server.log`.

## Drive

Drive Context Atlas through `control-atlas.mjs` using real `data-testid` handles, ARIA roles/names, routes, MCP calls, and CLI subcommands from this repository.

### Browser actions

Target elements with `--testid <id>` (preferred when present), `--role <role> --name <name>`, `--text <str>`, or `--selector <css>`. Add `--session <name>` (default `admin`) for multi-user journeys (e.g., `viewer`, `member`).

```bash
CTL=./.agents/skills/verify-context-atlas/scripts/control-atlas.mjs

# Navigate (relative paths resolve against the run's baseUrl)
$CTL browser goto /projects/atlas-core
$CTL browser wait --testid workspace-grid

# Click, fill, select, check, drag
$CTL browser click --testid stage-tab-data-er
$CTL browser wait --testid er-canvas-data
$CTL browser click --testid stage-tab-tasks
$CTL browser click --testid kanban-new-task
$CTL browser fill --testid task-title-input --value "注文テーブルに索引を追加"
$CTL browser fill --testid task-node-input --value "Order"
$CTL browser click --testid task-save-button
$CTL browser drag --from-testid task-card-1 --to-testid kanban-col-review

# Read state and capture proof
$CTL browser text --testid active-doc-title
$CTL browser attr --testid er-entity-Order --name data-ai-highlighted
$CTL browser snapshot --aria --path workspace/data-er.aria.txt
$CTL browser screenshot --path workspace/data-er.png

# Multi-user sessions (each gets its own isolated virtual WebAuthn authenticator)
$CTL browser new-session --name viewer
$CTL browser goto "$INVITE_URL" --session viewer
$CTL browser fill --testid name --value "Viewer Vic" --session viewer
$CTL browser click --testid register --session viewer
$CTL browser wait-url --pattern "/projects$" --session viewer
```

### MCP (Streamable HTTP & stdio)

Issue a real Personal Access Token in `/settings/tokens` (`pat-name`, `pat-scope-*`, `pat-create`, read `pat-plaintext`), then call MCP tools:

```bash
# Streamable HTTP (/api/mcp) — required for live Follow AI SSE highlights
$CTL mcp --token "$PAT" --tool context_focus_highlight \
  --args '{"project":"atlas-core","view":"data","targets":["Order"],"message":"注文テーブルを確認","ttlSeconds":120}' \
  --save mcp/focus-highlight.json

# Stdio MCP (./app mcp --token-env CONTEXT_ATLAS_TOKEN)
$CTL mcp --stdio --token "$PAT" --tool context_list_projects --args '{}' \
  --save mcp/stdio-list-projects.json
```

### CLI & read-only DB assertions

```bash
# Run any app CLI command against the isolated run environment
$CTL cli --save cli/recover.json -- admin:recover --email admin@example.com

# Verify side effects in SQLite (strictly read-only via PRAGMA query_only = ON)
$CTL db --sql "SELECT slug, title, status, created_by_name FROM documents ORDER BY id" \
  --save db/documents.json
```

### Existing automated E2E suite

For full regression sweeps alongside manual feature proofs, the repo ships four Playwright E2E suites covering auth/passkeys, workspace/sandbox/ER/comments, PAT/MCP/Follow-AI, and Kanban:

```bash
npm run test:e2e
```

## Evidence

All proof artifacts live under `/tmp/context-atlas-verify/evidence/<run-id>/` (relative `--path` and `--save` arguments resolve there automatically).

Proof standards:
- **Real user paths only:** drive UI controls, MCP endpoints with real PATs, and CLI binaries—never insert state directly into SQLite to simulate a user action or bypass validation/auth.
- **Action and result:** capture both the action performed (command/MCP/CLI transcript or pre-action state) and the resulting state (post-action ARIA snapshot, PNG screenshot showing the Context Atlas header/project identity, and a reload or second view confirming persistence).
- **Side effects alongside UI:** pair visible UI proof with read-only DB verification (`control-atlas.mjs db`) checking stored rows, `audit_logs`, `resolved_at`, or token revocation (`401` on subsequent MCP call).
- **External boundaries:** GitHub sync calls real GitHub APIs when `GITHUB_TOKEN` or a public repo is synced; `launch` sets `GITHUB_TOKEN=""` and does not mock network calls unless explicitly testing local config validation (`acme/atlas` validation does not hit the network—verify via DB + UI without triggering sync).
- **Never weaken a journey:** if a precondition or seed fixture is missing for a mapped feature, report the failure and document the gap under that feature's `Gotchas`.

## Cleanup

Always tear down after every run—including failed attempts—so no Chromium or Go server processes are stranded:

```bash
./.agents/skills/verify-context-atlas/scripts/control-atlas.mjs cleanup
```

`cleanup` gracefully closes Chromium, sends `SIGTERM` (then `SIGKILL` if needed) **only** to the exact `serverPid` and `daemonPid` recorded in `state.json` (never killing by process name), deletes `/tmp/context-atlas-verify/runs/<run-id>/`, and **preserves** `/tmp/context-atlas-verify/evidence/<run-id>/`. It prints `evidencePreservedAt` and `evidenceFiles` so you can confirm every proof artifact survived teardown.

## Helpers

| Helper | Purpose | Invocation |
| --- | --- | --- |
| [`scripts/control-atlas.mjs`](./scripts/control-atlas.mjs) | Lifecycle (`launch`, `doctor`, `cleanup`), browser driver (`browser`), MCP caller (`mcp`), isolated CLI runner (`cli`), and read-only SQLite inspector (`db`). | `./.agents/skills/verify-context-atlas/scripts/control-atlas.mjs <subcommand> [flags]` |

Key `browser` subcommands: `goto`, `reload`, `url`, `title`, `click`, `dblclick`, `fill` (`--value` or `--value-file`), `select`, `check`, `uncheck`, `press` (`--key`), `drag` (`--from-testid`, `--to-testid`), `wait` (`--state visible\|hidden\|detached`), `wait-url` (`--pattern`), `text`, `value`, `attr` (`--name`), `count`, `visible`, `viewport` (`--width`, `--height`), `snapshot` (`--aria`, `--path`), `screenshot` (`--path`, `--full-page`), `eval` (`--expr`), `new-session` (`--name`), `reset-authenticator`, `sessions`.
