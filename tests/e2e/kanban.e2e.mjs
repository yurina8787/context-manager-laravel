// Real-browser Kanban task board E2E suite against the compiled Context Atlas binary: manual tasks
// linked to documents and diagram nodes, filters, drag-and-drop persistence, GitHub repository
// configuration, and the 1-click jump to a linked ER table or Statechart state.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { existsSync, mkdtempSync, readdirSync, rmSync } from 'node:fs';
import { createServer as createNetServer } from 'node:net';
import { homedir, tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { after, before, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const ADMIN_EMAIL = 'admin@example.com';
const DOC_TITLE = '注文と支払いの状態遷移';

let server;
let browser;
let context;
let page;
let dir;
let db;
let base;
let serverLog = '';
let projectSlug = '';
let projectId = 0;
let adminId = 0;
let docId = 0;

const one = (sql, ...args) => Object.values(db.prepare(sql).get(...args) ?? { v: undefined })[0];

const freePort = () =>
    new Promise((resolvePort) => {
        const s = createNetServer().listen(0, () => {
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

async function waitFor(check, message, timeoutMs = 10_000) {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
        if (await check()) return;
        await new Promise((r) => setTimeout(r, 100));
    }
    assert.fail(message);
}

async function openBoard() {
    await page.goto(`${base}/projects/${projectSlug}`);
    await page.getByTestId('workspace-grid').waitFor();
    await page.getByTestId('stage-tab-tasks').click();
    await page.getByTestId('kanban-board').waitFor();
}

const visibleCards = () => page.locator('[data-testid^="task-card-"]').count();

async function createTask({ title, node, assignee }) {
    await page.getByTestId('kanban-new-task').click();
    await page.getByTestId('task-modal').waitFor();
    await page.getByTestId('task-title-input').fill(title);
    await page.getByTestId('task-doc-select').selectOption(String(docId));
    await page.getByTestId('task-node-input').fill(node);
    if (assignee) await page.getByTestId('task-assignee-select').selectOption(String(assignee));
    await page.getByTestId('task-save-button').click();
    await page.getByTestId('task-modal').waitFor({ state: 'detached' });
    await waitFor(async () => one('select id from tasks where title = ?', title) !== undefined, `${title} not stored`);
    const id = one('select id from tasks where title = ?', title);
    await page.getByTestId(`task-card-${id}`).waitFor();
    return id;
}

before(async () => {
    dir = mkdtempSync(join(tmpdir(), 'kanban-e2e-'));

    let bin = process.env.APP_BIN;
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
    const env = {
        ...process.env,
        APP_ENV: 'production',
        APP_DEBUG: 'false',
        APP_URL: base,
        APP_KEY: `base64:${randomBytes(32).toString('base64')}`,
        DATABASE_URL: `sqlite:${join(dir, 'kanban-e2e.sqlite')}`,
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
        WEBAUTHN_RP_NAME: 'Context Atlas Kanban E2E',
        WEBAUTHN_RP_ORIGINS: base,
        GITHUB_TOKEN: '',
    };

    execFileSync(bin, ['migrate', '--force', '-n'], { cwd: ROOT, env, stdio: 'pipe' });
    server = spawn(bin, [], { cwd: ROOT, env, stdio: ['ignore', 'pipe', 'pipe'] });
    server.stdout.on('data', (d) => (serverLog += d));
    server.stderr.on('data', (d) => (serverLog += d));

    for (let i = 0; i < 100; i++) {
        try {
            if ((await fetch(`${base}/up`)).ok) break;
        } catch {
            // not listening yet
        }
        await new Promise((r) => setTimeout(r, 100));
    }

    db = new DatabaseSync(join(dir, 'kanban-e2e.sqlite'), { timeout: 10_000 });
    browser = await chromium.launch({ executablePath: findChrome(), headless: true });

    // Bootstrap an admin and register them with a virtual passkey.
    const out = execFileSync(bin, ['admin:bootstrap', '--email', ADMIN_EMAIL], {
        cwd: ROOT,
        env,
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'pipe'],
    });
    const inviteUrl = out.trim().split('\n').at(-1);
    context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    page = await context.newPage();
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
    await page.goto(inviteUrl);
    await page.getByTestId('name').fill('Admin Ada');
    await page.getByTestId('register').click();
    await page.waitForURL(`${base}/projects`);

    await page.getByTestId('project-name').fill('Kanban Core');
    await page.getByTestId('create-project').click();
    await page.waitForURL(new RegExp(`^${base}/projects/kanban-core$`));
    projectSlug = 'kanban-core';
    projectId = one('select id from projects where slug = ?', projectSlug);
    adminId = one('select id from users where email = ?', ADMIN_EMAIL);

    // A formal document with a Statechart (Pending -> Paid) and a database ER table (Order).
    const body = [
        '## 支払いの状態遷移',
        '',
        '```mermaid',
        'stateDiagram-v2',
        '    [*] --> Pending',
        '    Pending --> Paid : 支払い完了',
        '    Paid --> [*]',
        '```',
        '',
        '```er',
        JSON.stringify([
            {
                name: 'Order',
                kind: 'table',
                logicalName: '注文',
                fields: [
                    { name: 'id', type: 'bigint', key: 'pk' },
                    { name: 'status', type: 'text' },
                ],
            },
        ]),
        '```',
    ].join('\n');
    const now = new Date().toISOString();
    db.prepare(
        `insert into documents (
            project_id, slug, title, summary, category, status, format, tags, evidence, body,
            created_by_user_id, created_by_name, updated_by_user_id, updated_by_name, created_at, updated_at
        ) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
    ).run(
        projectId,
        'order-payment',
        DOC_TITLE,
        '注文テーブルと支払い状態',
        'flow',
        'active',
        'markdown',
        JSON.stringify(['kanban']),
        JSON.stringify(['issue:#7']),
        body,
        adminId,
        'Admin Ada',
        adminId,
        'Admin Ada',
        now,
        now,
    );
    docId = one('select id from documents where slug = ?', 'order-payment');

    // A card a GitHub sync would have created, so source filters and badges have something to show.
    db.prepare(
        `insert into tasks (
            project_id, title, description, status, source, external_number, external_url, position,
            created_by_user_id, created_by_name, updated_by_user_id, updated_by_name, created_at, updated_at
        ) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
    ).run(
        projectId,
        'GitHub から来た不具合',
        'issue body',
        'backlog',
        'github_issue',
        12,
        'https://github.com/acme/atlas/issues/12',
        0,
        adminId,
        'Admin Ada (via GitHub sync)',
        adminId,
        'Admin Ada (via GitHub sync)',
        now,
        now,
    );
});

after(async () => {
    await context?.close();
    await browser?.close();
    server?.kill('SIGTERM');
    db?.close();
    if (process.env.SHOW_SERVER_LOG) console.log(serverLog);
    if (!process.env.KEEP_E2E_DIR) rmSync(dir, { recursive: true, force: true });
});

let orderTaskId = 0;
let paidTaskId = 0;

test(
    'creates linked tasks, filters the board, and drags a card across columns with persistence',
    { timeout: 90_000 },
    async () => {
        await openBoard();
        for (const status of ['backlog', 'todo', 'in_progress', 'review', 'done']) {
            await page.getByTestId(`kanban-col-${status}`).waitFor();
        }
        assert.equal(await page.getByTestId('kanban-col-count-backlog').innerText(), '1');

        // The GitHub card shows a safe external badge.
        const githubTaskId = one('select id from tasks where external_number = 12');
        const badge = page.getByTestId(`task-source-${githubTaskId}`);
        assert.equal((await badge.innerText()).trim(), 'Issue #12');
        assert.equal(await badge.getAttribute('href'), 'https://github.com/acme/atlas/issues/12');
        assert.equal(await badge.getAttribute('rel'), 'noreferrer noopener');
        assert.equal(await badge.getAttribute('target'), '_blank');

        orderTaskId = await createTask({ title: '注文テーブルに索引を追加', node: 'Order', assignee: adminId });
        paidTaskId = await createTask({ title: '支払い完了の通知', node: 'Paid' });
        assert.equal(await page.getByTestId('kanban-col-count-todo').innerText(), '2');
        assert.equal(one('select linked_doc_id from tasks where id = ?', orderTaskId), docId);
        assert.equal(one('select linked_node from tasks where id = ?', paidTaskId), 'Paid');
        assert.equal(one('select created_by_name from tasks where id = ?', orderTaskId), 'Admin Ada');
        assert.match(await page.getByTestId(`task-card-${orderTaskId}`).innerText(), /注文と支払いの状態遷移/);
        assert.match(await page.getByTestId(`task-assignee-${orderTaskId}`).innerText(), /Admin Ada/);
        assert.equal(
            one("select count(*) from audit_logs where action = 'task.created'"),
            2,
            'each created task is audited',
        );

        // Filters: source, status, assignee, and search.
        assert.equal(await visibleCards(), 3);
        await page.getByTestId('kanban-filter-source').selectOption('github_issue');
        assert.equal(await visibleCards(), 1);
        await page.getByTestId('kanban-filter-source').selectOption('manual');
        assert.equal(await visibleCards(), 2);
        await page.getByTestId('kanban-filter-source').selectOption('all');

        await page.getByTestId('kanban-filter-status').selectOption('backlog');
        assert.equal(await page.getByTestId('kanban-col-todo').count(), 0);
        assert.equal(await visibleCards(), 1);
        await page.getByTestId('kanban-filter-status').selectOption('all');

        await page.getByTestId('kanban-filter-assignee').selectOption(String(adminId));
        assert.equal(await visibleCards(), 1);
        await page.getByTestId(`task-card-${orderTaskId}`).waitFor();
        await page.getByTestId('kanban-filter-assignee').selectOption('none');
        assert.equal(await visibleCards(), 2);
        await page.getByTestId('kanban-filter-assignee').selectOption('all');

        await page.getByTestId('kanban-filter-search').fill('#12');
        assert.equal(await visibleCards(), 1);
        await page.getByTestId('kanban-filter-search').fill('');
        assert.equal(await visibleCards(), 3);

        // Drag the Paid task from Todo into the empty Review column.
        await page.getByTestId(`task-card-${paidTaskId}`).dragTo(page.getByTestId('kanban-col-review'));
        await waitFor(
            async () => one('select status from tasks where id = ?', paidTaskId) === 'review',
            'dragged card should be stored in review',
        );
        assert.equal(one('select position from tasks where id = ?', paidTaskId), 0);
        assert.equal(one('select position from tasks where id = ?', orderTaskId), 0, 'todo column is compacted');
        assert.equal(await page.getByTestId('kanban-col-count-review').innerText(), '1');
        assert.equal(one("select count(*) from audit_logs where action = 'task.moved'"), 1);

        // The keyboard-accessible quick move sends it one column back.
        await page.getByTestId(`task-move-left-${paidTaskId}`).click();
        await waitFor(
            async () => one('select status from tasks where id = ?', paidTaskId) === 'in_progress',
            'quick move should store in_progress',
        );

        // The board survives a reload.
        await openBoard();
        assert.equal(await page.getByTestId(`task-card-${paidTaskId}`).getAttribute('data-task-status'), 'in_progress');
        assert.equal(await page.getByTestId('kanban-col-count-in_progress').innerText(), '1');
        assert.equal(await page.getByTestId('kanban-col-count-todo').innerText(), '1');
    },
);

test('owners configure the GitHub repository with validation', { timeout: 60_000 }, async () => {
    await openBoard();
    assert.equal(await page.getByTestId('github-sync-button').count(), 0, 'no sync button before a repository is set');

    await page.getByTestId('github-repo-input').fill('https://evil.test/acme/atlas');
    await page.getByTestId('github-repo-save').click();
    await page.getByTestId('kanban-message').waitFor();
    assert.equal(one('select github_repo from projects where id = ?', projectId), null);

    await page.getByTestId('github-repo-input').fill('acme/atlas');
    await page.getByTestId('github-repo-save').click();
    await page.getByTestId('github-sync-button').waitFor();
    assert.equal(one('select github_repo from projects where id = ?', projectId), 'acme/atlas');
    assert.equal(await page.getByTestId('github-repo-link').getAttribute('href'), 'https://github.com/acme/atlas');
});

test('1-click jump opens the linked ER table and the linked Statechart state', { timeout: 60_000 }, async () => {
    await openBoard();

    await page.getByTestId(`task-jump-${orderTaskId}`).click();
    await page.getByTestId('er-canvas-data').waitFor();
    assert.equal(await page.getByTestId('stage-tab-data-er').getAttribute('aria-selected'), 'true');
    await waitFor(
        async () => (await page.getByTestId('er-entity-Order').getAttribute('data-ai-highlighted')) === 'true',
        'Order should be outlined after the jump',
    );

    await page.getByTestId('stage-tab-tasks').click();
    await page.getByTestId(`task-jump-${paidTaskId}`).click();
    await page.getByTestId('document-stage').waitFor();
    assert.equal(await page.getByTestId('stage-tab-visual').getAttribute('aria-selected'), 'true');
    assert.equal((await page.getByTestId('active-doc-title').innerText()).trim(), DOC_TITLE);
    const highlighted = page.locator('[data-testid="document-stage"] [data-ai-highlighted="true"]');
    await waitFor(async () => (await highlighted.count()) > 0, 'the Paid state should be outlined after the jump');
    assert.match(await highlighted.first().textContent(), /Paid/);
});
