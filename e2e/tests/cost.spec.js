// The cost on the big screen.
//
// As in lock.spec.js and leaf.spec.js: without a Maps key the big screen shows its notice in
// place of the map and the board, so Google Maps is a stub that draws nothing, /config hands
// the page a key, and /state is a game with a test taxi in each state: under the ceiling and
// earning, and then over the ceiling and not earning, each with its band and its points a
// minute. The page's own code is what runs; the referee's half (vehicleState.cost) is
// cmd/referee/cost_test.go. The phone view's half is in watch.spec.js.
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

// A stock taxi (1 vCPU, 512Mi, 1 instance) pays 25 a minute in the near band; 3 instances is the
// ceiling's, 4 is over it.
const cost = (per_min, band, factor, over) => ({ per_min, band, factor, over: !!over, readable: true,
  ...(over ? { why: '4 instances > 3' } : {}) });

// foxOver: Frankfurt Fox, in the Europe band, is over the ceiling now.
function state(foxOver) {
  const car = (id, name, score, extra) => ({ id, name, lat: 45.81, lng: 15.98, score, deliveries: 3, timeouts: 0,
    asks: 30, latency_ms: 120, carrying: false, ...extra });
  return {
    landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }],
    vehicles: [
      car('v1', 'Eemshaven Elk', 90, { leaf: true, cost: cost(25, 'near', 1) }),        // europe-west4
      car('v2', 'Frankfurt Fox', 60, { cost: foxOver ? cost(75, 'Europe', 0.75, true) : cost(18.75, 'Europe', 0.75) }),
      car('v3', 'Oregon Owl', 40, { cost: cost(12.5, 'far', 0.5) }),                    // us-central1
      car('v4', 'Hosted Hare', 30, {}),                                                 // not priced
    ],
    passengers: [], speedup: 20, routes: 'straight', traffic: 0, private_factor: 1.5,
  };
}

// A car the game cannot read: the mark beside its name, and a line
// under the board that names it, also when it is below the rows that fit.
test('a car the game cannot read is marked on the board and named under it, below the top too', async ({ page }) => {
  let refused = true;
  const unread = { per_min: 180, band: 'near', factor: 1, over: false, readable: false, no_grant: true };
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => {
    const s = state(false);
    s.vehicles[1].cost = refused ? unread : cost(18.75, 'Europe', 0.75); // Frankfurt Fox, first
    s.vehicles[1].score = 1000;
    // Fourteen more cars above Puffin, so it is below the twelve rows the board holds.
    for (let i = 0; i < 14; i++) s.vehicles.push({ ...s.vehicles[0], id: `x${i}`, name: `Filler ${i}`, score: 500 + i, cost: cost(25, 'near', 1) });
    s.vehicles.push({ ...s.vehicles[0], id: 'p', name: 'Jolly Puffin', score: 0, cost: refused ? unread : cost(25, 'near', 1) });
    return r.fulfill({ json: s });
  });
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto(`/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}#main`);

  const row = name => page.locator('#board tr', { hasText: name });
  await expect(row('Frankfurt Fox').locator('.noread')).toHaveAttribute('aria-label', 'the game cannot read this car');
  await expect(row('Eemshaven Elk').locator('.noread')).toHaveCount(0);
  await expect(row('Jolly Puffin')).toHaveCount(0); // below the rows that fit
  const line = page.locator('#nogrant');
  await expect(line).toBeVisible();
  await expect(line).toHaveText("The game cannot read Frankfurt Fox, Jolly Puffin. They pay as if at the ceiling. Owner: your taxi's page has the command that fixes it.");
  await expect(line.locator('.noread')).toHaveCount(1);
  await page.screenshot({ path: 'screenshots/cost/cost-board-nogrant.png' });

  // Both grants given: the next read answers, and the marks and the line go.
  refused = false;
  await expect(line).toBeHidden();
  await expect(page.locator('#board .noread')).toHaveCount(0);
});

test('the board shows points a minute and the band for each car, and the over-ceiling mark only on a car over it', async ({ page }) => {
  let foxOver = false;
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => r.fulfill({ json: state(foxOver) }));
  await page.setViewportSize({ width: 1920, height: 1080 });
  // The big screen opens only with the room's code in its address.
  await page.goto(`/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}#main`); // the main screen, past the intro

  const row = name => page.locator('#board tr', { hasText: name });
  const costOf = name => row(name).locator('td').nth(3); // # | Car | Score | Cost | Fares | ms | Missed

  // (a) Under the ceiling and earning: points a minute and the band, no over mark.
  await expect(page.locator('thead th').nth(3)).toHaveText('Cost');
  await expect(costOf('Eemshaven Elk')).toHaveText('25near');
  await expect(costOf('Frankfurt Fox')).toHaveText('18.75Europe');
  await expect(costOf('Oregon Owl')).toHaveText('12.5far');
  await expect(costOf('Hosted Hare')).toHaveText('–');   // a car the referee does not price
  await expect(page.locator('#board .over')).toHaveCount(0);
  // What a mark means is on the guide's scoring page; the big screen's footer holds the guide's address only.
  await expect(page.locator('#foot')).not.toContainText('Over the ceiling');
  await expect(page.locator('#foot .over')).toHaveCount(0);
  await expect(row('Frankfurt Fox')).toContainText('60'); // the score is the referee's, untouched by the mark
  await page.screenshot({ path: 'screenshots/cost/cost-board-under.png' });

  // (b) Over the ceiling, not earning: the mark beside that car and no other; its cost still shown.
  foxOver = true; // the referee's next /state
  await expect(row('Frankfurt Fox').locator('.over')).toHaveCount(1);
  await expect(row('Frankfurt Fox').locator('.over')).toHaveAttribute('aria-label', 'over the ceiling, not earning');
  await expect(costOf('Frankfurt Fox')).toHaveText('75Europe');
  await expect(page.locator('#board .over')).toHaveCount(1);
  await expect(row('Eemshaven Elk').locator('.over')).toHaveCount(0);
  await expect(row('Eemshaven Elk').locator('.leaf')).toHaveCount(1); // the leaf is unchanged beside it
  // The mark is a shape you can see: the size and the red the tokens give it.
  const seen = await row('Frankfurt Fox').locator('.over').evaluate(e => {
    const p = document.createElement('i'); p.style.cssText = 'position:absolute;width:var(--s-4);color:var(--red)';
    document.body.append(p);
    const want = { w: getComputedStyle(p).width, c: getComputedStyle(p).color };
    p.remove();
    return { w: getComputedStyle(e).width, c: getComputedStyle(e).color, want };
  });
  expect(seen.w).toBe(seen.want.w);
  expect(seen.c).toBe(seen.want.c);
  await page.screenshot({ path: 'screenshots/cost/cost-board-over.png' });

  // Back under it at the next read: the mark goes.
  foxOver = false;
  await expect(page.locator('#board .over')).toHaveCount(0);
  await expect(costOf('Frankfurt Fox')).toHaveText('18.75Europe');
});
