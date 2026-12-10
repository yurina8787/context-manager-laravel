// Real-browser E2E for Issue #6: PAT UI (/settings/tokens) -> Streamable HTTP MCP (/api/mcp) ->
// Follow AI real-time SSE highlight (OFF banner + 1-click jump, ON auto-switch) -> PAT revoke -> 401.
//
//   node --test tests/e2e/mcp_follow_ai.e2e.mjs
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { existsSync, mkdtempSync, readdirSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { homedir, tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { after, before, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const ADMIN_EMAIL = 'admin@example.com';

let server;
let browser;
let dir;
let db;
let base;
let serverLog = '';
let env;
let bin;
let adminSession;
let projectSlug = '';
let issuedToken = '';
let issuedTokenId = 0;

const freePort = () =>
    new Promise((resolvePort) => {
        const s = createServer().listen(0, () => {
            const port = s.address().port;
            s.close(() => resolvePort(port));
        });
    });

function findChrome() {
    if (process.env.CHROME_BIN) return process.env.CHROME_BIN;

    const cache = process.env.PLAYWRIGHT_BROWSERS_PATH ?? join(homedir(), '.cache', 'ms-playwright');
    if (existsSync(cache)) {
        const builds = readdirSync(cache)
            .filter((name) => /^chromium-\d+$/.test(name))
            .sort((a, b) => Number(b.split('-')[1]) - Number(a.split('-')[1]));
        for (const build of builds) {
            for (const sub of ['chrome-linux64', 'chrome-linux', 'chrome-mac', 'chrome-win']) {
                for (const exe of ['chrome', 'Chromium.app/Contents/MacOS/Chromium', 'chrome.exe']) {
                    const candidate = join(cache, build, sub, exe);
                    if (existsSync(candidate)) return candidate;
                }
            }
        }
    }

    for (const candidate of ['/usr/bin/google-chrome', '/usr/bin/google-chrome-stable', '/usr/bin/chromium']) {
        if (existsSync(candidate)) return candidate;
    }

    return undefined;
}

async function waitFor(check, message, tries = 100) {
    for (let i = 0; i < tries; i++) {
        if (await check()) return;
        await new Promise((r) => setTimeout(r, 100));
    }
    assert.fail(message);
}

async function callMCP(token, method, params) {
    const res = await fetch(`${base}/api/mcp`, {
        method: 'POST',
        headers: {
            Authorization: `Bearer ${token}`,
            'Content-Type': 'application/json',
            Accept: 'application/json, text/event-stream',
        },
        body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }),
    });
    const text = await res.text();
    return { status: res.status, text };
}

function parseMCPToolResult(raw) {
    // Streamable HTTP may return JSON directly or an SSE event line `data: {...}`.
    const trimmed = raw.trim();
    const jsonLine = trimmed.startsWith('{')
        ? trimmed
        : (trimmed
              .split('\n')
              .find((l) => l.startsWith('data: '))
              ?.slice('data: '.length) ?? '');
    const rpc = JSON.parse(jsonLine);
    assert.ok(!rpc.error, `JSON-RPC error: ${JSON.stringify(rpc.error)}`);
    const content = rpc.result?.content?.[0]?.text ?? '';
    return {
        isError: Boolean(rpc.result?.isError),
        text: content,
        data: content.startsWith('{') ? JSON.parse(content) : null,
    };
}

before(async () => {
    dir = mkdtempSync(join(tmpdir(), 'mcp-follow-e2e-'));

    bin = process.env.APP_BIN;
    if (!bin) {
        bin = join(dir, 'app');
        execFileSync('go', ['build', '-o', bin, '.'], { cwd: ROOT, stdio: 'inherit' });
    }
    if (
        !existsSync(join(ROOT, 'public/build/manifest.json')) &&
        !existsSync(join(ROOT, 'public/build/.vite/manifest.json'))
    ) {
        execFileSync('npm', ['run', 'build'], { cwd: ROOT, stdio: 'inherit' });
    }

    const port = await freePort();
    base = `http://localhost:${port}`;
    const dbPath = join(dir, 'test.sqlite');

    env = {
        ...process.env,
        APP_ENV: 'local',
        APP_DEBUG: 'false',
        APP_KEY: `base64:${randomBytes(32).toString('base64')}`,
        APP_URL: base,
        DATABASE_URL: `sqlite:${dbPath}`,
        SESSION_DRIVER: 'database',
        CACHE_STORE: 'memory',
        QUEUE_CONNECTION: 'sync',
        FEATURE_STORE: 'memory',
        WORKFLOW_STORE: 'memory',
        BROADCAST_CONNECTION: 'discard',
        MAIL_MAILER: 'log',
        OTEL_SDK_DISABLED: 'true',
        SEARCH_ENGINE: 'database',
        INERTIA_SSR: 'false',
        SERVER_HOST: '127.0.0.1',
        SERVER_PORT: String(port),
        LOG_LEVEL: 'warn',
        WEBAUTHN_RP_ID: 'localhost',
        WEBAUTHN_RP_ORIGINS: base,
        WEBAUTHN_RP_NAME: 'Context Atlas',
    };

    execFileSync(bin, ['migrate', '--force', '-n'], { cwd: ROOT, env, stdio: 'pipe' });
    db = new DatabaseSync(dbPath);

    server = spawn(bin, [], { cwd: ROOT, env, stdio: ['ignore', 'pipe', 'pipe'] });
    server.stdout.on('data', (chunk) => (serverLog += chunk));
    server.stderr.on('data', (chunk) => (serverLog += chunk));

    let ready = false;
    const deadline = Date.now() + 15_000;
    while (Date.now() < deadline) {
        try {
            const res = await fetch(`${base}/up`);
            if (res.ok) {
                ready = true;
                break;
            }
        } catch {
            // starting
        }
        await new Promise((r) => setTimeout(r, 150));
    }
    assert.ok(ready, `server did not become ready at ${base}/up:\n${serverLog}`);

    browser = await chromium.launch({ headless: true, executablePath: findChrome() });
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const page = await context.newPage();
    const cdp = await context.newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    await cdp.send('WebAuthn.addVirtualAuthenticator', {
        options: {
            protocol: 'ctap2',
            ctap2Version: 'ctap2_1',
            transport: 'internal',
            hasResidentKey: true,
            hasUserVerification: true,
            isUserVerified: true,
            automaticPresenceSimulation: true,
        },
    });
    adminSession = { context, page, cdp };

    // Bootstrap admin and register with passkey
    const boot = execFileSync(bin, ['admin:bootstrap', '--email', ADMIN_EMAIL], { cwd: ROOT, env, encoding: 'utf8' });
    const bootUrl = boot.match(/http:\/\/localhost:\d+\/register\?invite=\S+/)?.[0];
    assert.ok(bootUrl, `bootstrap URL missing: ${boot}`);
    await page.goto(bootUrl);
    await page.getByTestId('name').fill('Admin Ada');
    await page.getByTestId('register').click();
    await page.waitForURL(`${base}/projects`);

    // Create a project + seed one initial document with an ER table
    await page.getByTestId('project-name').fill('MCP Live Atlas');
    await page.getByTestId('create-project').click();
    await page.waitForURL(/\/projects\/mcp-live-atlas$/);
    projectSlug = 'mcp-live-atlas';
});

after(async () => {
    await adminSession?.context.close().catch(() => {});
    await browser?.close();
    server?.kill();
    db?.close();
    if (dir) rmSync(dir, { recursive: true, force: true });
});

test(
    'PAT creation in /settings/tokens -> MCP writes + Follow AI OFF banner & ON auto-switch -> PAT revoke 401',
    { timeout: 60_000 },
    async () => {
        const { page } = adminSession;

        // 1. Issue a scoped PAT via /settings/tokens UI
        await page.goto(`${base}/settings/tokens`);
        await page.getByTestId('pat-name').fill('claude-live');
        for (const scope of ['docs:write', 'simulations:write', 'focus:write']) {
            await page.getByTestId(`pat-scope-${scope}`).check();
        }
        await page.getByTestId('pat-create').click();
        await page.getByTestId('pat-disclosure').waitFor();

        issuedToken = await page.getByTestId('pat-plaintext').inputValue();
        assert.match(issuedToken, /^ctxm_[0-9a-f]{8}_[0-9a-f]{32}$/);
        issuedTokenId = db.prepare('select id from personal_access_tokens where name = ?').get('claude-live').id;

        // 2. Write a fact document (with ER table) and an ephemeral simulation via Streamable HTTP MCP
        const upsertRes = await callMCP(issuedToken, 'tools/call', {
            name: 'context_upsert_document',
            arguments: {
                project: projectSlug,
                slug: 'mcp-spec',
                title: 'MCP 連携仕様',
                summary: 'MCP 経由で生成した仕様',
                category: 'spec',
                status: 'active',
                evidence: ['file:mcpserver/tools.go'],
                body:
                    '## 概要\n\n```er\n' +
                    JSON.stringify([
                        {
                            name: 'Order',
                            kind: 'table',
                            fields: [{ name: 'id', type: 'bigint', key: 'pk' }],
                        },
                    ]) +
                    '\n```\n',
            },
        });
        assert.equal(upsertRes.status, 200, `MCP upsert failed: ${upsertRes.text}\n${serverLog}`);
        const upsertParsed = parseMCPToolResult(upsertRes.text);
        assert.equal(upsertParsed.isError, false);
        assert.equal(upsertParsed.data.document.createdByName, 'Admin Ada (via claude-live)');

        // Create a second document so Follow AI ON proves switching BETWEEN documents, not only tabs.
        const secondDocRes = await callMCP(issuedToken, 'tools/call', {
            name: 'context_upsert_document',
            arguments: {
                project: projectSlug,
                slug: 'payment-states',
                title: '決済ステート遷移',
                summary: '2 件目の正式ドキュメント',
                category: 'spec',
                status: 'active',
                evidence: ['file:actions/focus.go'],
                body: '## 遷移\n\n支払い完了後に確定します。\n',
            },
        });
        assert.equal(secondDocRes.status, 200);
        assert.equal(parseMCPToolResult(secondDocRes.text).isError, false);

        const simRes = await callMCP(issuedToken, 'tools/call', {
            name: 'context_present_simulation',
            arguments: {
                project: projectSlug,
                slug: 'tentative-flow',
                title: '仮案シミュレーション',
                format: 'markdown',
                body: '# 仮案',
            },
        });
        assert.equal(simRes.status, 200);
        assert.equal(parseMCPToolResult(simRes.text).isError, false);
        assert.equal(db.prepare('select count(*) as c from documents').get().c, 2);

        // 3. Open workspace with Follow AI OFF -> send focus highlight to DB ER Order -> banner appears, no auto-jump
        await page.goto(`${base}/projects/${projectSlug}`);
        await page.getByTestId('workspace-grid').waitFor();
        await page.getByTestId('active-doc-title').waitFor();
        assert.equal(await page.getByTestId('toggle-follow-ai').getAttribute('aria-pressed'), 'false');

        // Give EventSource a moment to connect
        await new Promise((r) => setTimeout(r, 300));

        const hl1 = await callMCP(issuedToken, 'tools/call', {
            name: 'context_focus_highlight',
            arguments: {
                project: projectSlug,
                view: 'data',
                targets: ['Order'],
                message: '注文テーブルを確認してください',
                ttlSeconds: 120,
            },
        });
        assert.equal(hl1.status, 200);
        assert.equal(parseMCPToolResult(hl1.text).isError, false);

        await page.getByTestId('follow-ai-banner').waitFor();
        assert.match(await page.getByTestId('follow-ai-banner').innerText(), /注文テーブルを確認してください/);
        // Must NOT have force-switched away from visual tab while Follow AI is OFF
        assert.equal(await page.getByTestId('er-canvas-data').count(), 0);

        // Click 1-click Jump -> switches to DB ER and highlights Order
        await page.getByTestId('follow-ai-jump').click();
        await page.getByTestId('er-canvas-data').waitFor();
        assert.equal(await page.getByTestId('er-entity-Order').getAttribute('data-ai-highlighted'), 'true');

        // 4. Turn Follow AI ON -> send focus highlight to the 2nd document -> auto-switches live!
        await page.getByTestId('toggle-follow-ai').click();
        assert.equal(await page.getByTestId('toggle-follow-ai').getAttribute('aria-pressed'), 'true');

        const hl2 = await callMCP(issuedToken, 'tools/call', {
            name: 'context_focus_highlight',
            arguments: {
                project: projectSlug,
                docId: 'payment-states',
                view: 'document',
                message: '決済ステート遷移へ移動します',
                ttlSeconds: 120,
            },
        });
        assert.equal(hl2.status, 200);
        assert.equal(parseMCPToolResult(hl2.text).isError, false);

        await page.getByTestId('follow-ai-active-callout').waitFor();
        await waitFor(
            async () => (await page.getByTestId('active-doc-title').innerText()).trim() === '決済ステート遷移',
            'Follow AI ON should auto-switch live to the 2nd document payment-states',
        );
        assert.match(await page.getByTestId('follow-ai-active-callout').innerText(), /決済ステート遷移へ移動します/);

        // 5. Revoke PAT via /settings/tokens UI -> immediate 401 on next MCP call
        await page.goto(`${base}/settings/tokens`);
        await page.getByTestId(`pat-revoke-${issuedTokenId}`).click();
        await waitFor(
            async () => (await page.getByTestId(`pat-row-${issuedTokenId}`).innerText()).includes('失効済'),
            'revoked token row should update to 失効済',
        );

        const afterRevoke = await callMCP(issuedToken, 'tools/call', {
            name: 'context_list_projects',
            arguments: {},
        });
        assert.equal(
            afterRevoke.status,
            401,
            `revoked PAT must return 401, got ${afterRevoke.status}: ${afterRevoke.text}`,
        );
    },
);
