---
name: formal-verify-passkey-auth
description: "Context Atlas の WebAuthn パスキー認証・追加・削除・リカバリー・アカウント停止の並行プロトコルを TLA+ (TLC) で形式検証する。actions/passkeys.go, actions/recovery.go, actions/challenges.go, actions/admin_users.go や関連ハンドラを変更するとき、または認証・リカバリー周りの競合（TOCTOU）やロックアウト防止を検証するときに使う。"
---

# Context Atlas パスキー認証・リカバリー並行プロトコルの形式検証

このスキルは、Context Atlas の WebAuthn パスキー認証（ログイン・追加・削除・リカバリー）と管理者によるアカウント停止が並行実行されたときのすべての割り込み順序（インターリービング）を、TLA+ モデルチェッカー（TLC）で網羅検査するためのものです。

## カバー範囲と同期コミット

- **最終同期コミット**: `ca4a2a6473871f38acdb95a4294ec4e781e3d569`
- **モデル**: [`spec/PasskeyAuthLifecycle.tla`](./spec/PasskeyAuthLifecycle.tla) / [`spec/PasskeyAuthLifecycle.cfg`](./spec/PasskeyAuthLifecycle.cfg)

### 変更検知コマンド

まず自分の変更（または同期コミット以降の履歴）が検証対象ファイルに触れているか確認します：

```bash
git diff --stat ca4a2a6473871f38acdb95a4294ec4e781e3d569 -- \
  actions/passkeys.go \
  actions/recovery.go \
  actions/challenges.go \
  actions/admin_users.go \
  handlers/passkeylogins/passkeylogins.go \
  handlers/passkeyrecoveries/passkeyrecoveries.go \
  handlers/passkeys/passkeys.go
```

差分が出た場合、コードの変更点がモデルに正確に反映されているかを必ず突き合わせてから検証を実行してください。

### 対象ファイル・関数とモデルの対応

| コード（ファイル・関数） | 実コードの原子性・トランザクション境界 | 対応する TLA+ アクション |
| --- | --- | --- |
| `actions/passkeys.go`: `FinishLogin` (L69–115), `actions/challenges.go`: `consumeChallenge` (L65–89) | トランザクション外でチャレンジ消費・active ユーザー/パスキー読込・署名検証・`storedSignCount` 比較 | `LoginValidateSync(w)`, `LoginValidateCounter(w)` |
| `actions/passkeys.go`: `FinishLogin` (L117–131), `recordPasskeyUse` (L154–177), `handlers/passkeylogins/passkeylogins.go`: `Store` (L25–29) | `db.Transaction` 内で `passkeys` 更新。`stored==0 && received==0` は `RowsAffected()` 未検査、`received>0` は `sign_count < ?` 条件付き更新。いずれも `users.status` 未再確認 | `LoginCommit(w)` |
| `actions/passkeys.go`: `DeletePasskey` (L259–278), `handlers/passkeys/passkeys.go`: `Destroy` (L78–91) | 1 トランザクション内で `LockForUpdate()` して `len(ids) <= 1` を拒否し削除 | `DeletePasskey(pk)` |
| `handlers/passkeys/passkeys.go`: `Store` (L33–48), `actions/passkeys.go`: `FinishAddPasskey` (L205–234) | セッション認証通過後、トランザクション外でチャレンジ消費・`CreateCredential` | `AddPasskeyVerify` |
| `actions/passkeys.go`: `FinishAddPasskey` (L236–243) | `db.TransactionValue` 内で `storePasskey` 実行（`users.status` / `users.password` 未再確認） | `AddPasskeyCommit` |
| `actions/recovery.go`: `IssueRecovery` (L34–70) | 1 トランザクション内で既存未使用トークン失効＋新規発行 | `IssueRecovery` |
| `actions/recovery.go`: `FinishRecovery` (L139–170) | トランザクション外でチャレンジ消費・active ユーザー確認・`CreateCredential` | `RecoveryVerify(r)` |
| `actions/recovery.go`: `FinishRecovery` (L172–207), `handlers/passkeyrecoveries/passkeyrecoveries.go`: `Store` (L38–42) | 1 トランザクション内で `used_at IS NULL AND revoked_at IS NULL` 条件付き更新、`users.password` ローテート、全旧パスキー削除＋新パスキー登録（`users.status` 未再確認） | `RecoveryCommit(r)` |
| `actions/admin_users.go`: `UpdateUser` (L32–101) | 1 トランザクション内で `users` 行を `LockForUpdate()` して `suspended` に更新 | `AdminSuspendUser` |

## 検証する不変条件（約束と被害）

| 不変条件 | コードが守るべき約束 | 破れたときの被害 | 同期コミット時点の状態 |
| --- | --- | --- | --- |
| `NoZeroPasskeyActiveUser` | アクティブユーザーの登録済みパスキーは決して 0 個にならない。 | パスワードレス認証のため、管理者リカバリーなしにアカウントから完全に締め出される。 | **PASS**（15,154 状態を網羅確認） |
| `SingleUseRecoveryToken` | 1 本のリカバリーリンクで `FinishRecovery` が 2 回以上成功することはない。 | 同じリカバリーリンクの並行悪用で、後から別の端末がパスキーを再乗っ取りできる。 | **PASS**（15,154 状態を網羅確認） |
| `CounterLoginExclusive` | カウンター付きパスキーの同一 `sign_count` に対する並行ログインは高々 1 件しか成功しない。 | クローンされた認証器やリプレイアサーションが同時に通り、クローン検知（`ErrCloneDetected`）をすり抜ける。 | **PASS**（15,154 状態を網羅確認） |
| `NoLoginWithDeletedPasskey` | 削除済みまたはリカバリー置換済みのパスキーで進行中だったログインは成功してはならない。 | 紛失した同期パスキー（`sign_count=0`）を削除した直後に、旧端末の進行中ログインが通って有効セッションが確立される。 | **FAIL（実コードの既存 Finding）** |
| `NoZombiePasskeyAfterRecovery` | リカバリー完了後に、リカバリー前の旧セッションで開始したパスキー追加が完了してはならない。 | 侵害対応でリカバリーし旧セッション・旧パスキーを全無効化したはずなのに、攻撃者の新パスキーが残留し再侵入される。 | **FAIL（実コードの既存 Finding）** |
| `NoCompletionWhileSuspended` | 管理者がアカウントを停止した後に、停止前に開始したログイン・リカバリー・パスキー追加が完了してはならない。 | インシデント対応でアカウントを即時停止しても、直前に開始した処理が完走してパスキー書換やログイン成功が通る。 | **FAIL（実コードの既存 Finding）** |

## 検証の実行方法

1 コマンドで全 6 不変条件を個別検証し、PASS/FAIL と最短反例を一覧表示します（`tla2tools.jar v1.8.0` を SHA-256 検証付きで `~/.cache/tla2tools/v1.8.0/` にキャッシュし、通常 1〜2 秒で完了します）：

```bash
./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh
```

特定の不変条件だけを確認する場合や、全条件一括モードで実行する場合：

```bash
./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh --only NoZeroPasskeyActiveUser
./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh --combined
```

### 結果の読み方と `/statechart`

TLC のすべての実行結果は、pstack の `/statechart` スキルを使って読み解いてください。

- 不変条件が破れたとき、`/statechart` は TLC が見つけた最短の反例経路を平易な言葉で提示します。
- 検証が通ったとき、`/statechart` は状態間をシステムがどう遷移するかを図示します。

（`/statechart` の実行方法やオプションはバージョン・環境によって変わるため、このスキルにはコピーしていません。実行時は `/statechart` スキルを参照してください。）

## 同期コミット時点の既存 Findings（実コードの競合）

以下の 3 件はモデル誤差ではなく、同期コミット `ca4a2a6473871f38acdb95a4294ec4e781e3d569` の実コードに存在する TOCTOU 競合です。プロダクトコードを修正するまで不変条件を弱めてはいけません。

1. **`NoLoginWithDeletedPasskey` 違反（最短 4 ステップ）**:
   1. ユーザーは同期パスキー `pk_sync`（`sign_count = 0`）とハードウェアパスキー `pk_cnt` を持つ。
   2. `FinishLogin`（`L1`）がトランザクション外で `pk_sync` の署名検証を通過する（`actions/passkeys.go:74-115`）。
   3. ユーザーが `DeletePasskey("pk_sync")` を実行し、DB から `pk_sync` を削除する（`actions/passkeys.go:259-278`）。
   4. `FinishLogin`（`L1`）が `recordPasskeyUse` に入り、`stored == 0 && received == 0` 分岐（`actions/passkeys.go:156-160`）が `RowsAffected()` を確認しないまま `nil` を返し、`passkeylogins.Store` がセッションを発行する。
2. **`NoZombiePasskeyAfterRecovery` 違反（最短 6 ステップ）**:
   1. 旧セッション（`passwordEpoch = 0`）で `FinishAddPasskey` が認証・チャレンジ消費・`CreateCredential` を通過する（`actions/passkeys.go:205-234`）。
   2. 管理者が `IssueRecovery` を実行し、本人が `FinishRecovery` の検証・トランザクションを完了して全旧パスキーを `pk_recov` に置換し、`users.password` をローテートする（`actions/recovery.go:172-207`）。
   3. 旧セッションの `FinishAddPasskey` が `db.TransactionValue`（`actions/passkeys.go:236-243`）に入り、`users.password` やセッション有効性を再確認せず `storePasskey` で `pk_added` を挿入してしまい、リカバリー後に旧セッション由来のパスキーが残留する。
3. **`NoCompletionWhileSuspended` 違反（最短 4 ステップ）**:
   1. `FinishLogin`（`L1`）がトランザクション外で `status = 'active' AND suspended_at IS NULL` を確認し署名検証を通過する（`actions/passkeys.go:81-115`）。
   2. 管理者が `UpdateUser` で対象ユーザーを `suspended` に停止する（`actions/admin_users.go:43-100`）。
   3. `FinishLogin`（`L1`）が `recordPasskeyUse` を実行する（`users` テーブルを再確認しないため成功）し、`passkey.login` を記録して `auth.Login` を完了する（同様に `FinishRecovery` L172-207・`FinishAddPasskey` L236-243 もトランザクション内で `users.status / suspended_at` をロック再確認していない）。

## 本物のバグとモデリング誤差の見分け方

1. **反例の各ステップを実コードの行に突き合わせる**: 反例の遷移（例: `LoginValidateSync` → `DeletePasskey` → `LoginCommit`）が、実コードのトランザクション境界で実際に起こり得るか確認する。
2. **DB 制約・行ロック・再確認が実コードに追加されているか確認する**: 実コード側に `LockForUpdate()` や `WHERE ...` の条件・`RowsAffected() == 1` チェックが新たに入ったにもかかわらずモデルが古いままなら **モデリング誤差**（モデルを更新する）。
3. **実コードに該当ガードが存在しない場合**: それは **本物のバグ（Finding）** である。不変条件を弱めたり、コードにない原子性をモデルに足したりして PASS させてはならない。

## 変更時のモデル更新と同期コミット更新ルール

対象コードを変更したときは次の手順を踏みます：

1. 実コードの変更に合わせて [`spec/PasskeyAuthLifecycle.tla`](./spec/PasskeyAuthLifecycle.tla) の対応アクションを 1 対 1 で更新する（トランザクション境界・条件付き `UPDATE`・`LockForUpdate()`・`RowsAffected()` の有無を忠実に反映する）。
2. `./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh` を実行し、結果を `/statechart` で確認する。
3. 新たにガードを実装して既存 Finding を修正した場合は、そのガードを外した壊れバリアントで不変条件が再び FAIL すること（Able to fail）も確認する。
4. **モデルが新コミットのコードを正確に記述していることを確認できた後にのみ**、このファイルの「最終同期コミット」と上記テーブルを新しいコミット SHA に更新する。

## スコープ・バウンド・前提と対象外

- **検証している範囲（バウンド）**:
  - 対象ユーザー 1 名（初期状態: `active`、同期パスキー `pk_sync` (`sign_count=0`) 1 個＋カウンター付きパスキー `pk_cnt` (`sign_count=1`) 1 個）
  - 並行ログイン要求 2 本（`LoginWorkers = {"L1", "L2"}`、`signCount` 上限 `2`）、パスキー追加要求 1 本、パスキー削除、リカバリー発行 1 本、並行リカバリー完了要求 2 本（`RecoveryWorkers = {"R1", "R2"}`）、管理者によるアカウント停止 1 回
- **前提**:
  - 単一トランザクション内の `LockForUpdate()` および単一 SQL 文の条件付き `UPDATE ... WHERE ...`＋`RowsAffected()` 検査は原子的に直列化される（PostgreSQL の行ロック／SQLite の書き込みトランザクション）。
  - WebAuthn の暗号署名検証・チャレンジの暗号学的ランダム性・`consumeChallenge` の単一消費は正しく動作する。
- **対象外（このモデルでは証明しないこと）**:
  - 次リクエスト時のセッションミドルウェア検証（`models.Users.Find` や `AuthPassword()` の一致チェック）。※ `NoLoginWithDeletedPasskey` で `DeletePasskey` 後に確立されたセッションは `users.password` が変わらないため次リクエストでもそのまま有効になり得る。
  - PostgreSQL と SQLite のロック粒度・分離レベル差異やデッドロック（例: `UpdateUser` 内のロック順序）。
  - 招待登録・オープン登録・レート制限・PAT/MCP 認可（別スコープ）。
