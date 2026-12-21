// Find yourself: a person who scans the QR code must find their own
// hosted taxi on the big screen. The hosted list takes the room the ranking leaves and gives way
// first when Cloud Run cars come; each hosted row has its taxi's map colour; a new hosted taxi shows
// its name at its dot for about 8 s. /state is stood in for, and the map is the stand-in (fakemaps.js).
const { test, expect } = require('@playwright/test');
const { fakeMap } = require('./fakemaps');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}#main`; // the main screen, past the intro
const TAG = process.env.SHOT_TAG || 'after';
const shot = name => `screenshots/local/find-yourself-${name}_${TAG}.png`;

// Names as the referee deals them, adjective and animal, so their colours spread as on the day.
const ADJ = ['Brave', 'Quiet', 'Amber', 'Swift', 'Gentle', 'Sleepy', 'Lucky', 'Clever', 'Bold', 'Merry'];
const ANIMAL = ['Otter', 'Falcon', 'Lynx'];
const NAMES = Array.from({ length: 30 }, (_, i) => `${ADJ[i % 10]} ${ANIMAL[Math.floor(i / 10)]}`);

// `hosted` hosted taxis and `own` Cloud Run cars; `extra` hosted taxis added by name, as if just joined,
// each on a street of its own, clear of the others and of the landmarks.
function room({ hosted = 30, own = 0, extra = [] } = {}) {
  const cars = Array.from({ length: own }, (_, i) => ({
    id: `c${i}`, name: `Quiet Falcon ${i}`, class: 'own', lat: 45.80 + 0.004 * i, lng: 15.95 + 0.01 * i, score: 900 - 10 * i,
    deliveries: 40, timeouts: 2, asks: 300, latency_ms: 120, carrying: false,
    cost: { per_min: 25, band: 'near', factor: 1, over: false, readable: true },
  }));
  const taxis = [...NAMES.slice(0, hosted), ...extra].map((name, i) => ({
    id: `h${i}`, name, class: 'hosted', lat: i < 30 ? 45.79 + 0.0012 * i : 45.815, lng: i < 30 ? 15.94 + 0.0021 * ((i * 7) % 30) : 15.985 + 0.004 * (i - 30),
    score: 4700 - 120 * i, deliveries: 150 - 3 * i, timeouts: 0, asks: 400, latency_ms: 3, carrying: i % 3 === 0, strategy: 'greedy', horn: 'car',
  }));
  return {
    landmarks: [{ id: 'a', name: 'Trg', lat: 45.79, lng: 15.94 }, { id: 'b', name: 'Most', lat: 45.83, lng: 16.01 }],
    vehicles: [...cars, ...taxis], passengers: [{ id: 'p1', from: 'a', to: 'b', fare: 10, expires_in_s: 30 }],
    speedup: 1, routes: 'google', traffic: 1.1, private_factor: 1.5,
  };
}

// The big screen at 1920 x 1080 on a stood-in /state the test changes through the returned object.
async function screenOn(page, first = {}) {
  const now = { ...first };
  await fakeMap(page);
  await page.route('**/state', r => r.fulfill({ json: room(now) }));
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto(SCREEN);
  await expect(page.locator('#hosted-board tr').first()).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(700); // a read after the fonts
  return now;
}

// The panel as it stands: rows in each list, and the room left under the hosted list inside the
// ranking's card, which runs down to the footer's.
const panel = page => page.evaluate(() => {
  const box = el => el.getBoundingClientRect();
  const side = document.getElementById('side'), rows = document.querySelectorAll('#hosted-board tr');
  return { own: document.querySelectorAll('#board tr').length, hosted: rows.length,
    row: rows.length ? box(rows[rows.length - 1]).height : 0,
    left: (c => box(c).bottom - parseFloat(getComputedStyle(c).paddingBottom))(document.querySelector('#side .ranking')) - box(document.getElementById('hosted')).bottom,
    over: side.scrollHeight - side.clientHeight, foot: box(document.getElementById('foot')).bottom };
});

test.describe('find yourself: the hosted list', () => {
  test('1920 x 1080, 30 hosted: the list takes the free space with no Cloud Run car, and gives way first when 5 come', async ({ page }) => {
    await page.route('**/clock', r => r.fulfill({ json: { length: 2700, left: 2000, running: true } })); // the host has started the clock: the ways in fold
    const now = await screenOn(page, { hosted: 30, own: 0 });
    const empty = await panel(page);
    console.log(`30 hosted, 0 Cloud Run: ${JSON.stringify(empty)}`);
    expect(empty.own, 'no Cloud Run rows').toBe(0);
    expect(empty.hosted, 'hosted rows: more than the old three').toBeGreaterThan(3);
    if (empty.hosted < 30) expect(empty.left, 'no room left for one more row').toBeLessThan(empty.row);
    expect(empty.over, 'nothing runs off the panel').toBeLessThanOrEqual(0);
    expect(empty.foot, 'the footer on screen').toBeLessThanOrEqual(1080);
    await page.screenshot({ path: shot('30-hosted-0-cloud-run_projector') });

    now.own = 5;
    await expect(page.locator('#board tr')).toHaveCount(5);
    await page.waitForTimeout(700);
    const five = await panel(page);
    console.log(`30 hosted, 5 Cloud Run: ${JSON.stringify(five)}`);
    expect(five.own, 'every Cloud Run car ranked: the ranking did not give way').toBe(5);
    expect(five.hosted, 'the hosted list gave way first').toBeLessThan(empty.hosted);
    expect(five.hosted, 'and still lists more than three').toBeGreaterThanOrEqual(3);
    expect(five.over, 'nothing runs off the panel').toBeLessThanOrEqual(0);
    await page.screenshot({ path: shot('30-hosted-5-cloud-run_projector') });
  });

  test('each hosted row has the colour of its taxi\'s dot on the map', async ({ page }) => {
    await screenOn(page, { hosted: 30, own: 0 });
    const rows = await page.evaluate(() => [...document.querySelectorAll('#hosted-board tr')].map(tr => {
      const name = tr.querySelector('td:nth-child(2)').textContent.trim();
      const dot = tr.querySelector('.car'), marker = document.querySelector(`.fake-marker[data-title="${name}"]`);
      return { name, row: dot && getComputedStyle(dot).backgroundColor, map: marker && getComputedStyle(marker).backgroundColor };
    }));
    for (const r of rows) {
      expect(r.row, `${r.name}: a dot in the row`).toBeTruthy();
      expect(r.row, `${r.name}: the row's dot is the map's`).toBe(r.map);
    }
    expect(new Set(rows.map(r => r.row)).size, 'the dots differ between taxis').toBeGreaterThan(1);
    expect(rows.length, 'hosted rows').toBeGreaterThan(3);
  });
});

test.describe('find yourself: a new taxi\'s name', () => {
  test('a reload names no one; a hosted taxi that joins shows its name at its dot for about 8 s', async ({ page }) => {
    const now = await screenOn(page, { hosted: 30 });
    const label = page.locator('.fake-label.taxi-name');
    await expect(label, 'no names at load').toHaveCount(0);
    now.extra = ['Brave Newt'];
    await expect(label).toHaveText('Brave Newt');
    const shown = Date.now();
    await expect(label).toHaveCount(1);
    // At its dot: centred over it, just above.
    const at = await page.evaluate(() => {
      const c = el => { const b = el.getBoundingClientRect(); return { x: (b.left + b.right) / 2, top: b.top, bottom: b.bottom }; };
      return { label: c(document.querySelector('.fake-label.taxi-name')), dot: c(document.querySelector('.fake-marker[data-title="Brave Newt"]')) };
    });
    expect(Math.abs(at.label.x - at.dot.x), 'centred on the dot').toBeLessThan(2);
    expect(at.label.bottom, 'above the dot').toBeLessThanOrEqual(at.dot.top + 1);
    expect(at.dot.top - at.label.bottom, 'close above the dot').toBeLessThan(20);
    await page.screenshot({ path: shot('arrival-name_projector') });
    await expect(label).toHaveCount(0, { timeout: 12_000 });
    const gone = (Date.now() - shown) / 1000;
    console.log(`the name showed for about ${gone.toFixed(1)} s`);
    expect(gone, 'about 8 s').toBeGreaterThan(6.5);
    expect(gone, 'about 8 s').toBeLessThan(10);
    await expect(page.locator('.fake-label.taxi-name'), 'one name, never all').toHaveCount(0);
  });
});
