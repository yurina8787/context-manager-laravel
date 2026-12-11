# PAT tokens, MCP, and Follow AI

Personal Access Tokens let external AI agents read and write Context Atlas over Streamable HTTP (`/api/mcp`) or stdio (`./app mcp`), guide live browsers via Follow AI Server-Sent Events, and lose access immediately upon revocation.

## Sub-features

- `pat-issue-and-revoke` issues a one-time `ctxm_...` token with explicit scopes in `/settings/tokens` and revokes it with immediate `401` enforcement.
- `mcp-http-and-stdio` executes `context_list_projects` and `context_upsert_document` over both Streamable HTTP and stdio transports, signing authorship as `<Owner> (via <token name>)`.
- `follow-ai-off-banner` delivers a real-time highlight banner (`follow-ai-banner`) with 1-click Jump (`follow-ai-jump`) without force-switching the user's current view while Follow AI is OFF.
- `follow-ai-on-auto-switch` switches the browser's active document and view automatically via SSE when Follow AI (`toggle-follow-ai`) is ON.

## How to get to it (user POV)

- Open `PAT / MCP` (`/settings/tokens`) from the top navigation bar to create or revoke tokens.
- Connect an agent to `POST /api/mcp` with `Authorization: Bearer <token>`, or run `./app mcp --token-env CONTEXT_ATLAS_TOKEN`.
- Open `/projects/<slug>` and toggle `AI追従` (`toggle-follow-ai`) in the workspace header.

## Driving it with control-atlas

Preconditions:

- Seeded baseline instance is healthy (`$CTL doctor` returns `healthy: true`).
- Project `atlas-core` has seeded document `architecture-overview` containing DB table `Order`.

- **Issue a scoped PAT.** Open token settings, enable `docs:write` and `focus:write`, and generate a token. Run `$CTL browser goto /settings/tokens`, `$CTL browser fill --testid pat-name --value "verify-agent"`, `$CTL browser check --testid pat-scope-docs:write`, `$CTL browser check --testid pat-scope-focus:write`, `$CTL browser click --testid pat-create`, and `$CTL browser wait --testid pat-disclosure`. Read `$CTL browser value --testid pat-plaintext` (matches `^ctxm_[0-9a-f]{8}_[0-9a-f]{32}$`).
- **Verify stdio MCP transport.** List projects over stdio. Run `$CTL mcp --stdio --token "$PAT" --tool context_list_projects --args '{}' --save mcp/stdio-projects.json`. `exitCode` is `0` and `toolResult.isError` is `false` with `atlas-core` listed.
- **Upsert a second document via Streamable HTTP MCP.** Write `payment-states` over `/api/mcp`. Run `$CTL mcp --token "$PAT" --tool context_upsert_document --args '{"project":"atlas-core","slug":"payment-states","title":"決済ステート遷移","summary":"MCP経由で作成","category":"spec","status":"active","evidence":["file:mcpserver/tools.go"],"body":"## 遷移\n\n支払い完了後に確定します。"}' --save mcp/http-upsert.json`. `httpStatus` is `200`, `toolResult.isError` is `false`, and `createdByName` is `Admin Ada (via verify-agent)`.
- **Test Follow AI OFF banner + 1-click Jump.** Open the workspace (Follow AI defaults to `aria-pressed="false"`), wait briefly for SSE connection, then send a focus highlight targeting DB ER entity `Order`. Run `$CTL browser goto /projects/atlas-core`, `$CTL browser wait --testid workspace-grid`, `$CTL browser attr --testid toggle-follow-ai --name aria-pressed` (`false`), then `$CTL mcp --token "$PAT" --tool context_focus_highlight --args '{"project":"atlas-core","view":"data","targets":["Order"],"message":"注文テーブルを確認してください","ttlSeconds":120}' --save mcp/highlight-off.json`. Wait for `$CTL browser wait --testid follow-ai-banner`, confirm `$CTL browser count --testid er-canvas-data` is still `0` (no forced jump), capture `$CTL browser screenshot --path mcp/follow-ai-off-banner.png`, then run `$CTL browser click --testid follow-ai-jump` and `$CTL browser wait --testid er-canvas-data`. `$CTL browser attr --testid er-entity-Order --name data-ai-highlighted` returns `true`.
- **Test Follow AI ON auto-switch.** Toggle Follow AI ON and send a highlight pointing to `payment-states`. Run `$CTL browser click --testid toggle-follow-ai`, `$CTL browser attr --testid toggle-follow-ai --name aria-pressed` (`true`), and `$CTL mcp --token "$PAT" --tool context_focus_highlight --args '{"project":"atlas-core","docId":"payment-states","view":"document","message":"決済ステート遷移へ移動します","ttlSeconds":120}' --save mcp/highlight-on.json`. Wait for `$CTL browser wait --testid follow-ai-active-callout`; `$CTL browser text --testid active-doc-title` updates to `決済ステート遷移`.
- **Capture live Follow AI proof.** Run `$CTL browser snapshot --aria --path mcp/follow-ai-on.aria.txt` and `$CTL browser screenshot --path mcp/follow-ai-on.png`.
- **Revoke PAT and confirm immediate 401.** Find the token ID via `$CTL db --sql "SELECT id FROM personal_access_tokens WHERE name = 'verify-agent'"`, revoke it in the UI via `$CTL browser goto /settings/tokens` and `$CTL browser click --testid pat-revoke-<id>`, wait for `失効済` in `pat-row-<id>`, then call `$CTL mcp --token "$PAT" --tool context_list_projects --args '{}' --save mcp/after-revoke.json`. `httpStatus` is `401`.

## Gotchas

- `context_focus_highlight` broadcasts in-process to SSE listeners on the same HTTP server; you MUST call it over Streamable HTTP (`/api/mcp`), not `--stdio`, for a live browser to receive the event.
- `pat-plaintext` is shown only once at creation time; record it immediately before navigating away from `/settings/tokens`.
- Session cookies are never accepted on `/api/mcp` or `/api/v1/*`; only `Authorization: Bearer ctxm_...` authenticates API/MCP calls.
