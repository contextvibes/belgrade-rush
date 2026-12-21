// The phone's trip card, route and rush nudge. On a Pixel 7, /state stood in for and the map
// the stand-in (fakemaps.js): the card's line going to a pickup, carrying, and idle; the leg's bar
// and arrival; the pop and the vibration on a delivery; your own taxi's line and its two rings, and
// nobody else's; "Follow my taxi"; and the rush nudge. The last test reads the real referee's
// /state for the leg's fields. Screenshots go to screenshots/trip/.
const { test, expect, devices } = require('@playwright/test');
const { fakeMap } = require('./fakemaps');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const { defaultBrowserType, ...PIXEL } = devices['Pixel 7'];

// Belgrade's stops, as cmd/referee/cities.go has them (a few).
const STOPS = [
  ['kalemegdan', 'Kalemegdan', 44.8231, 20.4503], ['trg-republike', 'Trg republike', 44.8163, 20.4603],
  ['vuk', 'Vukov spomenik', 44.8055, 20.4785], ['ada', 'Ada Ciganlija', 44.7890, 20.4130],
  ['zemun', 'Zemun', 44.8480, 20.4110], ['slavija', 'Slavija', 44.8025, 20.4665],
].map(([id, name, lat, lng]) => ({ id, name, lat, lng }));
const at = id => STOPS.find(l => l.id === id);

const ME = { id: 'v0', name: 'Brave Otter', token: 't'.repeat(32) };
const MINE_AT = { lat: 44.8200, lng: 20.4560 }; // between Kalemegdan and Trg republike

// The world the test sets, turned into a /state body. `you` is your taxi's own fields.
function state(w) {
  const vehicles = [{ id: ME.id, name: ME.name, class: 'hosted', strategy: 'greedy', lat: MINE_AT.lat, lng: MINE_AT.lng,
    score: w.score, deliveries: w.deliveries, timeouts: 0, asks: 10, latency_ms: 40, carrying: false, ...w.you }];
  for (let i = 1; i < 8; i++) {
    const l = STOPS[i % STOPS.length];
    vehicles.push({ id: `v${i}`, name: `Taxi ${i}`, class: 'hosted', lat: l.lat + 0.001, lng: l.lng + 0.001, score: 10 * i, deliveries: i,
      timeouts: 0, asks: 5, latency_ms: 50, carrying: i % 2 === 0, to: 'slavija', eta_s: 5, leg_s: 9, ...(i % 2 === 0 ? { fare: 20 } : {}) });
  }
  const passengers = [
    { id: 'p1', from: 'vuk', to: 'zemun', fare: 12, expires_in_s: 40 },
    { id: 'p2', from: 'vuk', to: 'ada', fare: 30, expires_in_s: 40 },
    { id: 'p3', from: 'kalemegdan', to: 'slavija', fare: 8, expires_in_s: 40 },
  ];
  const s = { landmarks: STOPS, vehicles, passengers, speedup: 20, routes: 'straight', traffic: 0, private_factor: 1.5,
    busy: { share: 1, orange_at: 6, red_at: 10 } };
  if (w.rush) s.rush = { stop: 'zemun', name: 'Zemun', start: '2026-12-12T10:00:00Z', end: '2026-12-12T10:00:45Z', ends_in_s: 38 };
  return s;
}

const TO_PICKUP = { to: 'vuk', eta_s: 6, leg_s: 12 };
const CARRYING = { carrying: true, to: 'ada', fare: 30, eta_s: 9, leg_s: 18 };

async function open(page, w, { taxi = ME } = {}) {
  await fakeMap(page);
  await page.route('**/state', r => r.fulfill({ json: state(w) }));
  await page.route('**/here', r => r.fulfill({ status: 204 }));
  await page.addInitScript(t => {
    window.__buzz = [];
    navigator.vibrate = ms => { window.__buzz.push(ms); return true; };
    if (t) localStorage.setItem('rush.taxi', JSON.stringify(t));
  }, taxi);
  await page.goto('/watch');
  await expect(page.locator('#live')).toHaveText('Live');
}

// The stand-in map's view of your line and the two rings.
const lines = page => page.evaluate(() => [...document.querySelectorAll('.fake-line')].map(e => JSON.parse(e.dataset.path || '[]')));
const ring = (page, title) => page.evaluate(t => {
  const e = [...document.querySelectorAll('.fake-marker')].find(m => m.dataset.title === t);
  return e && e.style.display !== 'none';
}, title);
const near = (a, b) => Math.abs(a.lat - b.lat) < 1e-6 && Math.abs(a.lng - b.lng) < 1e-6;

test.describe('the phone trip card, route and rush nudge', () => {
  test.use(PIXEL);

  test('going to a pickup, carrying, a delivery pop, then idle: the card, the bar, the line and the rings follow', async ({ page }) => {
    const w = { score: 100, deliveries: 3, you: TO_PICKUP };
    await open(page, w);

    // To a pickup: the stop, the best fare waiting there, and its drop-off.
    await expect(page.locator('#you-state')).toHaveText('Going to Vukov spomenik to pick up a passenger, then to Ada Ciganlija. Pays 30 points.');
    await expect(page.locator('#trip')).toBeVisible();
    await expect(page.locator('#trip-bar')).toHaveAttribute('aria-valuenow', '50');
    await expect(page.locator('#trip-eta')).toHaveText(/^Arrives in 6 s, at \d\d:\d\d:\d\d/);
    // One line, yours: from your taxi to the pickup, on to the drop-off. The rings at both.
    await expect.poll(async () => (await lines(page)).filter(p => p.length).length).toBe(1);
    const [path] = (await lines(page)).filter(p => p.length);
    expect(path).toHaveLength(3);
    expect(near(path[1], at('vuk')) && near(path[2], at('ada')), JSON.stringify(path)).toBe(true);
    expect(await ring(page, 'Pickup')).toBe(true);
    expect(await ring(page, 'Drop-off')).toBe(true);
    await page.waitForTimeout(400);
    await page.screenshot({ path: 'screenshots/trip/to-pickup_phone.png', fullPage: true });

    // Carrying: the drop-off and the fare; the line goes to the drop-off only, the pickup ring goes.
    w.you = CARRYING;
    await expect(page.locator('#you-state')).toHaveText('Carrying a passenger to Ada Ciganlija. Pays 30 points.', { timeout: 5000 });
    await expect(page.locator('#trip-bar')).toHaveAttribute('aria-valuenow', '50');
    await expect.poll(async () => (await lines(page)).find(p => p.length)?.length).toBe(2);
    expect(near((await lines(page)).find(p => p.length)[1], at('ada'))).toBe(true);
    expect(await ring(page, 'Pickup')).toBe(false);
    expect(await ring(page, 'Drop-off')).toBe(true);
    await page.waitForTimeout(400);
    await page.screenshot({ path: 'screenshots/trip/carrying_phone.png', fullPage: true });

    // Delivered: the pop names what it earned and where, and the phone buzzes once.
    Object.assign(w, { score: 130, deliveries: 4, you: {} });
    await expect(page.locator('#pop')).toHaveText('+30 at Ada Ciganlija', { timeout: 5000 });
    await expect(page.locator('#pop')).toBeVisible();
    expect(await page.evaluate(() => window.__buzz)).toEqual([60]);
    await expect(page.locator('#you-state')).toHaveText('No passenger on board.');
    await expect(page.locator('#trip')).toBeHidden();
    await page.waitForTimeout(350);
    await page.screenshot({ path: 'screenshots/trip/delivery-pop_phone.png' });
    // It goes by itself, and no line or ring stays behind.
    await expect(page.locator('#pop')).toBeHidden({ timeout: 4000 });
    expect((await lines(page)).filter(p => p.length)).toEqual([]);
    expect(await ring(page, 'Drop-off')).toBe(false);
    expect(await page.evaluate(() => window.__buzz)).toEqual([60]); // one delivery, one buzz
  });

  test('"Follow my taxi" keeps the map on your taxi, and a second press lets it go', async ({ page }) => {
    await open(page, { score: 100, deliveries: 3, you: CARRYING });
    const follow = page.getByRole('button', { name: 'Follow my taxi' });
    await expect(follow).toBeVisible();
    await expect(follow).toHaveAttribute('aria-pressed', 'false');
    await follow.click();
    await expect(page.getByRole('button', { name: 'Following my taxi' })).toHaveAttribute('aria-pressed', 'true');
    // The stand-in map's centre: on your taxi, at street zoom.
    const view = () => page.evaluate(() => {
      const m = document.querySelector('#map'), r = m.getBoundingClientRect();
      const mine = [...document.querySelectorAll('.fake-marker')].find(e => e.dataset.title === 'Brave Otter').getBoundingClientRect();
      return { dx: Math.abs(mine.x + mine.width / 2 - (r.x + r.width / 2)), dy: Math.abs(mine.y + mine.height / 2 - (r.y + r.height / 2)) };
    });
    await expect.poll(async () => { const v = await view(); return v.dx < 3 && v.dy < 3; }, { timeout: 5000 }).toBe(true);
    await page.getByRole('button', { name: 'Following my taxi' }).click();
    await expect(page.getByRole('button', { name: 'Follow my taxi' })).toHaveAttribute('aria-pressed', 'false');
  });

  test('the rush nudge: how far the rush is from your taxi, how that is reckoned, and a tip', async ({ page }) => {
    await open(page, { score: 100, deliveries: 3, you: CARRYING, rush: true });
    // Straight line at 25 km/h, game time, over speedup 20: the page's own sum, done here again.
    const R = 6371000, r = x => x * Math.PI / 180, z = at('zemun');
    const h = Math.sin(r(z.lat - MINE_AT.lat) / 2) ** 2 + Math.cos(r(MINE_AT.lat)) * Math.cos(r(z.lat)) * Math.sin(r(z.lng - MINE_AT.lng) / 2) ** 2;
    const sec = 2 * R * Math.asin(Math.sqrt(h)) / (25 / 3.6) / 20;
    expect(sec, 'Zemun from the test taxi, real seconds').toBeLessThan(90);
    await expect(page.locator('#nudge-head')).toHaveText(`Rush at Zemun, ~${Math.round(sec)} s from you`);
    await expect(page.locator('#nudge-how')).toHaveText('Ends in 38 s. Straight line at 25 km/h, game time ×20; streets are longer.');
    await expect(page.locator('#nudge-tip')).toHaveText(/^Tip: none of these strategies aims at rushes\. A change of strategy could chase them\.$/);
    await expect(page.locator('#rush')).toHaveText('Rush at Zemun!'); // the banner over the map stays
    await page.waitForTimeout(400);
    await page.screenshot({ path: 'screenshots/trip/rush-nudge_phone.png', fullPage: true });
  });

  test('a phone with no taxi gets no card, no line, no rings and no follow button', async ({ page }) => {
    await open(page, { score: 100, deliveries: 3, you: CARRYING, rush: true }, { taxi: null });
    await expect(page.locator('#you-name')).toHaveText('No taxi on this device');
    await expect(page.locator('#trip')).toBeHidden();
    await expect(page.locator('#nudge')).toBeHidden();
    await expect(page.locator('#follow')).toBeHidden();
    await page.waitForTimeout(1800); // a second read
    expect((await lines(page)).filter(p => p.length)).toEqual([]);
    expect(await ring(page, 'Pickup')).toBe(false);
    expect(await ring(page, 'Drop-off')).toBe(false);
  });

  // A stop's name with a Serbian letter fetches the ten-letter Roboto subset, a few kB, and never
  // the whole latin-ext file (web/fonts/fonts.css).
  test('a stop named with "ć" draws it in Roboto from the small Serbian subset, not latin-ext', async ({ page }) => {
    const fonts = [];
    page.on('response', async r => { if (r.url().includes('/fonts/') && r.url().endsWith('.woff2')) fonts.push([new URL(r.url()).pathname, (await r.body()).length]); });
    STOPS.push({ id: 'dorcol', name: 'Dorćol', lat: 44.8270, lng: 20.4610 });
    try {
      await open(page, { score: 100, deliveries: 3, you: { carrying: true, to: 'dorcol', fare: 21, eta_s: 4, leg_s: 8 } });
      await expect(page.locator('#you-state')).toHaveText('Carrying a passenger to Dorćol. Pays 21 points.');
      await expect.poll(() => page.evaluate(() => document.fonts.check('16px Roboto', 'ć') && [...document.fonts].some(f => f.family.includes('Roboto') && f.unicodeRange.includes('U+106-107') && f.status === 'loaded')))
        .toBe(true);
      const sr = fonts.find(([p]) => p === '/fonts/roboto-100-900-sr-latn.woff2');
      expect(sr, JSON.stringify(fonts)).toBeTruthy();
      expect(sr[1], 'the Serbian subset, bytes').toBeLessThan(5000);
      expect(fonts.map(([p]) => p)).not.toContain('/fonts/roboto-100-900-latin-ext.woff2');
    } finally { STOPS.pop(); }
  });

  test('the real referee sends a moving taxi\'s leg, and a carrying one\'s fare', async ({ request }) => {
    test.skip(!LOCAL, 'joins a taxi: local only');
    for (let i = 0; i < 3; i++) {
      const name = (await (await request.get('/name')).text()).trim();
      await request.post('/register', { data: { name, code: JOIN_CODE } });
    }
    let seen = null;
    await expect.poll(async () => {
      const s = await (await request.get('/state')).json();
      seen = s.vehicles.find(v => v.to && v.leg_s && (!v.carrying || v.fare));
      return !!seen;
    }, { timeout: 30000, message: 'a moving taxi with its leg on /state' }).toBe(true);
    expect(seen.leg_s).toBeGreaterThan(0);
    expect(seen.eta_s ?? 0).toBeLessThanOrEqual(seen.leg_s);
    const s = await (await request.get('/state')).json();
    for (const v of s.vehicles) {
      if (!v.to) expect(v.leg_s, `${v.name} stands`).toBeUndefined();
      if (v.carrying) expect(v.fare, `${v.name} carries`).toBeGreaterThan(0);
      else expect(v.fare, `${v.name} is empty`).toBeUndefined();
    }
  });
});
