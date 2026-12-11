------------------------- MODULE PasskeyAuthLifecycle -------------------------
(*
 * Context Atlas: WebAuthn パスキー認証・追加・削除・リカバリー・アカウント停止の並行モデル
 *
 * 対象コード（同期コミットは SKILL.md を参照）:
 *   - actions/passkeys.go      : FinishLogin, recordPasskeyUse, FinishAddPasskey, DeletePasskey
 *   - actions/recovery.go      : IssueRecovery, BeginRecovery, FinishRecovery
 *   - actions/admin_users.go   : UpdateUser (status = suspended)
 *   - actions/challenges.go    : consumeChallenge
 *   - handlers/passkeylogins/  : Store (auth.Login)
 *   - handlers/passkeyrecoveries/ : Store (auth.Login)
 *   - handlers/passkeys/       : Store, Destroy
 *
 * モデリング方針:
 *   - 実コードで 1 トランザクションまたは 1 原子的 SQL 文で実行される処理のみを 1 ステップとする。
 *   - トランザクション外の読み込み・検証と、後続トランザクションの書き込みは必ず別ステップに分離する。
 *   - コードに存在しないロックや再検証を勝手に補わない。
 *)
EXTENDS Integers, FiniteSets

CONSTANTS
    \* 各ガードを実コードに合わせて TRUE/FALSE で切り替えられるスイッチは持たず、
    \* モデル本体は常に実コードの正確な振る舞いのみを記述する。
    LoginWorkers,     \* 例: {"L1", "L2"} — 並行ログイン要求
    RecoveryWorkers   \* 例: {"R1", "R2"} — 並行リカバリー完了要求

Passkeys == {"pk_sync", "pk_cnt", "pk_added", "pk_recov"}

VARIABLES
    \* --- DB 永続状態 ---
    userStatus,         \* users.status + suspended_at: "active" | "suspended"
    passwordEpoch,      \* users.password のローテート世代: 0 (初期) | 1 (リカバリー後)
    passkeys,           \* DB passkeys テーブルに存在する credential 集合
    signCount,          \* pk_cnt の DB passkeys.sign_count (初期 1, 最大 2)
    recovToken,         \* passkey_recovery_tokens 状態: "none" | "issued" | "used" | "revoked"

    \* --- 進行中リクエストのローカル状態（トランザクション境界を跨ぐ中間状態） ---
    loginPc,            \* [LoginWorkers -> {"idle", "validated", "succeeded", "rejected"}]
    loginCred,          \* [LoginWorkers -> {"none", "pk_sync", "pk_cnt"}]
    loginStored,        \* [LoginWorkers -> 0..2]  FinishLogin L110 storedSignCount
    loginRecv,          \* [LoginWorkers -> 0..2]  FinishLogin L109 AuthenticatorData.Counter

    addPc,              \* "idle" | "verified" | "succeeded" | "rejected"
    addAuthEpoch,       \* FinishAddPasskey L206 認証時点で有効だった passwordEpoch

    recovPc,            \* [RecoveryWorkers -> {"idle", "verified", "succeeded", "rejected"}]
    recovHasToken,      \* [RecoveryWorkers -> BOOLEAN] BeginRecovery で発行済みトークンを掴んだか

    \* --- 不変条件観測用の履歴変数（実コードの状態には影響しない） ---
    recovCompletedCount,            \* 同一リカバリートークンで FinishRecovery が成功した回数
    counterLoginSuccessCount,       \* pk_cnt で signCount = 1 -> 2 に対して成功したログイン回数
    loginSucceededWithDeletedCred,  \* 削除/置換済みパスキーで FinishLogin が成功したか
    zombiePasskeyAddedAfterRecovery,\* リカバリー完了後に旧セッションの FinishAddPasskey が成功したか
    loginSucceededWhileSuspended,   \* 停止済みユーザーで FinishLogin が成功したか
    recoverySucceededWhileSuspended,\* 停止済みユーザーで FinishRecovery が成功したか
    addSucceededWhileSuspended      \* 停止済みユーザーで FinishAddPasskey が成功したか

vars == <<
    userStatus, passwordEpoch, passkeys, signCount, recovToken,
    loginPc, loginCred, loginStored, loginRecv,
    addPc, addAuthEpoch,
    recovPc, recovHasToken,
    recovCompletedCount, counterLoginSuccessCount,
    loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
    loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended
>>

TypeOK ==
    /\ userStatus \in {"active", "suspended"}
    /\ passwordEpoch \in 0..1
    /\ passkeys \subseteq Passkeys
    /\ signCount \in 1..2
    /\ recovToken \in {"none", "issued", "used", "revoked"}
    /\ loginPc \in [LoginWorkers -> {"idle", "validated", "succeeded", "rejected"}]
    /\ loginCred \in [LoginWorkers -> {"none", "pk_sync", "pk_cnt"}]
    /\ loginStored \in [LoginWorkers -> 0..2]
    /\ loginRecv \in [LoginWorkers -> 0..2]
    /\ addPc \in {"idle", "verified", "succeeded", "rejected"}
    /\ addAuthEpoch \in 0..1
    /\ recovPc \in [RecoveryWorkers -> {"idle", "verified", "succeeded", "rejected"}]
    /\ recovHasToken \in [RecoveryWorkers -> BOOLEAN]
    /\ recovCompletedCount \in 0..2
    /\ counterLoginSuccessCount \in 0..2
    /\ loginSucceededWithDeletedCred \in BOOLEAN
    /\ zombiePasskeyAddedAfterRecovery \in BOOLEAN
    /\ loginSucceededWhileSuspended \in BOOLEAN
    /\ recoverySucceededWhileSuspended \in BOOLEAN
    /\ addSucceededWhileSuspended \in BOOLEAN

Init ==
    /\ userStatus = "active"
    /\ passwordEpoch = 0
    /\ passkeys = {"pk_sync", "pk_cnt"}   \* 同期パスキー(counter=0)とハードウェアパスキー(counter=1)を保持
    /\ signCount = 1
    /\ recovToken = "none"
    /\ loginPc = [w \in LoginWorkers |-> "idle"]
    /\ loginCred = [w \in LoginWorkers |-> "none"]
    /\ loginStored = [w \in LoginWorkers |-> 0]
    /\ loginRecv = [w \in LoginWorkers |-> 0]
    /\ addPc = "idle"
    /\ addAuthEpoch = 0
    /\ recovPc = [r \in RecoveryWorkers |-> "idle"]
    /\ recovHasToken = [r \in RecoveryWorkers |-> FALSE]
    /\ recovCompletedCount = 0
    /\ counterLoginSuccessCount = 0
    /\ loginSucceededWithDeletedCred = FALSE
    /\ zombiePasskeyAddedAfterRecovery = FALSE
    /\ loginSucceededWhileSuspended = FALSE
    /\ recoverySucceededWhileSuspended = FALSE
    /\ addSucceededWhileSuspended = FALSE

-----------------------------------------------------------------------------
(* 1. FinishLogin ステージ 1: actions/passkeys.go L74-115
 *    consumeChallenge 後、トランザクション外で active ユーザーと passkeys を読み込み、
 *    ValidatePasskeyLogin と storedSignCount 比較を行う。
 *)
LoginValidateSync(w) ==
    /\ loginPc[w] = "idle"
    /\ userStatus = "active"
    /\ "pk_sync" \in passkeys
    /\ loginPc' = [loginPc EXCEPT ![w] = "validated"]
    /\ loginCred' = [loginCred EXCEPT ![w] = "pk_sync"]
    /\ loginStored' = [loginStored EXCEPT ![w] = 0]
    /\ loginRecv' = [loginRecv EXCEPT ![w] = 0]
    /\ UNCHANGED <<userStatus, passwordEpoch, passkeys, signCount, recovToken,
                   addPc, addAuthEpoch, recovPc, recovHasToken,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

LoginValidateCounter(w) ==
    /\ loginPc[w] = "idle"
    /\ userStatus = "active"
    /\ "pk_cnt" \in passkeys
    /\ signCount = 1  \* 初期値 1 に対して新アサーション counter=2 を検証（stored>0 && recv<=stored は L111 で即拒否）
    /\ loginPc' = [loginPc EXCEPT ![w] = "validated"]
    /\ loginCred' = [loginCred EXCEPT ![w] = "pk_cnt"]
    /\ loginStored' = [loginStored EXCEPT ![w] = signCount]
    /\ loginRecv' = [loginRecv EXCEPT ![w] = signCount + 1]
    /\ UNCHANGED <<userStatus, passwordEpoch, passkeys, signCount, recovToken,
                   addPc, addAuthEpoch, recovPc, recovHasToken,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

(* 2. FinishLogin ステージ 2: actions/passkeys.go FinishLogin + lockActiveUser + recordPasskeyUse
 *    db.Transaction 内で先頭に users 行を LockForUpdate() して status='active' & suspended_at IS NULL を再確認し、
 *    - stored==0 && received==0: UPDATE passkeys SET last_used_at=? WHERE credential_id=? かつ RowsAffected()==1 を検査
 *    - received > 0: UPDATE passkeys SET sign_count=? WHERE credential_id=? AND sign_count < ? かつ RowsAffected()==1 を検査
 *)
LoginCommit(w) ==
    /\ loginPc[w] = "validated"
    /\ IF userStatus /= "active" THEN
           /\ loginPc' = [loginPc EXCEPT ![w] = "rejected"]
           /\ UNCHANGED <<signCount, counterLoginSuccessCount, loginSucceededWithDeletedCred, loginSucceededWhileSuspended>>
       ELSE IF loginStored[w] = 0 /\ loginRecv[w] = 0 THEN
           IF loginCred[w] \in passkeys THEN
               /\ loginPc' = [loginPc EXCEPT ![w] = "succeeded"]
               /\ loginSucceededWithDeletedCred' = (loginSucceededWithDeletedCred \/ (loginCred[w] \notin passkeys))
               /\ loginSucceededWhileSuspended' = (loginSucceededWhileSuspended \/ (userStatus = "suspended"))
               /\ UNCHANGED <<signCount, counterLoginSuccessCount>>
           ELSE
               /\ loginPc' = [loginPc EXCEPT ![w] = "rejected"]
               /\ UNCHANGED <<signCount, counterLoginSuccessCount, loginSucceededWithDeletedCred, loginSucceededWhileSuspended>>
       ELSE
           IF loginCred[w] \in passkeys /\ signCount < loginRecv[w] THEN
               /\ signCount' = loginRecv[w]
               /\ loginPc' = [loginPc EXCEPT ![w] = "succeeded"]
               /\ counterLoginSuccessCount' = counterLoginSuccessCount + 1
               /\ loginSucceededWithDeletedCred' = (loginSucceededWithDeletedCred \/ (loginCred[w] \notin passkeys))
               /\ loginSucceededWhileSuspended' = (loginSucceededWhileSuspended \/ (userStatus = "suspended"))
           ELSE
               /\ loginPc' = [loginPc EXCEPT ![w] = "rejected"]
               /\ UNCHANGED <<signCount, counterLoginSuccessCount, loginSucceededWithDeletedCred, loginSucceededWhileSuspended>>
    /\ UNCHANGED <<userStatus, passwordEpoch, passkeys, recovToken,
                   loginCred, loginStored, loginRecv,
                   addPc, addAuthEpoch, recovPc, recovHasToken,
                   recovCompletedCount, zombiePasskeyAddedAfterRecovery,
                   recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

-----------------------------------------------------------------------------
(* 3. DeletePasskey: actions/passkeys.go DeletePasskey + lockActiveUser
 *    1 トランザクション内で users 行を LockForUpdate() して active & 非停止 & AuthPassword() 一致を確認し、
 *    続けて passkeys を LockForUpdate() して len(ids) <= 1 なら拒否、2 個以上なら削除。
 *)
DeletePasskey(pk) ==
    /\ userStatus = "active"
    /\ pk \in passkeys
    /\ Cardinality(passkeys) > 1
    /\ passkeys' = passkeys \ {pk}
    /\ UNCHANGED <<userStatus, passwordEpoch, signCount, recovToken,
                   loginPc, loginCred, loginStored, loginRecv,
                   addPc, addAuthEpoch, recovPc, recovHasToken,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

-----------------------------------------------------------------------------
(* 4. FinishAddPasskey ステージ 1: handlers/passkeys/passkeys.go Store + actions/passkeys.go FinishAddPasskey
 *    セッション認証通過後、トランザクション外で consumeChallenge と CreateCredential を実行。
 *)
AddPasskeyVerify ==
    /\ addPc = "idle"
    /\ userStatus = "active"
    /\ addPc' = "verified"
    /\ addAuthEpoch' = passwordEpoch
    /\ UNCHANGED <<userStatus, passwordEpoch, passkeys, signCount, recovToken,
                   loginPc, loginCred, loginStored, loginRecv,
                   recovPc, recovHasToken,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

(* 5. FinishAddPasskey ステージ 2: actions/passkeys.go FinishAddPasskey + lockActiveUser
 *    db.TransactionValue 内で users 行を LockForUpdate() し、
 *    status='active' & suspended_at IS NULL かつ AuthPassword() 一致（passwordEpoch = addAuthEpoch）
 *    のときのみ storePasskey を実行する。
 *)
AddPasskeyCommit ==
    /\ addPc = "verified"
    /\ IF userStatus = "active" /\ passwordEpoch = addAuthEpoch THEN
           /\ passkeys' = passkeys \cup {"pk_added"}
           /\ addPc' = "succeeded"
           /\ zombiePasskeyAddedAfterRecovery' = (zombiePasskeyAddedAfterRecovery \/ (passwordEpoch > addAuthEpoch))
           /\ addSucceededWhileSuspended' = (addSucceededWhileSuspended \/ (userStatus = "suspended"))
       ELSE
           /\ addPc' = "rejected"
           /\ UNCHANGED <<passkeys, zombiePasskeyAddedAfterRecovery, addSucceededWhileSuspended>>
    /\ UNCHANGED <<userStatus, passwordEpoch, signCount, recovToken,
                   loginPc, loginCred, loginStored, loginRecv,
                   addAuthEpoch, recovPc, recovHasToken,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, loginSucceededWhileSuspended, recoverySucceededWhileSuspended>>

-----------------------------------------------------------------------------
(* 6. IssueRecovery: actions/recovery.go L34-70
 *    active ユーザーに対して未使用リンクを失効させ、新しいリカバリートークンを 1 本発行する。
 *)
IssueRecovery ==
    /\ recovToken = "none"
    /\ userStatus = "active"
    /\ recovToken' = "issued"
    /\ UNCHANGED <<userStatus, passwordEpoch, passkeys, signCount,
                   loginPc, loginCred, loginStored, loginRecv,
                   addPc, addAuthEpoch, recovPc, recovHasToken,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

(* 7. FinishRecovery ステージ 1: actions/recovery.go L139-170
 *    consumeChallenge 後、トランザクション外で active ユーザーを読み CreateCredential を実行。
 *    (同じトークン ID を持つ 2 つのチャレンジが並行で BeginRecovery されるケースを許容する)
 *)
RecoveryVerify(r) ==
    /\ recovPc[r] = "idle"
    /\ recovToken = "issued"
    /\ userStatus = "active"
    /\ recovPc' = [recovPc EXCEPT ![r] = "verified"]
    /\ recovHasToken' = [recovHasToken EXCEPT ![r] = TRUE]
    /\ UNCHANGED <<userStatus, passwordEpoch, passkeys, signCount, recovToken,
                   loginPc, loginCred, loginStored, loginRecv,
                   addPc, addAuthEpoch,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

(* 8. FinishRecovery ステージ 2: actions/recovery.go FinishRecovery + lockActiveUser
 *    1 トランザクション内で:
 *      - users 行を LockForUpdate() し status='active' & suspended_at IS NULL を再確認
 *      - UPDATE passkey_recovery_tokens SET used_at=? WHERE id=? AND used_at IS NULL AND revoked_at IS NULL ...
 *      - users.password ローテート (passwordEpoch' = 1)
 *      - DELETE FROM passkeys WHERE user_id = ?
 *      - INSERT 新パスキー ("pk_recov")
 *)
RecoveryCommit(r) ==
    /\ recovPc[r] = "verified"
    /\ recovHasToken[r]
    /\ IF userStatus = "active" /\ recovToken = "issued" THEN
           /\ recovToken' = "used"
           /\ passwordEpoch' = 1
           /\ passkeys' = {"pk_recov"}
           /\ recovCompletedCount' = recovCompletedCount + 1
           /\ recovPc' = [recovPc EXCEPT ![r] = "succeeded"]
           /\ recoverySucceededWhileSuspended' = (recoverySucceededWhileSuspended \/ (userStatus = "suspended"))
       ELSE
           /\ recovPc' = [recovPc EXCEPT ![r] = "rejected"]
           /\ UNCHANGED <<recovToken, passwordEpoch, passkeys, recovCompletedCount, recoverySucceededWhileSuspended>>
    /\ UNCHANGED <<userStatus, signCount,
                   loginPc, loginCred, loginStored, loginRecv,
                   addPc, addAuthEpoch, recovHasToken,
                   counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, addSucceededWhileSuspended>>

-----------------------------------------------------------------------------
(* 9. AdminSuspendUser: actions/admin_users.go L32-101
 *    管理者が対象ユーザーを suspended に変更する（1 トランザクション・LockForUpdate）。
 *)
AdminSuspendUser ==
    /\ userStatus = "active"
    /\ userStatus' = "suspended"
    /\ UNCHANGED <<passwordEpoch, passkeys, signCount, recovToken,
                   loginPc, loginCred, loginStored, loginRecv,
                   addPc, addAuthEpoch, recovPc, recovHasToken,
                   recovCompletedCount, counterLoginSuccessCount,
                   loginSucceededWithDeletedCred, zombiePasskeyAddedAfterRecovery,
                   loginSucceededWhileSuspended, recoverySucceededWhileSuspended, addSucceededWhileSuspended>>

(* 終了状態（デッドロック誤検知を防ぐための stutter ステップ） *)
Done ==
    /\ (\A w \in LoginWorkers : loginPc[w] \in {"idle", "succeeded", "rejected"})
    /\ addPc \in {"idle", "succeeded", "rejected"}
    /\ (\A r \in RecoveryWorkers : recovPc[r] \in {"idle", "succeeded", "rejected"})
    /\ UNCHANGED vars

Next ==
    \/ (\E w \in LoginWorkers : LoginValidateSync(w))
    \/ (\E w \in LoginWorkers : LoginValidateCounter(w))
    \/ (\E w \in LoginWorkers : LoginCommit(w))
    \/ (\E pk \in Passkeys : DeletePasskey(pk))
    \/ AddPasskeyVerify
    \/ AddPasskeyCommit
    \/ IssueRecovery
    \/ (\E r \in RecoveryWorkers : RecoveryVerify(r))
    \/ (\E r \in RecoveryWorkers : RecoveryCommit(r))
    \/ AdminSuspendUser
    \/ Done

Spec == Init /\ [][Next]_vars

-----------------------------------------------------------------------------
(* === 不変条件 (INVARIANTS) === *)

\* 1. アクティブユーザーの登録済みパスキーは決して 0 個にならない（ロックアウト防止）
NoZeroPasskeyActiveUser ==
    userStatus = "active" => Cardinality(passkeys) >= 1

\* 2. 1 本のリカバリーリンクで FinishRecovery が 2 回以上成功してはならない
SingleUseRecoveryToken ==
    recovCompletedCount <= 1

\* 3. カウンター付きパスキーの同一カウンターに対する並行ログインは高々 1 件しか成功してはならない
CounterLoginExclusive ==
    counterLoginSuccessCount <= 1

\* 4. 削除またはリカバリーで置換済みのパスキーでログインが成功してはならない
NoLoginWithDeletedPasskey ==
    ~loginSucceededWithDeletedCred

\* 5. リカバリー完了後に旧セッションで開始したパスキー追加が成功して残留してはならない
NoZombiePasskeyAfterRecovery ==
    ~zombiePasskeyAddedAfterRecovery

\* 6. アカウント停止後に、停止前に開始していたログイン・リカバリー・パスキー追加が完了してはならない
NoCompletionWhileSuspended ==
    /\ ~loginSucceededWhileSuspended
    /\ ~recoverySucceededWhileSuspended
    /\ ~addSucceededWhileSuspended

=============================================================================
