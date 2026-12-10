# Workspace documents, ER layers, and comments

The project workspace lets users author formal Markdown documents with Mermaid diagrams and ER definitions, view DB ER and System ER in separate layers, preview sandboxed HTML mockups, and discuss documents through resolvable comments.

## Sub-features

- `doc-create-and-edit` creates and edits a formal Markdown document requiring at least one Evidence entry.
- `doc-er-layers` separates `table`/`view` entities in DB ER (`data-er`) from `service`/`stream` entities in System ER (`system-er`) while listing cross-layer links.
- `doc-html-sandbox` renders `format: html` mockups inside a `sandbox="allow-scripts"` iframe and auto-hides the right inspector without mutating persisted layout preferences.
- `doc-comments-resolve` lets project members post comments on a document and editors/owners mark them resolved (`解決済み`).

## How to get to it (user POV)

- Open a project from `/projects` or the top-bar project switcher (`project-switcher-trigger`) to reach `/projects/<slug>`.
- Choose `+ 新規ドキュメント` (`new-doc-button`) in the left index pane to create a document, or `編集` (`edit-doc-button`) in the center stage bar to edit the active document.
- Switch center stage tabs (`stage-tab-visual`, `stage-tab-gallery`, `stage-tab-data-er`, `stage-tab-system-er`, `stage-tab-html-mocks`) to inspect diagrams, ER graphs, and HTML mockups.
- Switch right inspector tabs (`inspector-tab-detail`, `inspector-tab-comments`, `inspector-tab-references`, `inspector-tab-diagnostics`) to inspect metadata and comments.

## Driving it with control-atlas

Preconditions:

- Seeded baseline instance is healthy (`$CTL doctor` returns `healthy: true`).
- Project `atlas-core` contains seeded document `architecture-overview` defining DB table `Order` and System service `CheckoutService`.

- **Open workspace.** Navigate to the seeded project. Run `$CTL browser goto /projects/atlas-core` and `$CTL browser wait --testid workspace-grid`. `active-doc-title` displays `アーキテクチャ全体像` and `mermaid-diagram-card` is visible.
- **Create a formal document.** Open the document modal, fill required slug, title, evidence, and body, then save. Run `$CTL browser click --testid new-doc-button`, `$CTL browser wait --testid document-modal`, `$CTL browser fill --testid doc-slug-input --value "checkout-flow"`, `$CTL browser fill --testid doc-title-input --value "決済フロー仕様"`, `$CTL browser fill --testid doc-evidence-input --value "file:routes/web.go"`, `$CTL browser fill --testid doc-body-input --value "## 決済フロー\n\n注文確定後に課金を実行します。"`, `$CTL browser click --testid doc-save-button`, and `$CTL browser wait --testid document-modal --state detached`. `doc-item-checkout-flow` appears in the left index and `active-doc-title` becomes `決済フロー仕様`.
- **Confirm persistence across reload.** Reload the page and select the created document. Run `$CTL browser reload`, `$CTL browser wait --testid workspace-grid`, `$CTL browser click --testid doc-item-checkout-flow`, and `$CTL browser text --testid active-doc-title`. Output is `決済フロー仕様`.
- **Verify DB ER vs System ER separation.** Switch to DB ER and System ER tabs. Run `$CTL browser click --testid stage-tab-data-er`, `$CTL browser wait --testid er-canvas-data`, `$CTL browser count --testid er-entity-Order` (returns `1`), `$CTL browser count --testid er-entity-CheckoutService` (returns `0`), and `$CTL browser text --testid er-cross-layer-data` (mentions `CheckoutService`). Then run `$CTL browser click --testid stage-tab-system-er`, `$CTL browser wait --testid er-canvas-system`, `$CTL browser count --testid er-entity-CheckoutService` (returns `1`), and `$CTL browser count --testid er-entity-Order` (returns `0`).
- **Post and resolve a comment.** Return to visual tab, open `architecture-overview`, post a comment, and resolve it. Run `$CTL browser click --testid stage-tab-visual`, `$CTL browser click --testid doc-item-architecture-overview`, `$CTL browser click --testid inspector-tab-comments`, `$CTL browser fill --testid comment-body-input --value "Order テーブルのインデックスを確認"`, `$CTL browser click --testid comment-submit`, and `$CTL browser wait --testid comment-list`. Query the new comment ID via `$CTL db --sql "SELECT id FROM document_comments ORDER BY id DESC LIMIT 1"` and resolve it via `$CTL browser click --testid comment-resolve-<id>`. `comment-status-<id>` updates to `解決済み`.
- **Verify DB side effects.** Run `$CTL db --sql "SELECT slug, title, status, evidence FROM documents ORDER BY id" --save workspace/documents-db.json` and `$CTL db --sql "SELECT id, body, resolved_at FROM document_comments ORDER BY id" --save workspace/comments-db.json`. `checkout-flow` is stored with evidence and the comment has a non-null `resolved_at`.
- **Proof.** Capture ARIA snapshot and screenshot on both DB ER and the resolved comment view. Run `$CTL browser snapshot --aria --path workspace/comments.aria.txt`, `$CTL browser screenshot --path workspace/comments.png`, `$CTL browser click --testid stage-tab-data-er`, `$CTL browser wait --testid er-canvas-data`, `$CTL browser snapshot --aria --path workspace/data-er.aria.txt`, and `$CTL browser screenshot --path workspace/data-er.png`.

## Gotchas

- Category `mockup` (and `skill`, `reference`, `runbook`) lives under index group `tech` (`index-group-tech`), which is collapsed by default; expand it with `$CTL browser click --selector '[data-testid="index-group-tech"] button' --first` before clicking a mockup doc.
- Formal documents reject empty `evidence`; saving without at least one source line shows `doc-modal-error` and refuses persistence.
- Viewing an `html` document hides `pane-right` automatically (`hidden` attribute); verify `localStorage.getItem('cm-atlas-layout-v1')` retains `rightCollapsed: false` if asserting layout state.
- Editing a document sends `expectedUpdatedAt` for optimistic locking; a concurrent write returns `409 Conflict`.
