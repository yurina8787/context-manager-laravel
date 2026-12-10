#!/usr/bin/env bash
# Builds the app, boots it against a throwaway SQLite database and runs the Playwright spike suite.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="${E2E_WORK:-$(mktemp -d)}"
PORT="${E2E_PORT:-8123}"
cd "$ROOT"

npm run build >/dev/null
go build -o "$WORK/app" .

export APP_ENV=local APP_DEBUG=false
export APP_KEY="$("$WORK/app" key:generate --show)"
export DATABASE_URL="sqlite:$WORK/spike.sqlite"
export SESSION_DRIVER=database CACHE_STORE=memory QUEUE_CONNECTION=sync INERTIA_SSR=false
export SERVER_HOST=127.0.0.1 SERVER_PORT="$PORT"

rm -f "$WORK/spike.sqlite"
"$WORK/app" migrate >/dev/null
"$WORK/app" db:seed >/dev/null

"$WORK/app" >"$WORK/server.log" 2>&1 &
SERVER=$!
trap 'kill $SERVER 2>/dev/null || true' EXIT

for _ in $(seq 1 50); do
    curl -fs "http://localhost:$PORT/up" >/dev/null && break
    sleep 0.2
done

BASE_URL="http://localhost:$PORT" node --test --test-reporter=spec tests/e2e/spike.test.mjs
