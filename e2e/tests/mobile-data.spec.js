// The phone view on a poor mobile connection (the part a
// machine can do). Chromium takes a Pixel 7's screen and touch, a slow network (CDP
// Network.emulateNetworkConditions) and a CPU four times slower, against a local referee holding a
// room of 30 hosted taxis. It reads when the board and your own row first stand, what the page
// costs in bytes, and what it asks the referee for.
//
// It is not a phone on mobile data: the radio, the carrier, Safari or Chrome on the phone, and
// Google's own map (a local referee has no Maps key; Google's script here is a stub that
// arrives eight seconds late, so the test can tell the board does not wait for it). A real phone
// on mobile data is checked by hand. Local only: it joins taxis.
const { test, expect, devices } = require('@playwright/test');
const fs = require('node:fs');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const ROOM = 30;
const { defaultBrowserType, ...PIXEL } = devices['Pixel 7'];

// A poor mobile connection, by its numbers: 1.6 Mbit/s down, 750 kbit/s up, 150 ms each way
// before a byte moves (150 ms of latency each request, as CDP takes it). Chosen as poor, not as
// any carrier's: nothing here says what a real network does.
const NETWORK = { offline: false, latency: 150, downloadThroughput: (1.6 * 1000 * 1000) / 8, uploadThroughput: (750 * 1000) / 8 };
const CPU_SLOWDOWN = 4;
const MAPS_LATE_MS = 8000;

const MAPS_STUB = `
window.google = { maps: {
  Map: class { constructor() {} fitBounds() {} setOptions() {} setZoom() {} panTo() {} },
  Marker: class { constructor() {} setIcon() {} setLabel() {} setPosition() {} setMap() {} },
  LatLngBounds: class { extend() {} },
  event: { addListenerOnce(m, name, cb) { setTimeout(cb, 50); } },
  SymbolPath: { CIRCLE: 0 }, Point: class { constructor() {} },
} };
window.__mapsReady();
`;

// The paths a phone on /watch may ask the referee for: its own files, the Maps key, and /state.
// /join/hosted.js and POST /here: the strategy picker and the signal that keeps a hosted taxi
// on the streets. /horn.js and POST /honk: the Honk button and its
// sound; /honk only on a press.
// The countdown to lunch (/clock.js reading /clock) and the host's script, which
// stops at once without the host key (/watch/questions.js), are the phone's own files too. The icons.
const ALLOWED = [/^\/watch$/, /^\/icons\/[a-z0-9-]+\.png$/, /^\/favicon\.ico$/, /^\/watch\/(watch\.css|watch\.js|lab\.js|questions\.js)$/, /^\/clock(\.js)?$/, /^\/join\/hosted\.js$/, /^\/here$/, /^\/horn\.js$/, /^\/honk$/, /^\/ask$/, /^\/join\/ask\.(js|css)$/, /^\/tokens\.css$/, /^\/fonts\//, /^\/workshop\/config\.js$/, /^\/config$/, /^\/state$/];

async function joinRoom(request, n) {
  const taxis = [];
  while (taxis.length < n) {
    const name = (await (await request.get('/name')).text()).trim();
    const r = await request.post('/register', { data: { name, code: JOIN_CODE } });
    if (r.status() === 409) continue; // a name taken a moment ago: ask for another
    expect(r.status(), `join ${name}`).toBe(200);
    taxis.push(await r.json());
  }
  // /state is a copy built once a tick (250 ms): let one pass, so the first read lists the room.
  await new Promise(done => setTimeout(done, 600));
  return taxis;
}

async function phone(page, taxi, { late = true } = {}) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Network.enable');
  await cdp.send('Network.emulateNetworkConditions', NETWORK);
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: CPU_SLOWDOWN });
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', async r => {
    if (late) await new Promise(done => setTimeout(done, MAPS_LATE_MS));
    await r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB });
  });
  await page.addInitScript(t => {
    localStorage.setItem('rush.taxi', JSON.stringify(t));
    window.__t = {};
    new MutationObserver(() => {
      if (window.__t.board == null && document.querySelector('#board tr')) window.__t.board = performance.now();
      if (window.__t.me == null && document.querySelector('#board tr.me')) window.__t.me = performance.now();
    }).observe(document, { childList: true, subtree: true });
  }, { id: taxi.id, name: taxi.name, token: taxi.token });
}

test.describe('the phone view on a poor mobile connection', () => {
  test.skip(!LOCAL, 'creates taxis: local only');
  test.use(PIXEL);

  test(`a room of ${ROOM} or more: the board and your taxi stand before Google's map, and the page stays small`, async ({ page, request }) => {
    const taxis = await joinRoom(request, ROOM);
    const mine = taxis[ROOM - 1];
    // Other tests share this referee, so the room is at least ROOM: count it from /state.
    const all = (await (await request.get('/state')).json()).vehicles;
    const room = all.length;
    expect(room, 'taxis on /state').toBeGreaterThanOrEqual(ROOM);
    // Your hosted taxi is ranked among the hosted taxis on the streets.
    const inClass = all.filter(v => v.class === 'hosted' && (!v.parked || v.name === mine.name)).length;
    await phone(page, mine);
    const t0 = Date.now();
    await page.goto('/watch', { waitUntil: 'commit' });
    await expect(page.locator('#board tr.me')).toHaveCount(1, { timeout: 30000 });
    const readAt = Date.now() - t0;
    const t = await page.evaluate(() => window.__t);
    // Google's script is still on its way: the board did not wait for it.
    expect(await page.evaluate(() => typeof window.google), 'Google\'s script has not arrived yet').toBe('undefined');
    await expect(page.locator('#you-rank')).toHaveText(new RegExp(`^\\d+ of ${inClass}$`));

    // Let the page settle: a few polls, and the late map script.
    await page.waitForTimeout(MAPS_LATE_MS + 2500);
    const sizes = await page.evaluate(() => {
      const res = performance.getEntriesByType('resource').filter(e => !e.name.includes('googleapis'));
      const nav = performance.getEntriesByType('navigation')[0];
      const state = res.filter(e => new URL(e.name).pathname === '/state');
      return {
        page_bytes: nav.transferSize + res.filter(e => new URL(e.name).pathname !== '/state').reduce((a, e) => a + e.transferSize, 0),
        files: res.filter(e => new URL(e.name).pathname !== '/state').map(e => [new URL(e.name).pathname, e.transferSize]),
        state_reads: state.length,
        state_bytes: state.length ? Math.round(state.reduce((a, e) => a + e.transferSize, 0) / state.length) : 0,
      };
    });
    const numbers = {
      network: NETWORK, cpu_slowdown: CPU_SLOWDOWN, room,
      board_ms: Math.round(t.board), your_row_ms: Math.round(t.me), your_row_seen_by_the_test_ms: readAt,
      page_bytes: sizes.page_bytes, state_bytes_per_read: sizes.state_bytes, state_reads_seen: sizes.state_reads,
      kb_per_minute_polling: Math.round((sizes.state_bytes * (60000 / 1500)) / 1024),
      files: sizes.files,
    };
    fs.writeFileSync(test.info().outputPath('mobile-numbers.json'), JSON.stringify(numbers, null, 2));
    console.log(`mobile numbers: ${JSON.stringify(numbers)}`);
    await page.screenshot({ path: 'screenshots/watch/watch-slow-4g_phone.png', fullPage: true });

    expect(t.me, 'your row stands before the map script, which arrives at 8 s').toBeLessThan(MAPS_LATE_MS);
    expect(t.me, 'your row on a poor connection, ms').toBeLessThan(3000);
    expect(sizes.page_bytes, 'the page, bytes over the network, without Google').toBeLessThan(150 * 1024);
    expect(sizes.state_bytes / room, `bytes of one /state read for each of ${room} taxis`).toBeLessThan(400);
    expect(sizes.state_reads, 'reads of /state seen').toBeGreaterThanOrEqual(2);
  });

  test('it asks the referee for its own files, the Maps key and /state, and nothing else', async ({ page, request }) => {
    const taxis = await joinRoom(request, 2);
    await phone(page, taxis[0], { late: false });
    const paths = new Set();
    const origin = () => new URL(page.url()).origin;
    page.on('request', r => { const u = new URL(r.url()); if (u.origin === origin()) paths.add(u.pathname); });
    await page.goto('/watch');
    await expect(page.locator('#board tr.me')).toHaveCount(1, { timeout: 30000 });
    await page.waitForTimeout(5000); // a few polls
    const stray = [...paths].filter(p => !ALLOWED.some(re => re.test(p)));
    expect(stray, `paths asked: ${[...paths].join(' ')}`).toEqual([]);
    expect(paths.has('/state'), '/state is read').toBe(true);
  });

  test('?timing=1 prints when the board and the map came up; without it nothing shows', async ({ page, request }) => {
    const taxis = await joinRoom(request, 1);
    await phone(page, taxis[0], { late: false });
    await page.goto('/watch');
    await expect(page.locator('#board tr.me')).toHaveCount(1, { timeout: 30000 });
    await page.waitForTimeout(1500);
    await expect(page.locator('#timing')).toBeHidden();

    await page.goto('/watch?timing=1');
    await expect(page.locator('#timing')).toBeVisible({ timeout: 30000 });
    await expect(page.locator('#timing')).toHaveText(/^From the start of this page: board \d+\.\d s, map (\d+\.\d s|not yet)\.$/);
    await expect(page.locator('#timing')).toHaveText(/map \d+\.\d s/, { timeout: 15000 });
    await page.screenshot({ path: 'screenshots/watch/watch-timing_phone.png', fullPage: true });
  });
});
