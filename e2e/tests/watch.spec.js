// The phone view at /watch.
//
// Two kinds of test. The first stands in for Google Maps and for /state, since a local referee
// has no Maps key and a room of 30 is not on hand: the page's own code is what runs, in a
// Pixel 7 profile (Chromium, a phone's viewport, touch, a mobile user agent). The second runs
// against the real local referee: a taxi joined through the real /register, found by the page
// from what /join keeps, on the real /state, with no Maps key, so the board must read without
// the map. Neither is a real phone.
const { test, expect, devices } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
// The profile without defaultBrowserType, which a describe group may not set.
const { defaultBrowserType, ...PIXEL } = devices['Pixel 7'];

// Google Maps, as much of it as the page uses, recording what the page asked for.
const MAPS_STUB = `
window.__marks = [];
window.__map = { zoom: null, pan: null };
window.google = { maps: {
  Map: class { constructor() {} fitBounds() {} setOptions() {} setZoom(z) { window.__map.zoom = z; } panTo(p) { window.__map.pan = p; } },
  Marker: class { constructor(o) { this.o = o; this.icon = null; this.label = null; window.__marks.push(this); }
    setIcon(i) { this.icon = i; } setLabel(l) { this.label = l; } setPosition() {} setMap() {} },
  LatLngBounds: class { extend() {} },
  event: { addListenerOnce(m, name, cb) { setTimeout(cb, 50); } },
  SymbolPath: { CIRCLE: 0 },
  Point: class { constructor() {} },
} };
window.__mapsReady();
`;

const names = Array.from({ length: 30 }, (_, i) => `Car ${String(i + 1).padStart(2, '0')}`);
// Thirty cars; Car 01 leads, each one point behind the last.
// priv: the names the referee has proven private, each carrying "private": true.
// costs: name → the "cost" /state carries on a priced taxi; a name not in it has none.
function state(score = n => 300 - n * 10, priv = [], costs = {}) {
  return {
    landmarks: [{ id: 'a', name: 'Alpha', lat: 45.81, lng: 15.98 }, { id: 'b', name: 'Bravo', lat: 45.82, lng: 15.99 }],
    vehicles: names.map((name, i) => ({ id: `v${i + 1}`, name, lat: 45.81 + i / 1000, lng: 15.98, score: score(i + 1),
      deliveries: i % 7, timeouts: 0, asks: 30, latency_ms: 120, carrying: i % 3 === 0, ...(i % 3 === 0 ? { to: 'b' } : {}),
      ...(priv.includes(name) ? { private: true } : {}), ...(costs[name] ? { cost: costs[name] } : {}) })),
    passengers: [{ id: 'p1', from: 'a', to: 'b', fare: 10, expires_in_s: 30 }],
    speedup: 20, routes: 'straight', traffic: 0, private_factor: 1.5,
  };
}

// A page with the stubs in place and the taxi /join keeps (or none) in this browser.
async function open(page, { taxi, getState = () => state() } = {}) {
  const seen = { state: 0 };
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
  await page.route('**/state', r => { seen.state++; return r.fulfill({ json: getState() }); });
  if (taxi) await page.addInitScript(t => localStorage.setItem('rush.taxi', JSON.stringify(t)), taxi);
  await page.goto('/watch');
  return seen;
}

test.describe('the phone view, Maps and /state stood in for', () => {
  test.use(PIXEL);

  test('finds your own taxi from what /join kept, and pins it below the top ten', async ({ page }) => {
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 'x'.repeat(32) } });
    const mine = page.locator('#board tr.me');
    await expect(mine).toHaveCount(1);
    await expect(mine).toHaveAttribute('aria-current', 'true');
    await expect(mine.locator('.tag')).toHaveText('You');
    await expect(mine.locator('.rank')).toHaveText('14');
    await expect(mine).toContainText('Car 14');
    // Ten rows, the gap, then your own: not a board of thirty to scroll through.
    await expect(page.locator('#board tr')).toHaveCount(12);
    await expect(page.locator('#you-name')).toHaveText('Car 14');
    await expect(page.locator('#you-rank')).toHaveText('14 of 30');
    await expect(page.locator('#you-score')).toHaveText('160');
    await expect(page.locator('#you-state')).toHaveText('No passenger on board.');
    await expect(page.locator('#live')).toHaveText('Live');
    // The token proves the taxi is yours; the page never shows it.
    await expect(page.locator('body')).not.toContainText('x'.repeat(32));

    // On the map: your marker is the larger one, labelled, and the others are not.
    await expect.poll(() => page.evaluate(() => window.__marks.filter(m => m.o.title === 'Car 14')[0]?.icon?.scale)).toBe(9);
    expect(await page.evaluate(() => window.__marks.filter(m => m.label).map(m => [m.o.title, m.label.text]))).toEqual([['Car 14', 'You']]);
    await page.getByRole('button', { name: 'Find on the map' }).click();
    await expect.poll(() => page.evaluate(() => window.__map.zoom)).toBe(15);
    expect(await page.evaluate(() => window.__map.pan)).not.toBeNull();
    await page.screenshot({ path: 'screenshots/watch/watch-own-taxi_phone.png', fullPage: true });
  });

  // The phone half of the lock: the big screen's mark
  // beside a proven-private taxi, a line about your own, and the footer line saying what it means.
  test('the lock shows beside a proven-private taxi, on your own row and in the notes, and goes when the proof is lost', async ({ page }) => {
    let priv = ['Car 14', 'Car 02'];
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' }, getState: () => state(undefined, priv) });
    const mine = page.locator('#board tr.me');
    await expect(mine.locator('.lock')).toHaveCount(1);
    await expect(mine.locator('.lock')).toHaveAttribute('aria-label', 'proven private');
    await expect(page.locator('#board tr', { hasText: 'Car 02' }).locator('.lock')).toHaveCount(1);
    await expect(page.locator('#board tr', { hasText: 'Car 03' }).locator('.lock')).toHaveCount(0);
    await expect(page.locator('#board .lock')).toHaveCount(2);
    await expect(page.locator('#you-notes')).toContainText('Your taxi is proven private. Each fare ×1.5.');
    await expect(page.locator('#you-notes .lock')).toHaveCount(1);
    await expect(page.locator('#foot-notes')).toContainText('Proven private: a Cloud Run car only the dispatch may call. Each fare ×1.5.');
    await expect(page.locator('#foot-notes .lock')).toHaveCount(1);
    // The lock is a mark you can see: the size and the green the tokens give it, as on the big screen.
    const seen = await mine.locator('.lock').evaluate(e => {
      const p = document.createElement('i'); p.style.cssText = 'position:absolute;width:var(--s-4);color:var(--green)';
      document.body.append(p);
      const want = { w: getComputedStyle(p).width, c: getComputedStyle(p).color };
      p.remove();
      return { w: getComputedStyle(e).width, c: getComputedStyle(e).color, want };
    });
    expect(seen.w).toBe(seen.want.w);
    expect(seen.c).toBe(seen.want.c);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: 'screenshots/watch/watch-lock_phone.png', fullPage: true });

    priv = []; // the referee's next /state: the proof is lost
    await expect(page.locator('#board .lock')).toHaveCount(0);
    await expect(page.locator('#you-notes')).toBeEmpty();
    await expect(page.locator('#you-notes')).toBeHidden();
    await expect(page.locator('#you-rank')).toHaveText('14 of 30'); // still your taxi, still found
  });

  test('a taxi that is not proven private shows no lock beside it or in its own notes', async ({ page }) => {
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' }, getState: () => state(undefined, ['Car 05']) });
    await expect(page.locator('#board tr.me')).toHaveCount(1);
    await expect(page.locator('#board tr.me .lock')).toHaveCount(0);
    await expect(page.locator('#you-notes .lock')).toHaveCount(0);
    await expect(page.locator('#you-notes')).not.toContainText('proven private');
    await expect(page.locator('#board tr', { hasText: 'Car 05' }).locator('.lock')).toHaveCount(1);
  });

  // The phone half of the cost: your own taxi's cost,
  // band and ceiling state in your notes, the over-the-ceiling mark in its row, and one footer
  // line. The referee's half is cmd/referee/cost_test.go; the big screen's is cost.spec.js.
  const priced = (per_min, band, factor, over) => ({ per_min, band, factor, over: !!over, readable: true,
    ...(over ? { why: '4 instances > 3' } : {}) });

  test('your own cost, band and ceiling state show: under the ceiling and earning, then over it and not earning', async ({ page }) => {
    let over = false;
    const getState = () => state(undefined, [], {
      'Car 14': over ? priced(75, 'Europe', 0.75, true) : priced(25, 'near', 1),
      'Car 02': priced(12.5, 'far', 0.5, true), // another taxi, over the ceiling
    });
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' }, getState });
    const line = k => page.locator(`#you-notes li[data-line=${k}]`);

    // (a) Under the ceiling and earning.
    await expect(line('cost')).toHaveText('Cost: 25 points a minute.');
    await expect(line('band')).toHaveText('Band: near (the full price).');
    await expect(line('ceiling')).toHaveText('Ceiling: under it. Your taxi earns its fares.');
    await expect(page.locator('#you-notes .over')).toHaveCount(0);
    await expect(page.locator('#board tr.me .over')).toHaveCount(0);
    // Another taxi's state is on its own row, and is not read as yours.
    await expect(page.locator('#board tr', { hasText: 'Car 02' }).locator('.over')).toHaveCount(1);
    await expect(page.locator('#board .over')).toHaveCount(1);
    await expect(page.locator('#foot-cost')).toContainText('Over the ceiling: the car keeps paying its cost and earns no fares until it is back under.');
    await expect(page.locator('#foot-cost .over')).toHaveCount(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: 'screenshots/watch/watch-cost-under_phone.png', fullPage: true });

    // (b) Over the ceiling, not earning: your taxi's own mark and the reason, the cost still shown.
    over = true; // the referee's next /state
    await expect(line('cost')).toHaveText('Cost: 75 points a minute.');
    await expect(line('band')).toHaveText('Band: Europe (×0.75 of the full price).');
    await expect(line('ceiling')).toHaveText('Ceiling: over it (4 instances > 3). Your taxi keeps paying and earns no fares until it is back under.');
    await expect(line('ceiling').locator('.over')).toHaveAttribute('aria-label', 'over the ceiling, not earning');
    await expect(page.locator('#board tr.me .over')).toHaveCount(1);
    await expect(page.locator('#board .over')).toHaveCount(2);
    // The mark is a shape you can see: the size and the red the tokens give it.
    const seen = await page.locator('#board tr.me .over').evaluate(e => {
      const p = document.createElement('i'); p.style.cssText = 'position:absolute;width:var(--s-4);color:var(--red)';
      document.body.append(p);
      const want = { w: getComputedStyle(p).width, c: getComputedStyle(p).color };
      p.remove();
      return { w: getComputedStyle(e).width, c: getComputedStyle(e).color, want };
    });
    expect(seen.w).toBe(seen.want.w);
    expect(seen.c).toBe(seen.want.c);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: 'screenshots/watch/watch-cost-over_phone.png', fullPage: true });

    // Back under it at the next read: the mark and the reason go.
    over = false;
    await expect(line('ceiling')).toHaveText('Ceiling: under it. Your taxi earns its fares.');
    await expect(page.locator('#board tr.me .over')).toHaveCount(0);
  });

  test('a taxi the referee does not price shows no cost lines', async ({ page }) => {
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' }, getState: () => state(undefined, [], {}) });
    await expect(page.locator('#you-name')).toHaveText('Car 14');
    await expect(page.locator('#you-rank')).toHaveText('14 of 30');
    await expect(page.locator('#you-notes')).toBeEmpty();
    await expect(page.locator('#you-notes')).toBeHidden();
    await expect(page.locator('#board .over')).toHaveCount(0);
  });

  test('a service the referee could not read says it is priced as if at the ceiling, and still earns', async ({ page }) => {
    const unread = { per_min: 36, band: 'near', factor: 1, over: false, readable: false };
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' }, getState: () => state(undefined, [], { 'Car 14': unread }) });
    await expect(page.locator('#you-notes li[data-line=cost]')).toHaveText('Cost: 36 points a minute.');
    await expect(page.locator('#you-notes li[data-line=ceiling]')).toHaveText('Ceiling: your service could not be read, so you pay as if at it. Your taxi still earns.');
    await expect(page.locator('#board .over')).toHaveCount(0);
  });

  // A car the game cannot read: the API refused the read, which is
  // what a missing run.viewer grant gives, so /state carries no_grant. The owner sees a warning with
  // the guide's command, the dispatch's service account filled in, and the mark in the row; the box
  // goes at the first read that answers. The referee's half is TestCostViewNamesAMissingGrant.
  test('a car the game cannot read shows a warning with the command that fixes it, until it can be read', async ({ page }) => {
    let refused = true;
    const unread = { per_min: 180, band: 'near', factor: 1, over: false, readable: false, no_grant: true };
    await page.route('**/workshop/config.js', r => r.fulfill({ contentType: 'text/javascript',
      body: 'window.RUSH = {"game":"Test Rush","refereeSa":"referee@rush-test.iam.gserviceaccount.com"};' }));
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' },
      getState: () => state(undefined, [], { 'Car 14': refused ? unread : priced(25, 'near', 1) }) });
    const box = page.locator('#nogrant');
    await expect(box).toBeVisible();
    await expect(box).toHaveAttribute('role', 'alert');
    await expect(box.locator('.nogrant-head')).toHaveText('The game cannot read your car');
    await expect(page.locator('#nogrant-how')).toContainText('So your car pays 180 points a minute, as if at the ceiling');
    await expect(page.locator('#nogrant-cmd')).toHaveText('gcloud run services add-iam-policy-binding my-taxi \\\n' +
      '  --member "serviceAccount:referee@rush-test.iam.gserviceaccount.com" \\\n  --role roles/run.viewer');
    await expect(page.locator('#board tr.me .noread')).toHaveAttribute('aria-label', 'the game cannot read this car');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: 'screenshots/watch/watch-nogrant_phone.png', fullPage: true });

    // The grant is given: the next read answers, and the box and the mark go.
    refused = false;
    await expect(box).toBeHidden();
    await expect(page.locator('#board .noread')).toHaveCount(0);
  });

  test('a read that failed another way shows no grant warning', async ({ page }) => {
    const unread = { per_min: 36, band: 'near', factor: 1, over: false, readable: false };
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' }, getState: () => state(undefined, [], { 'Car 14': unread }) });
    await expect(page.locator('#you-notes li[data-line=ceiling]')).toBeVisible();
    await expect(page.locator('#nogrant')).toBeHidden();
    await expect(page.locator('#board .noread')).toHaveCount(0);
  });

  test('a taxi in the top ten is marked in place, with no second row', async ({ page }) => {
    await open(page, { taxi: { id: 'v03', name: 'Car 03', token: 't' } });
    await expect(page.locator('#board tr.me .rank')).toHaveText('3');
    await expect(page.locator('#board tr')).toHaveCount(10);
    await expect(page.locator('#you-rank')).toHaveText('3 of 30');
  });

  test('a phone with no taxi still reads the board, and offers to join', async ({ page }) => {
    await open(page);
    await expect(page.locator('#board tr')).toHaveCount(10);
    await expect(page.locator('#board tr.me')).toHaveCount(0);
    await expect(page.locator('#you-name')).toHaveText('No taxi on this device');
    await expect(page.getByRole('link', { name: 'Join the game' })).toHaveAttribute('href', '/join');
    await expect(page.getByRole('button', { name: 'Find on the map' })).toBeHidden();
  });

  test('a saved taxi the referee does not list says so', async ({ page }) => {
    await open(page, { taxi: { id: 'v99', name: 'Gone Car', token: 't' } });
    await expect(page.locator('#you-name')).toHaveText('Gone Car');
    await expect(page.locator('#you-state')).toHaveText('Looking for your taxi.'); // the first read can be a tick behind a join
    await expect(page.locator('#you-state')).toHaveText('Your taxi is gone. A new game has started, and your taxi is not in it.');
    await expect(page.getByRole('link', { name: 'Get a new taxi' })).toHaveAttribute('href', '/join');
    expect(await page.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')).token), 'the saved taxi is kept').toBe('t');
    await expect(page.locator('#board tr.me')).toHaveCount(0);
  });

  test('your place follows the scores on the next read', async ({ page }) => {
    let boost = false;
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' },
      getState: () => state(n => (boost && n === 14 ? 1000 : 300 - n * 10)) });
    await expect(page.locator('#you-rank')).toHaveText('14 of 30');
    boost = true;
    await expect(page.locator('#you-rank')).toHaveText('1 of 30', { timeout: 6000 });
    await expect(page.locator('#board tr.me .rank')).toHaveText('1');
    await expect(page.locator('#board tr')).toHaveCount(10);
  });

  test('it fits the phone: no sideways scroll, and the map is on the page', async ({ page }) => {
    await open(page, { taxi: { id: 'v14', name: 'Car 14', token: 't' } });
    await expect(page.locator('#board tr.me')).toHaveCount(1);
    const w = await page.evaluate(() => ({ doc: document.documentElement.scrollWidth, win: window.innerWidth }));
    expect(w.doc, `page ${w.doc} px wide in a ${w.win} px window`).toBeLessThanOrEqual(w.win);
    const box = await page.locator('.mapbox').boundingBox();
    expect(box.width).toBeGreaterThan(w.win * 0.8);
    expect(box.height).toBeGreaterThanOrEqual(280);
  });

  test('it asks for /state more slowly than the big screen, and not at all while hidden', async ({ page }) => {
    const seen = await open(page);
    await expect(page.locator('#board tr')).toHaveCount(10);
    const t0 = seen.state;
    await page.waitForTimeout(6000);
    const n = seen.state - t0;
    // 1.5 s apart: three or four in six seconds. The big screen's 500 ms would make twelve.
    expect(n, `${n} reads of /state in 6 s`).toBeLessThanOrEqual(5);
    expect(n).toBeGreaterThanOrEqual(2);

    const hide = hidden => page.evaluate(h => {
      Object.defineProperty(document, 'hidden', { configurable: true, get: () => h });
      document.dispatchEvent(new Event('visibilitychange'));
    }, hidden);
    await hide(true);
    await page.waitForTimeout(500); // a read already on its way lands
    const h0 = seen.state;
    await page.waitForTimeout(4000);
    expect(seen.state - h0, 'reads of /state while the tab is hidden').toBe(0);
    await hide(false);
    await expect.poll(() => seen.state, { message: 'a read as soon as the tab shows again' }).toBeGreaterThan(h0);
  });

  test('a lost connection says so, and the board comes back with it', async ({ page }) => {
    let down = false;
    await open(page, { getState: () => state() });
    await page.route('**/state', r => (down ? r.abort() : r.fulfill({ json: state() })));
    await expect(page.locator('#live')).toHaveText('Live');
    down = true;
    await expect(page.locator('#live')).toHaveText('Reconnecting', { timeout: 6000 });
    await expect(page.locator('#board tr')).toHaveCount(10); // the last board stays
    down = false;
    await expect(page.locator('#live')).toHaveText('Live', { timeout: 12000 });
  });
});

test.describe('the phone view on the real referee', () => {
  test.skip(!LOCAL, 'creates a taxi: local only');
  test.use(PIXEL);

  test('a taxi joined for real is found on the real /state, with no Maps key', async ({ page, request }) => {
    const name = (await (await request.get('/name')).text()).trim();
    const r = await request.post('/register', { data: { name, code: JOIN_CODE } });
    expect(r.status(), 'the join').toBe(200);
    const taxi = await r.json();
    await page.addInitScript(t => localStorage.setItem('rush.taxi', JSON.stringify(t)), { id: taxi.id, name: taxi.name, token: taxi.token });
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.goto('/watch');
    await expect(page.locator('#board tr.me')).toHaveCount(1);
    await expect(page.locator('#board tr.me')).toContainText(name);
    await expect(page.locator('#you-name')).toHaveText(name);
    await expect(page.locator('#live')).toHaveText('Live');
    // No Maps key here: the page says why there is no map, and the board reads all the same.
    await expect(page.locator('#err')).toContainText('no Maps key');
    // With no map, the empty map box folds to the one line, so the board moves up; and your
    // row's name is whole. (Where the row falls depends on how many taxis the game holds.)
    const box = await page.locator('.mapbox').boundingBox();
    expect(box.height, 'the map box folds to its notice').toBeLessThan(150);
    expect(await page.locator('#board tr.me .name').evaluate(e => e.scrollWidth <= e.clientWidth), 'the name is not cut').toBe(true);
    expect(errors, 'no script error').toEqual([]);
    await page.screenshot({ path: 'screenshots/watch/watch-real-referee_phone.png', fullPage: true });
  });

  test('the join page leads to it', async ({ page }) => {
    await page.goto(`/join?code=${JOIN_CODE}`);
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    const name = await page.locator('#taxi-name').textContent();
    await page.getByRole('link', { name: 'Watch your taxi on the map' }).click();
    await expect(page).toHaveURL(/\/watch$/);
    await expect(page.locator('#board tr.me')).toContainText(name);
  });
});
