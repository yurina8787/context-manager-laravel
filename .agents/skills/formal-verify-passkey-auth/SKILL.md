---
name: formal-verify-passkey-auth
description: "Context Atlas の WebAuthn パスキー認証・追加・削除・リカバリー・アカウント停止の並行プロトコルを TLA+ (TLC) で形式検証する。actions/passkeys.go, actions/recovery.go, actions/challenges.go, actions/admin_users.go や関連ハンドラを変更するとき、または認証・リカバリー周りの競合（TOCTOU）やロックアウト防止を検証するときに使う。"
---

# Context Atlas パスキー認証・リカバリー並行プロトコルの形式検証

このスキルは、Context Atlas の WebAuthn パスキー認証（ログイン、追加、削除、リカバリー）と管理者によるアカウント停止が並行実行されたときのすべての割り込み順序を、TLA+ モデルチェッカー（TLC）で網羅検査するためのものです。

## カバー範囲と同期コミット

- **最終同期コミット**: `e4230963e2c784937e13fba3b035f0a2cabb27d1`
- **モデル**: [`spec/PasskeyAuthLifecycle.tla`](./spec/PasskeyAuthLifecycle.tla) / [`spec/PasskeyAuthLifecycle.cfg`](./spec/PasskeyAuthLifecycle.cfg)

### 変更検知コマンド

まず変更が検証対象ファイルに触れているか確認します。

```bash
git diff --stat e4230963e2c784937e13fba3b035f0a2cabb27d1 -- \
  actions/passkeys.go \
  actions/recovery.go \
  actions/challenges.go \
  actions/admin_users.go \
  handlers/passkeylogins/passkeylogins.go \
  handlers/passkeyrecoveries/passkeyrecoveries.go \
  handlers/passkeys/passkeys.go
```

差分が出た場合、コードの変更点がモデルに正確に反映されているかを突き合わせてから検証を実行してください。

### 対象ファイル・関数とモデルの対応

| コード（ファイル・関数） | 実コードの原子性・トランザクション境界 | 対応する TLA+ アクション |
| --- | --- | --- |
| `actions/passkeys.go`: `FinishLogin`, `actions/challenges.go`: `consumeChallenge` | トランザクション外でチャレンジ消費、active ユーザーおよびパスキー読込、署名検証、`storedSignCount` 比較 | `LoginValidateSync(w)`, `LoginValidateCounter(w)` |
| `actions/passkeys.go`: `FinishLogin`, `lockActiveUser`, `recordPasskeyUse`, `handlers/passkeylogins/passkeylogins.go`: `Store` | `db.Transaction` 先頭で `users` 行を `LockForUpdate()` して active かつ非停止を再確認。`stored==0 && received==0` は `RowsAffected()==1` 検査、`received>0` は `sign_count < ?` 条件付き更新と `RowsAffected()==1` 検査 | `LoginCommit(w)` |
| `actions/passkeys.go`: `DeletePasskey`, `lockActiveUser`, `handlers/passkeys/passkeys.go`: `Destroy` | 1 トランザクション先頭で `users` 行を `LockForUpdate()` して active、非停止、`current.AuthPassword() == user.AuthPassword()` を再確認し、続けて `passkeys` を `LockForUpdate()` して `len(ids) <= 1` を拒否し削除 | `DeletePasskey(pk)` |
| `handlers/passkeys/passkeys.go`: `Store`, `actions/passkeys.go`: `FinishAddPasskey` | セッション認証通過後、トランザクション外でチャレンジ消費と `CreateCredential` | `AddPasskeyVerify` |
| `actions/passkeys.go`: `FinishAddPasskey`, `lockActiveUser` | `db.TransactionValue` 先頭で `users` 行を `LockForUpdate()` し、active かつ非停止、かつ `current.AuthPassword() == user.AuthPassword()` を再確認してから `storePasskey` を実行 | `AddPasskeyCommit` |
| `actions/recovery.go`: `IssueRecovery` | 1 トランザクション内で既存未使用トークン失効と新規発行を実行 | `IssueRecovery` |
| `actions/recovery.go`: `FinishRecovery` | トランザクション外でチャレンジ消費、active ユーザー確認、`CreateCredential` | `RecoveryVerify(r)` |
| `actions/recovery.go`: `FinishRecovery`, `lockActiveUser`, `handlers/passkeyrecoveries/passkeyrecoveries.go`: `Store` | 1 トランザクション内で `users` 行を `LockForUpdate()` し、active かつ非停止を再確認、`used_at IS NULL AND revoked_at IS NULL` 条件付き更新、`users.password` ローテート、全旧パスキー削除と新パスキー登録を実行 | `RecoveryCommit(r)` |
| `actions/admin_users.go`: `UpdateUser` | 1 トランザクション内で `users` 行を `LockForUpdate()` して `suspended` に更新 | `AdminSuspendUser` |

## 検証する不変条件（約束と被害）

| 不変条件 | コードが守るべき約束 | 破れたときの被害 | 同期コミット時点の状態 |
| --- | --- | --- | --- |
| `NoZeroPasskeyActiveUser` | アクティブユーザーの登録済みパスキーは決して 0 個にならない。 | パスワードレス認証のため、管理者リカバリーなしにアカウントから完全に締め出される。 | **PASS**（14,776 状態を網羅確認） |
| `SingleUseRecoveryToken` | 1 本のリカバリーリンクで `FinishRecovery` が 2 回以上成功することはない。 | 同じリカバリーリンクの並行悪用で、後から別の端末がパスキーを再乗っ取りできる。 | **PASS**（14,776 状態を網羅確認） |
| `CounterLoginExclusive` | カウンター付きパスキーの同一 `sign_count` に対する並行ログインは高々 1 件しか成功しない。 | クローンされた認証器やリプレイアサーションが同時に通り、クローン検知（`ErrCloneDetected`）をすり抜ける。 | **PASS**（14,776 状態を網羅確認） |
| `NoLoginWithDeletedPasskey` | 削除済みまたはリカバリー置換済みのパスキーで進行中だったログインは成功してはならない。 | 紛失した同期パスキー（`sign_count=0`）を削除した直後に、旧端末の進行中ログインが通って有効セッションが確立される。 | **PASS**（14,776 状態を網羅確認、Issue #16 で修正済み） |
| `NoZombiePasskeyAfterRecovery` | リカバリー完了後に、リカバリー前の旧セッションで開始したパスキー追加が完了してはならない。 | 侵害対応でリカバリーし旧セッションと旧パスキーを全無効化したはずなのに、旧セッション由来の新パスキーが残留し再侵入される。 | **PASS**（14,776 状態を網羅確認、Issue #16 で修正済み） |
| `NoCompletionWhileSuspended` | 管理者がアカウントを停止した後に、停止前に開始したログイン、リカバリー、パスキー追加が完了してはならない。 | インシデント対応でアカウントを即時停止しても、直前に開始した処理が完走してパスキー書換やログイン成功が通る。 | **PASS**（14,776 状態を網羅確認、Issue #16 で修正済み） |

## 検証の実行方法

1 コマンドで全 6 不変条件を個別検証し、PASS と FAIL の一覧を表示します（`tla2tools.jar v1.8.0` を SHA-256 検証付きで `~/.cache/tla2tools/v1.8.0/` にキャッシュし、通常 1〜2 秒で完了します）。

```bash
./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh
```

特定の不変条件だけを確認する場合や、全条件一括モードで実行する場合のコマンドは次のとおりです。

```bash
./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh --only NoZeroPasskeyActiveUser
./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh --combined
```

### 結果の読み方と `/statechart`

TLC のすべての実行結果は、pstack の `/statechart` スキルを使って読み解いてください。

- 不変条件が破れたとき、`/statechart` は TLC が見つけた最短の反例経路を平易な言葉で提示します。
- 検証が通ったとき、`/statechart` は状態間をシステムがどう遷移するかを図示します。

（`/statechart` の実行方法やオプションはバージョン・環境によって変わるため、このスキルにはコピーしていません。実行時は `/statechart` スキルを参照してください。）

## 本物のバグとモデリング誤差の見分け方

1. 反例の各ステップを実コードの行に突き合わせ、トランザクション境界で実際に起こり得る遷移か確認する。
2. 実コード側に `LockForUpdate()` や条件付き `UPDATE`、`RowsAffected() == 1` チェックが追加されているのにモデルが古いままならモデリング誤差のためモデルを更新する。
3. 実コードに該当ガードが存在しない場合は本物のバグである。不変条件を弱めたり、コードにない原子性をモデルに足したりして PASS させてはならない。

## 変更時のモデル更新と同期コミット更新ルール

対象コードを変更したときは次の手順を踏みます。

1. 実コードの変更に合わせて [`spec/PasskeyAuthLifecycle.tla`](./spec/PasskeyAuthLifecycle.tla) の対応アクションを 1 対 1 で更新する（トランザクション境界、条件付き `UPDATE`、`LockForUpdate()`、`RowsAffected()` の有無を忠実に反映する）。
2. `./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh` を実行し、結果を `/statechart` で確認する。
3. 新たにガードを追加した場合は、そのガードを外した壊れバリアントで不変条件が FAIL すること（Able to fail）も確認する。
4. **モデルが新コミットのコードを正確に記述していることを確認できた後にのみ**、このファイルの「最終同期コミット」と上記テーブルを新しいコミット SHA に更新する。

## スコープ・バウンド・前提と対象外

- **検証している範囲（バウンド）**:
  - 対象ユーザー 1 名（初期状態: `active`、同期パスキー `pk_sync` (`sign_count=0`) 1 個とカウンター付きパスキー `pk_cnt` (`sign_count=1`) 1 個）
  - 並行ログイン要求 2 本（`LoginWorkers = {"L1", "L2"}`、`signCount` 上限 `2`）、パスキー追加要求 1 本、パスキー削除、リカバリー発行 1 本、並行リカバリー完了要求 2 本（`RecoveryWorkers = {"R1", "R2"}`）、管理者によるアカウント停止 1 回
- **前提**:
  - 単一トランザクション内の `LockForUpdate()` および単一 SQL 文の条件付き `UPDATE ... WHERE ...` と `RowsAffected()` 検査は原子的に直列化される（PostgreSQL の行ロック、SQLite の書き込みトランザクション）。
  - WebAuthn の暗号署名検証、チャレンジの暗号学的ランダム性、`consumeChallenge` の単一消費は正しく動作する。
- **対象外（このモデルでは証明しないこと）**:
  - 次リクエスト時のセッションミドルウェア検証（`models.Users.Find` や `AuthPassword()` の照合）。
  - PostgreSQL と SQLite のロック粒度・分離レベル差異やデッドロック。
  - 招待登録、オープン登録、レート制限、PAT・MCP 認可。
