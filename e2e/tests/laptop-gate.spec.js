// A laptop on the join page chooses first: a hosted taxi with a
// dashboard, its own car on Cloud Run, or its phone. The form stays hidden until it chooses; the
// phone's choice shows a QR code of the join page with the room's code and joins nothing; the
// choice is kept in the browser; "Choose again" brings the three back. A phone sees no gate.
// Playwright's Chromium takes a phone's touch and screen; it is not a real phone.
const { test, expect, devices } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const JOIN = `/join?code=${encodeURIComponent(JOIN_CODE)}`;
const LAPTOP = { viewport: { width: 1440, height: 900 } };
const emulate = name => { const { defaultBrowserType, ...rest } = devices[name]; return rest; };

// paths requests every request's method and path, from now on.
const paths = page => { const seen = []; page.on('request', r => seen.push(`${r.method()} ${new URL(r.url()).pathname}`)); return seen; };

test.describe('the join page on a laptop', () => {
  test.use(LAPTOP);

  test('the join form is hidden until one of three ways is chosen', async ({ page }) => {
    const seen = paths(page);
    await page.goto(JOIN);
    const gate = page.locator('#gate');
    await expect(gate).toBeVisible();
    await expect(page.locator('#form')).toBeHidden();
    await expect(page.locator('#on-laptop')).toBeHidden();
    await expect(gate.locator('#way-hosted')).toContainText('Drive a hosted taxi from this laptop');
    await expect(gate.locator('#way-own')).toContainText('Deploy my own car on Cloud Run');
    await expect(gate.locator('#way-own')).toHaveAttribute('href', `/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);
    await expect(gate.locator('#way-phone')).toContainText('I meant to use my phone');
    expect(seen, 'nothing asked of the referee before a choice').not.toContain('GET /name');
    await page.screenshot({ path: 'screenshots/local/join-gate_laptop.png', fullPage: true });

    await page.locator('#way-hosted').click();
    await expect(gate).toBeHidden();
    await expect(page.locator('#form')).toBeVisible();
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    await expect(page.locator('#choose-again')).toBeVisible();
  });

  test('the phone choice shows a QR code of the join link with the room code, and registers nothing', async ({ page, request, baseURL }) => {
    const before = (await (await request.get('/state')).json()).vehicles.length;
    const seen = paths(page), hosts = new Set();
    page.on('request', r => hosts.add(new URL(r.url()).host));
    await page.goto(JOIN);
    await page.locator('#way-phone').click();
    const link = `${new URL(baseURL).origin}/join?code=${encodeURIComponent(JOIN_CODE)}`;
    await expect(page.locator('#by-phone')).toBeVisible();
    await expect(page.locator('#join-link')).toHaveText(link);
    await expect(page.locator('#join-qr')).toBeVisible();
    await expect(page.locator('#join-qr path'), 'drawn once /qr.js is in').toHaveAttribute('d', /^M/);
    await expect(page.locator('#form')).toBeHidden();
    await expect(page.locator('#by-phone-code'), 'the code came with the link').toBeHidden();
    // The drawn code is the big screen's encoder's code of that link, module for module.
    const drawn = await page.evaluate(href => ({ d: document.querySelector('#join-qr path').getAttribute('d'),
      want: qrPath(qrMatrix(href), 4) }), link);
    expect(drawn.d.length).toBeGreaterThan(100);
    expect(drawn.d).toBe(drawn.want);
    await page.screenshot({ path: 'screenshots/local/join-phone-way_laptop.png', fullPage: true });
    await page.waitForTimeout(1500); // anything the page might send, it has sent
    expect(seen.filter(p => p.startsWith('POST ')), 'no POST at all').toEqual([]);
    expect(seen, 'no name asked for').not.toContain('GET /name');
    expect([...hosts], 'no other host: the QR code is drawn here').toEqual([new URL(baseURL).host]);
    const after = (await (await request.get('/state')).json()).vehicles.length;
    expect(after, 'no taxi joined').toBe(before);
  });

  test('with no code in the address, the phone choice takes the code and the QR code carries it', async ({ page, baseURL }) => {
    await page.goto('/join');
    await page.locator('#way-phone').click();
    await expect(page.locator('#by-phone-code')).toBeVisible();
    await expect(page.locator('#join-link')).toHaveText(`${new URL(baseURL).origin}/join`);
    await page.locator('#phone-code').fill('abc 1');
    await expect(page.locator('#join-link')).toHaveText(`${new URL(baseURL).origin}/join?code=abc%201`);
  });

  test('the choice is kept: a reload does not ask again, and Choose again brings the three back', async ({ page }) => {
    await page.goto(JOIN);
    await page.locator('#way-phone').click();
    await page.reload();
    await expect(page.locator('#by-phone')).toBeVisible();
    await expect(page.locator('#gate')).toBeHidden();
    await page.locator('#by-phone [data-back]').click();
    await expect(page.locator('#gate')).toBeVisible();
    await page.reload();
    await expect(page.locator('#gate')).toBeVisible();

    await page.locator('#way-hosted').click();
    await page.reload();
    await expect(page.locator('#form')).toBeVisible();
    await page.locator('#choose-again').click();
    await expect(page.locator('#gate')).toBeVisible();
    await expect(page.locator('#form')).toBeHidden();

    await page.locator('#way-own').click();
    await expect(page).toHaveURL(/\/workshop\/$/);
    await page.goto(JOIN);
    await expect(page.locator('#by-own')).toBeVisible();
    await expect(page.locator('#by-own a.btn')).toHaveAttribute('href', `/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);
    await expect(page.locator('#form')).toBeHidden();
  });

  test('a hosted taxi taken from the laptop has a dashboard: score, place in its class, latest asks', async ({ page }) => {
    test.skip(!LOCAL, 'creates a taxi: local only');
    await page.goto(JOIN);
    await page.locator('#way-hosted').click();
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    const name = await page.locator('#name').textContent();
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#status')).toHaveText('On the big screen.');
    const open = page.getByRole('link', { name: 'Open my dashboard' });
    await expect(open).toBeVisible();
    await expect(page.locator('#tally-laptop')).toBeHidden();

    const seen = paths(page);
    await open.click();
    await expect(page).toHaveURL(/\/join\/dash\.html$/);
    await expect(page.locator('#dash-name')).toHaveText(name);
    await expect(page.locator('#d-score')).toHaveText(/^\d+$/);
    await expect(page.locator('#d-place')).toHaveText(/^#\d+$/);
    await expect(page.locator('#d-of')).toHaveText(/^of \d+ hosted taxis?/);
    await expect(page.locator('#d-answers')).toHaveText(/^\d+ \/ \d+$/);
    // The taxi is asked about once a second while it stands, never while it drives: the asks fill in.
    await expect(page.locator('#d-asks tr').first()).toContainText('passengers', { timeout: 15_000 });
    await expect(page.locator('#drive input[type=radio]')).toHaveCount(4);
    await expect(page.locator('#honk-btn')).toBeVisible();
    await expect(page.locator('main'), 'a hosted taxi pays no running cost').not.toContainText(/running cost/i);
    expect(seen, 'the dashboard reads /dash, never /state').not.toContain('GET /state');
    expect(seen).toContain(`GET /dash`);
    expect(seen, 'and keeps the taxi on the streets').toContain('POST /here');
    await page.screenshot({ path: 'screenshots/local/hosted-dash_laptop.png', fullPage: true });
  });

  test('the dashboard with no taxi in this browser says so and links the join page', async ({ page }) => {
    await page.goto('/join/dash.html');
    await expect(page.locator('#none')).toBeVisible();
    await expect(page.locator('#none-msg')).toHaveText('This browser has no taxi. Get one on the join page.');
    await expect(page.locator('#board')).toBeHidden();
  });
});

test.describe('the join page on a phone', () => {
  test.use(emulate('iPhone 13'));
  test('sees no gate: the form at once, as before, and loads no QR code', async ({ page }) => {
    const seen = paths(page);
    await page.goto(JOIN);
    await expect(page.locator('#form')).toBeVisible();
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    await expect(page.locator('#gate')).toBeHidden();
    await expect(page.locator('#by-phone')).toBeHidden();
    await expect(page.locator('#by-own')).toBeHidden();
    await expect(page.locator('#choose-again')).toBeHidden();
    await expect(page.locator('#on-laptop')).toBeHidden();
    expect(seen).not.toContain('GET /qr.js');
  });
});
