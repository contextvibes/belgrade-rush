// The big screen behind the join code in its address.
//
// With a join code set, the referee serves the big screen only at /?code=<the join code>, and
// the footer then shows the room's way in: the guide's address, the code and a QR code of
// /join?code=<the code>, all read from its own address. The referee's half is
// cmd/referee/screencode_test.go; here the page's own code runs in a browser.
// As in cost.spec.js, Google Maps is a stub and /config hands the page a key, so the page
// draws the board and not its "No Maps key" notice.
const { test, expect } = require('@playwright/test');
const { execFileSync, spawnSync } = require('node:child_process');
const path = require('node:path');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}`;

const MAPS_STUB = `
window.google = { maps: {
  Map: class { constructor() {} fitBounds(box, pad) { window.__pad = pad; } },
  Marker: class { constructor() {} setIcon() {} setLabel() {} setPosition() {} },
  LatLngBounds: class { extend() {} },
  TrafficLayer: class { setMap() {} getMap() { return null; } },
  SymbolPath: { CIRCLE: 0 },
  Point: class { constructor() {} },
} };
window.__mapsReady();
`;
const state = () => ({
  landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }, { id: 'b', name: 'B', lat: 45.80, lng: 15.97 }],
  vehicles: [{ id: 'v1', name: 'Quiet Otter', lat: 45.81, lng: 15.98, score: 90, deliveries: 3, timeouts: 0, asks: 30, latency_ms: 120, carrying: false }],
  passengers: [], speedup: 20, routes: 'straight', traffic: 0, private_factor: 1.5,
});
async function stub(page) {
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => r.fulfill({ json: state() }));
}

test.describe('the big screen and the join code', () => {
  test.use({ viewport: { width: 1920, height: 1080 } });

  test('without the code, or with a wrong one, the visitor lands on the guide', async ({ page, request }) => {
    for (const url of ['/', '/?code=', `/?code=${JOIN_CODE}-wrong`, '/index.html']) {
      const r = await request.get(url, { maxRedirects: 0 });
      expect(r.status(), `GET ${url}`).toBe(302);
      expect(r.headers().location, `GET ${url}`).toBe('/workshop/');
      expect(r.headers()['cache-control'], `GET ${url}`).toBe('no-store');
    }
    await page.goto('/');
    expect(new URL(page.url()).pathname).toBe('/workshop/');
    await expect(page.locator('#board')).toHaveCount(0);
  });

  test('with the code, the intro shows the guide\'s address, the code and a QR code of the join page', async ({ page, baseURL }) => {
    await stub(page);
    const resp = await page.goto(SCREEN);
    expect(resp.status()).toBe(200);
    expect(resp.headers()['cache-control']).toBe('no-store');
    await expect(page.locator('#board tr')).toHaveCount(1);

    // On the intro; the main screen keeps the address and the code in one line.
    await expect(page.locator('#intro #room-code')).toHaveText(JOIN_CODE);
    // The guide's address is the bare host, no path and no trailing slash.
    await expect(page.locator('#intro #join')).toHaveText(`${new URL(baseURL).host}/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);
    await expect(page.locator('#intro #room-qr')).toBeVisible();
    await expect(page.locator('#foot #foot-code')).toHaveText(JOIN_CODE);
    await expect(page.locator('#foot #foot-join')).toHaveText(`${new URL(baseURL).host}/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);

    // A module is a whole number of pixels, at least 6, with a quiet zone of 4 modules around.
    const qr = await page.locator('#room-qr').evaluate(svg => {
      const box = svg.getBoundingClientRect(), n = +svg.getAttribute('viewBox').split(' ')[2];
      return { width: box.width, height: box.height, n, path: svg.querySelector('path').getAttribute('d').length };
    });
    expect(qr.width, 'the QR code is square').toBe(qr.height);
    expect(qr.width / qr.n, 'a module in pixels').toBeGreaterThanOrEqual(6);
    expect(Number.isInteger(qr.width / qr.n), 'a module is a whole number of pixels').toBe(true);
    expect(qr.path).toBeGreaterThan(1000);

    // The QR code decodes to the join page with the code, on this host. The decoder is macOS's
    // own (Core Image), so the repository takes on no dependency for it; elsewhere this part is skipped.
    test.skip(process.platform !== 'darwin' || spawnSync('swift', ['--version']).status !== 0, 'the QR decoder is macOS Core Image, through swift');
    const shot = test.info().outputPath('qr.png');
    await page.locator('#room-qr').screenshot({ path: shot });
    const out = execFileSync('swift', [path.resolve(__dirname, '../tools/qrdecode.swift'), shot], { encoding: 'utf8' }).trim();
    expect(out, 'what a phone reads from the QR code').toBe(`qr.png\t${new URL(baseURL).origin}/join?code=${encodeURIComponent(JOIN_CODE)}`);
  });

  // Error correction L: version 3 holds 53 bytes, so a join address of 48 bytes (a custom host as
  // long as a real one, and a short code) is a code of 29 modules; one byte more than 53 takes
  // version 4, 33 modules. The host is a made-up one under example.com.
  test('a 48-byte join address makes a code of 29 modules', async ({ page }) => {
    await stub(page);
    await page.goto(SCREEN);
    const real = 'https://rush-room-1.example.com/join?code=tram12';
    expect(new TextEncoder().encode(real).length).toBe(48);
    const sizes = await page.evaluate(([a]) => [a, a + 'x'.repeat(53 - 48), a + 'x'.repeat(54 - 48), 'x'.repeat(17), 'x'.repeat(18), 'x'.repeat(230), 'x'.repeat(231)]
      .map(t => { const m = qrMatrix(t); return m && m.length; }), [real]);
    expect(sizes).toEqual([29, 29, 33, 21, 25, 53, null]);
  });

  test('what the address holds goes on the page as text, never as markup', async ({ page, request }) => {
    // The referee serves the page only with the right code, so the page it serves is handed to
    // an address whose "code" is markup: what the page does with its address is what is tested.
    const body = await (await request.get(SCREEN)).text();
    const evil = '<img id="pwn" src=x onerror="window.pwned=1"><b>x</b>';
    await stub(page);
    await page.route(u => u.pathname === '/' && u.searchParams.get('code') === evil, r => r.fulfill({ contentType: 'text/html', body }));
    await page.goto(`/?code=${encodeURIComponent(evil)}`);
    await expect(page.locator('#room-code')).toHaveText(evil);
    await expect(page.locator('#pwn')).toHaveCount(0);
    expect(await page.evaluate(() => window.pwned)).toBeUndefined();
  });

  // Rows give way, never the footer, and nothing runs off the bottom: a full board of priced
  // cars with the total line, on a projector and on lower screens. The main screen, past the intro.
  for (const [name, viewport] of Object.entries({ '1920 x 1080': { width: 1920, height: 1080 }, '1440 x 900': { width: 1440, height: 900 }, '1280 x 720': { width: 1280, height: 720 } })) {
    test(`a full board at ${name}: the footer is on the screen, the rows are the top of the ranking`, async ({ page }) => {
      await page.setViewportSize(viewport);
      await stub(page);
      await page.route('**/clock', r => r.fulfill({ json: { length: 2700, left: 2000, running: true } })); // the host has started the clock
      await page.route('**/state', r => r.fulfill({ json: { ...state(), window_min: 30,
        vehicles: Array.from({ length: 30 }, (_, i) => ({ id: 'v' + i, name: `Car ${String(i + 1).padStart(2, '0')}`, lat: 45.81, lng: 15.98, score: 4000 - i, deliveries: 3,
          timeouts: 0, asks: 30, latency_ms: 120, carrying: false, speed_factor: 0.9, window: { points: 900 - i, rank: i + 1 },
          cost: { per_min: 25, band: 'near', factor: 1, over: false, readable: true } })) } }));
      await page.goto(`${SCREEN}#main`);
      await expect(page.locator('#board tr').first()).toContainText('Car 01');
      const m = await page.evaluate(() => {
        const side = document.getElementById('side');
        return { rows: document.querySelectorAll('#board tr').length, names: [...document.querySelectorAll('#board tr td:nth-child(2)')].map(td => td.textContent.slice(0, 6)),
          footBottom: document.getElementById('foot').getBoundingClientRect().bottom, tableBottom: document.querySelector('table').getBoundingClientRect().bottom,
          footTop: document.getElementById('foot').getBoundingClientRect().top, over: side.scrollHeight - side.clientHeight };
      });
      console.log(`${name}: ${m.rows} rows`);
      expect(m.over, 'nothing runs off the bottom of the board').toBeLessThanOrEqual(0);
      expect(m.footBottom, 'the footer ends on the screen').toBeLessThanOrEqual(viewport.height);
      expect(m.tableBottom, 'the last row ends above the footer').toBeLessThanOrEqual(m.footTop);
      expect(m.rows, 'some rows, twelve at most').toBeGreaterThanOrEqual(3);
      expect(m.rows).toBeLessThanOrEqual(12);
      expect(m.names, 'the rows are the top of the ranking, in order').toEqual(Array.from({ length: m.rows }, (_, i) => `Car ${String(i + 1).padStart(2, '0')}`));
    });
  }

  test('a narrow window scrolls the board and keeps every row', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await stub(page);
    await page.goto(SCREEN);
    await expect(page.locator('#board tr')).toHaveCount(1);
    await expect(page.locator('#room-qr')).toBeAttached();
  });
});

test.describe('the join page and the big screen', () => {
  test.skip(!LOCAL, 'this test creates a taxi: local only');
  test.use({ viewport: { width: 390, height: 844 } });

  // No participant page links to the big screen: it is for the projector; its address still works.
  test('no participant page links to the big screen, before or after a join', async ({ page }) => {
    await stub(page);
    await page.unroute('**/state'); // the join page asks the real referee whether the taxi is listed
    const toScreen = () => page.evaluate(() => [...document.querySelectorAll('a[href]')]
      .map(a => new URL(a.getAttribute('href'), location.href))
      .filter(u => u.origin === location.origin && u.pathname === '/').map(u => u.href));
    await page.goto('/join');
    expect(await toScreen()).toEqual([]);
    await page.locator('#code').fill(JOIN_CODE);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#taxi')).toBeVisible();
    expect(await toScreen()).toEqual([]);
    await expect(page.getByText('Open the big screen')).toHaveCount(0);
    await page.reload();
    await expect(page.locator('#taxi')).toBeVisible();
    expect(await toScreen()).toEqual([]);
    for (const path of ['/watch', '/join/dash.html']) {
      await page.goto(path);
      expect(await toScreen(), path).toEqual([]);
    }
  });
});
