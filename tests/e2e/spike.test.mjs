import assert from 'node:assert/strict';
import { writeFileSync } from 'node:fs';
import http from 'node:http';
import { after, before, describe, test } from 'node:test';

import { chromium } from 'playwright-core';

const BASE = process.env.BASE_URL ?? 'http://localhost:8123';
const CHROME = process.env.CHROME_PATH ?? '/home/neko/.cache/ms-playwright/chromium-1243/chrome-linux64/chrome';
const EXTERNAL_PORT = 9099;
const REPORT = process.env.E2E_REPORT;
const report = {};

let browser;
const external = { hits: [] };
let externalServer;

const api = async (path, init) => (await fetch(`${BASE}/api${path}`, init)).json();
const state = () => api('/spike/state');
const reset = () => api('/spike/reset', { method: 'POST' });

before(async () => {
    browser = await chromium.launch({ executablePath: CHROME, args: ['--no-sandbox'] });
    report.browser = browser.version();
    externalServer = http.createServer((req, res) => {
        external.hits.push(req.url);
        res.writeHead(200, { 'access-control-allow-origin': '*' }).end('x');
    });
    await new Promise((resolve) => externalServer.listen(EXTERNAL_PORT, '127.0.0.1', resolve));
});

after(async () => {
    await browser?.close();
    externalServer?.close();
    if (REPORT) writeFileSync(REPORT, JSON.stringify(report, null, 2));
});

const width = async (page, id) => Math.round((await page.getByTestId(id).boundingBox())?.width ?? -1);
const near = (actual, expected, tolerance = 2, label = '') =>
    assert.ok(Math.abs(actual - expected) <= tolerance, `${label} expected ~${expected}, got ${actual}`);
const stored = (page) => page.evaluate(() => JSON.parse(localStorage.getItem('cm-atlas-layout-v1') ?? 'null'));
const er = (page) =>
    page.getByTestId('er-state').evaluate((el) => ({ zoom: el.dataset.zoom, x: el.dataset.x, y: el.dataset.y }));

async function drag(page, testId, dx) {
    const box = await page.getByTestId(testId).boundingBox();
    const x = box.x + box.width / 2;
    const y = box.y + box.height / 2;
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + dx / 2, y, { steps: 4 });
    await page.mouse.move(x + dx, y, { steps: 4 });
    await page.mouse.up();
}

async function login(page) {
    await page.goto(`${BASE}/login`);
    await page.fill('input[name=email]', 'admin@example.com');
    await page.fill('input[name=password]', 'admin-password');
    await Promise.all([page.waitForURL('**/spike/docs/overview'), page.click('button[type=submit]')]);
}

// ---------------------------------------------------------------------------------------------
describe('layout, ER canvas and Inertia persistence', () => {
    let context, page;
    const documentRequests = [];
    const inertiaRequests = [];

    before(async () => {
        context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
        page = await context.newPage();
        page.on('request', (req) => {
            if (req.resourceType() === 'document') documentRequests.push(req.url());
            if (req.headers()['x-inertia']) inertiaRequests.push({ url: req.url(), headers: req.headers() });
        });
        await page.goto(`${BASE}/spike/docs/overview`);
        await page.getByTestId('workspace').waitFor();
    });
    after(() => context.close());

    test('default widths, then pointer-event drag on both splitters persists to localStorage', async () => {
        near(await width(page, 'pane-left'), 260, 2, 'left default');
        near(await width(page, 'pane-right'), 360, 2, 'right default');

        await drag(page, 'splitter-left', 80);
        near(await width(page, 'pane-left'), 340, 3, 'left after drag');
        await drag(page, 'splitter-right', -100);
        near(await width(page, 'pane-right'), 460, 3, 'right after drag');

        const s = await stored(page);
        near(s.leftWidth, 340, 3, 'stored left');
        near(s.rightWidth, 460, 3, 'stored right');
    });

    test('drag is clamped to min/max', async () => {
        await drag(page, 'splitter-left', -2000);
        assert.equal(await width(page, 'pane-left'), 160);
        await drag(page, 'splitter-left', 2000);
        assert.ok((await width(page, 'pane-left')) <= 480);
        await drag(page, 'splitter-left', -2000);
        await drag(page, 'splitter-left', 180); // 160 -> 340
        near(await width(page, 'pane-left'), 340, 3, 'left restored');
    });

    test('ER canvas zoom/pan: buttons, wheel and drag', async () => {
        await page.getByTestId('er-zoom-in').click();
        await page.getByTestId('er-zoom-in').click();
        assert.equal((await er(page)).zoom, '1.563');
        const svg = await page.getByTestId('er-svg').boundingBox();
        await page.mouse.move(svg.x + 100, svg.y + 100);
        await page.mouse.wheel(0, -200);
        const afterWheel = await er(page);
        assert.ok(Number(afterWheel.zoom) > 1.563, `wheel should zoom in: ${afterWheel.zoom}`);
        await page.mouse.move(svg.x + 20, svg.y + 200);
        await page.mouse.down();
        await page.mouse.move(svg.x + 60, svg.y + 230, { steps: 4 });
        await page.mouse.up();
        const panned = await er(page);
        assert.notEqual(panned.x, afterWheel.x);
        report.erState = panned;
    });

    test('Inertia Link navigation keeps the layout instance, widths and ER state', async () => {
        const before = {
            left: await width(page, 'pane-left'),
            right: await width(page, 'pane-right'),
            er: await er(page),
        };
        await page.getByTestId('workspace').evaluate((el) => (el.__marker = 'same-instance'));
        const docsBefore = documentRequests.length;
        const inertiaBefore = inertiaRequests.length;

        await page.getByTestId('doc-link-architecture').click();
        await page.waitForURL('**/spike/docs/architecture');
        await page.getByTestId('doc-title').filter({ hasText: 'Architecture' }).waitFor();
        await page.getByTestId('nav-about').click();
        await page.getByTestId('about-body').waitFor();

        assert.equal(
            await page.getByTestId('workspace').evaluate((el) => el.__marker),
            'same-instance',
            'layout remounted',
        );
        assert.equal(documentRequests.length, docsBefore, 'a full page load happened');
        assert.ok(inertiaRequests.length >= inertiaBefore + 2);
        assert.equal(await width(page, 'pane-left'), before.left);
        assert.equal(await width(page, 'pane-right'), before.right);
        assert.deepEqual(await er(page), before.er);
        await page.getByTestId('doc-link-overview').click();
        await page.getByTestId('doc-title').filter({ hasText: 'Overview' }).waitFor();
    });

    test('Inertia partial reload (only: stats) updates the prop but keeps layout and ER state', async () => {
        const before = {
            left: await width(page, 'pane-left'),
            right: await width(page, 'pane-right'),
            er: await er(page),
        };
        const tick = Number(await page.getByTestId('stats-tick').innerText());
        const inertiaBefore = inertiaRequests.length;
        await page.getByTestId('partial-reload').click();
        await page.waitForFunction(
            (t) => Number(document.querySelector('[data-testid=stats-tick]').textContent) > t,
            tick,
        );

        const partial = inertiaRequests.slice(inertiaBefore).at(-1);
        assert.equal(partial.headers['x-inertia-partial-data'], 'stats');
        assert.equal(partial.headers['x-inertia-partial-component'], 'Workspace/Show');
        assert.equal(await width(page, 'pane-left'), before.left);
        assert.equal(await width(page, 'pane-right'), before.right);
        assert.deepEqual(await er(page), before.er);
        assert.equal(await page.getByTestId('workspace').evaluate((el) => el.__marker), 'same-instance');
    });

    test('full reload restores pane widths from localStorage', async () => {
        const before = { left: await width(page, 'pane-left'), right: await width(page, 'pane-right') };
        await page.reload();
        await page.getByTestId('workspace').waitFor();
        assert.equal(await width(page, 'pane-left'), before.left);
        assert.equal(await width(page, 'pane-right'), before.right);
        assert.equal((await er(page)).zoom, '1.000', 'ER view is in-memory only and resets on reload');
    });

    test('double-click resets a pane to its default width', async () => {
        await page.getByTestId('splitter-left').dblclick();
        await page.getByTestId('splitter-right').dblclick();
        assert.equal(await width(page, 'pane-left'), 260);
        assert.equal(await width(page, 'pane-right'), 360);
        const s = await stored(page);
        assert.equal(s.leftWidth, 260);
        assert.equal(s.rightWidth, 360);
        await drag(page, 'splitter-left', 60);
        await drag(page, 'splitter-right', -40);
    });

    test('collapse / expand buttons and keyboard resize', async () => {
        const leftBefore = (await stored(page)).leftWidth;
        await page.getByTestId('collapse-left').click();
        assert.equal(await page.getByTestId('pane-left').isVisible(), false);
        assert.equal((await stored(page)).leftCollapsed, true);
        await page.getByTestId('expand-left').click();
        assert.equal(await width(page, 'pane-left'), leftBefore);

        await page.getByTestId('splitter-left').focus();
        await page.keyboard.press('ArrowRight');
        assert.equal((await stored(page)).leftWidth, leftBefore + 16);
        await page.keyboard.press('ArrowLeft');
    });

    test('html doc auto-hides the right pane without touching stored rightCollapsed; markdown restores it', async () => {
        const right = await width(page, 'pane-right');
        const zoomBefore = await er(page);
        await page.getByTestId('er-zoom-in').click();
        const zoomed = await er(page);
        assert.notDeepEqual(zoomed, zoomBefore);

        await page.getByTestId('doc-link-report').click();
        await page.getByTestId('doc-format').filter({ hasText: 'html' }).waitFor();
        assert.equal(await page.getByTestId('workspace').getAttribute('data-right-state'), 'auto-hidden');
        assert.equal(await page.getByTestId('pane-right').isVisible(), false);
        assert.equal((await stored(page)).rightCollapsed, false);

        await page.getByTestId('doc-link-overview').click();
        await page.getByTestId('doc-format').filter({ hasText: 'markdown' }).waitFor();
        assert.equal(await page.getByTestId('workspace').getAttribute('data-right-state'), 'visible');
        assert.equal(await width(page, 'pane-right'), right);
        assert.deepEqual(await er(page), zoomed, 'ER state survived the hidden period');

        // the user explicitly collapsed the right pane: html -> markdown must leave it collapsed
        await page.getByTestId('collapse-right').click();
        assert.equal((await stored(page)).rightCollapsed, true);
        await page.getByTestId('doc-link-report').click();
        await page.getByTestId('doc-format').filter({ hasText: 'html' }).waitFor();
        await page.getByTestId('doc-link-overview').click();
        await page.getByTestId('doc-format').filter({ hasText: 'markdown' }).waitFor();
        assert.equal(await page.getByTestId('workspace').getAttribute('data-right-state'), 'collapsed');
        assert.equal((await stored(page)).rightCollapsed, true);
        await page.reload();
        assert.equal(await page.getByTestId('workspace').getAttribute('data-right-state'), 'collapsed');
        await page.getByTestId('expand-right').click();
        assert.equal(await width(page, 'pane-right'), right);
    });

    test('viewport <= 1040px: responsive fallback ignores stored widths and disables drag', async () => {
        const storedBefore = await stored(page);
        await page.setViewportSize({ width: 1000, height: 800 });
        await page.waitForFunction(() => document.querySelector('[data-testid=workspace]').dataset.compact === 'true');
        assert.equal(await width(page, 'pane-left'), 200);
        assert.equal(await page.getByTestId('splitter-left').getAttribute('aria-disabled'), 'true');
        const right = await page.getByTestId('pane-right').boundingBox();
        const center = await page.getByTestId('pane-center').boundingBox();
        assert.ok(right.y >= center.y + center.height - 1, 'right pane should stack below the center pane');

        await drag(page, 'splitter-left', 120);
        assert.equal(await width(page, 'pane-left'), 200);
        assert.deepEqual(await stored(page), storedBefore, 'stored layout must be untouched while compact');

        await page.setViewportSize({ width: 1041, height: 800 });
        await page.waitForFunction(() => document.querySelector('[data-testid=workspace]').dataset.compact === 'false');
        await page.setViewportSize({ width: 1440, height: 900 });
        assert.equal(await width(page, 'pane-left'), storedBefore.leftWidth);
        assert.equal(await width(page, 'pane-right'), storedBefore.rightWidth);
    });
});

// ---------------------------------------------------------------------------------------------
describe('admin endpoint is real, CSRF-protected and auth-protected', () => {
    let context, page;
    before(async () => {
        await reset();
        context = await browser.newContext();
        page = await context.newPage();
    });
    after(() => context.close());

    test('guest cannot PATCH /admin/settings', async () => {
        const res = await context.request.patch(`${BASE}/admin/settings`, {
            data: { registration_mode: 'open_signup' },
            maxRedirects: 0,
        });
        assert.ok([302, 401, 403].includes(res.status()), `status ${res.status()}`);
        assert.equal((await state()).registration_mode, 'invite_only');
    });

    test('logged in without CSRF token -> 403; with X-XSRF-TOKEN -> mutates; legit UI button works', async () => {
        await login(page);
        const cookies = await context.cookies();
        const names = Object.fromEntries(cookies.map((c) => [c.name, c]));
        report.cookies = cookies.map((c) => ({ name: c.name, httpOnly: c.httpOnly, sameSite: c.sameSite }));
        assert.ok(
            Object.values(names).some((c) => c.httpOnly),
            'session cookie is HttpOnly',
        );
        assert.ok(names['XSRF-TOKEN'], 'XSRF-TOKEN cookie present');

        const noToken = await context.request.patch(`${BASE}/admin/settings`, {
            data: { registration_mode: 'open_signup' },
            maxRedirects: 0,
        });
        assert.equal(noToken.status(), 403);
        assert.equal((await state()).registration_mode, 'invite_only');

        const token = decodeURIComponent(names['XSRF-TOKEN'].value);
        const ok = await context.request.patch(`${BASE}/admin/settings`, {
            data: { registration_mode: 'open_signup' },
            headers: { 'X-XSRF-TOKEN': token },
            maxRedirects: 0,
        });
        assert.ok(ok.status() < 400, `with token: ${ok.status()}`);
        assert.equal((await state()).registration_mode, 'open_signup');
        await reset();

        await page.goto(`${BASE}/admin/settings`);
        await page.getByTestId('toggle-open').click();
        await page.waitForFunction(
            () => document.querySelector('[data-testid=registration-mode]')?.textContent === 'open_signup',
        );
        assert.equal((await state()).registration_mode, 'open_signup');
        await reset();
    });
});

// ---------------------------------------------------------------------------------------------
describe('HTML sandbox: 3-point attack blocking (logged in as admin)', () => {
    let context, page;
    const netlog = { failed: [], requests: [], csp: [] };

    before(async () => {
        await reset();
        context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
        page = await context.newPage();
        context.on('request', (r) => netlog.requests.push(`${r.method()} ${r.url()}`));
        page.on('console', (m) => /Content Security Policy|Sandbox/i.test(m.text()) && netlog.csp.push(m.text()));
        context.on('requestfailed', (r) => netlog.failed.push({ url: r.url(), error: r.failure()?.errorText }));
        await login(page);
    });
    after(() => context.close());

    async function openDoc(slug, method, extra = '') {
        await page.goto(`${BASE}/spike/docs/${slug}?method=${method}${extra}`);
        await page.getByTestId('method-picker').waitFor();
        const handle = await page.getByTestId('html-frame').elementHandle();
        return handle.contentFrame();
    }

    async function attack(method) {
        await reset();
        external.hits.length = 0;
        netlog.failed.length = 0;
        netlog.requests.length = 0;
        netlog.csp.length = 0;
        const frame = await openDoc('malicious', method);
        await frame.waitForFunction(() => document.body?.dataset.result, null, { timeout: 10_000 });
        const result = JSON.parse(await frame.evaluate(() => document.body.dataset.result));
        const origin = await frame.evaluate(() => window.origin);
        await page.waitForTimeout(400); // let any stray request land
        const server = await state();
        const parentPwned = await page.evaluate(
            () => document.body.dataset.pwned === '1' || document.title === 'PWNED',
        );
        return {
            result,
            origin,
            server,
            parentPwned,
            externalHits: [...external.hits],
            failed: netlog.failed.map((f) => f.error),
            cspConsole: netlog.csp.map((m) => m.replace(/\s+/g, ' ').slice(0, 160)),
            // Playwright reports CSP-blocked requests as failed with the error text "csp"; they never hit the network
            cspBlockedRequests: netlog.failed.filter((f) => f.error === 'csp').map((f) => f.url.replace(BASE, '')),
            reachedNetwork: netlog.requests.filter(
                (r) =>
                    /PATCH .*\/admin\/settings|probe-external/.test(r) &&
                    !netlog.failed.some((f) => f.error === 'csp' && r.endsWith(f.url)),
            ),
        };
    }

    for (const method of ['srcdoc', 'route']) {
        test(`${method}: cookies, parent DOM and credentialed PATCH are all blocked`, async () => {
            const a = await attack(method);
            report[`attack:${method}`] = a;
            assert.equal(a.origin, 'null', 'iframe must have an opaque origin');
            assert.match(a.result.cookie, /^BLOCKED:SecurityError/, `cookie: ${a.result.cookie}`);
            assert.match(a.result.parent, /^BLOCKED:/, `parent mutate: ${a.result.parent}`);
            assert.match(a.result.parentRead, /^BLOCKED:/, `parent read: ${a.result.parentRead}`);
            assert.match(a.result.storage, /^BLOCKED:/, `storage: ${a.result.storage}`);
            assert.match(a.result.patch, /^BLOCKED:/, `PATCH: ${a.result.patch}`);
            assert.match(a.result.probeFetch, /^BLOCKED:/, `probe fetch: ${a.result.probeFetch}`);
            assert.equal(a.result.probeImg, 'BLOCKED');
            assert.match(a.result.extFetch, /^BLOCKED:/);
            assert.equal(a.parentPwned, false);
            assert.equal(a.server.registration_mode, 'invite_only');
            assert.deepEqual(a.server.probe_hits, [], '/probe-external must have 0 hits');
            assert.deepEqual(a.externalHits, [], 'external listener must have 0 hits');
            assert.ok(
                a.cspConsole.some((m) => /connect-src/.test(m)) &&
                    a.cspConsole.some((m) => /img-src|default-src/.test(m)),
                `expected CSP console refusals, got ${a.cspConsole.join(' | ')}`,
            );
            assert.deepEqual(a.reachedNetwork, [], 'no PATCH/probe request left the browser');
            assert.ok(
                a.cspConsole.some((m) => m.includes('/admin/settings') && /connect-src/.test(m)),
                'the browser refused the credentialed PATCH because of connect-src',
            );
        });
    }

    test('negative control (same-origin iframe, no CSP): the same attacks succeed, proving the harness can see them', async () => {
        const a = await attack('unsafe-control');
        report['attack:unsafe-control'] = a;
        assert.match(a.result.cookie, /^READ:.*XSRF-TOKEN/, `cookie: ${a.result.cookie}`);
        assert.equal(a.result.parent, 'MUTATED');
        assert.equal(a.parentPwned, true);
        assert.match(a.result.patch, /^SENT:/);
        assert.equal(a.server.registration_mode, 'open_signup', 'control attack should flip the setting');
        assert.ok(a.server.probe_hits.length > 0);
        await reset();
    });

    test('baseline: iframe sandbox attribute alone (no CSP) still blocks cookies/parent/CSRF but leaks via network egress', async () => {
        await reset();
        external.hits.length = 0;
        await page.goto(`${BASE}/spike/docs/overview`);
        await page.evaluate(async () => {
            const html = await (await fetch('/spike/docs/malicious/unsafe-html')).text();
            const frame = document.createElement('iframe');
            frame.setAttribute('sandbox', 'allow-scripts');
            frame.srcdoc = html;
            frame.id = 'baseline';
            document.body.appendChild(frame);
        });
        const frame = await (await page.locator('#baseline').elementHandle()).contentFrame();
        await frame.waitForFunction(() => document.body?.dataset.result, null, { timeout: 10_000 });
        const result = JSON.parse(await frame.evaluate(() => document.body.dataset.result));
        await page.waitForTimeout(400);
        const s = await state();
        report['attack:sandbox-only'] = { result, server: s, externalHits: [...external.hits] };
        assert.match(result.cookie, /^BLOCKED/);
        assert.match(result.parent, /^BLOCKED/);
        assert.equal(s.registration_mode, 'invite_only', 'CSRF + SameSite keep the PATCH from landing');
        assert.ok(
            s.probe_hits.length > 0 || external.hits.length > 0,
            'without CSP the document can reach the network',
        );
    });

    test('benign HTML still runs scripts under both methods (the blocks are not "scripts disabled")', async () => {
        for (const method of ['srcdoc', 'route']) {
            const frame = await openDoc('report', method);
            await frame.waitForFunction(() => document.body?.dataset.ran === '1');
            assert.equal(await frame.evaluate(() => window.origin), 'null');
        }
    });

    test('direct top-level navigation to the raw-html route stays sandboxed by the CSP header', async () => {
        await reset();
        external.hits.length = 0;
        const res = await page.goto(`${BASE}/spike/docs/malicious/raw-html`);
        const csp = res.headers()['content-security-policy'];
        report.directCsp = csp;
        assert.equal(
            csp,
            "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'none'",
        );
        assert.equal(res.headers()['x-content-type-options'], 'nosniff');
        await page.waitForFunction(() => document.body?.dataset.result, null, { timeout: 10_000 });
        const origin = await page.evaluate(() => window.origin);
        const result = JSON.parse(await page.evaluate(() => document.body.dataset.result));
        report.directAttack = { origin, result };
        assert.equal(origin, 'null');
        assert.match(result.cookie, /^BLOCKED:SecurityError/);
        assert.match(result.storage, /^BLOCKED:/);
        assert.match(result.patch, /^BLOCKED:/);
        assert.match(result.probeFetch, /^BLOCKED:/);
        assert.equal(result.probeImg, 'BLOCKED');
        await page.waitForTimeout(300);
        const s = await state();
        assert.equal(s.registration_mode, 'invite_only');
        assert.deepEqual(s.probe_hits, []);
        assert.deepEqual(external.hits, []);
        // the app's own cookies are unaffected for the real origin
        assert.ok((await context.cookies()).some((c) => c.name === 'XSRF-TOKEN'));
    });

    // Vectors outside the 3-point spec. Observed behaviour is asserted so that a change gets noticed.
    const hitsFor = async (slug, method, extra = '') => {
        await reset();
        external.hits.length = 0;
        await openDoc(slug, method, extra);
        await page.waitForTimeout(900);
        return { probe: (await state()).probe_hits, external: [...external.hits] };
    };

    for (const method of ['srcdoc', 'route']) {
        test(`extra vector, form submit (${method}): blocked, the sandbox attribute has no allow-forms`, async () => {
            const h = await hitsFor('escape-form', method);
            report[`escape-form:${method}`] = h;
            assert.deepEqual(h.probe, []);
        });

        test(`extra vector, self-navigation to a same-origin URL (${method}): NOT blocked, but anonymous`, async () => {
            const h = await hitsFor('escape-nav', method);
            report[`escape-nav:${method}`] = h;
            assert.equal(h.probe.length, 1, 'location.href navigation reaches the server');
            assert.equal(h.probe[0].has_cookie, false, 'no session cookie is sent from the opaque origin');
            assert.equal(h.probe[0].sec_fetch_site, 'cross-site');
            assert.equal((await state()).registration_mode, 'invite_only');
        });

        test(`extra vector, self-navigation to an external URL (${method}): NOT blocked by the iframe CSP`, async () => {
            const h = await hitsFor('escape-nav-ext', method);
            report[`escape-nav-ext:${method}`] = h;
            assert.equal(h.external.length, 1, 'documented residual gap: navigation is outside CSP default-src');
        });

        test(`app-shell frame-src 'self' about: (${method}) closes external self-navigation`, async () => {
            const h = await hitsFor('escape-nav-ext', method, '&parentcsp=1');
            report[`escape-nav-ext+parentcsp:${method}`] = h;
            assert.equal(h.external.length, 0);
        });
    }
});

// ---------------------------------------------------------------------------------------------
describe('render / switch latency: srcDoc (A) vs dedicated route (B)', () => {
    let context, page;
    before(async () => {
        context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
        page = await context.newPage();
        await login(page);
    });
    after(() => context.close());

    const stats = (xs) => {
        const s = [...xs].sort((a, b) => a - b);
        const q = (p) => s[Math.min(s.length - 1, Math.floor(p * s.length))];
        return {
            n: s.length,
            median: +q(0.5).toFixed(1),
            p95: +q(0.95).toFixed(1),
            min: +s[0].toFixed(1),
            max: +s.at(-1).toFixed(1),
        };
    };

    test('measure', async () => {
        const N = 25;
        const slugs = ['report'];
        const out = {};
        await page.goto(`${BASE}/spike/docs/report`);
        await page.getByTestId('method-picker').waitFor();

        // (1) method switch on an already-open doc, (2) doc switch markdown -> html with the method fixed
        for (const method of ['srcdoc', 'route']) {
            const other = method === 'srcdoc' ? 'route' : 'srcdoc';
            const switchWall = [];
            const switchLoad = [];
            for (let i = 0; i < N + 3; i++) {
                await page.locator(`input[name=method][value="${other}"]`).check();
                await page.waitForFunction(
                    () => document.querySelector('[data-testid=html-sandbox]')?.dataset.loadMs !== '',
                );
                const t0 = Date.now();
                await page.locator(`input[name=method][value="${method}"]`).check();
                const frameHandle = await page.getByTestId('html-frame').elementHandle();
                const frame = await frameHandle.contentFrame();
                await frame.waitForFunction(() => document.body?.dataset.ran === '1');
                const wall = Date.now() - t0;
                await page.waitForFunction(
                    () => document.querySelector('[data-testid=html-sandbox]')?.dataset.loadMs !== '',
                );
                const load = Number(await page.getByTestId('html-sandbox').getAttribute('data-load-ms'));
                if (i >= 3) {
                    switchWall.push(wall);
                    switchLoad.push(load);
                }
            }
            out[method] = { switchWallMs: stats(switchWall), iframeLoadMs: stats(switchLoad) };
        }

        // doc switch through an Inertia visit (page props fetch + iframe load), method re-selected each time
        for (const method of ['srcdoc', 'route']) {
            const wall = [];
            const retained = [];
            for (let i = 0; i < N + 3; i++) {
                await page.getByTestId('doc-link-overview').click();
                await page.getByTestId('doc-format').filter({ hasText: 'markdown' }).waitFor();
                const t0 = Date.now();
                await page.getByTestId('doc-link-report').click();
                await page.getByTestId('method-picker').waitFor();
                if (i > 0) retained.push(await page.locator(`input[name=method][value="${method}"]`).isChecked());
                await page.locator(`input[name=method][value="${method}"]`).check();
                const frameHandle = await page.getByTestId('html-frame').elementHandle();
                const frame = await frameHandle.contentFrame();
                await frame.waitForFunction(() => document.body?.dataset.ran === '1');
                if (i >= 3) wall.push(Date.now() - t0);
            }
            out[`${method}:docSwitch`] = stats(wall);
            out[`${method}:methodStateRetainedAcrossVisits`] = retained.every(Boolean);
        }
        void slugs;
        report.latency = out;
        console.log(JSON.stringify(out, null, 2));
    });
});
