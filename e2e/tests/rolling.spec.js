// The rolling board on the two boards. As in speed.spec.js, Google
// Maps is a stub and /state is stood in for; the page's own code is what runs. The referee's
// half, the window and the order, is cmd/referee/rolling_test.go.
const { test, expect } = require('@playwright/test');

const MAPS_STUB = `
window.google = { maps: {
  Map: class { constructor() {} fitBounds() {} setOptions() {} },
  Marker: class { constructor() {} setIcon() {} setLabel() {} setPosition() {} setMap() {} },
  LatLngBounds: class { extend() {} },
  TrafficLayer: class { setMap() {} getMap() { return null; } },
  event: { addListenerOnce() {} },
  SymbolPath: { CIRCLE: 0 },
  Point: class { constructor() {} },
} };
window.__mapsReady();
`;

// A full board, every car priced, so each row is two lines high with the window off too. By total
// the order is the list's; by the window the last car leads and the first is at the bottom, below 0.
const names = ['Radiant Hedgehog', 'Early Egret', ...Array.from({ length: 9 }, (_, i) => `Gentle Stoat ${i + 1}`), 'Late Lynx'];
const state = (min, speed) => ({
  landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }],
  vehicles: names.map((name, i) => ({
    id: `v${i}`, name, lat: 45.81, lng: 15.98, score: 12000 - 1000 * i, deliveries: 130, timeouts: 0, asks: 260,
    latency_ms: 123, carrying: false, private: i === 0, leaf: i === 1,
    cost: { per_min: 18.75, band: 'Europe', factor: 0.75, over: i === 0, why: '4 instances > 3', readable: true },
    ...(speed ? { speed_factor: 0.98 } : {}),
    ...(min ? { window: { points: i ? 100 * i : -1250, rank: names.length - i } } : {}),
  })),
  passengers: [], speedup: 20, routes: 'google', traffic: 1.2, private_factor: 1.5,
  ...(speed ? { speed: { base: 1.1, slope: 1, floor: 0.3 } } : {}),
  ...(min ? { window_min: min } : {}),
});

// The big screen opens only with the room's code in its address.
const SCREEN = `/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}#main`; // the main screen, past the intro
async function open(page, path, s) {
  await page.unroute('**/state');
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => r.fulfill({ json: s }));
  await page.goto(path);
  await expect(page.locator('#board tr').first()).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

const sizes = { phone: [390, 844], laptop: [1440, 900], projector: [1920, 1080] };

for (const [where, [width, height]] of Object.entries(sizes)) {
  test(`on: the big screen ranks by the window and shows the total, at ${where} width`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await open(page, SCREEN, state(30));
    await expect(page.locator('#h-score')).toHaveText('Last 30 min');
    const first = page.locator('#board tr').first().locator('td');
    await expect(first.nth(1)).toContainText('Late Lynx');
    await expect(first.nth(1).locator('small')).toHaveText('total 1000');
    await expect(first.nth(2)).toHaveText('1100');
    // On a wide screen the rows give way to the QR code in the footer:
    // the board is the top of the ranking, so its last row is that place by the window. Where all
    // twelve show, at phone width, the last is the car below zero.
    const shown = await page.locator('#board tr').count();
    expect(shown).toBeGreaterThanOrEqual(3);
    const lastRow = page.locator('#board tr').last().locator('td');
    await expect(lastRow.nth(1)).toContainText(names[names.length - shown]);
    if (where === 'phone') expect(shown).toBe(names.length);
    if (shown === names.length) await expect(lastRow.nth(2)).toHaveText('-1250');
    // The head runs left over the empty end of Car, and not into the word.
    const gap = await page.evaluate(() => {
      const r = document.createRange();
      const box = n => { r.selectNodeContents(n); return r.getBoundingClientRect(); };
      return box(document.getElementById('h-score')).left - box(document.querySelectorAll('th')[1]).right;
    });
    expect(gap).toBeGreaterThan(4);
    await page.screenshot({ path: `screenshots/rolling/rolling-board-on_${where}.png` });
  });

  test(`on: the phone view ranks by the window and shows the total, at ${where} width`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.addInitScript(() => localStorage.setItem('rush.taxi', JSON.stringify({ name: 'Radiant Hedgehog' })));
    await open(page, '/watch', state(30));
    await expect(page.locator('#score-head')).toHaveText('Last 30 min');
    await expect(page.locator('#board tr').first()).toHaveText('1Late LynxTotal 10001100130');
    await expect(page.locator('#you-score-head')).toHaveText('Last 30 min');
    await expect(page.locator('#you-score')).toHaveText('-1250');
    await expect(page.locator('#you-rank')).toHaveText('12 of 12');
    await expect(page.locator('#you-notes [data-line=total]')).toHaveText('Total score: 12000. Your place counts only the last 30 minutes.');
    await page.screenshot({ path: `screenshots/rolling/rolling-watch-on_${where}.png`, fullPage: true });
  });
}

test('off: both boards rank the total and say Score', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await open(page, SCREEN, state(0));
  await expect(page.locator('#h-score')).toHaveText('Score');
  await expect(page.locator('#board tr').first().locator('td').nth(1)).toHaveText('Radiant Hedgehog');
  await expect(page.locator('#board tr').first().locator('td').nth(2)).toHaveText('12000');
  await expect(page.locator('.total')).toHaveCount(0);
  await page.screenshot({ path: 'screenshots/rolling/rolling-board-off_projector.png' });
  await open(page, '/watch', state(0));
  await expect(page.locator('#score-head')).toHaveText('Score');
  await expect(page.locator('#board tr').first()).toHaveText('1Radiant Hedgehog12000130');
  await expect(page.locator('.total')).toHaveCount(0);
});

// A full board at 1920 × 1080, with the window off or on. On must not push the footer further
// down, with the speed factor and without.
test('on: a full big screen is no taller than off', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  const heights = async s => {
    await open(page, SCREEN, s);
    return page.evaluate(() => ({
      table: document.querySelector('table').getBoundingClientRect().height,
      foot: document.getElementById('foot').getBoundingClientRect().top,
      side: document.getElementById('side').scrollHeight,
    }));
  };
  for (const speed of [false, true]) {
    const off = await heights(state(0, speed)), on = await heights(state(30, speed));
    console.log(`speed ${speed}: off ${JSON.stringify(off)}, on ${JSON.stringify(on)}`);
    expect(on.table).toBeLessThanOrEqual(off.table);
    expect(on.side).toBeLessThanOrEqual(off.side);
  }
});
