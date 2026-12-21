// The city as a deploy setting.
//
// The referee is started for each city it knows with -city, as the deploy does with RUSH_CITY, and
// the big screen is opened on it. A local referee has no Maps key, so the real map cannot
// draw: Google Maps is a stub that puts each landmark the page asks for on the map area as a
// dot and its label, placed by the landmarks' own latitude and longitude. What this shows is
// what the referee serves for the city and what the page draws from it; the street map itself
// is Google's and is checked only on a run with a key. The screenshots are in
// e2e/screenshots/city/.
const { test, expect } = require('@playwright/test');
const { spawn, execFileSync } = require('node:child_process');
const fs = require('node:fs');
const net = require('node:net');
const os = require('node:os');
const path = require('node:path');

// What each city must serve: its name's landmarks, by name, and the box they lie in. A city
// added to cmd/referee/cities.go is added here, so the Go set and this check are written apart.
const CITIES = {
  belgrade: {
    box: { lat: [44.7, 44.9], lng: [20.3, 20.6] },
    names: ['Kalemegdan', 'Trg republike', 'Skadarlija', 'Dorćol', 'Slavija', 'Hram Svetog Save', 'Vukov spomenik',
      'Autokomanda', 'Marakana', 'Beograd na vodi', 'Ada Ciganlija', 'Ušće', 'Arena', 'Zemun', 'FON'],
  },
};

const MAPS_STUB = `
const ELS = new Set();
const lay = () => {
  const pts = [...ELS].filter(m => m.landmark);
  if (!pts.length) return;
  const lats = pts.map(m => m.pos.lat), lngs = pts.map(m => m.pos.lng);
  const [a, b, c, d] = [Math.min(...lats), Math.max(...lats), Math.min(...lngs), Math.max(...lngs)];
  for (const m of pts) {
    m.el.style.left = (6 + 84 * (m.pos.lng - c) / ((d - c) || 1)) + '%';
    m.el.style.top = (8 + 80 * (b - m.pos.lat) / ((b - a) || 1)) + '%';
  }
};
window.google = { maps: {
  Map: class { constructor(el) { this.el = el; el.classList.add('gm-style'); } fitBounds() {} },
  Marker: class {
    constructor(o) {
      this.pos = { lat: o.position.lat, lng: o.position.lng };
      // A landmark's name is its own marker over the taxis, zIndex 30;
      // its circle (zIndex 1) and the cars draw nothing here.
      this.landmark = o.zIndex === 30;
      if (!this.landmark) return;
      this.el = document.createElement('div');
      this.el.className = 'stub-landmark';
      this.el.style.cssText = 'position:absolute;transform:translate(-50%,-50%);color:#fff;font:600 14px sans-serif;white-space:nowrap';
      o.map.el.appendChild(this.el);
      ELS.add(this);
    }
    setIcon() {}
    setLabel(l) { if (this.el) { this.el.textContent = '● ' + l.text; lay(); } }
    setPosition() {}
    setZIndex() {}
  },
  LatLngBounds: class { extend() {} },
  TrafficLayer: class { setMap() {} getMap() { return null; } },
  SymbolPath: { CIRCLE: 0 },
  Point: class { constructor() {} },
} };
window.__mapsReady();
`;

const free = () => new Promise(ok => {
  const s = net.createServer().listen(0, () => { const { port } = s.address(); s.close(() => ok(port)); });
});

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'rush-city-'));
const bin = path.join(tmp, 'referee');
const running = [];

// The referee as the config starts it, on a port of its own (PORT and RUSH_CITY cleared: the
// referee reads both from the environment) so the shared referee is left alone.
async function start(city, game) {
  const port = await free();
  const args = ['-addr', `:${port}`, '-fresh', '-join-code', 'e2e', '-cache', path.join(tmp, `${city}-routes.json`),
    '-snapshot', path.join(tmp, `${city}-state.json`), '-game', game];
  if (city) args.push('-city', city);
  const p = spawn(bin, args, { env: { ...process.env, PORT: '', RUSH_CITY: '', GOOGLE_MAPS_BROWSER_KEY: '', GOOGLE_ROUTES_API_KEY: '' } });
  let err = '';
  p.stderr.on('data', d => { err += d; });
  p.stdout.on('data', d => { err += d; });
  running.push(p);
  const exited = new Promise(ok => p.on('exit', code => ok(code)));
  for (let i = 0; i < 100; i++) {
    try { if ((await fetch(`http://localhost:${port}/state`)).ok) return { port, log: () => err, exited }; } catch {}
    if (p.exitCode !== null) break;
    await new Promise(r => setTimeout(r, 100));
  }
  return { port: 0, log: () => err, exited };
}

test.describe.configure({ mode: 'serial' });
test.beforeAll(() => {
  test.setTimeout(180_000);
  execFileSync('go', ['build', '-o', bin, './cmd/referee'], { cwd: path.resolve(__dirname, '../..') });
});
test.afterAll(() => { for (const p of running) p.kill(); });

for (const [city, want] of Object.entries(CITIES)) {
  test(`a referee started with -city ${city} serves and draws ${city}'s landmarks`, async ({ page }) => {
    const game = `${city[0].toUpperCase()}${city.slice(1)} Rush`;
    const ref = await start(city, game);
    expect(ref.port, `the referee started: ${ref.log()}`).not.toBe(0);
    const base = `http://localhost:${ref.port}`;

    const state = await (await fetch(`${base}/state`)).json();
    expect(state.landmarks.map(l => l.name).sort(), `/state landmarks of ${city}`).toEqual([...want.names].sort());
    for (const l of state.landmarks) {
      expect(l.lat, l.name).toBeGreaterThan(want.box.lat[0]);
      expect(l.lat, l.name).toBeLessThan(want.box.lat[1]);
      expect(l.lng, l.name).toBeGreaterThan(want.box.lng[0]);
      expect(l.lng, l.name).toBeLessThan(want.box.lng[1]);
    }

    await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stub' } }));
    await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: MAPS_STUB }));
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.goto(`${base}/?code=e2e#main`); // past the intro; the join code this referee was started with: the big screen needs it
    await expect(page.locator('#game')).toHaveText(game);
    await expect(page.locator('.stub-landmark')).toHaveCount(want.names.length);
    const drawn = (await page.locator('.stub-landmark').allTextContents()).map(t => t.replace(/^● /, '').replace(/ · \d+$/, ''));
    expect(drawn.sort(), `the big screen draws the referee's landmarks`).toEqual([...want.names].sort());
    fs.mkdirSync(path.resolve(__dirname, '../screenshots/city'), { recursive: true });
    await page.screenshot({ path: path.resolve(__dirname, `../screenshots/city/big-screen_${city}.png`) });
  });
}

test('a referee started with no -city plays in Belgrade', async () => {
  const ref = await start('', 'Test Rush');
  expect(ref.port, `the referee started: ${ref.log()}`).not.toBe(0);
  const state = await (await fetch(`http://localhost:${ref.port}/state`)).json();
  expect(state.landmarks.map(l => l.name).sort()).toEqual([...CITIES.belgrade.names].sort());
  expect(ref.log()).toContain('city "belgrade"');
});

test('a referee started with a city it does not know stops and names the ones it knows', async () => {
  const ref = await start('atlantis', 'Test Rush');
  expect(ref.port, 'it never serves').toBe(0);
  expect(await ref.exited, 'it exits with an error').not.toBe(0);
  expect(ref.log()).toContain('unknown city "atlantis"');
  expect(ref.log()).toContain('belgrade');
});
