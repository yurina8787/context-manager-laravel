# Context Atlas 再設計アーキテクチャ計画 & 実装ブループリント（Laravel for Go 版）

> [!IMPORTANT]
> 本リポジトリ `context-manager-laravel` は **Laravel for Go (`go.laravel.com v0.3.0`) + Inertia v3 + React 19 + TypeScript + Tailwind CSS v4** で初期化されています。  
> **Livewire / Flux Pro は PHP + Blade 専用であり Laravel for Go には存在しない**ため、本ブループリントは引き継ぎ要件のすべての目的・セキュリティ不変条件を満たしつつ、**Laravel for Go のシングルバイナリ（モジュラーモノリス）＋ Inertia v3 / React** に最適化した設計を第一推奨案として定義します（PHP Laravel + Go 2 ランタイム案との比較も併記）。

---

## 0. 事前調査の一次確認結果（MCP・Livewire・React）

### 0.1 Laravel MCP について
- **Laravel 公式の MCP（`laravel/boost` / `laravel/mcp`）は PHP Laravel（Composer）向け**であり、`go.laravel.com v0.3.0` 公式および ``laravel`` CLI には MCP サーバーは含まれていません。
- 代わりに **Laravel for Go 公式は、インストール済みバージョンと完全一致する Markdown ドキュメント（`go.laravel.com@v0.3.0/docs/` 全 75 ファイル）とリポジトリ内の `AGENTS.md` + `.agents/skills/*`** を AI エージェント向け一次仕様として同梱しています。
- コミュニティ製ポートとして `github.com/itsmirik/laravel-go-boost`（`laravel/boost` の Go 移植）が存在しますが、個人リポジトリ（0 star・`v0.1` 向けベータ表記・未監査）のため未導入です。ご希望があれば中身を精査した上で導入可否を判断します。
- なお本アプリ完成後は、本リポジトリ自身の **`./app mcp` コマンド（公式 `github.com/modelcontextprotocol/go-sdk` 製）** を T3 Code の MCP サーバーとして登録します。

### 0.2 Livewire + Flux Pro vs Laravel for Go（Inertia v3 + React）比較

| 観点 | 案 1: Laravel for Go + Inertia v3 + React（推奨・現リポジトリ） | 案 2: PHP Laravel 12 (Livewire + Flux Pro) + 別プロセス Go |
| --- | --- | --- |
| **Livewire / Flux Pro** | 不可（PHP/Blade 専用） | 利用可能（Flux Pro は商用ライセンス＋CI での Composer 認証管理が必要） |
| **ランタイム構成** | **Go 単一バイナリ（モジュラーモノリス）**＋ Vite ビルド資産 | PHP-FPM/Octane + Go プロセス（HTTP/gRPC 連携・起動管理・認証ブリッジが必要） |
| **Policy / ドメイン共有** | Web / Inertia / JSON API / MCP が **同一 Go バイナリの `policies/` と `actions/` を直接実行** | Laravel Policy と Go 側 MCP/グラフ間の契約同期・トークン連携・二重管理が発生 |
| **UI コンポーネント** | **React 19 + Tailwind v4 + Radix UI / shadcn/ui**（OSS・ライセンス管理不要） | Flux Pro（有償ライセンス管理が必要） |
| **3 ペイン・ER・iframe 共存** | React 状態と Inertia Persistent Layout でネイティブ共存（DOM morph 衝突なし） | Livewire DOM morph と `wire:ignore` + Alpine.js 境界の慎重な維持が必要 |
| **ビルド・テスト速度** | `go test -race ./...` + `vp check` で高速・単一ツールチェーン | PHP (`Pest` + `Larastan` + `Pint`) と Go (`go test` + `golangci-lint`) の 2 系統 CI |

---

## 1. 一次資料の確認サマリーと前作の死因解剖

### 1.1 確認済み一次資料
1. **既存 `yurina8787/context-manager` ソースコード & Issues #2〜#6**
   - 肥大化ファイル実測:
     - `src/adapters/http/viewer-page.ts`: **167,266 bytes (167 KB)** — HTML/CSS/JS をテンプレートリテラルに全埋め込み
     - `src/domain/markdown.ts`: **49,072 bytes (49 KB)** — フロントマター、Wiki リンク、ER 抽出、HTML 変換が単一ファイルに混在
     - `src/adapters/http/viewer-server.ts`: **42,115 bytes (42 KB)** — HTTP ルーティング、SSE、CSP、認証/API が集中
     - `src/domain/t3-html-renderer.ts`: **38,049 bytes (38 KB)**
     - `src/adapters/cli/main.ts`: **30,320 bytes (30 KB)**
   - 既存コーパス `docs/context/*.md`（8 ファイル）の ER 定義実測:
     - `data` 候補（`table`/`view`）: `EntityDefinition` (`table`), `AtlasGraph` (`view`), `ContextDocument` (`table`), `DocumentFile` (`table`)
     - `system` 候補（`service`/`stream`）: `McpTool` (`service`) — **`ContextDocument` と `AtlasGraph` への実クロスレイヤー参照を 2 本保持**
   - 既存境界チェッカ: `scripts/check-boundaries.mjs`（正規表現ベースの import 検査）
2. **W3C WebAuthn Level 2/3 仕様**
   - `rpId` は登録ドメインの有効ドメイン一致が必須（開発時 `localhost` は Secure Context 例外で HTTP 可、LAN IP や本番ドメインは HTTPS 必須）。
   - `origin` は完全一致検証、`challenge` は暗号学的乱数（>= 32 bytes）・短 TTL（例: 5 分）・**検証時に原子的消費（単一使用）**。
   - `userVerification`: `"preferred"` または `"required"`（パスキー単要素ログイン時は `UV` フラグ検証と `signCount` 逆行検知＝クローン警告/拒否を実装）。
3. **Laravel for Go `v0.3.0` 仕様**（`go.laravel.com@v0.3.0/docs`）
   - 認証: `auth.Session[models.User]{}`（Web）、`auth.Via(authguard.APIToken)`（Stateless Bearer Request Guard）、`models.Users` による停止ユーザー排除（`WhereNull("suspended_at")`）。
   - 認可: `policies/` に `auth.Ability[models.User]` 関数を集約、`auth.Authorize(r, ...)` / `auth.Can(r, ...)`、テナント秘匿時は `auth.DenyAsNotFound()`（404）。
   - レート制限: `middleware.ThrottlePerMinute(...)` + `rate.Check` / `rate.Hit`（DB/Redis キャッシュバックエンド）。
   - Inertia v3: `inertia.RenderPage(...)` によるコンパイル時型安全 Props、`EncryptHistory: true` + `inertia.ClearHistory(r)`、Persistent Layout。
   - Console: `commands/` に `laravel.Command` 実装を追加するだけで `./app <cmd>` として全アプリ設定・DB・Policy を共有実行可能（`admin:bootstrap` や `mcp` に直結）。

### 1.2 前作の死因解剖と再発防止マッピング

| 分類 | 前作の根本原因（一次資料より） | 新アーキテクチャの設計制約 | CI 自動検査（再発防止ゲート） |
| --- | --- | --- | --- |
| **コード構造が追えない原因** | `viewer-page.ts` が 167KB の文字列連結 UI になり、状態・描画・DOM 操作が分離不能 | UI は Inertia v3 + React コンポーネントへ完全分解（`pages/`, `features/atlas/`, `features/admin/`, `components/ui/`）。1 コンポーネント 1 責務 | `vp check` + ファイル行数/複雑度チェック + TypeScript strict |
| **コード構造が追えない原因** | `viewer-server.ts` (42KB) と `markdown.ts` (49KB) に複数責務が混在 | Laravel for Go の資源単位 Thin Handler（`handlers/<resource>`）＋ `actions/` ＋純粋ドメイン `internal/atlas/`（`frontmatter`, `er`, `graph`, `diagnostics`, `search` に責務分割） | `golangci-lint` (`depguard`, `cyclop`, `funlen`) + Go AST 構造テスト |
| **コード構造が追えない原因** | 認証・権限の概念がなく、ローカル前提 API が同一オリジン Cookie 保護に脆弱 | 全経路（Web / API / MCP）が単一 `policies/` を通過。HTML 表示は不透明オリジン `iframe` で隔離 | 全ルート認可テスト + Playwright 悪意ある HTML 3 点攻撃テスト |
| **表示モデルで全体像が掴めない原因** | `.atlas-workspace` が `256px 1fr 410px` 固定で中央を ER が常時占有（Issue #2, #4） | 中央を主閲覧ステージ（ドキュメント / 図表 / DB ER / システム ER / HTML）へ再定義。3 ペイン可変リサイズ・折りたたみ・1040px 以下退避 | Playwright レスポンシブ & リロード復元 E2E テスト |
| **表示モデルで全体像が掴めない原因** | `ENTITY_KINDS` 4 種を 1 キャンバスへ混在配置（Issue #3） | `internal/atlas` が `layers.data` (`table`/`view`) と `layers.system` (`service`/`stream`) を独立決定論的レイアウトで計算し、クロスレイヤー参照は `crossLayer: true` としてリンク切れと区別 | 実コーパス投入の決定論テスト＆クロスレイヤー回帰テスト |
| **表示モデルで全体像が掴めない原因** | 開発者寄り `INDEX_GROUPS` と ER 優先 SKILL（Issue #6）＋ HTML モック非対応（Issue #5） | 人間向け索引階層（全体像・ユースケース → フロー・状態・パターン → 仕様・決定 → 技術詳細）＋ `format: markdown \| html` ＋編集テンプレート & 改訂 SKILL | 既存 `docs/context/*.md` 警告ゼロ互換テスト |

---

## 2. C4 アーキテクチャ図・排他的所有権（Single Owner）・ディレクトリ構成

### 2.1 C4 コンテナ図（Laravel for Go シングルバイナリ構成）

```mermaid
flowchart TD
    Browser["Browser (React 19 + Inertia v3 + Tailwind v4)"]
    Sandbox["HTML Sandbox iframe (opaque origin null, sandbox=allow-scripts)"]
    Agent["AI Coding Agent (T3 Code / Claude / Cursor)"]
    App["Context Atlas Binary (Laravel for Go v0.3.0)"]
    DB["PostgreSQL or SQLite (Users, Passkeys, Invites, RBAC, Projects, Docs, Audit)"]
    GitFS["Git Repo / Local docs/context/*.md (Optional Sync Target)"]

    Browser -->|"HTTPS + Session Cookie + CSRF (Inertia/JSON)"| App
    Browser -->|"GET .../raw-html (HTTP CSP, standard; srcdoc only for unsaved draft preview)"| Sandbox
    Agent -->|"MCP stdio (./app mcp --token ...) or Streamable HTTP + Bearer PAT"| App
    App -->|"go.laravel.com/model + transactions"| DB
    App -->|"FS Watcher / Git Sync Worker (jobs/)"| GitFS
```

### 2.2 C4 コンポーネント図（Go バックエンド内部の依存方向）

```mermaid
flowchart LR
    subgraph Entry["Entrypoints (Thin Adapters)"]
        WebH["handlers/* (Inertia Web & JSON API)"]
        McpH["handlers/mcp/ (Streamable HTTP MCP, Stateless)"]
        McpC["commands/mcp.go (MCP stdio + main.go fd1->fd2 guard)"]
        McpShared["mcpserver/ (Shared MCP Tool Registry)"]
        CliC["commands/admin_bootstrap.go (CLI)"]
    end

    subgraph Core["Application Core (Single Policy & Use Cases)"]
        Pol["policies/* (auth.Ability Single Source)"]
        Act["actions/* (Transactional Use Cases)"]
        WebAuthnSvc["services/passkey.go (go-webauthn)"]
    end

    subgraph Domain["Pure Domain & Data"]
        Atlas["internal/atlas/* (Zero Framework/IO Deps)"]
        Models["models/* (DB Models & Enums)"]
    end

    WebH --> Pol
    McpH --> McpShared
    McpC --> McpShared
    McpShared --> Pol
    WebH --> Act
    McpShared --> Act
    CliC --> Act
    Act --> Pol
    Act --> WebAuthnSvc
    Act --> Atlas
    Act --> Models
    Pol --> Models
```

> [!IMPORTANT]
> **依存不変条件（`depguard` で CI 強制）**:
> - `internal/atlas/...` は `go.laravel.com/*`, `models`, `handlers`, `database/sql`, `net/http`, `os` を **一切 import 禁止**（純粋関数・決定論を永久保証）。
> - `handlers/...` と `commands/mcp.go` は `internal/atlas` の内部計算や DB 直接書込をバイパスせず、必ず **`policies/` で認可し `actions/` 経由で実行**する。
> - `policies/...` は `handlers/`, `actions/`, `commands/` に依存しない（`models/` と `go.laravel.com/auth`, `go.laravel.com/model` のみ）。

### 2.3 排他的所有権マトリクス（Single Owner）

| 責務 | 唯一の所有者（Single Owner） | 実装場所 | 二重実装禁止ルール |
| --- | --- | --- | --- |
| **Web UI・管理画面・ナビ・モーダル** | React + Inertia v3 | `resources/js/pages/`, `resources/js/features/admin/` | サーバー側 HTML テンプレート文字列の組み立て禁止（Root `app.html` 除く） |
| **3 ペイン幅・折りたたみ・ER ズーム/パン** | React クライアント状態コントローラ | `resources/js/features/atlas/layout/`, `canvas/` | サーバー Session や URL に UI 一時座標を持たせない（ディープリンク用の `doc`/`view`/`entity` のみ URL 管理） |
| **HTML モック描画隔離** | 隔離 iframe コンポーネント + 専用配信/CSP ヘッダ | `resources/js/features/atlas/HtmlSandboxFrame.tsx`, `handlers/documentrawhtml/` | メイン DOM への `dangerouslySetInnerHTML` 絶対禁止 |
| **パスキー認証（WebAuthn Ceremony）** | Go Laravel WebAuthn Service + Handlers | `services/passkey.go`, `handlers/passkeyregistrations/`, `handlers/passkeylogins/` | フロントは `@simplewebauthn/browser` による WebAuthn API 呼び出しのみ。検証・状態判定は 100% サーバー所有 |
| **招待・自由登録トグル・初期管理者起動** | Go Laravel Actions + Models | `actions/invitations.go`, `actions/settings.go`, `commands/admin_bootstrap.go` | UI 非表示だけで制御しない。`challenge` 発行と `verify` 両方で `actions` が強制 |
| **RBAC・認可判定（全経路統一）** | Go Laravel Policies | `policies/` | Handler / API / MCP のどこにも `if user.Role == ...` を直書き禁止。必ず `policies.*` 経由 |
| **PAT（MCP/CLI トークン）認証** | Go Laravel Request Guard | `authguard/apitoken.go` | MCP（stdio の都度再検証含む）/ API で独自トークン検証を書かず必ず `authguard.ResolveToken` を共有 |
| **永続化・楽観ロック・監査ログ** | Go Laravel Models + Actions | `models/`, `database/migrations/`, `actions/audit.go` | すべての書き込みはトランザクション内で `expected_updated_at` 検査＋監査ログ記録（例外：拒否・クローン検知等の失敗イベントはロールバック後も残すため `db.Outside` で記録） |
| **Markdown / Frontmatter / ER 2 レイヤー計算 / 診断** | 純粋 Go ドメインエンジン | `internal/atlas/` | TypeScript 側で ER 座標計算やリンク切れ判定を再実装しない（React はサーバー算出済み JSON を描画するのみ） |
| **FS 監視・Git 同期・ライブ通知** | Go Laravel Jobs / Reverb / SSE | `jobs/sync_project.go`, `services/watcher.go` | フロントからの直接 FS/Git 操作なし |
| **MCP サーバー（AI エージェント窓口）** | Go MCP Command + Streamable HTTP | `commands/mcp.go`, `handlers/mcp/` | ビジネスロジックを持たず、必ず `authguard` → `policies` → `actions` へ委譲 |

### 2.4 ディレクトリ構成案

```text
context-manager-laravel/
├── bootstrap/app.go                 # Routes, Middleware, Inertia Share, Drivers, Commands, Services
├── routes/
│   ├── web.go                       # Inertia Web ルート + WebAuthn Ceremony + Raw HTML 隔離ルート
│   ├── api.go                       # Bearer PAT 保護 JSON API + Streamable HTTP MCP
│   └── channels.go                  # Reverb リアルタイム通知（プロジェクト更新イベント）
├── internal/atlas/                  # 【純粋ドメイン・外部IO/FW依存ゼロ】
│   ├── types.go                     # Document, EntityDefinition, ErLayer(data/system), Diagnostics
│   ├── frontmatter.go               # YAML frontmatter + format(markdown|html) パース/シリアライズ
│   ├── er.go                        # ```er ブロック抽出・バリデーション
│   ├── graph.go                     # data/system 独立決定論的 2D レイアウト + crossLayer 判定
│   ├── links.go                     # [[wiki-link]] 抽出・バックリンク・孤立/リンク切れ診断
│   ├── search.go                    # ランキング検索・ファセット集計
│   └── t3render.go                  # T3 inline html_render 用自己完結 HTML 生成
├── models/                          # DB モデル（json:"-" で秘密情報漏洩防止）
│   ├── user.go                      # User (system_role: admin|member, status: active|pending|suspended)
│   ├── passkey.go                   # Passkey (credential_id, public_key, sign_count, transports, name)
│   ├── invitation.go                # Invitation (token_hash, email, role, expires_at, used_at, revoked_at)
│   ├── recovery_token.go            # PasskeyRecoveryToken (管理者発行の一時再登録トークン)
│   ├── api_token.go                 # PersonalAccessToken (token_hash, scopes, project_ids, expires_at)
│   ├── app_setting.go               # AppSetting (registration_mode: invite_only|open_signup 等)
│   ├── project.go                   # Project + ProjectMember (role: owner|editor|viewer)
│   ├── document.go                  # ContextDocument (project_id, slug, format, category, status, body)
│   └── audit_log.go                 # AuditLog (actor_id, action, target_type, target_id, metadata)
├── policies/                        # 【単一認可ソース】auth.Ability[models.User]
│   ├── admin.go                     # ManageSettings, ManageUsers, ManageInvitations, ViewAuditLogs
│   ├── project.go                   # ViewProject, CreateProject, ManageProjectMembers, SyncProject
│   ├── document.go                  # ViewDocument, UpsertDocument, DeleteDocument
│   └── passkey.go                   # ManageOwnPasskeys, DeletePasskey(最後の1個禁止)
├── authguard/
│   └── apitoken.go                  # auth.Via 用 Bearer PAT 検証＋スコープ・プロジェクト制限コンテキスト
├── actions/                         # トランザクション境界・マルチステップユースケース
│   ├── auth_passkey.go              # Registration/Login Ceremony（招待制/自由登録の2段階検証含む）
│   ├── invitations.go               # 発行・再送・失効・トランザクション消費
│   ├── admin_users.go               # ロール変更・停止（最後のAdmin降格/停止禁止）・復旧トークン発行
│   ├── settings.go                  # 登録モード切替＋監査ログ
│   ├── documents.go                 # Upsert(expectedUpdatedAt楽観ロック)・Delete・Atlas再計算
│   └── audit.go                     # 監査ログ記録ヘルパ
├── handlers/                        # 資源単位 Thin Handlers（CRUD 7 動詞＋サブ資源パッケージ）
│   ├── passkeylogins/               # Create(ログイン画面), Store(verify)
│   ├── passkeyloginchallenges/      # Store(challenge 発行)
│   ├── passkeyregistrations/        # Create(登録/招待受諾画面), Store(verify + ユーザー作成/パスキー紐付け)
│   ├── passkeyregistrationchallenges/ # Store(challenge 発行 + 登録許可チェック)
│   ├── passkeys/                    # Index, Store(追加登録), Destroy(最後の1個禁止)
│   ├── apitokens/                   # Index, Store(平文1回表示), Destroy(失効)
│   ├── projects/                    # Index, Store, Show(Atlas 3ペイン), Update, Destroy
│   ├── projectmembers/              # Store, Update, Destroy
│   ├── documents/                   # Show, Store(Upsert), Destroy
│   ├── documentrawhtml/             # Show(標準 HTML サンドボックス配信: HTTP CSP ヘッダ付き)
│   ├── mcp/                         # Handler(Streamable HTTP MCP: Stateless + auth.Via + AttachPAT)
│   ├── adminsettings/               # Edit, Update(招待制⇄自由登録トグル)
│   ├── admininvitations/            # Index, Store, Destroy(失効)
│   ├── admininvitationresends/      # Store(再送)
│   ├── adminusers/                  # Index, Update(ロール/承認/停止)
│   ├── adminpasskeyrecoveries/      # Store(再登録リンク発行)
│   └── adminauditlogs/              # Index
├── mcpserver/
│   └── server.go                    # stdio / Streamable HTTP 共通の MCP ツール登録＋PAT 再検証ミドルウェア
├── commands/
│   ├── admin_bootstrap.go           # 初回管理者ブートストラップコマンド
│   └── mcp.go                       # `./app mcp` (stdio MCP サーバー、main.go の fd 1→2 隔離＋mcpserver 共有)
├── services/
│   ├── services.go                  # DI コンテナ（WebAuthn 設定、Watcher、Git Sync）
│   └── passkey.go                   # github.com/go-webauthn/webauthn ラッパー
├── database/migrations/             # Forward-only マイグレーション
├── resources/js/
│   ├── layouts/AppLayout.tsx        # Inertia Persistent Layout
│   ├── components/ui/               # Radix UI + Tailwind v4 基本部品
│   ├── features/
│   │   ├── passkey/                 # WebAuthn Ceremony クライアント (`@simplewebauthn/browser`)
│   │   ├── atlas/                   # 3 ペインリサイズ、左索引、中央ステージ、ER キャンバス、右インスペクタ、HtmlSandboxFrame
│   │   └── admin/                   # 登録モード切替、招待一覧、ユーザー・ロール管理、監査ログ
│   └── pages/                       # Inertia Page コンポーネント（Thin）
└── tests/
    ├── feature/                     # HTTP/Inertia/API/Policy/Race 統合テスト
    ├── arch/                        # Go AST 構造・認可網羅テスト
    └── e2e/                         # Playwright + CDP 仮想認証器 & HTML サンドボックス攻撃テスト
```

---

## 3. パスキー認証・招待制・自由登録トグル・復旧のライフサイクル設計

### 3.1 状態遷移図（登録・招待・自由登録・復旧）

```mermaid
stateDiagram-v2
    [*] --> Uninitialized : DB に Admin が 0 人
    Uninitialized --> InviteOnly : 初回 Admin ブートストラップ完了 (1人目パスキー登録)

    state "通常運用 (デフォルト: 招待制)" as ActiveOps {
        InviteOnly --> OpenSignup : Admin が管理画面で自由登録 ON (Audit記録)
        OpenSignup --> InviteOnly : Admin が管理画面で自由登録 OFF (Audit記録)
    }

    state "ユーザー登録フロー" as RegFlow {
        [*] --> ChallengeReq : POST /register/challenge
        ChallengeReq --> Rejected403 : 招待制かつ有効招待なし / 失効・期限切れ・使用済
        ChallengeReq --> ChallengeIssued : 単一使用 challenge 保存 (TTL 5分, webauthn_challenges DB)
        ChallengeIssued --> VerifyReq : POST /register/verify (WebAuthn Attestation)
        VerifyReq --> TxLock : DB Transaction 開始
        TxLock --> ConsumedFail : 再検証NG (切替レース/招待消費済/重複Email)
        TxLock --> ActiveUser : 招待ユーザー または 即時有効モード
        TxLock --> PendingUser : 自由登録 + 承認待ちモード
        PendingUser --> ActiveUser : Admin 承認 (Audit記録)
    }

    state "パスキー紛失・復旧フロー" as RecoveryFlow {
        ActiveUser --> RecoveryIssued : Admin が一時復旧トークン発行 (SHA-256保存, TTL 30分, Audit記録)
        RecoveryIssued --> RecoveryVerified : ユーザーが新端末でパスキー追加登録
        RecoveryVerified --> ActiveUser : 復旧トークン原子消費 + 旧セッション失効任意
    }
```

### 3.2 セキュリティ不変条件（必須実装）

1. **招待トークン (`invitations` テーブル)**:
   - 発行時は `crypto/rand` で 32 bytes 生成 → Base64URL の平文トークンは **発行レスポンス/招待 URL に 1 度だけ出力**し、DB には **`SHA-256(token)` の hex** のみ保存。
   - 列: `id`, `token_hash (UNIQUE)`, `email (lowercase)`, `system_role`, `default_project_id (nullable)`, `default_project_role (nullable)`, `invited_by_user_id`, `expires_at` (デフォルト 72h), `used_at`, `used_by_user_id`, `revoked_at`, `created_at`。
   - **同時登録レース防止**: `verify` の DB トランザクション内で、原子的条件付き更新を実行：
     ```sql
     UPDATE invitations
     SET used_at = ?, used_by_user_id = ?
     WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?
     ```
     影響行数が `1` でなければロールバックして `409 Conflict` / `403 Forbidden` を返す（PostgreSQL・SQLite 両対応）。
2. **招待制 ⇄ 自由登録トグルの二重サーバー検証**:
   - デフォルトは `registration_mode = 'invite_only'`（DB に未設定でも安全側 `invite_only` へフォールバック）。
   - **検証ポイント 1（`challenge` 発行時）**: 有効な招待トークンがない場合、`registration_mode == 'open_signup'` でなければ即 `403`（challenge 自体を発行しない）。
   - **検証ポイント 2（`verify` 完了時の DB トランザクション内）**: challenge 発行後に管理者が自由登録を OFF にしてもすり抜けられないよう、トランザクション内で再度 `registration_mode` または招待トークンの原子的消費を検証する。
   - 自由登録ユーザーには常に最小権限（`system_role = 'member'`、プロジェクト所属なし）のみ付与。
3. **WebAuthn Ceremony の厳格検証**:
   - `challenge` は **`webauthn_challenges` テーブルへ保存し、`DELETE FROM webauthn_challenges WHERE id = ? AND expires_at > ?`（`RowsAffected == 1`）による真の原子的単一消費**を行う（`Timeout: 5m`、`Timeouts.*.Enforce = true` 必須）。`r.Session().Pull` 単体は同一 Cookie の並行リクエストおよび `cookie` セッションドライバでのリプレイを防げず、`0/0` 同期パスキー（iCloud 等）のリプレイ耐性も弱いため、DB 条件付き DELETE を採用し、さらに本番起動時 (`services.New`) で `SESSION_DRIVER=cookie` を拒否して `database` / `redis` に限定する。
   - `rpId` / `rpOrigins` は `.env` の `WEBAUTHN_RP_ID`, `WEBAUTHN_RP_ORIGINS` から読み込み、`services.New` で起動時バリデーション。
   - `signCount`: `go-webauthn` は `CloneWarning` のみでエラーを返さないため、登録済みパスキーの `sign_count > 0` かつ応答の `sign_count <= stored_sign_count` の明示検査＋`UPDATE passkeys SET sign_count = ? WHERE id = ? AND sign_count < ?` の二重防御でログインを拒否し、`db.Outside` で監査ログに `passkey.clone_detected` を記録する（`0/0` の同期パスキーは許容）。
   - **ローカル開発の HTTPS 制約**: W3C 仕様により `http://localhost:<port>` は特例で WebAuthn 動作可。`127.0.0.1` や LAN IP は不可のため、開発ガイド・`.env.example` は `http://localhost:8000` を標準とし、本番・LAN 利用時はリバースプロキシ（Caddy 等）による HTTPS 終端を必須化。
4. **複数端末・紛失対応とロックアウト防止**:
   - 1 ユーザーは複数のパスキー（例: MacBook Touch ID / iPhone / YubiKey）を登録可能。
   - **最後の 1 個のパスキー削除禁止**: `DELETE /settings/passkeys/{passkey}` の DB トランザクション内で対象ユーザーの残パスキー件数をロック付き集計し、`count <= 1` なら `422 Unprocessable Entity` で拒否。
   - **最後の管理者の自己降格・停止禁止**: `PATCH /admin/users/{user}` の DB トランザクション内で `active` な `admin` 件数を集計し、`count <= 1` かつ対象が最後の `admin` なら拒否。

---

## 4. 権限管理（RBAC）と全経路統一認可マトリクス

### 4.1 2 階層ロールモデル
- **システムロール (`users.system_role`)**:
  - `admin`: システム全体設定（自由登録切替）、招待発行/失効/再送、ユーザー承認/停止/ロール変更、パスキー復旧発行、監査ログ閲覧、全プロジェクト管理。
  - `member`: 自分が所属するプロジェクトのロールに応じた操作、自身のパスキー・PAT 管理。
- **プロジェクトロール (`project_members.role`)**:
  - `owner`: プロジェクト設定・メンバー権限管理・Git 同期・文書 CRUD・閲覧。
  - `editor`: 文書 CRUD（作成/更新/削除）・Git 同期実行・閲覧。
  - `viewer`: 文書・ER・HTML モック・診断の閲覧、検索、T3 ビュー出力（読み取り専用）。

### 4.2 全操作 × 全ロール認可マトリクス（単一 `policies/` で評価）

| 操作 / 経路 | Guest | Member (未所属) | Project Viewer | Project Editor | Project Owner | System Admin | 拒否時ステータス / 備考 |
| --- | :---: | :---: | :---: | :---: | :---: | :---: | --- |
| ログイン / 招待受諾 / 自由登録(ON時) | ✅ | — | — | — | — | — | Rate Limit 必須 |
| 自身のパスキー追加・一覧 | ❌ | ✅ | ✅ | ✅ | ✅ | ✅ | `401` |
| 自身のパスキー削除 (2個以上時) | ❌ | ✅ | ✅ | ✅ | ✅ | ✅ | 最後の1個は `422` |
| 自身の PAT 発行・失効 | ❌ | ✅ | ✅ | ✅ | ✅ | ✅ | スコープ上限は保有権限以下 |
| プロジェクト一覧 (`Index`) | ❌ | 所属のみ | 所属のみ | 所属のみ | 所属のみ | 全件 | クエリ段階でスコープ絞込 |
| プロジェクト・文書・ER・HTML 閲覧 | ❌ | ❌ (404) | ✅ | ✅ | ✅ | ✅ | IDOR 防止のため未所属は **`404`** |
| 文書作成・更新・削除 (`Upsert`/`Delete`) | ❌ | ❌ (404) | ❌ (403) | ✅ | ✅ | ✅ | 楽観ロック `expectedUpdatedAt` + Audit |
| プロジェクト Git 同期 (`Sync`) | ❌ | ❌ (404) | ❌ (403) | ✅ | ✅ | ✅ | Audit 記録 |
| プロジェクト作成 (`CreateProject`) | ❌ | 設定依存* | 設定依存* | 設定依存* | ✅ | ✅ | Admin のみか Member 可かは設定可能 |
| プロジェクト設定・メンバー管理・削除 | ❌ | ❌ (404) | ❌ (403) | ❌ (403) | ✅ | ✅ | 最後の Owner 削除禁止 + Audit |
| 招待発行・失効・再送 | ❌ | ❌ (403) | ❌ (403) | ❌ (403) | ❌ (403) | ✅ | Audit 記録 |
| 登録モード切替（招待制 ⇄ 自由登録） | ❌ | ❌ (403) | ❌ (403) | ❌ (403) | ❌ (403) | ✅ | Audit 記録 |
| ユーザー承認・停止・システムロール変更 | ❌ | ❌ (403) | ❌ (403) | ❌ (403) | ❌ (403) | ✅ | 最後の Admin 降格/停止禁止 + Audit |
| パスキー復旧リンク発行 | ❌ | ❌ (403) | ❌ (403) | ❌ (403) | ❌ (403) | ✅ | Audit 記録 |
| 監査ログ閲覧 | ❌ | ❌ (403) | ❌ (403) | ❌ (403) | ❌ (403) | ✅ | 変更・削除不可 (Append-only) |

### 4.3 Go MCP / CLI とパスキー認証のブリッジ（スコープ付き PAT）
生体認証ができない AI エージェント（T3 Code / Claude / Cursor）や CLI から安全にアクセスするため、**スコープ付き Personal Access Token (PAT)** を採用します。

1. ユーザーはパスキーログイン済みの Web 設定画面で PAT を発行（例: `scopes: ["atlas:read", "docs:write"]`、`project_ids: [1, 3]`、`expires_at: 30日`）。
2. トークン形式は `ctxm_<prefix8>_<secret32>`。DB には `token_prefix` と `SHA-256(token)` のみ保存。
3. **2 通りの MCP 接続モード**がいずれも同一の `authguard` + `policies/` を通過：
   - **ローカル stdio モード（単独・CLI 既定）**: `./app mcp --token-env CONTEXT_ATLAS_TOKEN`（`main.go` で `fd 1 → fd 2` 隔離＋`LongRunning() bool { return true }`＋`tools/call` ごとに **`authguard.ResolveToken` を共有して PAT の失効・期限・対象ユーザーの `suspended_at`・現在ロールを再読込検証**するミドルウェアを必須化。**コールドスタート中央値 14.44 ms・ウォーム読取 653 µs**）。なお別プロセス起動となるため、`context_focus_highlight`（Follow AI）をリアルタイム配信するには後述の Streamable HTTP を使うか、Redis / Reverb / DB 経由のプロセス間ブローカーが必要。
   - **チーム共有・Web サーバー併用モード（Streamable HTTP / API）**: `POST /api/mcp` に `StreamableHTTPOptions{Stateless: true}` を採用し、`auth.Via(authguard.APIToken)` + `authguard.AttachPAT{}`（`laravel.OnceFor` メモ化）で検証して同一の `policies/` と `actions/` を実行（**ウォーム読取 828 µs**、Web サーバー内 SSE/イベントブローカーと直結でき `Follow AI` と SQLite 競合回避に最適）。
4. **権限積集合（Intersection）ルール**: 実効権限 = `ユーザーの現在ロール権限 ∩ PAT の scopes ∩ PAT の project_ids`。ユーザーのプロジェクト権限が剥奪された瞬間に既存 PAT でも即アクセス拒否されます。

---

## 5. 境界契約スキーマ（JSON API / Inertia Props / MCP 共通契約）

Laravel for Go シングルバイナリ構成では、**`internal/atlas` の Go 型が Single Source of Truth** となり、JSON API・Inertia Props・MCP ツール入出力・TypeScript 型生成のすべてがこのスキーマに従います。

### 5.1 ER 2 レイヤー分離スキーマ（Issue #3 完全準拠）

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://context-atlas.local/schemas/atlas-snapshot.v1.json",
  "title": "ContextAtlasSnapshot",
  "type": "object",
  "required": ["project", "documents", "atlas", "warnings", "generatedAt"],
  "properties": {
    "project": {
      "type": "object",
      "required": ["id", "slug", "name"],
      "properties": {
        "id": { "type": "integer" },
        "slug": { "type": "string", "pattern": "^[a-z0-9]+(?:-[a-z0-9]+)*$" },
        "name": { "type": "string" }
      }
    },
    "atlas": {
      "type": "object",
      "required": ["entities", "edges", "layers", "backlinksByDoc", "connectedDocIds", "diagnostics", "canvas"],
      "properties": {
        "layers": {
          "type": "object",
          "required": ["data", "system"],
          "properties": {
            "data": { "$ref": "#/$defs/AtlasLayerGraph" },
            "system": { "$ref": "#/$defs/AtlasLayerGraph" }
          }
        },
        "edges": {
          "type": "array",
          "items": { "$ref": "#/$defs/AtlasEdge" }
        },
        "diagnostics": {
          "type": "array",
          "items": { "$ref": "#/$defs/AtlasDiagnostic" }
        }
      }
    }
  },
  "$defs": {
    "AtlasLayerGraph": {
      "type": "object",
      "required": ["layer", "entities", "edges", "canvas"],
      "properties": {
        "layer": { "enum": ["data", "system"] },
        "entities": { "type": "array" },
        "edges": {
          "type": "array",
          "items": { "$ref": "#/$defs/AtlasEdge" }
        },
        "canvas": {
          "type": "object",
          "required": ["width", "height"],
          "properties": {
            "width": { "type": "number", "minimum": 680 },
            "height": { "type": "number", "minimum": 400 }
          }
        }
      }
    },
    "AtlasEdge": {
      "type": "object",
      "required": ["id", "from", "to", "label", "broken", "crossLayer", "fromDocId"],
      "properties": {
        "id": { "type": "string" },
        "from": { "type": "string" },
        "to": { "type": "string" },
        "label": { "type": "string" },
        "cardinality": { "type": "string" },
        "broken": { "type": "boolean" },
        "crossLayer": { "type": "boolean" },
        "fromLayer": { "enum": ["data", "system"] },
        "toLayer": { "enum": ["data", "system"] },
        "fromDocId": { "type": "string" },
        "toDocId": { "type": "string" }
      }
    },
    "AtlasDiagnostic": {
      "type": "object",
      "required": ["kind", "severity", "message"],
      "properties": {
        "kind": {
          "enum": ["orphan_document", "broken_wiki_link", "broken_relation", "invalid_filename", "invalid_document"]
        },
        "severity": { "enum": ["warning", "error"] },
        "message": { "type": "string" },
        "docId": { "type": "string" },
        "target": { "type": "string" }
      }
    }
  }
}
```

### 5.2 HTTP / API / MCP エンドポイント契約一覧

| 経路 | メソッド / ツール名 | 認可 Policy | 入力 / 出力契約 |
| --- | --- | --- | --- |
| Web (Auth) | `POST /passkeys/register/challenge` | Guest + (Valid Invite OR OpenSignup) | `{ email, name, invite_token? }` → PublicKeyCredentialCreationOptions |
| Web (Auth) | `POST /passkeys/register/verify` | Guest + Tx 再検証 | Attestation JSON → Session Login + Redirect |
| Web (Auth) | `POST /passkeys/login/challenge` | Guest (Rate Limited) | `{ email? }` → PublicKeyCredentialRequestOptions (Discoverable 対応) |
| Web (Auth) | `POST /passkeys/login/verify` | Guest (Rate Limited) | Assertion JSON → `signCount` 検査 + Session Regenerate + Redirect |
| Web (Atlas) | `GET /projects/{project}` | `policies.ViewProject` (404) | Inertia `Projects/Show` (`ContextAtlasSnapshot` + `canEdit`) |
| Web (HTML) | 全 Web HTML レスポンス (`m.Web` 共通ミドルウェア) | 全ルート適用 | `Content-Security-Policy: frame-src 'self' about:`（Inertia 画面遷移後も全ページで iframe 外部遷移を遮断） |
| Web (HTML) | `GET /projects/{project}/docs/{doc}/raw-html` | `policies.ViewDocument` (404) | `Content-Security-Policy: sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'` + `nosniff` + `no-referrer` + `no-store` |
| Web (Admin) | `PATCH /admin/settings` | `policies.ManageSettings` (403) | `{ registration_mode: "invite_only" \| "open_signup" }` + Audit |
| Web (Admin) | `POST /admin/invitations` | `policies.ManageInvitations` (403) | `{ email, system_role, project_id?, project_role? }` → 招待 URL (1回のみ表示) |
| API / MCP | `POST /api/mcp` (Streamable HTTP MCP) | `auth.Via(authguard.APIToken)` + `authguard.AttachPAT` | `StreamableHTTPOptions{Stateless: true}`、Cookie 単体送信は `401` 拒否 |
| API / MCP | `context_list_projects` / `GET /api/v1/projects` | `authguard.APIToken` + `ViewProject` | 閲覧可能プロジェクト一覧 |
| API / MCP | `context_get_atlas` / `GET /api/v1/projects/{project}/atlas` | `atlas:read` + `ViewProject` | `ContextAtlasSnapshot`（`layers.data` & `layers.system` 含む） |
| API / MCP | `context_upsert_document` / `PUT /api/v1/projects/{project}/documents/{slug}` | `docs:write` + `UpsertDocument` | `expectedUpdatedAt` 楽観ロック対応 (`409` on conflict) |
| API / MCP | `context_delete_document` / `DELETE /api/v1/projects/{project}/documents/{slug}` | `docs:write` + `DeleteDocument` | 削除 + Audit 記録 |

---

## 6. React + Inertia v3 における 3 ペイン・ER キャンバス・HTML サンドボックスの共存と隔離

### 6.1 状態所有権の分離
- **Inertia サーバー状態（`props`）**: 認証ユーザー、権限フラグ（`can`）、プロジェクト一覧、選択ドキュメント、サーバー算出済み `atlas.layers.data` / `atlas.layers.system`、管理画面一覧。
- **React クライアント永続状態（`useWorkspaceLayout` + `localStorage` キー `cm-atlas-layout-v1`）**:
  - `{ leftWidth, rightWidth, leftCollapsed, rightCollapsed }`
  - CSS カスタムプロパティ `--atlas-left-w` / `--atlas-right-w` と Pointer Events スプリッター（最小/最大クランプ、ダブルクリックリセット、左右矢印キー操作）。
  - ビューポート `<= 1040px`（T3 Preview 幅）では自動的にリサイズ値を無効化し、縦積み＋左ドロワーへフォールバック。
- **HTML 表示時の右パネル自動非表示**:
  - `activeDoc.format === "html"` のとき `effectiveRightHidden = true` として右インスペクタを自動退避（ユーザーの `rightCollapsed` 設定自体は破壊せず、Markdown 文書に戻ると自動復元）。

### 6.2 認証済み管理者セッション下での HTML サンドボックス隔離（多層防御・Phase 0 実測確定）
悪意ある HTML モックが管理者のログイン済みブラウザで開かれた場合でも、**「Cookie 読取」「親 DOM 操作」「管理 API（自由登録 ON / 招待発行）への `fetch`」「外部へのデータ持ち出し」を構造的に遮断**します。

1. **標準配信方式：専用ルート＋HTTP CSP ヘッダ（Phase 0 実測で確定）**:
   ```tsx
   <iframe
     sandbox="allow-scripts"
     referrerPolicy="no-referrer"
     src={`/projects/${project.slug}/docs/${doc.slug}/raw-html`}
     title={doc.title}
   />
   ```
   - `GET /projects/{project}/docs/{doc}/raw-html`（`policies.ViewDocument` で文書単位認可）は以下の HTTP ヘッダを必ず返却します：
     - `Content-Security-Policy: sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'`
     - `X-Content-Type-Options: nosniff`
     - `Referrer-Policy: no-referrer`
     - `Cache-Control: no-store`
   - `sandbox` 属性は厳密に `"allow-scripts"` のみとし、`allow-same-origin` / `allow-forms` / `allow-popups` / `allow-downloads` / `allow-modals` / `allow-top-navigation` 等を一切付与しない（E2E / コンポーネントテストで属性値を固定検証し、親ページ側に iframe からの `message` イベントを信頼するリスナーを置かない）。HTTP ヘッダ側にも `sandbox allow-scripts` を付与しているため、専用 URL を直接新規タブで開いた場合も Cookie 読取・管理 API `fetch` が遮断されます。
   - **未保存ドラフトの即時プレビュー用途に限り** `srcDoc` を補助利用してよいものとしますが、その場合も DOCTYPE 直後（文書先頭）へ同一ポリシーの `<meta http-equiv="Content-Security-Policy">` を挿入します（注意：将来アプリ本体へ厳しい `script-src` CSP を追加した場合、`srcDoc` へ継承されプレビュー内インラインスクリプトが停止する可能性がある）。
2. **Cookie / CSRF 強化と不変条件**:
   - セッション Cookie は `HttpOnly; SameSite=Lax`（HTTPS 本番は `Secure`）。
   - 全状態変更ルート（`POST`/`PUT`/`PATCH`/`DELETE`）は Laravel 標準 `ValidateCSRFToken` を必須化（opaque origin からのリクエストは `Sec-Fetch-Site: cross-site` かつ Cookie 非送信で遮断）。
   - **不変条件**: 状態を変更する `GET` ルートは一切作成しない（`frame-src 'self'` 下で iframe が同一オリジンの任意 `GET` URL へ遷移しても状態変更を起こさせないため。追加防御として非 `raw-html` ルートで `Sec-Fetch-Dest: iframe` かつ `Sec-Fetch-Site: cross-site` を拒否するミドルウェア、および長期的な別オリジン／サブドメイン配信への拡張パスを維持）。
3. **ネットワーク / 外部通信および `location.href` 遷移の遮断**:
   - CSP の `default-src 'none'; connect-src 'none'` により `fetch` / XHR / WebSocket / `<img>` 等による外部・同一オリジン通信をブラウザレベルで遮断します（Phase 0 実測で `sandbox` 単体ではネットワーク通信を止められず CSP が必須であることを確認済）。
   - さらに Phase 0 実測で判明した **`iframe` 内の `location.href` 遷移による外部持ち出し対策** として、**`m.Web` の共通ミドルウェアで全 HTML レスポンスへ `Content-Security-Policy: frame-src 'self' about:` を付与**します（Inertia の SPA 遷移では初回読込ページの CSP が継続するため、ワークスペース画面単独への付与では他ページからの遷移時に抜け穴になる）。Phase 1/2 の E2E で「別画面から Inertia 遷移後に HTML モックを開いても外部遷移が遮断される」ことを必須検証します。
   - **受容する残存リスク**: WebRTC（ICE 等）は `connect-src` の対象外のため閲覧者の IP・時刻が外部へ到達し得るが、Cookie・親 DOM・管理 API・他文書データには一切アクセス不能であるため Phase 1–3 では受容リスクとして記録する。

---

## 7. 構造劣化の自動ゲート（CI）

| レイヤー | ツール / テスト | 機械的に落とすルール |
| --- | --- | --- |
| **Go 静的解析・境界強制** | `golangci-lint` (`depguard`, `revive`, `errcheck`, `bodyclose`) | `internal/atlas/*` からの FW/DB/HTTP/OS import 禁止。`policies/*` からの `handlers/*`・`actions/*` import 禁止。`handlers/*` から `models.User.SystemRole` 直接比較の禁止 |
| **Go アーキテクチャテスト** | `tests/arch/architecture_test.go` (Go `go/ast` + ルート検査) | 全保護ルートに Auth ミドルウェアが付与されていること。全 `handlers/*` が CRUD 7 動詞（`Index/Create/Store/Show/Edit/Update/Destroy`）のみを export していること。JSON Schema 契約と Go struct タグのドリフト検査 |
| **Go 機能・並行性テスト** | `go test -race ./...` | 全経路（Web / API / MCP）認可マトリクス網羅テスト、招待トークン同時消費レーステスト、最後の Admin/最後の Passkey 保護テスト、実コーパス ER 2 レイヤー決定論テスト |
| **Frontend 品質** | `npm run types:check` + `npm run check` + `npm run build` | TypeScript strict エラーゼロ、Vite Plus lint/format 通過、本番ビルド成功 |
| **ブラウザ E2E・セキュリティ** | Playwright + CDP (`WebAuthn.addVirtualAuthenticator`) | 初回ブートストラップ → 招待＆パスキー登録 → ログイン → 登録モード切替 → 3 ペインリサイズ/復元 → **管理者ログイン状態で悪意ある HTML を開き Cookie 読取・親 DOM 操作・管理 API `fetch` が 3 件すべて失敗することを確認** |

---

## 8. 最小プロトタイプ検証計画（実測して確定する 4 論点）

プロダクト判断の合意後、本実装に入る前に以下の 4 つを最小プロトタイプで実測します：

1. **Go WebAuthn (`github.com/go-webauthn/webauthn`) + Inertia v3 + Playwright CDP 仮想認証器**:
   - `go.laravel.com` のセッション/DB トランザクションと `go-webauthn/webauthn` を接続し、Playwright の `WebAuthn.addVirtualAuthenticator` でパスキー登録・ログイン・招待制拒否（`challenge` 時 & `verify` 時）・`signCount` 検証がクリーンに通る最小構成を実測。
2. **MCP 接続トポロジー（`./app mcp` ローカル stdio vs Streamable HTTP + Bearer PAT）**:
   - `github.com/modelcontextprotocol/go-sdk` を `commands/mcp.go` に組み込み、コールドスタート時間・応答レイテンシ・PAT 認可エラー時の挙動を実測比較。
3. **React + Inertia v3 上での 3 ペイン可変レイアウト＋ER キャンバス＋HTML サンドボックス攻撃耐性**:
   - ページ遷移・Inertia Partial Reload 時に ER ズーム/幅/`iframe` が破綻しないこと、および `srcdoc` vs 専用ルート配信（HTTP CSP ヘッダ付き）の 2 方式で、悪意ある HTML からの 3 種攻撃（`document.cookie`, `parent.document`, `fetch('/admin/settings')`）が両方とも 100% 遮断されることを Playwright 実ブラウザで検証し推奨方式を確定。
4. **ER 2 レイヤー分離（`internal/atlas`）の実コーパス検証**:
   - `yurina8787/context-manager` の実コーパス `docs/context/*.md`（8 ファイル、`McpTool` → `ContextDocument`/`AtlasGraph` のクロスレイヤー参照含む）を投入し、`layers.data` と `layers.system` の独立決定論的座標・混在影響ゼロ・`broken_relation` 誤検知ゼロを自動テストで検証。

### 8.1 Phase 0 実測結果と確定設計（Issue #2 完了記録・2026-12-10）

4 論点すべてを独立ワークツリー上の自動テスト・実ブラウザ E2E・ベンチマークで実測し、全項目 PASS を確認しました。使い捨て検証コードは本番ブランチ (`feat/issue-2-phase0-spikes` / `main`) へ一切残さず、第三者が再現検証できるよう不変のアーカイブタグとしてリポジトリに保存しています：

| 論点 | アーカイブタグ | コミット SHA | 検証コマンド結果 |
| --- | --- | --- | --- |
| 1. WebAuthn + Inertia + CDP | `spike/issue-2/1-webauthn` | `439b8c26122bb5e890d452014e64d66677c1d1ad` | `go test -race -count=3 ./...` (18 件) PASS / Chrome CDP E2E `8/8` × 3 PASS |
| 2. MCP stdio vs Streamable HTTP | `spike/issue-2/2-mcp` | `c2d504b6499daeaeabd2f135180c7718a559715f` | `go test -race ./...` (5 件) + 10 cold / 50 warm benchmark PASS |
| 3. 3 ペイン + ER + HTML サンドボックス | `spike/issue-2/3-ui-sandbox` | `b3ebc13d5ff39064d86cbe4483f0cb0466486046` | `go test -race` + `vp check` + Chromium E2E `27/27` × 3 PASS |
| 4. 純粋 Go `internal/atlas` 実コーパス | `spike/issue-2/4-atlas` | `be1d05c3925623ae0ddc2e02ad9bb24a5fb1cb89` | `go test -race -v ./internal/atlas/...` (5 件) + 3x bench PASS |

#### 論点 1: Go WebAuthn (`go-webauthn v0.18.2`) + Inertia v3 + Playwright CDP 仮想認証器
- **検証結果**: Go 機能テスト 18 件（`go test -race -count=3 ./...`）PASS、実 Chrome 159 + Playwright CDP（`WebAuthn.enable` / `addVirtualAuthenticator`）E2E 8/8 PASS（連続 3 回）。
- **実測値**:
  - ブラウザ上のログイン ceremony 所要時間（`n=10`, HTTP 込み）: 全体 p50 **約 40 ms**（`challenge` p50 `~13 ms` / p95 `~14 ms`、認証器 p50 `~2 ms`、`verify` p50 `~16–20 ms` / p95 `~28 ms`）。登録 ceremony: `challenge ~10–15 ms` / 認証器 `~17 ms` / `verify ~15 ms`。
  - Go 内（インメモリ SQLite, `n=30`）: `challenge ~0.6 ms`、`verify` p50 `~4.7 ms` / p95 `~5.4 ms`。
  - 招待同時消費レース: Go `-race` 16 並行で `1 成功 / 15 拒否`。実ブラウザ 8 並列 `verify` で `200` が 1 件、`409` が 7 件、`5xx` および `SQLITE_BUSY` ともに **0 件**。
  - `signCount` 逆行検知: 保存値 `11` に対し受信値 `3` で `403` 拒否＋`audit_logs` に `passkey.clone_detected` 記録、セッション未発行。
- **Phase 1 (#3) へ引き継ぐ必須実装規約**:
  1. `go-webauthn` はクローン検知でエラーを返さず `CloneWarning=true` を立てるのみ。必ず `stored > 0 && received <= stored` の明示検査＋`UPDATE passkeys SET sign_count = ? WHERE id = ? AND sign_count < ?` の二重防御を実装する（`0/0` の同期パスキーは許容）。
  2. `Timeout: 5m` と `Timeouts.*.Enforce = true` を必ず設定する（未設定だと `SessionData.Expires` がゼロ値になる）。
  3. スパイクでは `r.Session().Pull` で単一リクエスト消費を確認したが、クロスモデルレビュー（Opus 5.5）の指摘を受け、本番 Phase 1 では **`webauthn_challenges` DB テーブル＋条件付き `DELETE ... WHERE id = ? AND expires_at > ?`（`RowsAffected == 1`）** で同一 Cookie 並行送信および `0/0` 同期パスキーのリプレイまで構造的に遮断する。併せて `services.New` 起動時に `SESSION_DRIVER=cookie` を拒否し、`database` / `redis` を必須化する。拒否イベントの監査ログはトランザクションロールバックで消えないよう `db.Outside` で記録する。
  4. `auth.Login` は内部でセッション ID を再生成する。フロントエンドは Inertia v3 の `useHttp` で JSON ceremony を呼び（`403`/`409` は `HttpResponseError` の `error.response.data` を解釈）、成功後に `router.visit` で遷移する。
  5. CDP には `WebAuthn.setSignCount` が存在しないため、クローン検知 E2E は `getCredentials` → `removeCredential` → `addCredential`（低 `signCount` 指定）で再現する。
  6. 初期スキャフォールドの `users.password` は `NOT NULL` のため、Phase 1 のマイグレーションで nullable 化または不要列整理を行う。PostgreSQL 14.25 実機での `RefreshDatabase`・招待同時消費レースパリティも下記のリモート検証で通過を確認済み。

#### 論点 2: MCP 接続トポロジー比較（`./app mcp` stdio vs `POST /api/mcp` Streamable HTTP + Bearer PAT）
- **使用 SDK**: 公式 `github.com/modelcontextprotocol/go-sdk v1.9.1`。両トポロジーで同一の `authguard` → `policies/` → `actions/` を共有実行し、`go test -race ./...` 全 PASS。
- **実測値（SQLite / ローカルループバック）**:

| 指標 | 方式 A: `./app mcp` (ローカル stdio) | 方式 B: `POST /api/mcp` (Streamable HTTP + `auth.Via`) |
| --- | --- | --- |
| **コールドスタート / セッション初期化** (`n=10`) | min `12.21 ms` / 中央値 **`14.44 ms`** / p95 `30.75 ms` | min `1.31 ms` / 中央値 **`1.66 ms`** / p95 `2.59 ms`（起動済サーバー） |
| **ウォーム読取 (`context_list_projects`, `n=50`)** | min `561 µs` / 中央値 **`653 µs`** / p95 `1.01 ms` | min `656 µs` / 中央値 **`828 µs`** / p95 `1.39 ms` |
| **ウォーム書込 (`context_upsert_document`, `n=50`)** | min `2.91 ms` / 中央値 **`3.18 ms`** / p95 `4.94 ms` | min `3.05 ms` / 中央値 **`3.37 ms`** / p95 `4.15 ms` |
| **PAT 失効 / 無効** | 起動時 exit 1 (stdout 0 bytes)、セッション中失効は次呼出で即拒否 | `auth.Via` が HTTP `401` で即拒否 |
| **PAT スコープ不足 / プロジェクト権限剥奪** | 即拒否（`isError: true`、同一ポリシー） | 即拒否（`isError: true`、同一ポリシー） |

- **確定した MCP 起動方式（推奨案）**:
  - **ローカル単独・CLI エージェント既定**: **方式 A（`./app mcp --token-env CONTEXT_ATLAS_TOKEN` stdio）**。コールドスタート `14.44 ms`・ウォーム読取 `0.65 ms` でポート管理不要。
  - **チーム共有・リモート・Web サーバー併用時（`Follow AI` リアルタイムハイライト含む）**: **方式 B（`POST /api/mcp` Streamable HTTP、`StreamableHTTPOptions{Stateless: true}`）**。stdio とのウォームレイテンシ差は `+0.18 ms` 程度で、SQLite マルチプロセス書込競合を避けつつ Web サーバーのインプロセス SSE/イベントブローカーと直結できる（stdio プロセスから `context_focus_highlight` を即時配信する場合は Redis / Reverb / DB 経由のプロセス間ブローカーが必要）。
- **Phase 1–3 (#6) へ引き継ぐ必須実装規約**:
  1. `LOG_CHANNEL=stdout` 時に `go.laravel.com` の `slog` が `os.Stdout` を汚染して JSON-RPC を壊すことを再現確認済み。`main.go` で `mcp` サブコマンド起動時に `laravel.Run()` より前で `fd 1` を複製して `IOTransport` へ渡し、`fd 1 → fd 2` へリダイレクトする（併せて `c.Input` / `c.Stdout()` は使わない）。
  2. `commands.MCP` は `LongRunning() bool { return true }` を実装し、さらに `server.AddReceivingMiddleware` で `tools/call` ごとに **`authguard.ResolveToken` を共有して PAT の失効・期限・対象ユーザーの `suspended_at`・現在ロールを再読込検証**する。
  3. Streamable HTTP は `go-sdk` の stateful モードが初回 `initialize` の `context.Context` を固定してしまうため **`Stateless: true` を必須**とする。`auth.Via` は `r.Context()` を書き換えられないため、`laravel.OnceFor` で解決をメモ化した `authguard.APIToken` と直後の `authguard.AttachPAT{}` ミドルウェアを必ず組で適用する。また `/api/mcp` に Cookie のみ送信して `401` となること、`/api/*` の CORS が過剰開放でないことを feature テストで固定検証する。

#### 論点 3: 3 ペイン可変レイアウト・ER キャンバス・HTML サンドボックス 3 点攻撃実測
- **検証結果**: `npm run types:check` / `npm run check` / `go vet ./...` / `go test -race ./...` (新規 6 件) / 実 Chromium Playwright E2E **27/27 PASS**（連続 3 回）。
- **レイアウト・Inertia 共存実測**:
  - Pointer Events ドラッグ・最小/最大クランプ・ダブルクリックリセット・キーボード操作・`localStorage` (`cm-atlas-layout-v1`) リロード復元・幅 `1000px` (`<= 1040px`) 退避と `1440px` 復帰がすべて正常動作。
  - Inertia Persistent Layout（`Page.layout`）と `Link` 遷移・`router.reload({ only: [...] })` 部分リロードでペイン幅と ER ズーム/パンが維持され、フルリロード 0 回を確認。
  - `format: html` 選択時の右ペイン自動非表示は、ER キャンバス状態を維持するため条件アンマウントではなく `hidden` 属性で収納し、`markdown` 復帰時に `rightCollapsed` を壊さず復元。
- **HTML サンドボックス攻撃耐性・レイテンシ比較（管理者ログイン中、`n=25` × 2 回実測）**:

| 検証項目 | 方式 A: `srcDoc` + meta CSP | 方式 B: 専用ルート + HTTP CSP ヘッダ | 対照（`allow-same-origin`・CSP なし） |
| --- | :---: | :---: | :---: |
| `document.cookie` 読取 | 遮断 (`SecurityError`) | 遮断 (`SecurityError`) | 読取成功 (`XSRF-TOKEN`) |
| 親 `window.parent.document` 操作 | 遮断 | 遮断 | 書換成功 |
| `localStorage` 読取 | 遮断 | 遮断 | 読取成功 |
| `PATCH /admin/settings` (`credentials: include`) | 遮断 (`connect-src`, 送信 0) | 遮断 (`connect-src`, 送信 0) | 変更成功 (`open_signup`) |
| `/probe-external`・外部ポートへの `fetch`/`<img>` | 遮断（0 ヒット） | 遮断（0 ヒット） | 到達 |
| 直接タブで開いたときの隔離 | —（URL なし） | **遮断**（`window.origin === "null"`） | 脆弱 |
| ペイン切替〜iframe スクリプト実行（中央値 / p95） | `129–138 ms` / `178–190 ms` | `131–133 ms` / `143–155 ms` | — |
| iframe `load` 時間（中央値） | `35–38 ms` | `49–52 ms` | — |
| Inertia 遷移込み文書切替（中央値 / p95） | `148–157 ms` / `173–227 ms` | `160–166 ms` / `201–215 ms` | — |

- **確定した HTML 配信方式（推奨案）**:
  - **標準方式：方式 B（専用ルート `GET /projects/{project}/docs/{doc}/raw-html` + HTTP CSP ヘッダ）**。文書本体の文字列加工に依存せず HTTP ヘッダで強制でき、直接 URL を開いた場合も保護され、Inertia props を肥大化させず文書単位認可と整合する（体感速度も `srcDoc` と同等）。ヘッダには `form-action 'none'; base-uri 'none'; frame-ancestors 'self'` も併記する。
  - **補助方式：方式 A（`srcDoc` + 先頭 meta CSP）**は未保存編集中のライブプレビュー用途のみに限定する。
  - **実測＋クロスモデルレビューで確定した追加防御（必須）**:
    1. `sandbox` 単体ではネットワーク通信を遮断できないため CSP 必須。`sandbox` 属性値は厳密に `"allow-scripts"` のみとし、自動テストで固定検証する。
    2. `iframe` 内の `location.href` 遷移による外部持ち出しを防ぐため、**`m.Web` 共通ミドルウェアで全 Web HTML レスポンスに `Content-Security-Policy: frame-src 'self' about:` を付与**する（Inertia 遷移では初回ページの CSP が維持されるため、ワークスペース画面単独ではなく全ページ必須。Phase 1/2 の E2E で他画面からの遷移後遮断も検証する）。
    3. 状態を変更する `GET` ルートを作らない不変条件を徹底し、親ページに iframe からの `postMessage` を信用する処理は置かない。

#### 論点 4: 純粋 Go `internal/atlas` への実コーパス 8 ファイル投入検証
- **検証結果**: `go test -race -v ./internal/atlas/...` 5/5 PASS、`go list -f '{{.Imports}}' ./internal/atlas` は標準ライブラリ 9 個（`cmp`, `encoding/json`, `fmt`, `math`, `regexp`, `slices`, `strconv`, `strings`, `time`）のみで外部・FW・IO・OS 依存 **0 件**（`go/parser` AST テスト通過）。
- **実コーパス（`yurina8787/context-manager` `docs/context/*.md` 8 ファイル）実測値**:
  - `layers.data`: **4 エンティティ**（`AtlasGraph`, `ContextDocument`, `EntityDefinition`, `DocumentFile`）、レイヤー内辺 7 本、キャンバス `1068x648`、重なり 0 件。
  - `layers.system`: **1 エンティティ**（`McpTool`）、レイヤー内辺 0 本、キャンバス `680x400`。
  - クロスレイヤー辺: **2 本**（`McpTool -> AtlasGraph` (`queries`, `1:1`), `McpTool -> ContextDocument` (`manages`, `1:N`)）、いずれも `CrossLayer: true`, `Broken: false`。
  - 診断件数: `invalid_filename: 0`, `invalid_document: 0`, `broken_relation: 0`, `broken_wiki_link: 0`, `orphan_document: 0`（警告 0 件）。
  - 決定論・分離保証: 入力 20 順列（逆順＋ランダム 19 通り）で JSON バイト完全一致。`McpTool` 削除および合成 `service`/`stream` 5 件＋クロスレイヤー辺追加のいずれでも `layers.data` の座標・キャンバス寸法は **バイト単位で完全不変**。
  - 性能ベンチマーク (`BenchmarkBuildAtlasRealCorpus-8`): **`0.30–0.47 ms/op`**（約 `128 KB/op`、`~588 allocs/op`）。
- **Phase 1–2 (#4) へ引き継ぐ実コーパスエッジケース**:
  1. インラインコード内のプレースホルダ（`` `[[...]]` ``, `` `[[target]]` ``, `` `[[doc-id]]` ``）を誤検知しないよう、フェンスコードブロックとインラインコードスパンを除外して Wiki リンク抽出する。
  2. `er` ブロック内の JSON 文字列にリテラル `` ```er `` が含まれる（`atlas-graph-spec.md`）ため、閉じフェンス判定は独立行 `^\s{0,3}`{N,}\s*$` を厳格に要求する。
  3. `er` ペイロードは配列 `[...]` と単一オブジェクト `{...}`（`cli-and-mcp-reference.md`）の両形式をサポートする。
  4. FK `references` と明示 `relations` の重複排除＋未宣言 FK（`DocumentFile.doc_id -> ContextDocument.id`）の補完を行う。
  5. `layers.data` は相互循環を含む（入次数 0 ノードが存在しない）ため、レイアウト順位計算は循環安全なアルゴリズムを採用する。
  6. 既存コーパス互換として `format` 省略時は `markdown`、ステータスは `deprecated` も受理する。

#### 補足実測: リモート Linux（PostgreSQL 14.25 + Clean-room Docker Playwright/CDP）パリティ検証
Devin リモート環境（Ubuntu 22.04 / Go 1.27.5 / PostgreSQL 14.25 / Node 24.22.3 / Playwright 1.65.2 / Chromium 159.0.8154.6）でローカル環境に無い PostgreSQL 実機パリティとクリーン Docker コンテナ上のヘッドレス CDP WebAuthn 再現性を実測し、全項目 PASS を確認しました。

- **SQLite / PostgreSQL 14.25 パリティ検証**:
  - ベースライン（PostgreSQL `RefreshDatabase`）: `DATABASE_URL=postgres://postgres@127.0.0.1/laravel go test -race ./...` → **PASS** (`1.342s`)
  - 16 goroutine 招待同時消費レース（`UPDATE invitations SET used_at = ?, used_by_user_id = ? WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?`）:
    - SQLite (file-backed WAL): **PASS** (`0.10s`, winner = 1, `SQLITE_BUSY` 0 件)
    - PostgreSQL 14.25: **PASS** (`0.21s`, winner = 1, deadlock / dialect / timestamp エラー 0 件)
  - `app_settings` (text)、`passkeys` (`[]byte` credential ID, `sign_count` default `0`)、およびトランザクション内 DDL マイグレーションが両 dialect で正常往復。
  - **Phase 1 向け DB 移植性規約**:
    1. `?` プレースホルダーは必ず Laravel の `db.Exec` / `db.Select` 経由で使用する（PG で `$1, $2` へ自動変換。生 `database/sql` へ降りない）。
    2. 時刻比較は必ず `time.Time` をバインドする（ドライバが UTC + マイクロ秒精度を統一するため文字列比較・ローカル時刻を使わない）。
    3. 複数コネクション競合テストは `laraveltest.RefreshDatabase`（単一テストトランザクション維持）や `sqlite::memory:` ではなく、`db.Open` で独立した一時 DB（SQLite ファイル / PG 一時 DB）を開いて検証する。
- **Clean-room Docker ヘッドレス Playwright + CDP WebAuthn 検証**:
  - `node:24-bookworm-slim`（`DISPLAY` 未設定・Xvfb なし・`launchArgs: []`・`--no-sandbox` 不要）で `npm ci && npx playwright install --with-deps chromium` → `WebAuthn.enable` / `addVirtualAuthenticator`（`ctap2`/`internal`）による登録・認証 assertion が **PASS**。
  - **CI 構築規約**: Playwright は `devDependencies` にバージョン固定し、`chromium.launch({ headless: true })` で実行する。テスト URL は必ず `http://localhost:<port>` を使用する（`http://127.0.0.1:<port>` は WebAuthn で `SecurityError: This is an invalid domain` になることを実測確認）。

---

## 9. 段階的ロードマップ（Walking Skeleton → 本実装）

### Phase 0: 方針確定 & プロトタイプ実測（4 検証）
- プロダクト判断の確定、上記 4 プロトタイプの検証結果と推奨案の確定。
- ゲート: 4 プロトタイプすべての実測テスト通過。

### Phase 1: Walking Skeleton（端から端まで動く最小骨格）
1. DB マイグレーション（`users`, `passkeys`, `invitations`, `app_settings`, `projects`, `project_members`, `documents`, `personal_access_tokens`, `audit_logs`）と `sqlite`/`postgres` 両対応確認。
2. 初回管理者ブートストラップ → 招待発行 → パスキー登録＆ログイン → 管理画面で登録モード切替（招待制 ⇄ 自由登録）。
3. `internal/atlas`（Markdown + ER 2 レイヤー分離）と最小 3 ペイン React UI（ドキュメント＋DB ER＋システム ER 切替）。
4. `./app mcp` による PAT 認証付き `context_get_atlas` / `context_list_documents`。
- **完了ゲート**: `go test -race ./...` + `npm run types:check` + `npm run check` + Playwright CDP 仮想認証器 E2E 通過。

### Phase 2: セキュリティ・運用完全化
- 複数パスキー管理（最後の 1 個削除禁止）、管理者によるパスキー復旧フロー、最後の管理者保護、監査ログ画面、レート制限。
- HTML サンドボックス表示＋右パネル自動非表示＋悪意ある HTML 3 点攻撃 E2E テスト。
- **完了ゲート**: 全経路認可マトリクステスト 100% 通過＋セキュリティ攻撃テスト通過。

### Phase 3: 人間向け全体像体験の完成（Issue #2〜#6 全回収）
- 3 ペインドラッグリサイズ・折りたたみ・`localStorage` 復元・`1040px` 以下レスポンシブ退避。
- 人間向け左索引グループ刷新、編集モーダル（ユースケース図・シーケンス図・状態遷移図・パターン表・DB テーブル定義テンプレート）、Mermaid 図表フォーカス、改訂 `SKILL.md`。
- **AI リアルタイムハイライト（MCP `context_focus_highlight` → SSE/Reverb → ブラウザ追従・ノード強調・吹き出し案内）** の本実装と `Follow AI` トグル。
- Git 同期 / FS 監視 / リアルタイム更新（Reverb or SSE）＋ `context_render_t3_view`。
- **完了ゲート**: 全 CI 自動ゲート（`golangci-lint` + `depguard` + AST Arch Test + `go test -race` + 契約テスト + Playwright E2E）グリーン。

### Phase 4: Issue / PR 連携 Kanban ボード（コア安定後の拡張フェーズ）
- `tasks` テーブル（`project_id`, `status: backlog|todo|in_progress|review|done`, `source: manual|github_issue|github_pr`, `external_number`, `external_url`, `linked_doc_id`, `linked_node`, `assignee_id`）と GitHub Issue/PR 同期ジョブを追加。
- Kanban カードから関連する設計図（Statechart / ER / HTML モック）や AI ハイライトへ 1 クリックジャンプできる統合体験を提供（Phase 1〜3 の間はデータモデルと画面拡張枠のみ整合させ、コア実装の複雑化を防ぐ）。

---

## 10. 確定済みプロダクト決定事項（2026-12-10 合意済）

以下 7 項目を本設計の確定仕様として固定しました：

| # | 決定項目 | 確定仕様 |
| --- | --- | --- |
| 1 | **技術スタック** | **Laravel for Go (`go.laravel.com v0.3.0`) + Inertia v3 + React 19 + TypeScript + Tailwind v4**（Go シングルバイナリ・モジュラーモノリス構成） |
| 2 | **開発用 MCP** | 公式同梱ドキュメント（`go.laravel.com@v0.3.0/docs/`）＋ `.agents/skills/*` を使用（サードパーティ Laravel MCP 不使用）。完成後に本アプリの `./app mcp` を T3 Code へ登録 |
| 3 | **データの正本** | **Laravel DB（SQLite / PostgreSQL 両対応）を正本**とし、Git リポジトリへの同期・エクスポートに対応 |
| 4 | **ロール & 自由登録 ON 時** | システム権限 `Admin / Member`、プロジェクト権限 `Owner / Editor / Viewer`。デフォルト招待制固定、自由登録 ON 時の新規登録ユーザーは **管理者承認待ち（`pending`）**（承認までアプリ本体・API・MCP すべて不可） |
| 5 | **パスキー紛失時復旧** | **複数パスキー登録（最後の 1 個削除禁止）＋ 管理者による時限・使い切り再登録リンク発行**（＋単独 Admin 用の CLI 復旧コマンド `laravel admin:recover`）。静的リカバリーコードは発行しない |
| 6 | **初回管理者ブートストラップ** | **CLI コマンド（`laravel admin:bootstrap --email ...`）** で時限・使い切りの初回管理者招待リンクを発行 |
| 7 | **コンテンツ体験 & HTML 隔離** | **「AI が課題に応じて提供するビジュアル理解成果物」を主役**とする（ユースケース図・Statechart／状態遷移図・シーケンス図等の **Mermaid 図表**、**分離 ER（data / system）**、**自己完結インタラクティブ HTML**）。実コード解析はツールに抱えず AI エージェント＋MCP に委ねる。HTML は DB `format: html`・Git 同期時はフロントマター統一形式とし、サンドボックス内は **外部 URL 完全禁止（`default-src 'none'` ベースの完全オフライン自己完結 HTML）** |

### ビジュアル主役 UI の具体反映（決定 #7 に基づく中央ステージ設計）
- 中央ステージは「テキストを読む場所」ではなく **ビジュアル理解のメインキャンバス** として設計：
  1. **ビジュアル / ドキュメント表示（既定）**: Mermaid（ユースケース・Statechart・シーケンス等）を本文内でも大きく描画しつつ、図表ごとの **1 クリック全画面フォーカス／パン・ズーム** を標準提供。`format: html` 文書は右ペインを自動収納し、中央全体で自己完結インタラクティブ HTML（画面モック・状態シミュレータ・解説ボード等）を表示。
  2. **図表ギャラリー（Diagram Focus）**: 選択文書やプロジェクト内の全 Mermaid 図表（UseCase / Statechart / Sequence / Flow）を一覧・切り替えて即座に全体像を俯瞰。
  3. **DB テーブル ER（`layers.data`）**: `table` / `view` のみの独立決定論的キャンバス。
  4. **システム構成（`layers.system`）**: `service` / `stream` のみの独立決定論的キャンバス（クロスレイヤー参照はリンク切れ扱いせず関連リンクとして明示）。
- AI 向け `SKILL.md` と MCP ツール説明文も「テキスト長文を書くのではなく、まずユースケース図・Statechart・シーケンス図・インタラクティブ HTML モックで“今どうなっているか”を可視化する」ガイドへ刷新する。

### 画面見本レビューで確定した追加仕様（v2 反映済）
1. **固定ビューポート＆内部スクロール**: 管理画面（プロジェクト一覧・メンバー一覧・招待一覧・監査ログ）およびワークスペース各ペインは固定ビューポート内で **sticky ヘッダ付き内部スクロール** とし、メンバーや監査ログが増えてもページ全体の高さが伸びない構造にする。
2. **プロジェクトごとのベースカラー（`projects.accent_color`）**: 管理画面のプロジェクト作成・一覧からプロジェクト単位のベースカラー（プリセット＋任意 HEX）を設定可能にし、ワークスペース上端ライン・ブランドマーク・選択ハイライト・図表アクセントに即時反映して誤プロジェクト操作を防ぐ。
3. **管理画面のプロジェクト管理タブ**: プロジェクト一覧・新規作成・ベースカラー変更・メンバー割当・Git 同期設定・アーカイブを 1 画面で完結管理する（ナビバーのプロジェクト切替はダーク／ライト両モードで確実に読めるカスタムポップオーバー＋カラードット付き）。
4. **メールサーバー不要（Mail-less）の 1 クリック共有**: SMTP / Resend 未設定でも完結運用できるよう、招待リンク・パスキー時限復旧リンク発行時に **1 回限りの平文 URL 表示＋「URL をコピー」「案内文ごとコピー」** を標準提供する（DB は従来通り SHA-256 ハッシュのみ保存、再共有時は旧トークン失効→再発行）。
5. **ユーザーコメント機能（`document_comments` テーブル）**: ドキュメント全体または図表ノード（`anchor_node`）に紐づくコメントを右インスペクタの `コメント` タブで閲覧・投稿・解決（Resolve）できる。権限は **`Viewer` 以上が投稿＆自分のコメント編集/削除可、`Editor` / `Owner` / `Admin` が解決・モデレーション可**とし、`policies/comment.go` で統一認可する。
6. **メールサーバーなしの招待なりすまし防止設計**: 初期パスワードや必須メールサーバーは導入せず、① 256-bit 使い切り URL（先回り使用時は本人アクセス時に `410/409` で即時検知＋監査ログ通知）、② 招待発行時の任意オプション「**招待受諾後も管理者承認（Pending）を必須にする**」または「**別経路で伝える確認コード（6 桁）を付与**」により、メール未設定環境でもなりすましを確実に防ぐ。
7. **AI リアルタイムハイライト機能（MCP `context_focus_highlight`）**: AI が作業・説明中に MCP ツール `context_focus_highlight(project, docId, view, targets[], message, ttlSeconds)` を呼ぶと、`policies.ViewProject` 検証後に SSE / Reverb でブラウザへ即時配信。ワークスペース側はヘッダーの **`AI追従 (Follow AI)` トグル** が ON なら対象ドキュメント／図表タブへ自動切替し、該当ノード（Statechart 状態・ER テーブル/カラム・見出し）を明確な強調枠＋案内吹き出しでフォーカス表示する（OFF 時は「AI がここを指しています → 移動」の非侵入バナーを表示）。
8. **事実ベース・ドキュメントの厳格な不変条件（私的コメント分離・根拠必須・作成者＆時刻強制）**:
   - **3 系統の完全テーブル分離**:
     - `documents`: **事実・合意済みの正本のみ**。MCP `context_upsert_document` および Web 作成時に **`evidence`（事実根拠：ファイルパス／コミット／Issue・PR／決定記録など 1 件以上）をサーバー側バリデーションで必須化**し、根拠ゼロや私的メモ相当（`note` 等の非事実カテゴリ）を `422` で拒否する。
     - `document_comments`: 人間の私的メモ・感想・質問・レビュー議論専用（Web のコメント入力欄が唯一の所有者。AI は MCP で私的コメントをドキュメント化できない）。
     - `ephemeral_simulations`: **一時シミュレーション／仮案の隔離テーブル**。AI が検討案・仮図表・仮 HTML モックを提示する際は MCP `context_present_simulation` でここへ一時保存（TTL 24h 自動失効、正式一覧・ER グラフ・Git 同期を汚さない）。人間がその案で意思決定したときのみ、権限付き **`PromoteSimulation` アクション**（`POST /projects/{project}/simulations/{sim}/promote`、決定根拠 `evidence` 入力必須）で正式な `documents` レコードへ昇格し、監査ログに記録する。
   - **作成者名・時刻のサーバー強制刻印（偽装不可）**:
     - `documents`, `ephemeral_simulations`, `document_comments` すべてで `created_by_user_id`, `created_by_name`, `updated_by_user_id`, `updated_by_name`, `created_at`, `updated_at` を **`NOT NULL`** とし、セッションまたは PAT の認証ユーザー＋`date.Now(ctx)` からサーバー側で強制設定する（MCP 経由時は `"{User.Name} (via {PAT.Name})"` 形式で責任者と AI 経路を必ず記録し、Git エクスポートのフロントマターおよび UI にも常時表示する）。
