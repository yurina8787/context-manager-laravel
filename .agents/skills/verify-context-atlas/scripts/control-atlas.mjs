#!/usr/bin/env node
/**
 * control-atlas.mjs — Isolated verification harness for Context Atlas.
 *
 * Manages a disposable SQLite-backed Context Atlas server and a headless Chromium
 * browser with CDP Virtual Authenticators (for passwordless WebAuthn passkeys),
 * plus Streamable HTTP / stdio MCP, CLI, and read-only DB inspection.
 *
 * Scratch state lives in:  /tmp/context-atlas-verify/runs/<run-id>/    (removed on cleanup)
 * Proof artifacts live in: /tmp/context-atlas-verify/evidence/<run-id>/ (preserved on cleanup)
 */
import { execFileSync, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import {
    closeSync,
    existsSync,
    mkdirSync,
    openSync,
    readdirSync,
    readFileSync,
    rmSync,
    unlinkSync,
    writeFileSync,
} from 'node:fs';
import { createServer as createHttpServer, request as httpRequest } from 'node:http';
import { createServer as createNetServer } from 'node:net';
import { homedir } from 'node:os';
import { dirname, isAbsolute, join, resolve } from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const SCRIPT_PATH = fileURLToPath(import.meta.url);
const REPO_ROOT = resolve(dirname(SCRIPT_PATH), '../../../..');
const VERIFY_ROOT = '/tmp/context-atlas-verify';
const RUNS_ROOT = join(VERIFY_ROOT, 'runs');
const EVIDENCE_ROOT = join(VERIFY_ROOT, 'evidence');
const CURRENT_RUN_FILE = join(VERIFY_ROOT, 'current-run-id');

const ADMIN_EMAIL = 'admin@example.com';
const ADMIN_NAME = 'Admin Ada';
const SEED_PROJECT_NAME = 'Atlas Core';
const SEED_PROJECT_SLUG = 'atlas-core';
const SEED_DOC_SLUG = 'architecture-overview';
const SEED_DOC_TITLE = 'アーキテクチャ全体像';

function fail(message, code = 1) {
    process.stderr.write(`control-atlas error: ${message}\n`);
    process.exit(code);
}

function parseFlags(argv) {
    const flags = {};
    const positionals = [];
    for (let i = 0; i < argv.length; i++) {
        const arg = argv[i];
        if (arg === '--') {
            flags['--'] = argv.slice(i + 1);
            break;
        }
        if (arg.startsWith('--')) {
            const eq = arg.indexOf('=');
            if (eq !== -1) {
                flags[arg.slice(2, eq)] = arg.slice(eq + 1);
            } else {
                const key = arg.slice(2);
                const next = argv[i + 1];
                if (next !== undefined && !next.startsWith('--')) {
                    flags[key] = next;
                    i++;
                } else {
                    flags[key] = true;
                }
            }
        } else {
            positionals.push(arg);
        }
    }
    return { flags, positionals };
}

function gitHead() {
    try {
        return execFileSync('git', ['rev-parse', '--short=12', 'HEAD'], {
            cwd: REPO_ROOT,
            encoding: 'utf8',
            stdio: ['ignore', 'pipe', 'ignore'],
        }).trim();
    } catch {
        return 'unknown';
    }
}

function findChrome() {
    if (process.env.CHROME_BIN && existsSync(process.env.CHROME_BIN)) {
        return process.env.CHROME_BIN;
    }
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
    for (const candidate of [
        '/usr/bin/google-chrome',
        '/usr/bin/google-chrome-stable',
        '/usr/bin/chromium',
        '/usr/bin/chromium-browser',
    ]) {
        if (existsSync(candidate)) return candidate;
    }
    return undefined;
}

function freePort() {
    return new Promise((resolvePort, reject) => {
        const srv = createNetServer();
        srv.on('error', reject);
        srv.listen(0, '127.0.0.1', () => {
            const addr = srv.address();
            const port = typeof addr === 'object' && addr ? addr.port : 0;
            srv.close(() => resolvePort(port));
        });
    });
}

function isPidAlive(pid) {
    if (!Number.isInteger(pid) || pid <= 0) return false;
    try {
        process.kill(pid, 0);
        return true;
    } catch {
        return false;
    }
}

function resolveRunId(flags) {
    if (typeof flags['run-id'] === 'string' && flags['run-id'].trim()) {
        return flags['run-id'].trim();
    }
    if (process.env.CONTEXT_ATLAS_VERIFY_RUN_ID?.trim()) {
        return process.env.CONTEXT_ATLAS_VERIFY_RUN_ID.trim();
    }
    if (existsSync(CURRENT_RUN_FILE)) {
        const saved = readFileSync(CURRENT_RUN_FILE, 'utf8').trim();
        if (saved) return saved;
    }
    fail('No active run ID found. Run `control-atlas.mjs launch` first or pass `--run-id <id>`.');
}

function loadRunState(runId) {
    const runDir = join(RUNS_ROOT, runId);
    const statePath = join(runDir, 'state.json');
    if (!existsSync(statePath)) {
        fail(`Run "${runId}" not found at ${statePath}.`);
    }
    return { runDir, statePath, state: JSON.parse(readFileSync(statePath, 'utf8')) };
}

function resolveEvidencePath(evidenceDir, relOrAbs) {
    const full = isAbsolute(relOrAbs) ? relOrAbs : join(evidenceDir, relOrAbs);
    mkdirSync(dirname(full), { recursive: true });
    return full;
}

function daemonRequest(socketPath, method, path, body, timeoutMs = 30_000) {
    return new Promise((resolveReq, reject) => {
        const payload = body === undefined ? null : Buffer.from(JSON.stringify(body), 'utf8');
        const req = httpRequest(
            {
                socketPath,
                path,
                method,
                headers: payload
                    ? {
                          'Content-Type': 'application/json',
                          'Content-Length': String(payload.length),
                      }
                    : {},
            },
            (res) => {
                const chunks = [];
                res.on('data', (c) => chunks.push(c));
                res.on('end', () => {
                    const text = Buffer.concat(chunks).toString('utf8');
                    let parsed = null;
                    try {
                        parsed = text ? JSON.parse(text) : {};
                    } catch {
                        parsed = { raw: text };
                    }
                    resolveReq({ status: res.statusCode ?? 0, data: parsed });
                });
            },
        );
        req.setTimeout(timeoutMs, () => {
            req.destroy(new Error(`Daemon RPC timeout after ${timeoutMs}ms (${method} ${path})`));
        });
        req.on('error', reject);
        if (payload) req.write(payload);
        req.end();
    });
}

function listFilesRecursive(dir, base = dir) {
    if (!existsSync(dir)) return [];
    const results = [];
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
        const full = join(dir, entry.name);
        if (entry.isDirectory()) {
            results.push(...listFilesRecursive(full, base));
        } else {
            results.push(full.slice(base.length + 1));
        }
    }
    return results.sort((a, b) => a.localeCompare(b));
}

// ============================================================================
// Daemon mode: owns the Context Atlas server process + Playwright Chromium
// ============================================================================
async function runDaemon(runDir) {
    const config = JSON.parse(readFileSync(join(runDir, 'config.json'), 'utf8'));
    const env = JSON.parse(readFileSync(join(runDir, 'env.json'), 'utf8'));
    const socketPath = join(runDir, 'daemon.sock');
    const statePath = join(runDir, 'state.json');
    const serverLogPath = join(runDir, 'server.log');

    if (existsSync(socketPath)) unlinkSync(socketPath);

    const serverLogFd = openSync(serverLogPath, 'a');
    const serverProc = spawn(config.binPath, [], {
        cwd: REPO_ROOT,
        env,
        stdio: ['ignore', serverLogFd, serverLogFd],
    });
    closeSync(serverLogFd);

    let browser = null;
    const sessions = new Map();
    let shuttingDown = false;

    async function createBrowserSession(name, viewport = { width: 1440, height: 900 }) {
        if (sessions.has(name)) {
            throw new Error(`Browser session "${name}" already exists`);
        }
        const context = await browser.newContext({
            viewport,
            permissions: ['clipboard-read', 'clipboard-write'],
        });
        const page = await context.newPage();
        const cdp = await context.newCDPSession(page);
        await cdp.send('WebAuthn.enable');
        const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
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
        const session = { name, context, page, cdp, authenticatorId };
        sessions.set(name, session);
        return session;
    }

    function getSession(name = 'admin') {
        const s = sessions.get(name);
        if (!s) {
            throw new Error(`Unknown browser session "${name}". Active: ${[...sessions.keys()].join(', ')}`);
        }
        return s;
    }

    function resolveLocator(page, target) {
        let loc;
        if (target.testid) {
            loc = page.getByTestId(target.testid);
        } else if (target.role) {
            const opts = {};
            if (target.name !== undefined) opts.name = target.name;
            if (target.exact) opts.exact = true;
            loc = page.getByRole(target.role, opts);
        } else if (target.selector) {
            loc = page.locator(target.selector);
        } else if (target.text) {
            loc = page.getByText(target.text, { exact: Boolean(target.exact) });
        } else {
            throw new Error('Target required: pass one of --testid, --role, --selector, or --text');
        }
        if (target.nth !== undefined && target.nth !== null) {
            loc = loc.nth(Number(target.nth));
        } else if (target.last) {
            loc = loc.last();
        } else if (target.first) {
            loc = loc.first();
        }
        return loc;
    }

    async function shutdown() {
        if (shuttingDown) return;
        shuttingDown = true;
        for (const s of sessions.values()) {
            await s.context.close().catch(() => {});
        }
        sessions.clear();
        await browser?.close().catch(() => {});
        if (serverProc.pid && isPidAlive(serverProc.pid)) {
            serverProc.kill('SIGTERM');
            const deadline = Date.now() + 4000;
            while (Date.now() < deadline && isPidAlive(serverProc.pid)) {
                await new Promise((r) => setTimeout(r, 100));
            }
            if (isPidAlive(serverProc.pid)) {
                serverProc.kill('SIGKILL');
            }
        }
        if (existsSync(socketPath)) {
            try {
                unlinkSync(socketPath);
            } catch {
                // ignore
            }
        }
    }

    process.on('SIGTERM', () => {
        void shutdown().finally(() => process.exit(0));
    });
    process.on('SIGINT', () => {
        void shutdown().finally(() => process.exit(0));
    });

    try {
        // 1. Wait for /up and /api/version to be ready
        let ready = false;
        const deadline = Date.now() + 20_000;
        while (Date.now() < deadline) {
            if (serverProc.exitCode !== null) {
                throw new Error(`Context Atlas server exited early with code ${serverProc.exitCode}`);
            }
            try {
                const upRes = await fetch(`${config.baseUrl}/up`);
                if (upRes.ok) {
                    const verRes = await fetch(`${config.baseUrl}/api/version`);
                    if (verRes.ok) {
                        ready = true;
                        break;
                    }
                }
            } catch {
                // waiting for listener
            }
            await new Promise((r) => setTimeout(r, 150));
        }
        if (!ready) {
            throw new Error(`Server did not become ready at ${config.baseUrl}/up within 20s`);
        }

        // 2. Launch headless Chromium and create the default "admin" session
        const chromePath = findChrome();
        browser = await chromium.launch({ headless: true, executablePath: chromePath });
        const admin = await createBrowserSession('admin');

        // 3. Seed baseline usable state if requested (through real CLI + UI paths!)
        let seedInfo = { seeded: false };
        if (config.seed) {
            const bootOut = execFileSync(config.binPath, ['admin:bootstrap', '--email', ADMIN_EMAIL], {
                cwd: REPO_ROOT,
                env,
                encoding: 'utf8',
                stdio: ['ignore', 'pipe', 'pipe'],
            });
            const inviteUrl = bootOut.match(/http:\/\/localhost:\d+\/register\?invite=\S+/)?.[0];
            if (!inviteUrl) {
                throw new Error(`admin:bootstrap did not return an invitation URL: ${bootOut}`);
            }

            const { page } = admin;
            await page.goto(inviteUrl, { waitUntil: 'networkidle' });
            await page.getByTestId('name').fill(ADMIN_NAME);
            await page.getByTestId('register').click();
            await page.waitForURL(`${config.baseUrl}/projects`, { timeout: 15_000 });

            // Create baseline project via UI
            await page.getByTestId('project-name').fill(SEED_PROJECT_NAME);
            await page.getByTestId('create-project').click();
            await page.waitForURL(`${config.baseUrl}/projects/${SEED_PROJECT_SLUG}`, { timeout: 15_000 });
            await page.getByTestId('workspace-grid').waitFor({ timeout: 15_000 });

            // Create baseline formal Markdown document with Mermaid Statechart + DB/System ER blocks via UI
            const baselineBody = [
                '## システム全体像と支払い状態遷移',
                '',
                '```mermaid',
                'stateDiagram-v2',
                '    [*] --> Pending',
                '    Pending --> Paid : 支払い完了',
                '    Paid --> [*]',
                '```',
                '',
                '```er',
                JSON.stringify(
                    [
                        {
                            name: 'Order',
                            kind: 'table',
                            logicalName: '注文',
                            fields: [
                                { name: 'id', type: 'bigint', key: 'pk' },
                                { name: 'status', type: 'text' },
                                { name: 'total', type: 'int' },
                            ],
                        },
                        {
                            name: 'CheckoutService',
                            kind: 'service',
                            logicalName: '決済サービス',
                            fields: [{ name: 'endpoint', type: 'string' }],
                            relations: [{ to: 'Order', label: 'writes', cardinality: '1:N' }],
                        },
                    ],
                    null,
                    2,
                ),
                '```',
            ].join('\n');

            await page.getByTestId('new-doc-button').click();
            await page.getByTestId('document-modal').waitFor({ timeout: 10_000 });
            await page.getByTestId('doc-slug-input').fill(SEED_DOC_SLUG);
            await page.getByTestId('doc-title-input').fill(SEED_DOC_TITLE);
            await page.locator('[data-testid="document-modal"] select').first().selectOption('architecture');
            await page.getByTestId('doc-evidence-input').fill('file:routes/web.go\nfile:bootstrap/app.go');
            await page.getByTestId('doc-body-input').fill(baselineBody);
            await page.getByTestId('doc-save-button').click();
            await page.getByTestId('document-modal').waitFor({ state: 'detached', timeout: 15_000 });
            await page.getByTestId(`doc-item-${SEED_DOC_SLUG}`).waitFor({ timeout: 15_000 });
            await page.getByTestId('active-doc-title').waitFor({ timeout: 15_000 });

            seedInfo = {
                seeded: true,
                adminEmail: ADMIN_EMAIL,
                adminName: ADMIN_NAME,
                projectName: SEED_PROJECT_NAME,
                projectSlug: SEED_PROJECT_SLUG,
                documentSlug: SEED_DOC_SLUG,
                documentTitle: SEED_DOC_TITLE,
            };
        }

        // 4. Start Unix-socket control server
        const rpcServer = createHttpServer(async (req, res) => {
            const sendJson = (status, data) => {
                const body = JSON.stringify(data);
                res.writeHead(status, {
                    'Content-Type': 'application/json',
                    'Content-Length': Buffer.byteLength(body),
                });
                res.end(body);
            };

            const chunks = [];
            for await (const chunk of req) chunks.push(chunk);
            let payload = {};
            if (chunks.length > 0) {
                try {
                    payload = JSON.parse(Buffer.concat(chunks).toString('utf8'));
                } catch (err) {
                    return sendJson(400, { ok: false, error: `Invalid JSON: ${err.message}` });
                }
            }

            try {
                if (req.method === 'GET' && req.url === '/health') {
                    return sendJson(200, {
                        ok: true,
                        daemonPid: process.pid,
                        serverPid: serverProc.pid,
                        serverAlive: isPidAlive(serverProc.pid),
                    });
                }

                if (req.method === 'GET' && req.url === '/doctor') {
                    const sessionStatus = {};
                    for (const [name, s] of sessions.entries()) {
                        let authStatus = null;
                        try {
                            authStatus = await s.page.evaluate(async (baseUrl) => {
                                const r = await fetch(`${baseUrl}/projects`, {
                                    method: 'GET',
                                    credentials: 'same-origin',
                                    redirect: 'manual',
                                });
                                return { status: r.status, type: r.type, ok: r.status === 200 };
                            }, config.baseUrl);
                        } catch (err) {
                            authStatus = { ok: false, error: err.message };
                        }
                        sessionStatus[name] = {
                            url: s.page.url(),
                            authCheck: authStatus,
                        };
                    }
                    return sendJson(200, {
                        ok: isPidAlive(serverProc.pid),
                        daemonPid: process.pid,
                        serverPid: serverProc.pid,
                        sessions: sessionStatus,
                    });
                }

                if (req.method === 'POST' && req.url === '/shutdown') {
                    sendJson(200, { ok: true });
                    setTimeout(() => {
                        rpcServer.close(() => {
                            void shutdown().finally(() => process.exit(0));
                        });
                    }, 30);
                    return;
                }

                if (req.method === 'POST' && req.url === '/browser') {
                    const { action, session: sessionName = 'admin', timeout = 15_000 } = payload;

                    if (action === 'new-session') {
                        const created = await createBrowserSession(
                            payload.name,
                            payload.viewport ?? { width: 1440, height: 900 },
                        );
                        return sendJson(200, { ok: true, session: created.name });
                    }

                    if (action === 'sessions') {
                        const list = [...sessions.entries()].map(([name, s]) => ({
                            name,
                            url: s.page.url(),
                        }));
                        return sendJson(200, { ok: true, sessions: list });
                    }

                    const s = getSession(sessionName);
                    const { page } = s;

                    switch (action) {
                        case 'goto': {
                            const targetUrl = /^https?:\/\//.test(payload.url)
                                ? payload.url
                                : `${config.baseUrl}${payload.url.startsWith('/') ? '' : '/'}${payload.url}`;
                            const resp = await page.goto(targetUrl, {
                                waitUntil: payload.waitUntil ?? 'networkidle',
                                timeout,
                            });
                            return sendJson(200, {
                                ok: true,
                                url: page.url(),
                                status: resp?.status() ?? null,
                                title: await page.title(),
                            });
                        }
                        case 'reload': {
                            await page.reload({ waitUntil: 'networkidle', timeout });
                            return sendJson(200, { ok: true, url: page.url(), title: await page.title() });
                        }
                        case 'url':
                            return sendJson(200, { ok: true, url: page.url() });
                        case 'title':
                            return sendJson(200, { ok: true, title: await page.title() });
                        case 'viewport': {
                            await page.setViewportSize({
                                width: Number(payload.width),
                                height: Number(payload.height),
                            });
                            return sendJson(200, { ok: true, viewport: page.viewportSize() });
                        }
                        case 'click': {
                            const loc = resolveLocator(page, payload.target);
                            await loc.click({ timeout });
                            return sendJson(200, { ok: true, url: page.url() });
                        }
                        case 'dblclick': {
                            const loc = resolveLocator(page, payload.target);
                            await loc.dblclick({ timeout });
                            return sendJson(200, { ok: true, url: page.url() });
                        }
                        case 'fill': {
                            const loc = resolveLocator(page, payload.target);
                            await loc.fill(String(payload.value ?? ''), { timeout });
                            return sendJson(200, { ok: true });
                        }
                        case 'select': {
                            const loc = resolveLocator(page, payload.target);
                            const selected = await loc.selectOption(String(payload.value ?? ''), { timeout });
                            return sendJson(200, { ok: true, selected });
                        }
                        case 'check': {
                            const loc = resolveLocator(page, payload.target);
                            await loc.check({ timeout });
                            return sendJson(200, { ok: true });
                        }
                        case 'uncheck': {
                            const loc = resolveLocator(page, payload.target);
                            await loc.uncheck({ timeout });
                            return sendJson(200, { ok: true });
                        }
                        case 'press': {
                            if (
                                payload.target &&
                                (payload.target.testid ||
                                    payload.target.role ||
                                    payload.target.selector ||
                                    payload.target.text)
                            ) {
                                const loc = resolveLocator(page, payload.target);
                                await loc.press(payload.key, { timeout });
                            } else {
                                await page.keyboard.press(payload.key);
                            }
                            return sendJson(200, { ok: true });
                        }
                        case 'drag': {
                            const src = resolveLocator(page, payload.from);
                            const dst = resolveLocator(page, payload.to);
                            await src.dragTo(dst, { timeout });
                            return sendJson(200, { ok: true });
                        }
                        case 'wait': {
                            const loc = resolveLocator(page, payload.target);
                            await loc.waitFor({ state: payload.state ?? 'visible', timeout });
                            return sendJson(200, { ok: true, url: page.url() });
                        }
                        case 'wait-url': {
                            const regex = new RegExp(payload.pattern);
                            await page.waitForURL(regex, { timeout });
                            return sendJson(200, { ok: true, url: page.url() });
                        }
                        case 'text': {
                            const loc = resolveLocator(page, payload.target);
                            const text = await loc.innerText({ timeout });
                            return sendJson(200, { ok: true, text });
                        }
                        case 'value': {
                            const loc = resolveLocator(page, payload.target);
                            const value = await loc.inputValue({ timeout });
                            return sendJson(200, { ok: true, value });
                        }
                        case 'attr': {
                            const loc = resolveLocator(page, payload.target);
                            const value = await loc.getAttribute(payload.attrName, { timeout });
                            return sendJson(200, { ok: true, value });
                        }
                        case 'count': {
                            const loc = resolveLocator(page, payload.target);
                            const count = await loc.count();
                            return sendJson(200, { ok: true, count });
                        }
                        case 'visible': {
                            const loc = resolveLocator(page, payload.target);
                            const visible = await loc.isVisible();
                            return sendJson(200, { ok: true, visible });
                        }
                        case 'snapshot': {
                            const snapshot = await page.locator('body').ariaSnapshot({ timeout });
                            let savedPath = null;
                            if (payload.path) {
                                savedPath = resolveEvidencePath(config.evidenceDir, payload.path);
                                const header = `# Context Atlas ARIA Snapshot\n# url: ${page.url()}\n# title: ${await page.title()}\n# captured_at: ${new Date().toISOString()}\n\n`;
                                writeFileSync(savedPath, header + snapshot + '\n', 'utf8');
                            }
                            return sendJson(200, {
                                ok: true,
                                url: page.url(),
                                path: savedPath,
                                snapshot,
                            });
                        }
                        case 'screenshot': {
                            const targetPath = payload.path ?? `screenshot-${Date.now()}.png`;
                            const savedPath = resolveEvidencePath(config.evidenceDir, targetPath);
                            await page.screenshot({ path: savedPath, fullPage: Boolean(payload.fullPage) });
                            return sendJson(200, { ok: true, url: page.url(), path: savedPath });
                        }
                        case 'eval': {
                            const result = await page.evaluate(payload.expr);
                            return sendJson(200, { ok: true, result });
                        }
                        case 'reset-authenticator': {
                            await s.cdp.send('WebAuthn.removeVirtualAuthenticator', {
                                authenticatorId: s.authenticatorId,
                            });
                            const { authenticatorId } = await s.cdp.send('WebAuthn.addVirtualAuthenticator', {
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
                            s.authenticatorId = authenticatorId;
                            return sendJson(200, { ok: true, authenticatorId });
                        }
                        default:
                            return sendJson(400, { ok: false, error: `Unknown browser action "${action}"` });
                    }
                }

                return sendJson(404, { ok: false, error: `Unknown route ${req.method} ${req.url}` });
            } catch (err) {
                return sendJson(500, { ok: false, error: err?.message ?? String(err) });
            }
        });

        await new Promise((resolveListen, reject) => {
            rpcServer.on('error', reject);
            rpcServer.listen(socketPath, resolveListen);
        });

        // 5. Write state.json atomically last to signal readiness to `launch`
        const state = {
            ready: true,
            runId: config.runId,
            daemonPid: process.pid,
            serverPid: serverProc.pid,
            port: config.port,
            baseUrl: config.baseUrl,
            dbPath: config.dbPath,
            binPath: config.binPath,
            socketPath,
            serverLogPath,
            evidenceDir: config.evidenceDir,
            gitHead: config.gitHead,
            chromePath: chromePath ?? 'playwright-default',
            startedAt: new Date().toISOString(),
            seed: seedInfo,
        };
        writeFileSync(statePath, JSON.stringify(state, null, 2) + '\n', 'utf8');
    } catch (err) {
        writeFileSync(
            statePath,
            JSON.stringify({ ready: false, error: err?.message ?? String(err) }, null, 2) + '\n',
            'utf8',
        );
        await shutdown();
        process.exit(1);
    }
}

// ============================================================================
// Client commands
// ============================================================================
async function cmdLaunch(flags) {
    const stamp = new Date()
        .toISOString()
        .replace(/[-:T.Z]/g, '')
        .slice(0, 14);
    const runId =
        typeof flags['run-id'] === 'string' && flags['run-id'].trim()
            ? flags['run-id'].trim()
            : `run-${stamp}-${randomBytes(2).toString('hex')}`;

    const runDir = join(RUNS_ROOT, runId);
    const evidenceDir = join(EVIDENCE_ROOT, runId);
    if (existsSync(join(runDir, 'state.json'))) {
        fail(`Run "${runId}" already exists at ${runDir}. Clean it up or choose another --run-id.`);
    }

    mkdirSync(runDir, { recursive: true });
    mkdirSync(evidenceDir, { recursive: true });

    // Build frontend assets if missing or explicitly requested
    const manifestExists =
        existsSync(join(REPO_ROOT, 'public/build/manifest.json')) ||
        existsSync(join(REPO_ROOT, 'public/build/.vite/manifest.json'));
    if (!manifestExists || flags['rebuild-assets']) {
        execFileSync('npm', ['run', 'build'], { cwd: REPO_ROOT, stdio: 'inherit' });
    }

    // Build Go binary into isolated run directory unless --bin was provided
    let binPath = typeof flags.bin === 'string' ? resolve(flags.bin) : join(runDir, 'app');
    if (typeof flags.bin === 'string') {
        if (!existsSync(binPath)) fail(`Provided --bin does not exist: ${binPath}`);
    } else {
        execFileSync('go', ['build', '-o', binPath, '.'], { cwd: REPO_ROOT, stdio: 'inherit' });
    }

    const port = await freePort();
    const baseUrl = `http://localhost:${port}`; // WebAuthn requires localhost, never 127.0.0.1
    const dbPath = join(runDir, 'verify.sqlite');
    const gitExportRoot = join(runDir, 'git-exports');
    mkdirSync(gitExportRoot, { recursive: true });

    const env = {
        ...process.env,
        APP_NAME: 'Context Atlas',
        APP_ENV: 'production',
        APP_DEBUG: 'false',
        APP_URL: baseUrl,
        APP_KEY: `base64:${randomBytes(32).toString('base64')}`,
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
        WEBAUTHN_RP_NAME: 'Context Atlas',
        WEBAUTHN_RP_ORIGINS: baseUrl,
        GIT_EXPORT_ROOT: gitExportRoot,
        GITHUB_TOKEN: '',
    };

    // Run migrations synchronously against the empty SQLite DB
    execFileSync(binPath, ['migrate', '--force', '-n'], { cwd: REPO_ROOT, env, stdio: 'pipe' });

    const seed = !flags['no-seed'];
    const config = {
        runId,
        port,
        baseUrl,
        dbPath,
        binPath,
        evidenceDir,
        gitHead: gitHead(),
        seed,
    };
    writeFileSync(join(runDir, 'config.json'), JSON.stringify(config, null, 2) + '\n', 'utf8');
    writeFileSync(join(runDir, 'env.json'), JSON.stringify(env, null, 2) + '\n', 'utf8');

    const daemonLogPath = join(runDir, 'daemon.log');
    const daemonLogFd = openSync(daemonLogPath, 'a');
    const daemon = spawn(process.execPath, [SCRIPT_PATH, '_daemon', runDir], {
        cwd: REPO_ROOT,
        env: process.env,
        detached: true,
        stdio: ['ignore', daemonLogFd, daemonLogFd],
    });
    closeSync(daemonLogFd);
    daemon.unref();

    // Poll until state.json is written by the daemon
    const statePath = join(runDir, 'state.json');
    const deadline = Date.now() + 45_000;
    let state = null;
    while (Date.now() < deadline) {
        if (existsSync(statePath)) {
            state = JSON.parse(readFileSync(statePath, 'utf8'));
            break;
        }
        await new Promise((r) => setTimeout(r, 150));
    }

    if (!state || !state.ready) {
        const daemonLog = existsSync(daemonLogPath) ? readFileSync(daemonLogPath, 'utf8') : '';
        const serverLog = existsSync(join(runDir, 'server.log'))
            ? readFileSync(join(runDir, 'server.log'), 'utf8')
            : '';
        rmSync(runDir, { recursive: true, force: true });
        fail(
            `Launch failed: ${state?.error ?? 'timed out waiting for daemon'}\n--- daemon.log ---\n${daemonLog}\n--- server.log ---\n${serverLog}`,
        );
    }

    writeFileSync(CURRENT_RUN_FILE, runId + '\n', 'utf8');
    process.stdout.write(JSON.stringify(state, null, 2) + '\n');
}

async function cmdDoctor(flags) {
    const runId = resolveRunId(flags);
    const { state } = loadRunState(runId);

    const checks = {
        daemonAlive: isPidAlive(state.daemonPid),
        serverAlive: isPidAlive(state.serverPid),
        httpUp: false,
        apiVersion: null,
        dbReadable: false,
        dbCounts: null,
        gitHeadMatch: null,
        daemonDoctor: null,
    };
    const errors = [];

    if (!checks.daemonAlive) errors.push(`Daemon PID ${state.daemonPid} is not running`);
    if (!checks.serverAlive) errors.push(`Server PID ${state.serverPid} is not running`);

    try {
        const upRes = await fetch(`${state.baseUrl}/up`);
        checks.httpUp = upRes.ok;
        if (!upRes.ok) errors.push(`GET ${state.baseUrl}/up returned ${upRes.status}`);
    } catch (err) {
        errors.push(`GET ${state.baseUrl}/up failed: ${err.message}`);
    }

    try {
        const verRes = await fetch(`${state.baseUrl}/api/version`);
        if (verRes.ok) {
            checks.apiVersion = await verRes.json();
        } else {
            errors.push(`GET ${state.baseUrl}/api/version returned ${verRes.status}`);
        }
    } catch (err) {
        errors.push(`GET ${state.baseUrl}/api/version failed: ${err.message}`);
    }

    try {
        const db = new DatabaseSync(state.dbPath, { timeout: 5000 });
        db.exec('PRAGMA query_only = ON;');
        const count = (tbl) => Number(db.prepare(`SELECT count(*) AS c FROM ${tbl}`).get().c);
        checks.dbCounts = {
            users: count('users'),
            projects: count('projects'),
            documents: count('documents'),
            ephemeral_simulations: count('ephemeral_simulations'),
            tasks: count('tasks'),
            personal_access_tokens: count('personal_access_tokens'),
        };
        checks.dbReadable = true;
        db.close();
    } catch (err) {
        errors.push(`SQLite read failed (${state.dbPath}): ${err.message}`);
    }

    const currentHead = gitHead();
    checks.gitHeadMatch = { built: state.gitHead, current: currentHead, matches: state.gitHead === currentHead };

    if (checks.daemonAlive && existsSync(state.socketPath)) {
        try {
            const resp = await daemonRequest(state.socketPath, 'GET', '/doctor');
            checks.daemonDoctor = resp.data;
            if (!resp.data?.ok) {
                errors.push(`Daemon reported unhealthy: ${JSON.stringify(resp.data)}`);
            }
            if (state.seed?.seeded && !resp.data?.sessions?.admin?.authCheck?.ok) {
                errors.push(
                    `Admin browser session is not authenticated: ${JSON.stringify(resp.data?.sessions?.admin)}`,
                );
            }
        } catch (err) {
            errors.push(`Daemon socket check failed: ${err.message}`);
        }
    } else {
        errors.push(`Daemon socket missing at ${state.socketPath}`);
    }

    const healthy = errors.length === 0;
    const report = {
        healthy,
        runId: state.runId,
        baseUrl: state.baseUrl,
        dbPath: state.dbPath,
        evidenceDir: state.evidenceDir,
        checks,
        errors,
    };
    process.stdout.write(JSON.stringify(report, null, 2) + '\n');
    if (!healthy) process.exit(1);
}

async function cmdBrowser(positionals, flags) {
    const action = positionals[0];
    if (!action) fail('Usage: control-atlas.mjs browser <action> [options]');

    const runId = resolveRunId(flags);
    const { state } = loadRunState(runId);

    const target = {
        testid: typeof flags.testid === 'string' ? flags.testid : undefined,
        role: typeof flags.role === 'string' ? flags.role : undefined,
        name: typeof flags.name === 'string' ? flags.name : undefined,
        selector: typeof flags.selector === 'string' ? flags.selector : undefined,
        text: typeof flags.text === 'string' ? flags.text : undefined,
        exact: Boolean(flags.exact),
        nth: flags.nth !== undefined ? Number(flags.nth) : undefined,
        first: Boolean(flags.first),
        last: Boolean(flags.last),
    };

    const body = {
        action,
        session: typeof flags.session === 'string' ? flags.session : 'admin',
        timeout: flags.timeout ? Number(flags.timeout) : 15_000,
        target,
    };

    if (action === 'goto') {
        body.url = positionals[1] ?? flags.url;
        if (!body.url) fail('browser goto requires a path or URL');
        if (typeof flags['wait-until'] === 'string') body.waitUntil = flags['wait-until'];
    } else if (action === 'fill') {
        if (typeof flags['value-file'] === 'string') {
            body.value = readFileSync(flags['value-file'], 'utf8');
        } else {
            body.value = flags.value ?? positionals[1] ?? '';
        }
    } else if (action === 'select') {
        body.value = flags.value ?? positionals[1];
        if (body.value === undefined) fail('browser select requires --value <option>');
    } else if (action === 'press') {
        body.key = flags.key ?? positionals[1];
        if (!body.key) fail('browser press requires --key <key>');
    } else if (action === 'drag') {
        body.from = {
            testid: flags['from-testid'],
            selector: flags['from-selector'],
        };
        body.to = {
            testid: flags['to-testid'],
            selector: flags['to-selector'],
        };
        if ((!body.from.testid && !body.from.selector) || (!body.to.testid && !body.to.selector)) {
            fail('browser drag requires --from-testid/--from-selector and --to-testid/--to-selector');
        }
    } else if (action === 'wait') {
        if (typeof flags.state === 'string') body.state = flags.state;
    } else if (action === 'wait-url') {
        body.pattern = flags.pattern ?? positionals[1];
        if (!body.pattern) fail('browser wait-url requires --pattern <regex>');
    } else if (action === 'attr') {
        body.attrName = flags.name ?? flags.attr ?? positionals[1];
        if (!body.attrName) fail('browser attr requires --name <attr>');
    } else if (action === 'viewport') {
        body.width = Number(flags.width);
        body.height = Number(flags.height);
        if (!body.width || !body.height) fail('browser viewport requires --width and --height');
    } else if (action === 'snapshot' || action === 'screenshot') {
        if (typeof flags.path === 'string') body.path = flags.path;
        if (flags['full-page']) body.fullPage = true;
    } else if (action === 'eval') {
        body.expr = flags.expr ?? positionals[1];
        if (!body.expr) fail('browser eval requires --expr <js>');
    } else if (action === 'new-session') {
        body.name = flags.name ?? positionals[1];
        if (!body.name) fail('browser new-session requires --name <session>');
    }

    const resp = await daemonRequest(state.socketPath, 'POST', '/browser', body, body.timeout + 10_000);
    if (resp.status !== 200 || !resp.data?.ok) {
        fail(`browser ${action} failed: ${resp.data?.error ?? JSON.stringify(resp.data)}`);
    }

    if (action === 'snapshot' && flags.path) {
        process.stdout.write(JSON.stringify({ ok: true, url: resp.data.url, path: resp.data.path }, null, 2) + '\n');
    } else {
        process.stdout.write(JSON.stringify(resp.data, null, 2) + '\n');
    }
}

function parseMCPBody(raw) {
    const trimmed = raw.trim();
    const jsonLine = trimmed.startsWith('{')
        ? trimmed
        : (trimmed
              .split('\n')
              .find((l) => l.startsWith('data: '))
              ?.slice('data: '.length) ?? '');
    if (!jsonLine) return { rpc: null, toolResult: null };
    const rpc = JSON.parse(jsonLine);
    const content = rpc.result?.content?.[0]?.text ?? null;
    let parsedData = null;
    if (typeof content === 'string' && (content.startsWith('{') || content.startsWith('['))) {
        try {
            parsedData = JSON.parse(content);
        } catch {
            parsedData = null;
        }
    }
    return {
        rpc,
        toolResult:
            content === null
                ? null
                : {
                      isError: Boolean(rpc.result?.isError),
                      text: content,
                      data: parsedData,
                  },
    };
}

async function cmdMcp(flags) {
    const runId = resolveRunId(flags);
    const { runDir, state } = loadRunState(runId);

    const token = typeof flags.token === 'string' ? flags.token : process.env.CONTEXT_ATLAS_TOKEN;
    if (!token) fail('mcp requires --token <pat> (or CONTEXT_ATLAS_TOKEN env var)');

    const method = typeof flags.method === 'string' ? flags.method : 'tools/call';
    const args = typeof flags.args === 'string' ? JSON.parse(flags.args) : {};
    const params = method === 'tools/call' ? { name: flags.tool, arguments: args } : args;
    if (method === 'tools/call' && !flags.tool) {
        fail('mcp tools/call requires --tool <tool-name>');
    }

    let output;
    if (flags.stdio) {
        const env = { ...JSON.parse(readFileSync(join(runDir, 'env.json'), 'utf8')), CONTEXT_ATLAS_TOKEN: token };
        const initMsg = JSON.stringify({
            jsonrpc: '2.0',
            id: 1,
            method: 'initialize',
            params: {
                protocolVersion: '2025-03-26',
                capabilities: {},
                clientInfo: { name: 'control-atlas', version: '1.0' },
            },
        });
        const notifMsg = JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' });
        const callMsg = JSON.stringify({ jsonrpc: '2.0', id: 2, method, params });
        const stdinData = `${initMsg}\n${notifMsg}\n${callMsg}\n`;

        const result = await new Promise((resolveRun) => {
            const child = spawn(state.binPath, ['mcp', '--token-env', 'CONTEXT_ATLAS_TOKEN'], {
                cwd: REPO_ROOT,
                env,
                stdio: ['pipe', 'pipe', 'pipe'],
            });
            let stdout = '';
            let stderr = '';
            child.stdout.on('data', (c) => (stdout += c));
            child.stderr.on('data', (c) => (stderr += c));
            child.on('close', (code) => resolveRun({ exitCode: code ?? 0, stdout, stderr }));
            child.stdin.write(stdinData);
            child.stdin.end();
        });

        const lines = result.stdout
            .split('\n')
            .map((l) => l.trim())
            .filter(Boolean);
        const replyLine = lines.find((l) => {
            try {
                return JSON.parse(l).id === 2;
            } catch {
                return false;
            }
        });
        const parsed = replyLine ? parseMCPBody(replyLine) : { rpc: null, toolResult: null };
        output = {
            transport: 'stdio',
            exitCode: result.exitCode,
            stderr: result.stderr,
            ...parsed,
        };
    } else {
        const res = await fetch(`${state.baseUrl}/api/mcp`, {
            method: 'POST',
            headers: {
                Authorization: `Bearer ${token}`,
                'Content-Type': 'application/json',
                Accept: 'application/json, text/event-stream',
            },
            body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }),
        });
        const raw = await res.text();
        let parsed = { rpc: null, toolResult: null };
        if (res.ok) {
            try {
                parsed = parseMCPBody(raw);
            } catch {
                // non-JSON response
            }
        }
        output = {
            transport: 'http',
            httpStatus: res.status,
            ...parsed,
            ...(res.ok ? {} : { raw }),
        };
    }

    if (typeof flags.save === 'string') {
        const savedPath = resolveEvidencePath(state.evidenceDir, flags.save);
        writeFileSync(savedPath, JSON.stringify(output, null, 2) + '\n', 'utf8');
        output.savedPath = savedPath;
    }

    process.stdout.write(JSON.stringify(output, null, 2) + '\n');
}

async function cmdCli(flags) {
    const cliArgs = flags['--'];
    if (!Array.isArray(cliArgs) || cliArgs.length === 0) {
        fail('Usage: control-atlas.mjs cli [--save <path>] -- <app-command> [args...]');
    }

    const runId = resolveRunId(flags);
    const { runDir, state } = loadRunState(runId);
    const env = JSON.parse(readFileSync(join(runDir, 'env.json'), 'utf8'));

    const result = await new Promise((resolveRun) => {
        const child = spawn(state.binPath, cliArgs, {
            cwd: REPO_ROOT,
            env,
            stdio: ['ignore', 'pipe', 'pipe'],
        });
        let stdout = '';
        let stderr = '';
        child.stdout.on('data', (c) => (stdout += c));
        child.stderr.on('data', (c) => (stderr += c));
        child.on('close', (code) => resolveRun({ exitCode: code ?? 0, stdout, stderr }));
    });

    const record = {
        command: [state.binPath, ...cliArgs],
        exitCode: result.exitCode,
        stdout: result.stdout,
        stderr: result.stderr,
    };

    if (typeof flags.save === 'string') {
        const savedPath = resolveEvidencePath(state.evidenceDir, flags.save);
        writeFileSync(savedPath, JSON.stringify(record, null, 2) + '\n', 'utf8');
        record.savedPath = savedPath;
    }

    process.stdout.write(JSON.stringify(record, null, 2) + '\n');
    if (result.exitCode !== 0 && !flags['allow-nonzero']) {
        process.exit(result.exitCode);
    }
}

function cmdDb(flags) {
    const sql = typeof flags.sql === 'string' ? flags.sql : null;
    if (!sql) fail('Usage: control-atlas.mjs db --sql "<SELECT query>" [--params \'[...]\'] [--save <path>]');

    const runId = resolveRunId(flags);
    const { state } = loadRunState(runId);
    const params = typeof flags.params === 'string' ? JSON.parse(flags.params) : [];

    const db = new DatabaseSync(state.dbPath, { timeout: 5000 });
    try {
        db.exec('PRAGMA query_only = ON;');
        const rows = db
            .prepare(sql)
            .all(...params)
            .map((r) => ({ ...r }));
        const output = { runId, sql, rowCount: rows.length, rows };
        if (typeof flags.save === 'string') {
            const savedPath = resolveEvidencePath(state.evidenceDir, flags.save);
            writeFileSync(savedPath, JSON.stringify(output, null, 2) + '\n', 'utf8');
            output.savedPath = savedPath;
        }
        process.stdout.write(JSON.stringify(output, null, 2) + '\n');
    } finally {
        db.close();
    }
}

async function cmdCleanup(flags) {
    const runId = resolveRunId(flags);
    const { runDir, state } = loadRunState(runId);

    // 1. Ask daemon to shut down cleanly (closes Chromium + sends SIGTERM to exact serverPid)
    if (existsSync(state.socketPath) && isPidAlive(state.daemonPid)) {
        await daemonRequest(state.socketPath, 'POST', '/shutdown', {}, 8000).catch(() => {});
        const deadline = Date.now() + 5000;
        while (Date.now() < deadline && (isPidAlive(state.daemonPid) || isPidAlive(state.serverPid))) {
            await new Promise((r) => setTimeout(r, 100));
        }
    }

    // 2. Fallback: signal ONLY the exact PIDs started by this run (never kill by process name)
    for (const pid of [state.serverPid, state.daemonPid]) {
        if (isPidAlive(pid)) {
            try {
                process.kill(pid, 'SIGTERM');
            } catch {
                // ignore
            }
        }
    }
    const deadline = Date.now() + 3000;
    while (Date.now() < deadline && (isPidAlive(state.serverPid) || isPidAlive(state.daemonPid))) {
        await new Promise((r) => setTimeout(r, 100));
    }
    for (const pid of [state.serverPid, state.daemonPid]) {
        if (isPidAlive(pid)) {
            try {
                process.kill(pid, 'SIGKILL');
            } catch {
                // ignore
            }
        }
    }

    // 3. Remove scratch run directory ONLY — NEVER touch evidenceDir!
    rmSync(runDir, { recursive: true, force: true });

    if (existsSync(CURRENT_RUN_FILE) && readFileSync(CURRENT_RUN_FILE, 'utf8').trim() === runId) {
        unlinkSync(CURRENT_RUN_FILE);
    }

    const preservedFiles = listFilesRecursive(state.evidenceDir);
    process.stdout.write(
        JSON.stringify(
            {
                ok: true,
                cleanedRunId: runId,
                removedRunDir: runDir,
                evidencePreservedAt: state.evidenceDir,
                evidenceFiles: preservedFiles,
            },
            null,
            2,
        ) + '\n',
    );
}

// ============================================================================
// Entrypoint
// ============================================================================
const [subcommand, ...rest] = process.argv.slice(2);
if (subcommand === '_daemon') {
    await runDaemon(rest[0]);
} else {
    const { flags, positionals } = parseFlags(rest);
    switch (subcommand) {
        case 'launch':
            await cmdLaunch(flags);
            break;
        case 'doctor':
            await cmdDoctor(flags);
            break;
        case 'browser':
            await cmdBrowser(positionals, flags);
            break;
        case 'mcp':
            await cmdMcp(flags);
            break;
        case 'cli':
            await cmdCli(flags);
            break;
        case 'db':
            cmdDb(flags);
            break;
        case 'cleanup':
            await cmdCleanup(flags);
            break;
        default:
            process.stderr.write(
                [
                    'Usage: control-atlas.mjs <command> [options]',
                    '',
                    'Commands:',
                    '  launch [--run-id <id>] [--no-seed] [--bin <path>] [--rebuild-assets]',
                    '  doctor [--run-id <id>]',
                    '  browser <goto|reload|url|title|click|dblclick|fill|select|check|uncheck|press|drag|wait|wait-url|text|value|attr|count|visible|viewport|snapshot|screenshot|eval|new-session|reset-authenticator|sessions> [options]',
                    '  mcp --token <pat> [--stdio] [--method tools/call] --tool <name> [--args <json>] [--save <path>]',
                    '  cli [--save <path>] [--allow-nonzero] -- <app-subcommand> [args...]',
                    '  db --sql "<SELECT ...>" [--params <json>] [--save <path>]',
                    '  cleanup [--run-id <id>]',
                ].join('\n') + '\n',
            );
            process.exit(subcommand ? 1 : 0);
    }
}
