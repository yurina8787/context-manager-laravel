// Real-browser passkey flows against a live server, using Chrome's CDP virtual authenticator.
//
//   npm run test:e2e
//
// The test builds the frontend and the application binary when they are missing (set APP_BIN to
// reuse a binary), migrates a throwaway SQLite database and drives the full lifecycle:
// admin:bootstrap -> invitation -> passkey login -> invitation with code -> registration mode ->
// pending open-signup user -> approval -> sign count rollback.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdtempSync, readdirSync, rmSync } from 'node:fs';
import { randomBytes } from 'node:crypto';
import { createServer } from 'node:net';
import { DatabaseSync } from 'node:sqlite';
import { homedir, tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { after, before, test } from 'node:test';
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
let sessions = {};

const q = (sql, ...args) => db.prepare(sql).all(...args);
const one = (sql, ...args) => Object.values(db.prepare(sql).get(...args))[0];

const freePort = () =>
    new Promise((resolvePort) => {
        const s = createServer().listen(0, () => {
            const port = s.address().port;
            s.close(() => resolvePort(port));
        });
    });

/** Finds a Chromium: CHROME_BIN, a cached Playwright Chromium, system Chrome, or Playwright's own download. */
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

    return undefined; // Playwright's default browser, if installed
}

async function newSession(name) {
    const context = await browser.newContext({ permissions: ['clipboard-read', 'clipboard-write'] });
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
    page.responses = [];
    page.on('response', (res) => {
        if (res.request().method() !== 'GET') {
            page.responses.push({ url: new URL(res.url()).pathname, status: res.status() });
        }
    });
    sessions[name] = { context, page, cdp, authenticatorId };

    return sessions[name];
}

async function waitFor(check, message) {
    for (let i = 0; i < 100; i++) {
        if (check()) return;
        await new Promise((r) => setTimeout(r, 100));
    }
    assert.fail(message);
}

async function logout(page) {
    await page.getByTestId('logout').click();
    await page.waitForURL(`${base}/login`);
}

before(async () => {
    dir = mkdtempSync(join(tmpdir(), 'auth-e2e-'));

    bin = process.env.APP_BIN;
    if (!bin) {
        bin = join(dir, 'app');
        execFileSync('go', ['build', '-o', bin, '.'], { cwd: ROOT, stdio: 'inherit' });
    }
    if (!existsSync(join(ROOT, 'public/build/.vite/manifest.json'))) {
        execFileSync('npm', ['run', 'build'], { cwd: ROOT, stdio: 'inherit' });
    }

    const port = await freePort();
    base = `http://localhost:${port}`; // WebAuthn only works on localhost, never on 127.0.0.1
    env = {
        ...process.env,
        APP_ENV: 'production',
        APP_DEBUG: 'false',
        APP_URL: base,
        APP_KEY: `base64:${randomBytes(32).toString('base64')}`,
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
        WEBAUTHN_RP_NAME: 'Context Atlas E2E',
        WEBAUTHN_RP_ORIGINS: base,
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

    db = new DatabaseSync(join(dir, 'e2e.sqlite'), { timeout: 10_000 });
    browser = await chromium.launch({ executablePath: findChrome(), headless: true });
});

after(async () => {
    for (const { context } of Object.values(sessions)) await context.close();
    await browser?.close();
    server?.kill('SIGTERM');
    db?.close();
    if (process.env.SHOW_SERVER_LOG) console.log(serverLog);
    if (!process.env.KEEP_E2E_DIR) rmSync(dir, { recursive: true, force: true });
});

test(
    'admin:bootstrap issues one invitation, which registers the first administrator',
    { timeout: 60_000 },
    async () => {
        const out = execFileSync(bin, ['admin:bootstrap', '--email', ADMIN_EMAIL], {
            cwd: ROOT,
            env,
            encoding: 'utf8',
            stdio: ['ignore', 'pipe', 'pipe'],
        });
        const inviteUrl = out.trim().split('\n').at(-1);
        assert.match(inviteUrl, new RegExp(`^${base}/register\\?invite=`));

        const [invitation] = q('select * from invitations');
        assert.equal(invitation.system_role, 'admin');
        assert.equal(invitation.invited_by_user_id, null);
        assert.equal(invitation.token_hash.length, 64, 'only a SHA-256 hash is stored');
        assert.ok(!inviteUrl.includes(invitation.token_hash));

        const { page } = await newSession('admin');
        await page.goto(inviteUrl);
        assert.equal(await page.getByTestId('email').inputValue(), ADMIN_EMAIL, 'the invitation fills in the address');
        await page.getByTestId('name').fill('Admin Ada');
        await page.getByTestId('register').click();
        await page.waitForURL(`${base}/projects`);
        assert.match(await page.getByTestId('current-user').innerText(), /admin@example.com/);

        assert.equal(one('select system_role from users where email = ?', ADMIN_EMAIL), 'admin');
        assert.equal(one('select count(*) from passkeys'), 1);
        assert.ok(one('select used_at from invitations'), 'the invitation is consumed');

        // The command refuses once an administrator exists.
        assert.throws(
            () =>
                execFileSync(bin, ['admin:bootstrap', '--email', 'second@example.com'], {
                    cwd: ROOT,
                    env,
                    stdio: 'pipe',
                }),
            (error) => /administrator already exists/.test(String(error.stderr)),
        );
    },
);

test('the administrator signs out and back in with the passkey', { timeout: 60_000 }, async () => {
    const { page } = sessions.admin;
    await logout(page);
    await page.getByTestId('login').click();
    await page.waitForURL(`${base}/projects`);
    assert.match(await page.getByTestId('current-user').innerText(), /admin@example.com/);
    assert.equal(one("select count(*) from audit_logs where action = 'passkey.login'"), 1);
});

let memberInviteUrl;
let memberCode;

test('creating an invitation shows a one-time URL and copyable guidance', { timeout: 60_000 }, async () => {
    const { page } = sessions.admin;
    await page.goto(`${base}/admin/invitations`);
    await page.getByTestId('invite-email').fill('member@example.com');
    await page.getByTestId('with-code').check();
    await page.getByTestId('issue-invite').click();
    await page.getByTestId('disclosure').waitFor();

    memberInviteUrl = await page.getByTestId('issued-url').inputValue();
    const guidance = await page.getByTestId('issued-guidance').inputValue();
    memberCode = await page.getByTestId('issued-code').innerText();
    assert.match(memberInviteUrl, new RegExp(`^${base}/register\\?invite=`));
    assert.match(memberCode, /^\d{6}$/);
    assert.ok(guidance.includes(memberInviteUrl), 'the pasteable message carries the URL');
    assert.ok(guidance.includes(memberCode), 'and the verification code');

    await page.getByTestId('copy-url').click();
    await page.getByTestId('copied').waitFor();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), memberInviteUrl);
    await page.getByTestId('copy-guidance').click();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), guidance);

    const token = new URL(memberInviteUrl).searchParams.get('invite');
    assert.equal(
        one('select count(*) from invitations where token_hash = ?', token),
        0,
        'the plaintext token is never stored',
    );
    assert.ok(one("select verification_code_hash from invitations where email = 'member@example.com'"));

    // Shown once: after a reload the secrets are gone.
    await page.reload();
    await page.getByTestId('invitations').waitFor();
    assert.equal(await page.getByTestId('disclosure').count(), 0);
    assert.ok(!(await page.content()).includes(token));
    assert.equal(one("select count(*) from audit_logs where action = 'invitation.issued'"), 1);
});

test('the invitee registers with the link and code; the link then stops working', { timeout: 60_000 }, async () => {
    const { page } = await newSession('member');
    await page.goto(memberInviteUrl);
    await page.getByTestId('name').fill('Member Mia');
    await page.getByTestId('verification-code').fill('000000' === memberCode ? '111111' : '000000');
    await page.getByTestId('register').click();
    await page.getByTestId('error').waitFor();
    assert.match(await page.getByTestId('error').innerText(), /verification code/i);
    assert.equal(one("select count(*) from users where email = 'member@example.com'"), 0);

    await page.getByTestId('verification-code').fill(memberCode);
    await page.getByTestId('register').click();
    await page.waitForURL(`${base}/projects`);
    assert.equal(one("select status from users where email = 'member@example.com'"), 'active');
    assert.equal(await page.getByTestId('no-projects').count(), 1);
    assert.equal(await page.getByRole('link', { name: '招待' }).count(), 0, 'members see no admin navigation');
    await page.goto(`${base}/admin/users`);
    assert.match(await page.content(), /403|This action is unauthorized/);

    // The same link, in a fresh browser, is refused.
    const { page: late } = await newSession('late');
    await late.goto(memberInviteUrl);
    await late.getByTestId('name').fill('Late Lee');
    await late.getByTestId('email').fill('late@example.com');
    await late.getByTestId('register').click();
    await late.getByTestId('error').waitFor();
    assert.match(await late.getByTestId('error').innerText(), /cannot be used/i);
    assert.equal(one("select count(*) from users where email = 'late@example.com'"), 0);
});

test('a member manages passkeys but can never delete the last one', { timeout: 60_000 }, async () => {
    const { page } = sessions.member;
    await page.goto(`${base}/settings/passkeys`);
    await page.getByTestId('delete-passkey').click();
    await page.getByTestId('passkey-error').waitFor();
    assert.equal(
        one("select count(*) from passkeys where user_id = (select id from users where email = 'member@example.com')"),
        1,
    );

    // The first authenticator already holds this account's credential and would refuse the
    // exclude-list, so plug in a fresh "second device".
    const { cdp, authenticatorId } = sessions.member;
    await cdp.send('WebAuthn.removeVirtualAuthenticator', { authenticatorId });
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
    await page.getByTestId('new-passkey-name').fill('Second device');
    await page.getByTestId('add-passkey').click();
    await page.getByTestId('passkey-name').filter({ hasText: 'Second device' }).waitFor();
    assert.equal(
        one("select count(*) from passkeys where user_id = (select id from users where email = 'member@example.com')"),
        2,
    );
    await page.getByTestId('delete-passkey').last().click();
    await waitFor(
        () =>
            one(
                "select count(*) from passkeys where user_id = (select id from users where email = 'member@example.com')",
            ) === 1,
        'one passkey should be deleted',
    );
    await logout(page);
});

test('the administrator switches registration to open signup', { timeout: 60_000 }, async () => {
    const { page } = sessions.admin;
    await page.goto(`${base}/admin/settings`);
    await page.getByTestId('mode-open-signup').check();
    await page.getByTestId('save-settings').click();
    await page.getByTestId('saved').waitFor();
    assert.equal(one('select value from app_settings where "key" = \'registration_mode\''), 'open_signup');
    assert.equal(one("select count(*) from audit_logs where action = 'settings.registration_mode_changed'"), 1);
});

test(
    'an open-signup user is pending and locked out until the administrator approves',
    { timeout: 90_000 },
    async () => {
        const { page } = await newSession('walkin');
        await page.goto(`${base}/register`);
        await page.getByTestId('name').fill('Walk In');
        await page.getByTestId('email').fill('walkin@example.com');
        await page.getByTestId('register').click();
        await page.waitForURL(`${base}/login?status=pending`);
        await page.getByTestId('pending-notice').waitFor();
        assert.deepEqual(
            q("select status, system_role from users where email = 'walkin@example.com'").map((r) => ({ ...r })),
            [{ status: 'pending', system_role: 'member' }],
        );

        // The passkey exists, but a pending account cannot sign in or open any page.
        await page.getByTestId('login').click();
        await page.getByTestId('error').waitFor();
        assert.equal(new URL(page.url()).pathname, '/login');
        await page.goto(`${base}/projects`);
        assert.equal(new URL(page.url()).pathname, '/login');

        // The administrator approves from the users page.
        const admin = sessions.admin.page;
        await admin.goto(`${base}/admin/users`);
        await admin.getByTestId('user-walkin@example.com').getByTestId('approve').click();
        await waitFor(
            () => one("select status from users where email = 'walkin@example.com'") === 'active',
            'the user should be approved',
        );
        assert.equal(one("select count(*) from audit_logs where action = 'user.approved'"), 1);

        await page.goto(`${base}/login`);
        await page.getByTestId('login').click();
        await page.waitForURL(`${base}/projects`);
        assert.match(await page.getByTestId('current-user').innerText(), /walkin@example.com/);
    },
);

test('a rolled-back sign count is rejected and audited', { timeout: 90_000 }, async () => {
    const { page, cdp, authenticatorId } = sessions.walkin;
    await logout(page);
    await page.getByTestId('login').click();
    await page.waitForURL(`${base}/projects`);
    await logout(page);

    const stored = one(
        "select sign_count from passkeys where user_id = (select id from users where email = 'walkin@example.com')",
    );
    assert.ok(stored >= 1, `the counter should have moved, got ${stored}`);
    const { credentials } = await cdp.send('WebAuthn.getCredentials', { authenticatorId });
    assert.equal(credentials.length, 1);

    // CDP has no setSignCount: restore the credential with a lower counter, like a restored backup.
    await cdp.send('WebAuthn.removeCredential', { authenticatorId, credentialId: credentials[0].credentialId });
    await cdp.send('WebAuthn.addCredential', { authenticatorId, credential: { ...credentials[0], signCount: 0 } });

    await page.getByTestId('login').click();
    await page.getByTestId('error').waitFor();
    assert.match(await page.getByTestId('error').innerText(), /rejected/i);
    assert.equal(page.responses.filter((r) => r.url === '/passkeys/login/verify').at(-1).status, 403);
    assert.equal(one("select count(*) from audit_logs where action = 'passkey.clone_detected'"), 1);
    assert.equal(
        one(
            "select sign_count from passkeys where user_id = (select id from users where email = 'walkin@example.com')",
        ),
        stored,
        'the stored high-water mark is kept',
    );
    await page.goto(`${base}/projects`);
    assert.equal(new URL(page.url()).pathname, '/login', 'no session was established');

    // The administrator sees the event in the audit log.
    const admin = sessions.admin.page;
    await admin.goto(`${base}/admin/audit-logs`);
    assert.match(await admin.getByTestId('audit-logs').innerText(), /passkey\.clone_detected/);
});

test('HTML pages restrict iframe navigation to the same origin', { timeout: 30_000 }, async () => {
    for (const path of ['/login', '/register']) {
        const res = await fetch(`${base}${path}`, { headers: { Accept: 'text/html' } });
        assert.equal(res.headers.get('content-security-policy'), "frame-src 'self' about:");
    }
});
