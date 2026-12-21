// The speed factor on the two boards. As in cost.spec.js, Google
// Maps is a stub and /state is stood in for; the page's own code is what runs. The referee's
// half is cmd/referee/speed_test.go.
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

// A full board: twelve cars, every one priced, so each row is already two lines high.
const names = ['Frankfurt Fox', 'Oregon Owl', 'Slow Snail', 'New Newt', ...Array.from({ length: 8 }, (_, i) => `Gentle Stoat ${i + 1}`)];
const times = [[40, 1.06], [200, 0.9], [500, 0.6], [0, 1]];
const state = on => ({
  landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }],
  vehicles: names.map((name, i) => {
    const [ms, f] = times[i % 4];
    return { id: `v${i}`, name, lat: 45.81, lng: 15.98, score: 5000 - i, deliveries: 30, timeouts: 0, asks: 60,
      latency_ms: ms, carrying: false, private: i === 0, leaf: i === 1,
      cost: { per_min: 18.75, band: 'Europe', factor: 0.75, over: false, readable: true },
      ...(on ? { speed_factor: f } : {}) };
  }),
  passengers: [], speedup: 20, routes: 'google', traffic: 1.2, private_factor: 1.5,
  ...(on ? { speed: { base: 1.1, slope: 1, floor: 0.3 } } : {}),
});

// The big screen opens only with the room's code in its address.
const SCREEN = `/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}#main`; // the main screen, past the intro
async function open(page, path, on) {
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => r.fulfill({ json: state(on) }));
  await page.goto(path);
}

const msOf = (page, name) => page.locator('#board tr', { hasText: name }).locator('td').nth(5);

test('on: the big screen shows each factor under its ms, and its footer fits under a full 1080p board', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await open(page, SCREEN, true);
  await expect(msOf(page, 'Frankfurt Fox')).toHaveText('40×1.06');
  await expect(msOf(page, 'Oregon Owl')).toHaveText('200×0.9');
  await expect(msOf(page, 'Slow Snail')).toHaveText('500×0.6');
  await expect(msOf(page, 'New Newt')).toHaveText('0×1');
  // What the factor means is on the guide's scoring page, not in the footer.
  await expect(page.locator('#speed-note')).toHaveCount(0);
  await expect(page.locator('#foot')).not.toContainText('Under ms');
  await page.screenshot({ path: 'screenshots/speed/speed-board-on.png' });
  // The footer holds the guide's address and no notes, so all of it is on the screen under
  // twelve two-line rows.
  const foot = await page.locator('#foot').boundingBox();
  expect(foot.y + foot.height).toBeLessThanOrEqual(1080);
});

test('off: the big screen is as it was', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await open(page, SCREEN, false);
  await expect(msOf(page, 'Frankfurt Fox')).toHaveText('40');
  await expect(page.locator('#speed-note')).toHaveCount(0);
  await page.screenshot({ path: 'screenshots/speed/speed-board-off.png' });
});

test('the phone view says it of your own taxi, and only while the rule is on', async ({ page }) => {
  await page.setViewportSize({ width: 412, height: 839 });
  await page.addInitScript(() => localStorage.setItem('rush.taxi', JSON.stringify({ name: 'Oregon Owl' })));
  await open(page, '/watch', true);
  const line = page.locator('#you-notes [data-line=speed]');
  await expect(line).toHaveText('Your taxi answered in 200 ms, so each fare pays ×0.9. Faster answers pay more.');
  await page.screenshot({ path: 'screenshots/speed/speed-watch-on.png' });
  await page.unroute('**/state');
  await page.route('**/state', r => r.fulfill({ json: state(false) }));
  await expect(line).toHaveCount(0);
});
