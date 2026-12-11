#!/usr/bin/env bash
# run-tlc.sh — Context Atlas パスキー認証・リカバリー並行モデルの TLC 検証ランナー
#
# 使い方:
#   ./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh            # 全 6 不変条件を個別チェックして一覧表示
#   ./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh --combined # PasskeyAuthLifecycle.cfg をそのまま一括実行
#   ./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh --only <INVARIANT_NAME>
#   ./.agents/skills/formal-verify-passkey-auth/scripts/run-tlc.sh --spec <path/to/Spec.tla> [--only <INVARIANT_NAME>]
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SPEC_DIR="$(cd "$SCRIPT_DIR/../spec" && pwd)"

TLA_VERSION="v1.8.0"
TLA_URL="https://github.com/tlaplus/tlaplus/releases/download/${TLA_VERSION}/tla2tools.jar"
TLA_SHA256="28db9aefb82351b746c3d87cfab58a9c82ae704ebcc9ee7544b79e68462d6f1b"
CACHE_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/tla2tools/${TLA_VERSION}"
JAR_PATH="${TLA2TOOLS_JAR:-$CACHE_DIR/tla2tools.jar}"

SPEC_FILE="$SPEC_DIR/PasskeyAuthLifecycle.tla"
CFG_FILE="$SPEC_DIR/PasskeyAuthLifecycle.cfg"
MODE="each"
ONLY_INV=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --combined)
            MODE="combined"
            shift
            ;;
        --each)
            MODE="each"
            shift
            ;;
        --only)
            MODE="only"
            ONLY_INV="${2:?--only requires an invariant name}"
            shift 2
            ;;
        --spec)
            SPEC_FILE="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
            shift 2
            ;;
        --cfg)
            CFG_FILE="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
            shift 2
            ;;
        -h|--help)
            sed -n '2,8p' "$0"
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            exit 2
            ;;
    esac
done

ensure_jar() {
    if ! command -v java >/dev/null 2>&1; then
        echo "error: java が見つかりません (Java 17+ をインストールしてください)。" >&2
        exit 2
    fi
    if [[ ! -f "$JAR_PATH" ]]; then
        mkdir -p "$(dirname "$JAR_PATH")"
        echo "Downloading tla2tools.jar (${TLA_VERSION}) to ${JAR_PATH}..." >&2
        curl -fsSL -o "$JAR_PATH" "$TLA_URL"
    fi
    if [[ -z "${TLA2TOOLS_JAR:-}" ]]; then
        local actual
        actual="$(sha256sum "$JAR_PATH" | awk '{print $1}')"
        if [[ "$actual" != "$TLA_SHA256" ]]; then
            echo "error: tla2tools.jar SHA-256 mismatch (expected $TLA_SHA256, got $actual)" >&2
            exit 2
        fi
    fi
}

run_one() {
    local cfg="$1"
    local workdir
    workdir="$(mktemp -d /tmp/tlc-passkey-XXXXXX)"
    trap 'rm -rf "$workdir"' RETURN
    cp "$SPEC_FILE" "$workdir/$(basename "$SPEC_FILE")"
    set +e
    local out
    out="$(java -XX:+UseParallelGC -cp "$JAR_PATH" tlc2.TLC \
        -workers 1 -cleanup -metadir "$workdir/states" \
        -config "$cfg" "$workdir/$(basename "$SPEC_FILE")" 2>&1)"
    local rc=$?
    set -e
    printf '%s\n' "$out"
    return "$rc"
}

ensure_jar

if [[ "$MODE" == "combined" ]]; then
    run_one "$CFG_FILE"
    exit $?
fi

if [[ "$MODE" == "only" ]]; then
    tmpcfg="$(mktemp /tmp/tlc-cfg-XXXXXX.cfg)"
    trap 'rm -f "$tmpcfg"' EXIT
    cat > "$tmpcfg" <<EOF
SPECIFICATION Spec

CONSTANTS
    LoginWorkers = {"L1", "L2"}
    RecoveryWorkers = {"R1", "R2"}

INVARIANT TypeOK
INVARIANT ${ONLY_INV}
EOF
    run_one "$tmpcfg"
    exit $?
fi

# --each (デフォルト): 全 6 不変条件をそれぞれ独立検証して全結果を表示
INVARIANTS=(
    "NoZeroPasskeyActiveUser"
    "SingleUseRecoveryToken"
    "CounterLoginExclusive"
    "NoLoginWithDeletedPasskey"
    "NoZombiePasskeyAfterRecovery"
    "NoCompletionWhileSuspended"
)

PASS_COUNT=0
FAIL_COUNT=0
TMP_DIR="$(mktemp -d /tmp/tlc-each-XXXXXX)"
trap 'rm -rf "$TMP_DIR"' EXIT
cp "$SPEC_FILE" "$TMP_DIR/$(basename "$SPEC_FILE")"

echo "=== TLC Formal Verification: $(basename "$SPEC_FILE") (tla2tools ${TLA_VERSION}) ==="
for inv in "${INVARIANTS[@]}"; do
    cfg="$TMP_DIR/${inv}.cfg"
    cat > "$cfg" <<EOF
SPECIFICATION Spec

CONSTANTS
    LoginWorkers = {"L1", "L2"}
    RecoveryWorkers = {"R1", "R2"}

INVARIANT TypeOK
INVARIANT ${inv}
EOF
    set +e
    out="$(java -XX:+UseParallelGC -cp "$JAR_PATH" tlc2.TLC \
        -workers 1 -cleanup -metadir "$TMP_DIR/states-${inv}" \
        -config "$cfg" "$TMP_DIR/$(basename "$SPEC_FILE")" 2>&1)"
    rc=$?
    set -e
    states="$(printf '%s\n' "$out" | grep -E 'distinct states found' | tail -n 1 || true)"
    if [[ $rc -eq 0 ]]; then
        PASS_COUNT=$((PASS_COUNT + 1))
        echo "[PASS] ${inv} (${states})"
    else
        FAIL_COUNT=$((FAIL_COUNT + 1))
        echo "[FAIL] ${inv}"
        printf '%s\n' "$out" | awk '/Error: Invariant/,/Finished in/' | sed 's/^/  /'
    fi
done

echo "=== Summary: PASS=${PASS_COUNT} / FAIL=${FAIL_COUNT} ==="
if [[ $FAIL_COUNT -gt 0 ]]; then
    exit 1
fi
exit 0
