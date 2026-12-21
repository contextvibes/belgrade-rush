// Busy stops and rushes (rush.go), on the big screen and on a phone: a stop's dot is ink, orange
// and red by the lines /state sends in `busy` (relative to a stop's share of the target), it grows up to 15, and while /state has a rush a banner names its stop. Maps and
// /state are stood in for (fakemaps.js on the big screen, a recording stub on the phone).
const { test, expect, devices } = require('@playwright/test');
const { fakeMap } = require('./fakemaps');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}#main`;
const { defaultBrowserType, ...PIXEL } = devices['Pixel 7'];

// Belgrade's stops, as cmd/referee/cities.go has them.
const BELGRADE = [
  ['kalemegdan', 'Kalemegdan', 44.8231, 20.4503], ['trg-republike', 'Trg republike', 44.8163, 20.4603],
  ['skadarlija', 'Skadarlija', 44.8178, 20.4645], ['dorcol', 'Dorćol', 44.8270, 20.4610],
  ['slavija', 'Slavija', 44.8025, 20.4665], ['hram', 'Hram Svetog Save', 44.7981, 20.4690],
  ['vuk', 'Vukov spomenik', 44.8055, 20.4785], ['autokomanda', 'Autokomanda', 44.7880, 20.4720],
  ['marakana', 'Marakana', 44.7832, 20.4648], ['waterfront', 'Beograd na vodi', 44.8040, 20.4480],
  ['ada', 'Ada Ciganlija', 44.7890, 20.4130], ['usce', 'Ušće', 44.8155, 20.4365],
  ['arena', 'Arena', 44.8142, 20.4213], ['zemun', 'Zemun', 44.8480, 20.4110], ['fon', 'FON', 44.7725, 20.4751],
].map(([id, name, lat, lng]) => ({ id, name, lat, lng }));

// How many wait at each stop: each side of each line at 100 taxis (7, 10), one past the old cap of 8
// and one past the new of 15.
const WAITING = { kalemegdan: 0, 'trg-republike': 3, skadarlija: 6, dorcol: 7, slavija: 9, hram: 10, vuk: 17, autokomanda: 2, fon: 12 };
const AT_100 = { share: 4.67, orange_at: 7, red_at: 10 }, AT_250 = { share: 11.67, orange_at: 18, red_at: 24 };
const band = (n, b) => n >= b.red_at ? 'red' : n >= b.orange_at ? 'orange' : 'ink';

function state(rush, busy = AT_100) {
  const passengers = [];
  for (const [from, n] of Object.entries(WAITING)) for (let j = 0; j < n; j++) passengers.push({ id: `${from}${j}`, from, to: 'zemun', fare: 10, expires_in_s: 60 });
  const vehicles = Array.from({ length: 20 }, (_, i) => {
    const l = BELGRADE[i % BELGRADE.length];
    return { id: `v${i}`, name: `Taxi ${i}`, class: 'hosted', lat: l.lat + 0.0005, lng: l.lng + 0.0007, score: 100 + i, deliveries: i,
      timeouts: 0, asks: 10, latency_ms: 50, carrying: i % 2 === 0 };
  });
  const s = { landmarks: BELGRADE, vehicles, passengers, speedup: 1, routes: 'google', traffic: 1.1, private_factor: 1.5, busy };
  if (rush) s.rush = { stop: 'vuk', name: 'Vukov spomenik', start: '2026-12-12T10:00:00Z', end: '2026-12-12T10:00:45Z', ends_in_s: 30 };
  return s;
}

const hex = rgb => '#' + rgb.match(/\d+/g).slice(0, 3).map(n => (+n).toString(16).padStart(2, '0')).join('');

test.describe('busy stops and rushes', () => {
  test('the big screen: dots by band, growing to 15, and a rush banner clear of the board and the QR code', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await fakeMap(page);
    let rush = true, busy = AT_100;
    await page.route('**/state', r => r.fulfill({ json: state(rush, busy) }));
    await page.goto(SCREEN);
    await expect(page.locator('#rush')).toHaveText('Rush at Vukov spomenik!');
    await expect(page.locator('.fake-label.lm-label')).toHaveCount(BELGRADE.length);
    const tokens = await page.evaluate(() => {
      const p = document.body.appendChild(document.createElement('i')), t = n => { p.style.color = `var(${n})`; return getComputedStyle(p).color; };
      return { ink: t('--ink'), orange: t('--orange'), red: t('--red') };
    });
    // A stop's dot is the marker at zIndex 1 under its name's label; the dots are made in the landmarks' order.
    const dots = () => page.evaluate(() => [...document.querySelectorAll('.fake-marker')]
      .filter(e => e.style.zIndex === '1').map(e => ({ bg: getComputedStyle(e).backgroundColor, scale: +e.dataset.scale })));
    const bands = async b => {
      const d = await dots(), got = { ink: [], orange: [], red: [] };
      expect(d).toHaveLength(BELGRADE.length);
      BELGRADE.forEach((l, i) => {
        const n = WAITING[l.id] || 0;
        expect(hex(d[i].bg), `${l.name}, ${n} waiting, lines ${b.orange_at}/${b.red_at}`).toBe(hex(tokens[band(n, b)]));
        expect(d[i].scale, `${l.name}, ${n} waiting`).toBe(4 + Math.min(n, 15) * 1.5);
        got[band(n, b)].push(l.name);
      });
      return got;
    };
    const names = await page.evaluate(() => [...document.querySelectorAll('.fake-label.lm-label')].map(e => e.textContent));
    expect(names).toContain('Vukov spomenik · 17');
    const at100 = await bands(AT_100);
    expect(at100.orange).toEqual(['Dorćol', 'Slavija']);
    expect(at100.red).toEqual(['Hram Svetog Save', 'Vukov spomenik', 'FON']);

    // The banner covers neither the board nor the QR code.
    const box = sel => page.locator(sel).first().boundingBox();
    const banner = await box('#rush'), side = await box('#side');
    expect(banner.x + banner.width).toBeLessThanOrEqual(side.x);
    await page.screenshot({ path: 'screenshots/local/rush-big-screen_projector.png' });

    // The rush ends: the banner goes. At 250 taxis the lines move up, and the same stops redraw.
    rush = false; busy = AT_250;
    await expect(page.locator('#rush')).toBeHidden({ timeout: 5000 });
    await expect.poll(async () => hex((await dots())[6].bg)).toBe(hex(tokens.ink)); // Vukov spomenik, 17
    const at250 = await bands(AT_250);
    expect(at250.orange).toEqual([]);
    expect(at250.red).toEqual([]);
    await page.screenshot({ path: 'screenshots/local/rush-big-screen-250-lines_projector.png' });
  });

  test('a phone: dots by band and the rush banner over the map', async ({ browser }) => {
    const ctx = await browser.newContext(PIXEL);
    const page = await ctx.newPage();
    await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
    await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: `
      window.__marks = [];
      window.google = { maps: {
        Map: class { constructor() {} fitBounds() {} setOptions() {} setZoom() {} panTo() {} },
        Marker: class { constructor(o) { this.o = o; this.icon = null; window.__marks.push(this); } setIcon(i) { this.icon = i; } setLabel() {} setPosition() {} setMap() {} },
        LatLngBounds: class { extend() {} }, event: { addListenerOnce(m, n, cb) { setTimeout(cb, 50); } },
        SymbolPath: { CIRCLE: 0 }, Point: class { constructor() {} },
      } };
      window.__mapsReady();` }));
    let rush = true;
    await page.route('**/state', r => r.fulfill({ json: state(rush) }));
    await page.goto('/watch');
    await expect(page.locator('#rush')).toHaveText('Rush at Vukov spomenik!');
    const banner = await page.locator('#rush').boundingBox(), map = await page.locator('.mapbox').boundingBox();
    expect(banner.y).toBeGreaterThanOrEqual(map.y);
    expect(banner.y + banner.height).toBeLessThanOrEqual(map.y + map.height);
    await expect.poll(() => page.evaluate(() => window.__marks.filter(m => m.o.zIndex === 1 && m.icon).length)).toBe(BELGRADE.length);
    const stops = await page.evaluate(() => Object.fromEntries(window.__marks.filter(m => m.o.zIndex === 1)
      .map(m => [m.o.title, { fill: m.icon.fillColor, scale: m.icon.scale }])));
    const tokens = await page.evaluate(() => {
      const p = document.body.appendChild(document.createElement('i')), out = {};
      for (const n of ['--ink', '--orange', '--red']) { p.style.color = `var(${n})`; out[n] = getComputedStyle(p).color; }
      return out;
    });
    await page.screenshot({ path: 'screenshots/local/rush-phone_pixel7.png' });
    for (const l of BELGRADE) {
      const n = WAITING[l.id] || 0;
      expect(stops[l.name].fill, `${l.name}, ${n} waiting`).toBe(hex(tokens['--' + band(n, AT_100)]));
      expect(stops[l.name].scale, `${l.name}, ${n} waiting`).toBe(4 + Math.min(n, 15) * 1.5);
    }
    rush = false;
    await expect(page.locator('#rush')).toBeHidden({ timeout: 5000 });
    await ctx.close();
  });
});
