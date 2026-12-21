// The lock on the big screen.
//
// A local referee cannot prove a taxi private (that needs Cloud Run), and without a Maps key
// the big screen shows its notice in place of the map and the board. So this test stands in
// for both: Google Maps is a stub that draws nothing, /config hands the page a key, and
// /state is a game in which one taxi is proven private and then loses the proof. The page's
// own code is what runs; the referee's half (vehicleState.private) is cmd/referee/proof_test.go.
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

function state(privateNow) {
  const car = (id, name, score, priv) => ({ id, name, lat: 45.81, lng: 15.98, score, deliveries: 3, timeouts: 0,
    asks: 30, latency_ms: 120, carrying: false, ...(priv ? { private: true } : {}) });
  return {
    landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }],
    vehicles: [car('v1', 'Quiet Otter', 90, privateNow), car('v2', 'Loud Lynx', 60, false)],
    passengers: [], speedup: 20, routes: 'straight', traffic: 0, private_factor: 1.5,
  };
}

test('the lock shows beside a proven-private taxi and goes when the proof is lost', async ({ page }) => {
  let priv = true;
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => r.fulfill({ json: state(priv) }));
  await page.setViewportSize({ width: 1920, height: 1080 });
  // The big screen opens only with the room's code in its address.
  await page.goto(`/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}#main`); // the main screen, past the intro

  const otter = page.locator('#board tr', { hasText: 'Quiet Otter' });
  const lynx = page.locator('#board tr', { hasText: 'Loud Lynx' });
  await expect(otter.locator('.lock')).toHaveCount(1);
  await expect(otter.locator('.lock')).toHaveAttribute('aria-label', 'proven private');
  await expect(lynx.locator('.lock')).toHaveCount(0);
  // What a mark means is on the guide's scoring page; the big screen's footer holds the guide's address only.
  await expect(page.locator('#foot')).not.toContainText('Proven private');
  await expect(page.locator('#foot .lock')).toHaveCount(0);
  await page.screenshot({ path: 'screenshots/lock/lock-shown.png' });

  priv = false; // the referee's next /state: the proof is lost
  await expect(otter.locator('.lock')).toHaveCount(0);
  await page.screenshot({ path: 'screenshots/lock/lock-gone.png' });
});
