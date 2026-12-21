// The leaf on the big screen.
//
// As in lock.spec.js: without a Maps key the big screen shows its notice in place of the map
// and the board, so Google Maps is a stub that draws nothing, /config hands the page a key,
// and /state is a game with a taxi in europe-west4 (leaf) and one in europe-west3 (none). The
// page's own code is what runs; the referee's half (vehicleState.leaf from the taxi's URL) is
// cmd/referee/leaf_test.go.
const { test, expect } = require('@playwright/test');

const MAPS_STUB = `
window.google = { maps: {
  Map: class { constructor() {} fitBounds() {} },
  Marker: class { constructor() {} setIcon() {} setLabel() {} setPosition() {} },
  LatLngBounds: class { extend() {} },
  TrafficLayer: class { setMap() {} getMap() { return null; } },
  SymbolPath: { CIRCLE: 0 },
  Point: class { constructor() {} },
} };
window.__mapsReady();
`;

function state() {
  const car = (id, name, score, extra) => ({ id, name, lat: 45.81, lng: 15.98, score, deliveries: 3, timeouts: 0,
    asks: 30, latency_ms: 120, carrying: false, ...extra });
  return {
    landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }],
    vehicles: [
      car('v1', 'Eemshaven Elk', 90, { leaf: true }),         // europe-west4: Low CO2
      car('v2', 'Frankfurt Fox', 60, {}),                      // europe-west3: no label
      car('v3', 'Both Badger', 40, { leaf: true, private: true }),
    ],
    passengers: [], speedup: 20, routes: 'straight', traffic: 0, private_factor: 1.5,
  };
}

test('the leaf shows beside a taxi in a Low CO2 region and not beside one in europe-west3', async ({ page }) => {
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => r.fulfill({ json: state() }));
  await page.setViewportSize({ width: 1920, height: 1080 });
  // The big screen opens only with the room's code in its address.
  await page.goto(`/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}#main`); // the main screen, past the intro

  const elk = page.locator('#board tr', { hasText: 'Eemshaven Elk' });
  const fox = page.locator('#board tr', { hasText: 'Frankfurt Fox' });
  const badger = page.locator('#board tr', { hasText: 'Both Badger' });
  await expect(elk.locator('.leaf')).toHaveCount(1);
  await expect(elk.locator('.leaf')).toHaveAttribute('aria-label', 'low carbon region');
  await expect(fox.locator('.leaf')).toHaveCount(0);
  await expect(badger.locator('.lock')).toHaveCount(1);
  await expect(badger.locator('.leaf')).toHaveCount(1);
  // What a mark means is on the guide's scoring page; the big screen's footer holds the guide's address only.
  await expect(page.locator('#foot')).not.toContainText('Low CO2');
  await expect(page.locator('#foot .leaf')).toHaveCount(0);
  await expect(elk).toContainText('90'); // the score is the referee's, untouched by the mark
  await page.screenshot({ path: 'screenshots/leaf/leaf-shown.png' });
});
