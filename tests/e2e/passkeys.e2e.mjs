// Real-browser passkey flows against a live server, using Chrome's CDP virtual authenticator.
//   npm run build && go build -o /tmp/app-bin . && node --test tests/e2e/passkeys.e2e.mjs
import assert from 'node:assert/strict';
import { createHash, randomBytes } from 'node:crypto';
import { spawn, execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { DatabaseSync } from 'node:sqlite';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright-core';

const BIN = process.env.APP_BIN ?? join(tmpdir(), 'passkeys-app-bin');
const CHROME = process.env.CHROME_BIN ?? '/usr/bin/google-chrome';

let server,
    browser,
    dir,
    db,
    base,
    serverLog = '';
const report = { timings: {}, notes: [] };

const sha256 = (s) => createHash('sha256').update(s).digest('hex');
const freePort = () =>
    new Promise((res) => {
        const s = createServer().listen(0, () => {
            const p = s.address().port;
            s.close(() => res(p));
        });
    });
const q = (sql, ...args) => db.prepare(sql).all(...args);
const one = (sql, ...args) => Object.values(db.prepare(sql).get(...args))[0];
const setMode = (mode) => db.prepare("update app_settings set value = ? where name = 'registration_mode'").run(mode);
const stats = (xs) => {
    const s = [...xs].sort((a, b) => a - b);
    const f = (p) => s[Math.min(s.length - 1, Math.floor(s.length * p))];
    return {
        n: s.length,
        min: +s[0].toFixed(1),
        p50: +f(0.5).toFixed(1),
        p95: +f(0.95).toFixed(1),
        max: +s.at(-1).toFixed(1),
    };
};

function invite({ ttlMs = 3600_000 } = {}) {
    const token = randomBytes(24).toString('base64url');
    const now = new Date().toISOString();
    db.prepare('insert into invitations (token_hash, expires_at, created_at, updated_at) values (?, ?, ?, ?)').run(
        sha256(token),
        new Date(Date.now() + ttlMs).toISOString(),
        now,
        now,
    );
    return token;
}

async function newPage(opts = {}) {
    const context = await browser.newContext();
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
            ...opts,
        },
    });
    page.requests = [];
    page.on('request', async (req) => {
        if (req.method() === 'POST')
            page.requests.push({ url: new URL(req.url()).pathname, headers: await req.allHeaders() });
    });
    page.responses = [];
    page.on('response', (res) => {
        if (res.request().method() === 'POST')
            page.responses.push({ url: new URL(res.url()).pathname, status: res.status(), at: performance.now() });
    });
    return { context, page, cdp, authenticatorId };
}

async function fillRegistration(page, { name, email, token }) {
    await page.goto(`${base}/passkeys/register${token ? `?invite=${token}` : ''}`);
    await page.getByTestId('name').fill(name);
    await page.getByTestId('email').fill(email);
    if (!token) await page.getByTestId('invite').fill('');
}

before(async () => {
    dir = mkdtempSync(join(tmpdir(), 'passkeys-e2e-'));
    const port = await freePort();
    base = `http://localhost:${port}`;
    const env = {
        ...process.env,
        APP_ENV: 'production',
        APP_DEBUG: 'false',
        APP_URL: base,
        APP_KEY: execFileSync(BIN, ['key:generate', '--show'], { encoding: 'utf8' }).trim(),
        DATABASE_URL: `sqlite:${join(dir, 'e2e.sqlite')}`,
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
    };
    execFileSync(BIN, ['migrate', '--force', '-n'], { env, stdio: 'pipe' });
    server = spawn(BIN, [], { env, stdio: ['ignore', 'pipe', 'pipe'] });
    server.stdout.on('data', (d) => (serverLog += d));
    server.stderr.on('data', (d) => (serverLog += d));
    for (let i = 0; i < 100; i++) {
        try {
            if ((await fetch(`${base}/up`)).ok) break;
        } catch {}
        await new Promise((r) => setTimeout(r, 100));
    }
    db = new DatabaseSync(join(dir, 'e2e.sqlite'), { timeout: 10_000 });
    browser = await chromium.launch({ executablePath: CHROME, headless: true });
});

after(async () => {
    console.log('\n=== REPORT ===\n' + JSON.stringify(report, null, 2));
    await browser?.close();
    server?.kill('SIGTERM');
    db?.close();
    if (!process.env.KEEP_E2E_DIR) rmSync(dir, { recursive: true, force: true });
    if (process.env.SHOW_SERVER_LOG) console.log(serverLog);
});

let session; // the registered user's browser, reused by the login tests

test('a) register with a valid invite token, then land signed in', async () => {
    const token = invite();
    session = await newPage();
    const { page } = session;
    await fillRegistration(page, { name: 'Ada', email: 'ada@example.com', token });
    await page.getByTestId('register').click();
    await page.waitForURL(`${base}/dashboard`);
    assert.match(await page.getByTestId('whoami').innerText(), /ada@example.com/);

    assert.equal(one('select count(*) from users'), 1);
    assert.equal(one('select count(*) from passkeys'), 1);
    const [inv] = q('select * from invitations');
    assert.equal(inv.token_hash, sha256(token));
    assert.notEqual(inv.token_hash, token);
    assert.ok(inv.used_at && inv.used_by_user_id, 'invite consumed');
    assert.equal(one("select count(*) from audit_logs where event = 'passkey.registered'"), 1);

    const posts = page.requests.filter((r) => r.url.startsWith('/passkeys/register'));
    assert.equal(posts.length, 2);
    for (const p of posts)
        report.notes.push(
            `${p.url}: sec-fetch-site=${p.headers['sec-fetch-site']} x-xsrf-token=${p.headers['x-xsrf-token'] ? 'sent' : 'absent'} accept=${p.headers.accept}`,
        );
    assert.ok(
        posts.every((p) => p.headers['sec-fetch-site'] === 'same-origin'),
        'Chrome sends Sec-Fetch-Site on http://localhost',
    );
    report.timings.register = await page.evaluate(() => window.__passkeyTimings?.register);
    // Dashboard needs the session cookie to be rotated: a fresh GET still works.
    await page.reload();
    assert.match(await page.getByTestId('whoami').innerText(), /Ada/);
});

test('b) login with the registered passkey (10 round trips for timings)', async () => {
    const { page } = session;
    const runs = { challengeMs: [], authenticatorMs: [], verifyMs: [], total: [] };
    for (let i = 0; i < 10; i++) {
        await page.getByTestId('logout').click();
        await page.waitForURL(`${base}/login`);
        await page.getByTestId('login').click();
        const t0 = performance.now();
        await page.waitForURL(`${base}/dashboard`);
        runs.total.push(performance.now() - t0);
        assert.match(await page.getByTestId('whoami').innerText(), /ada@example.com/);
        const t = await page.evaluate(() => window.__passkeyTimings?.login);
        runs.challengeMs.push(t.challengeMs);
        runs.authenticatorMs.push(t.authenticatorMs);
        runs.verifyMs.push(t.verifyMs);
    }
    report.timings.login = {
        challengeMs: stats(runs.challengeMs),
        authenticatorMs: stats(runs.authenticatorMs),
        verifyMs: stats(runs.verifyMs),
        clickToDashboardMs: stats(runs.total),
    };
    assert.equal(one("select count(*) from audit_logs where event = 'passkey.login'"), 10);
    // Chrome's virtual authenticator reports counter=1 at registration and +1 per assertion.
    assert.equal(one('select sign_count from passkeys'), 11, 'stored sign_count follows the virtual authenticator');
});

test('c) sign count rollback is rejected and audited', async () => {
    const { page, cdp, authenticatorId } = session;
    await page.getByTestId('logout').click();
    await page.waitForURL(`${base}/login`);

    const stored = one('select sign_count from passkeys');
    const { credentials } = await cdp.send('WebAuthn.getCredentials', { authenticatorId });
    assert.equal(credentials.length, 1);
    const c = credentials[0];
    report.notes.push(`CDP getCredentials signCount=${c.signCount} (DB ${stored})`);
    await assert.rejects(
        cdp.send('WebAuthn.setSignCount', { authenticatorId, credentialId: c.credentialId, signCount: 0 }),
        /not found|wasn't found/i,
    );
    report.notes.push(
        'CDP has no WebAuthn.setSignCount; rolling back via removeCredential + addCredential(signCount lower)',
    );

    // Roll the authenticator back to a count below what the server stored.
    await cdp.send('WebAuthn.removeCredential', { authenticatorId, credentialId: c.credentialId });
    await cdp.send('WebAuthn.addCredential', { authenticatorId, credential: { ...c, signCount: 2 } });

    await page.getByTestId('login').click();
    await page.getByTestId('error').waitFor();
    assert.match(await page.getByTestId('error').innerText(), /rejected/i);
    assert.equal(page.url(), `${base}/login`);
    const last = page.responses.filter((r) => r.url === '/passkeys/login/verify').at(-1);
    assert.equal(last.status, 403);
    assert.equal(one("select count(*) from audit_logs where event = 'passkey.clone_detected'"), 1);
    const [log] = q("select metadata from audit_logs where event = 'passkey.clone_detected'");
    report.notes.push(`clone_detected metadata: ${log.metadata}`);
    assert.equal(one('select sign_count from passkeys'), stored, 'stored high-water mark is kept');
    await page.goto(`${base}/dashboard`);
    assert.equal(new URL(page.url()).pathname, '/login', 'no session was established');

    // The authenticator moves past the stored count again: login recovers.
    const { credentials: now } = await cdp.send('WebAuthn.getCredentials', { authenticatorId });
    await cdp.send('WebAuthn.removeCredential', { authenticatorId, credentialId: now[0].credentialId });
    await cdp.send('WebAuthn.addCredential', { authenticatorId, credential: { ...now[0], signCount: stored + 5 } });
    await page.getByTestId('login').click();
    await page.waitForURL(`${base}/dashboard`);
    assert.equal(one('select sign_count from passkeys'), stored + 6);
    report.notes.push(`recovery: authenticator count ${stored + 5} -> assertion ${stored + 6} accepted`);
});

test('d1) invite_only: challenge without a valid invite is 403 and no credential is created', async () => {
    setMode('invite_only');
    const users = one('select count(*) from users');
    for (const token of [undefined, 'not-a-real-token']) {
        const s = await newPage();
        await fillRegistration(s.page, { name: 'Eve', email: 'eve@example.com', token });
        if (token) await s.page.getByTestId('invite').fill(token);
        await s.page.getByTestId('register').click();
        await s.page.getByTestId('error').waitFor();
        assert.match(await s.page.getByTestId('error').innerText(), /invitation only/i);
        const res = s.page.responses.filter((r) => r.url === '/passkeys/register/challenge');
        assert.deepEqual(
            res.map((r) => r.status),
            [403],
        );
        assert.equal(
            s.page.responses.some((r) => r.url === '/passkeys/register/verify'),
            false,
            'verify was never called',
        );
        const { credentials } = await s.cdp.send('WebAuthn.getCredentials', { authenticatorId: s.authenticatorId });
        assert.equal(credentials.length, 0, 'the authenticator was never asked to create a key');
        await s.context.close();
    }
    assert.equal(one('select count(*) from users'), users);
});

test('d2) challenge under open_signup, admin flips to invite_only before verify: 403 and no user', async () => {
    setMode('open_signup');
    const users = one('select count(*) from users');
    const s = await newPage();
    await fillRegistration(s.page, { name: 'Mallory', email: 'mallory@example.com' });
    await s.page.route('**/passkeys/register/verify', async (route) => {
        setMode('invite_only'); // the admin closes registration while the browser is mid-ceremony
        await route.continue();
    });
    await s.page.getByTestId('register').click();
    await s.page.getByTestId('error').waitFor();
    assert.match(await s.page.getByTestId('error').innerText(), /invitation only/i);
    const statuses = s.page.responses
        .filter((r) => r.url.startsWith('/passkeys/register'))
        .map((r) => [r.url, r.status]);
    assert.deepEqual(statuses, [
        ['/passkeys/register/challenge', 200],
        ['/passkeys/register/verify', 403],
    ]);
    assert.equal(one('select count(*) from users'), users);
    assert.equal(one("select count(*) from users where email = 'mallory@example.com'"), 0);
    assert.equal(one('select count(*) from passkeys where user_id not in (select id from users)'), 0);
    assert.ok(one("select count(*) from audit_logs where event = 'passkey.register_rejected'") >= 1);
    await s.context.close();
});

test('d3) 8 browsers race to consume one invite: exactly one wins, no 5xx', async () => {
    setMode('invite_only');
    const N = 8;
    const token = invite();
    const users = one('select count(*) from users');
    const racers = await Promise.all(
        Array.from({ length: N }, async (_, i) => {
            const s = await newPage();
            await fillRegistration(s.page, { name: `Racer ${i}`, email: `racer${i}@example.com`, token });
            return s;
        }),
    );

    // Hold every verify request at a barrier so all N are past the challenge gate (valid invite) before any commits.
    let arrived = 0;
    let release;
    const gate = new Promise((r) => (release = r));
    await Promise.all(
        racers.map((s) =>
            s.page.route('**/passkeys/register/verify', async (route) => {
                if (++arrived === N) release();
                await gate;
                await route.continue();
            }),
        ),
    );
    await Promise.all(racers.map((s) => s.page.getByTestId('register').click()));
    await Promise.all(
        racers.map((s) =>
            s.page.locator('[data-testid=error], [data-testid=whoami]').first().waitFor({ timeout: 15_000 }),
        ),
    );

    const verifyStatuses = racers.map(
        (s) => s.page.responses.find((r) => r.url === '/passkeys/register/verify')?.status,
    );
    const tally = Object.fromEntries(
        [...new Set(verifyStatuses)].map((st) => [st, verifyStatuses.filter((x) => x === st).length]),
    );
    report.notes.push(`race verify statuses: ${JSON.stringify(tally)}`);
    assert.equal(tally[200], 1, `exactly one 200, got ${JSON.stringify(tally)}`);
    assert.equal(tally[409], N - 1);
    assert.equal(
        Object.keys(tally).some((s) => Number(s) >= 500),
        false,
    );
    assert.equal(one('select count(*) from users'), users + 1);
    const [inv] = q('select * from invitations where token_hash = ?', sha256(token));
    assert.ok(inv.used_by_user_id);
    assert.equal(one('select count(*) from users where id = ?', inv.used_by_user_id), 1);
    assert.equal(one("select count(*) from users where email like 'racer%@example.com'"), 1);
    for (const s of racers) await s.context.close();
});

test('f) CSRF without Sec-Fetch-Site: XSRF-TOKEN cookie echoed in X-XSRF-TOKEN is accepted, no token is 403', async () => {
    const { context } = session;
    const cookies = await context.cookies(base);
    const xsrf = cookies.find((c) => c.name === 'XSRF-TOKEN');
    assert.ok(xsrf, 'XSRF-TOKEN cookie is set on web responses');
    const cookie = cookies.map((c) => `${c.name}=${c.value}`).join('; ');
    const post = (headers) =>
        fetch(`${base}/passkeys/login/challenge`, {
            method: 'POST',
            headers: { cookie, accept: 'application/json', ...headers },
        });
    // Node's fetch sends no Sec-Fetch-Site, like an old browser or a plain-HTTP non-localhost origin.
    const missing = await post({});
    assert.equal(missing.status, 403);
    assert.equal(missing.headers.get('x-csrf-error'), 'token-mismatch');
    const ok = await post({ 'x-xsrf-token': decodeURIComponent(xsrf.value) });
    assert.equal(ok.status, 200);
    report.notes.push(
        `XSRF-TOKEN cookie value is encrypted (${xsrf.value.length} chars); echoing it in X-XSRF-TOKEN works`,
    );
});

test('e) server log has no 5xx or panics', () => {
    assert.doesNotMatch(serverLog, /panic|level=ERROR|SQLITE_BUSY|database is locked/i, serverLog.slice(-2000));
});
