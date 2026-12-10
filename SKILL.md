---
name: context-atlas
description: Explain and record a project's design in Context Atlas through its MCP tools. Use when you need to read the agreed facts of a project, show people how something works, record a decision as a document, propose an undecided change, or point people at a diagram in their browser.
---

# Context Atlas for AI agents

Context Atlas is where a team keeps the **agreed facts** of a project: specifications, data
models, system structure and decisions. People read it as pictures first. Your job is to make
the current state *visible*, not to write long prose.

## Connect

| Where you run | How to connect |
| --- | --- |
| On the same machine as the database | `./app mcp --token-env CONTEXT_ATLAS_TOKEN` (stdio) |
| Anywhere else, or when people should follow you live | `POST https://<host>/api/mcp` with `Authorization: Bearer $CONTEXT_ATLAS_TOKEN` (Streamable HTTP) |

The token (`ctxm_…`) is created by a person under **Settings → Tokens**. It only ever has the
intersection of: what its owner may do right now × its scopes × its projects. If the owner is
removed from a project, demoted or suspended, or the token is revoked or expires, your next call
fails. Do not retry a `401`, `403` or `404`; tell the person what is missing.

| Scope | Unlocks |
| --- | --- |
| `atlas:read` | `context_list_projects`, `context_list_documents`, `context_get_document`, `context_get_atlas`, `context_render_t3_view` |
| `docs:write` | `context_upsert_document`, `context_delete_document` (editor or owner role) |
| `simulations:write` | `context_present_simulation` (editor or owner role) |
| `focus:write` | `context_focus_highlight` |

Tool errors start with the HTTP status, for example `409 Conflict: …` or `422 Unprocessable Entity: …`.

## Read before you write

1. `context_list_projects` → pick the project slug.
2. `context_get_atlas` → documents plus two **separate** ER graphs: `atlas.layers.data` (tables
   and views) and `atlas.layers.system` (services and streams), with `diagnostics` for broken links.
3. `context_get_document` for the bodies you need. Keep its `updatedAt`.
4. `context_render_t3_view` gives one offline HTML page of the whole atlas to show inline.

## Visual first

Prefer, in this order, whatever makes "how it works now" obvious at a glance:

- **Mermaid** diagrams in Markdown bodies: use-case (`flowchart` with actors), state machines
  (`stateDiagram-v2`), and `sequenceDiagram` for interactions.
- **ER blocks**, keeping data and system apart. A fenced block tagged `er` holds a JSON list:

  ````markdown
  ```er
  [
    {"name": "orders", "kind": "table", "fields": [{"name": "id", "type": "bigint", "key": "pk"}]},
    {"name": "Checkout", "kind": "service", "relations": [{"to": "orders", "label": "writes", "cardinality": "1:N"}]}
  ]
  ```
  ````

  `table` and `view` belong to the data layer; `service` and `stream` to the system layer. A
  relation across layers is shown as a related link, not a broken one.
- **Self-contained HTML mock-ups** (`format: "html"`) for screens and interactive explanations.
  They run in a sandbox with **no network**: inline all CSS and JavaScript, and use no external
  URLs, fonts, CDNs or images.

Keep prose to the few sentences a diagram cannot say.

## Record facts: `context_upsert_document`

- Only facts the team has agreed on belong here. `category` names what kind of fact it is
  (`spec`, `architecture`, `data-model`, `decision`, `mockup`, …). Private notes, memos and
  scratchpads are refused; people discuss in comments, which agents cannot write.
- **`evidence` is required when creating a document** (and preserved on partial updates if omitted; clearing it is always refused): at least one source such as `file:src/checkout.go`,
  `commit:abc123`, `issue:#42`, `pr:#57` or `decision:ADR-3`.
- New documents need `title`, `category` and `status` (`draft`, `active`, `deprecated` or `archived`).
- Updates are partial: fields you leave out keep their stored value.
- Pass `expectedUpdatedAt` (the `updatedAt` you read) when your change depends on what you read.
  A `409` means someone changed the document: read it again, merge, and retry. Without
  `expectedUpdatedAt`, repeating the same call is safe.
- You never set the author or the time. The server signs every write as `"{owner} (via {token name})"`.

## Propose: `context_present_simulation`

Anything not yet decided — an option, a what-if diagram, a draft screen — goes here, never into
the documents. Simulations are kept apart from the formal record and the ER graphs, and expire
after 24 hours unless a person promotes one with their own evidence.

## Guide people: `context_focus_highlight`

While you explain, point at what you mean:

```json
{"project": "shop", "view": "diagram", "docId": "order-lifecycle", "targets": ["Paid", "Shipped"],
 "message": "Orders wait here until payment settles", "ttlSeconds": 120}
```

`view` is `document`, `diagram`, `data`, `system` or `tasks` (the Kanban board); `docId` is required for `document`.
`ttlSeconds` defaults to 60 (max 600). Browsers with **Follow AI** on jump to the target; others
see a banner. Highlights reach browsers served by the same web server, so use the HTTP endpoint
when people should follow you live.
