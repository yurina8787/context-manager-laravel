# Kanban tasks and diagram 1-click jump

The project Kanban board lets members create tasks linked to formal documents and specific ER entities or Mermaid diagram nodes, filter and move cards across workflow columns with persistence, configure a GitHub repository, and jump in one click directly to the linked diagram target.

## Sub-features

- `kanban-create-linked` creates a manual task linked to a formal document (`task-doc-select`) and diagram node (`task-node-input`) with audit logging.
- `kanban-filter` filters visible cards by search text, assignee, source (`manual` / `github_issue`), and status column.
- `kanban-move-persist` moves a card across columns via drag-and-drop and keyboard quick-move buttons (`task-move-left-<id>` / `task-move-right-<id>`) and persists status/position across reload.
- `kanban-github-config` validates and saves a GitHub `owner/repo` slug on the project while rejecting malformed URLs.
- `kanban-jump` jumps in one click (`task-jump-<id>`) to the linked DB ER entity or Mermaid Statechart node and highlights it (`data-ai-highlighted="true"`).

## How to get to it (user POV)

- Open `/projects/<slug>` and choose the `タスク` (`stage-tab-tasks`) tab in the center stage tab bar.
- Choose `+ 新規タスク` (`kanban-new-task`) to open the task creation modal (`task-modal`).
- Use the filter controls (`kanban-filter-search`, `kanban-filter-assignee`, `kanban-filter-source`, `kanban-filter-status`) above the five status columns (`backlog`, `todo`, `in_progress`, `review`, `done`).
- Click the diagram jump button (`task-jump-<id>`) on any linked task card.

## Driving it with control-atlas

Preconditions:

- Seeded baseline instance is healthy (`$CTL doctor` returns `healthy: true`).
- Project `atlas-core` contains document `architecture-overview` with Mermaid state `Paid` and DB ER table `Order`.

- **Open the Kanban board.** Navigate to the workspace and switch to the tasks tab. Run `$CTL browser goto /projects/atlas-core`, `$CTL browser wait --testid workspace-grid`, `$CTL browser click --testid stage-tab-tasks`, and `$CTL browser wait --testid kanban-board`. All five columns (`kanban-col-backlog`, `todo`, `in_progress`, `review`, `done`) are visible.
- **Create linked tasks.** Look up the seeded document ID via `$CTL db --sql "SELECT id FROM documents WHERE slug = 'architecture-overview'"`. Create one task linked to ER table `Order` and one linked to Statechart state `Paid`:
  Run `$CTL browser click --testid kanban-new-task`, `$CTL browser wait --testid task-modal`, `$CTL browser fill --testid task-title-input --value "注文テーブルに索引を追加"`, `$CTL browser select --testid task-doc-select --value "<docId>"`, `$CTL browser fill --testid task-node-input --value "Order"`, `$CTL browser click --testid task-save-button`, and `$CTL browser wait --testid task-modal --state detached`.
  Repeat for title `"支払い完了の通知"` with node `"Paid"`. `kanban-col-count-todo` displays `2`.
- **Drag card and quick-move with reload persistence.** Query the two task IDs via `$CTL db --sql "SELECT id, title, status FROM tasks ORDER BY id" --save kanban/tasks-created.json`. Drag the `Paid` task (`<paidId>`) into Review: `$CTL browser drag --from-testid task-card-<paidId> --to-testid kanban-col-review`. Confirm `kanban-col-count-review` is `1`, then quick-move one column left via `$CTL browser click --testid task-move-left-<paidId>`. Reload the board (`$CTL browser reload`, `$CTL browser click --testid stage-tab-tasks`, `$CTL browser wait --testid kanban-board`) and verify `$CTL browser attr --testid task-card-<paidId> --name data-task-status` is `in_progress`.
- **Configure GitHub repo with validation.** Test rejecting an invalid URL, then save a valid `owner/repo`. Run `$CTL browser fill --testid github-repo-input --value "https://evil.test/acme/atlas"`, `$CTL browser click --testid github-repo-save`, and `$CTL browser wait --testid kanban-message`. Then run `$CTL browser fill --testid github-repo-input --value "acme/atlas"`, `$CTL browser click --testid github-repo-save`, and `$CTL browser wait --testid github-sync-button`. `$CTL browser attr --testid github-repo-link --name href` is `https://github.com/acme/atlas`.
- **1-click Jump to DB ER entity.** Click `$CTL browser click --testid task-jump-<orderId>` and `$CTL browser wait --testid er-canvas-data`. `$CTL browser attr --testid stage-tab-data-er --name aria-selected` is `true` and `$CTL browser attr --testid er-entity-Order --name data-ai-highlighted` is `true`. Capture `$CTL browser screenshot --path kanban/jump-er-order.png`.
- **1-click Jump to Mermaid Statechart state.** Return to tasks and jump from the `Paid` card. Run `$CTL browser click --testid stage-tab-tasks`, `$CTL browser click --testid task-jump-<paidId>`, `$CTL browser wait --testid document-stage`, and `$CTL browser wait --selector '[data-testid="document-stage"] [data-ai-highlighted="true"]'`. Highlighted element text contains `Paid`.
- **Verify DB audit trail and capture proof.** Run `$CTL db --sql "SELECT action, target_type FROM audit_logs WHERE action LIKE 'task.%' ORDER BY id" --save kanban/audit-db.json` (contains `task.created` and `task.moved`), `$CTL browser snapshot --aria --path kanban/jump-state-paid.aria.txt`, and `$CTL browser screenshot --path kanban/jump-state-paid.png`.

## Gotchas

- Do not click `github-sync-button` during isolated verification unless you explicitly intend to hit the live GitHub API; `launch` sets `GITHUB_TOKEN=""` and saving `github-repo-input` validates locally without network traffic.
- `task-jump-<id>` highlights expire automatically after a short window; assert `data-ai-highlighted="true"` and capture the screenshot immediately after jumping.
- Only project owners (and admins) see `github-repo-input` and `github-repo-save`; editors and viewers see only the repository link when configured.
