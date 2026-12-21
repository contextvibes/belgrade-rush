// The big screen's board without a map, and its widest names.
// The board never waits for Google Maps: without a key, or with a script that fails or hangs,
// only the map is missing, and the page says so. /state is stood in for; the page's own code runs.
const { test, expect } = require('@playwright/test');

const MAPS_STUB = `
window.google = { maps: {
  Map: class { constructor() { window.__maps = (window.__maps || 0) + 1; } fitBounds() {} },
  Marker: class { constructor() { window.__marks = (window.__marks || 0) + 1; } setIcon() {} setLabel() {} setPosition() {} setZIndex() {} },
  LatLngBounds: class { extend() {} },
  TrafficLayer: class { setMap() {} getMap() { return null; } },
  SymbolPath: { CIRCLE: 0 },
  Point: class { constructor() {} },
} };
window.__mapsReady();
`;
// The big screen opens only with the room's code in its address.
const SCREEN = `/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}#main`; // the main screen, past the intro

// 30 cars on the window's board. The leader has the longest name the referee gives (names.go).
const state = (n = 30, marks = false) => ({
  landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }],
  vehicles: Array.from({ length: n }, (_, i) => ({
    id: `v${i}`, name: i ? `Gentle Stoat ${i}` : 'Radiant Hedgehog', lat: 45.81, lng: 15.98, score: 4291 - i, deliveries: 130,
    timeouts: i ? 0 : 260, asks: 260, latency_ms: 302, carrying: false, private: marks, leaf: marks, speed_factor: 0.85,
    window: { points: 2464 - i, rank: i + 1 }, cost: { per_min: 25, band: 'near', factor: 1, over: marks, readable: true },
  })),
  passengers: [{ id: 'p1', from: 'a', to: 'a', fare: 10, expires_in_s: 30 }], speedup: 20, routes: 'google', traffic: 1.2, private_factor: 1.5, window_min: 30,
});

test.use({ viewport: { width: 1920, height: 1080 } });

test.describe('the board without a map', () => {
  const open = async (page, key, script) => {
    const game = { cars: 30 };
    await page.route('**/config', r => r.fulfill({ json: { mapsKey: key } }));
    await page.route('https://maps.googleapis.com/**', script);
    await page.route('**/state', r => r.fulfill({ json: state(game.cars) }));
    await page.goto(SCREEN);
    return game;
  };
  const reads = async (page, game) => {
    await expect(page.locator('#n-cars')).toHaveText('30', { timeout: 3000 });
    await expect(page.locator('#n-wait')).toHaveText('1');
    await expect(page.locator('#board tr').first()).toContainText('Radiant Hedgehog');
    game.cars = 7; // and it goes on reading
    await expect(page.locator('#n-cars')).toHaveText('7', { timeout: 3000 });
  };

  test('no Maps key: the board and the counts show, and the page says why there is no map', async ({ page }) => {
    const game = await open(page, '', r => r.abort());
    await reads(page, game);
    await expect(page.locator('#err')).toHaveText('No map: the dispatch has no Maps key (run.sh sets GOOGLE_MAPS_BROWSER_KEY). The board still updates.');
  });

  test('the Maps script fails: the board shows, and the page says so', async ({ page }) => {
    const game = await open(page, 'stub', r => r.abort());
    await reads(page, game);
    await expect(page.locator('#err')).toHaveText('No map: Google Maps did not load. The board still updates.');
  });

  test('the Maps script hangs: the board shows, the page says so, and a map that comes late still draws', async ({ page }) => {
    let answer;
    const held = new Promise(done => { answer = done; });
    const game = await open(page, 'stub', async r => { await held; await r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }); });
    await reads(page, game);
    await expect(page.locator('#err')).toBeHidden();
    await expect(page.locator('#err')).toHaveText('The map has not loaded yet. The board still updates.', { timeout: 15000 });
    answer();
    await expect(page.locator('#err')).toBeHidden();
    // A stop has two markers: its circle, and its name over the taxis.
    await expect.poll(() => page.evaluate(() => window.__marks), { message: 'two markers a stop, one a car' }).toBe(9);
    expect(await page.evaluate(() => window.__maps)).toBe(1);
  });

  test('with Maps there is one map, its cars follow, and no notice', async ({ page }) => {
    const game = await open(page, 'stub', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
    await expect.poll(() => page.evaluate(() => window.__marks), { message: 'two markers a stop, one a car' }).toBe(32);
    game.cars = 32;
    await expect.poll(() => page.evaluate(() => window.__marks), { message: 'a car that joins gets its marker' }).toBe(34);
    expect(await page.evaluate(() => window.__maps)).toBe(1);
    await expect(page.locator('#err')).toBeHidden();
  });
});

for (const marks of [false, true]) {
  test(`at 1920 x 1080 the leader's name is whole and Missed ends on the panel's line, ${marks ? 'with' : 'without'} marks`, async ({ page }) => {
    await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
    await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
    await page.route('**/state', r => r.fulfill({ json: state(30, marks) }));
    await page.goto(SCREEN);
    await expect(page.locator('#board tr').first()).toContainText('Radiant Hedgehog');
    await page.evaluate(() => document.fonts.ready);
    const m = await page.evaluate(() => {
      const r = document.createRange(), text = n => { r.selectNodeContents(n); return r.getBoundingClientRect(); };
      const name = document.querySelector('#board tr td:nth-child(2)'), heads = document.querySelectorAll('th');
      return { name: name.scrollWidth - name.clientWidth, text: text(name).right - name.getBoundingClientRect().right,
        missed: text(heads[6]).right - document.querySelector('.readout').getBoundingClientRect().right,
        ms: text(heads[6]).left - text(heads[5]).right, cell: text(document.querySelector('#board tr td:last-child')).right - document.querySelector('.readout').getBoundingClientRect().right };
    });
    expect(m.name, 'the name cell cuts nothing').toBe(0);
    expect(m.text, 'the name ends inside its cell').toBeLessThanOrEqual(0.5);
    expect(m.missed, 'Missed past the line').toBeLessThanOrEqual(0.5);
    expect(m.cell, 'its figure past the line').toBeLessThanOrEqual(0.5);
    expect(m.ms, 'room between ms and Missed').toBeGreaterThan(4);
  });
}
