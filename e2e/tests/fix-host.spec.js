// The host console and big screen fixes: the parked count, the queue's Remove on every row with
// the inbox above it, the lunch panel's Close, the busy big screen at 200 taxis, and the 1280 x 720 intro.
// The map is the stand-in (fakemaps.js): Google's own label and marker drawing is not seen here.
const { test, expect, devices } = require('@playwright/test');
const { fakeMap } = require('./fakemaps');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const HOST_KEY = process.env.HOST_KEY || 'e2e-host-key';
const MAIN = `/?code=${encodeURIComponent(JOIN_CODE)}#main`;
const LM = [['a', 'Alpha', 45.80, 15.95], ['b', 'Beta', 45.82, 15.99], ['c', 'Gamma', 45.78, 16.0]].map(([id, name, lat, lng]) => ({ id, name, lat, lng }));
const taxis = (n, extra = {}) => Array.from({ length: n }, (_, i) => ({ id: `h${i}`, name: `Stoat ${i}`, class: 'hosted', lat: 45.79 + 0.0003 * (i % 40),
  lng: 15.96 + 0.0004 * (i % 50), score: 100 - i, deliveries: 1, timeouts: 0, asks: 1, latency_ms: 3, carrying: false, horn: 'car', ...(extra[i] || {}) }));
const world = vehicles => ({ landmarks: LM, vehicles, passengers: [], speedup: 1, routes: 'google' });

test('the phone says a taxi parks after 5 minutes and comes back when the page is opened', async ({ page }) => {
  await page.goto('/watch');
  const note = page.locator('#park-note');
  await expect(note).toBeVisible();
  await expect(note).toHaveText('A taxi parks after 5 minutes away and comes back when this page is opened.');
});

test('the intro counts the parked taxis as ready; the strip draws only those on the streets', async ({ page }) => {
  await page.route('**/config', r => r.fulfill({ json: {} }));
  await page.route('**/state', r => r.fulfill({ json: world(taxis(5, { 1: { parked: true }, 3: { parked: true } })) }));
  await page.goto(`/?code=${encodeURIComponent(JOIN_CODE)}#intro`);
  await expect(page.locator('#room-count')).toHaveText('5 taxis ready');
  await expect(page.locator('#room-flow .rt')).toHaveCount(3);
});

test.describe('the host console queue', () => {
  const { defaultBrowserType, ...pixel } = devices['Pixel 7'];
  test.use(pixel);
  test('the inbox is above the queue, each queued row has a Remove, and Remove takes that row off the queue', async ({ page }) => {
    const queue = Array.from({ length: 20 }, (_, i) => ({ id: 100 + i, taxi: `Q${i}`, text: `Queued ${i}` }));
    const inbox = [{ id: 1, taxi: 'In1', text: 'First waiting' }, { id: 2, taxi: 'In2', text: 'Second waiting' }];
    const posted = [];
    await page.addInitScript(() => Object.defineProperty(Navigator.prototype, 'wakeLock', { configurable: true,
      get: () => ({ request: async () => Object.assign(new EventTarget(), { release: async () => {} }) }) }));
    await page.route('**/clock', r => r.fulfill({ json: { lunch: '2026-12-12T11:45:00Z', left: 6300 } }));
    await page.route('**/state', r => r.fulfill({ json: world(taxis(3)) }));
    await page.route('**/questions', r => r.fulfill({ json: { questions: inbox, queue } }));
    await page.route('**/questions/done', async r => {
      const id = JSON.parse(r.request().postData()).id; posted.push(id);
      queue.splice(queue.findIndex(q => q.id === id), 1);
      await r.fulfill({ json: { questions: inbox, queue } });
    });
    await page.goto(`/watch#host=${encodeURIComponent(HOST_KEY)}`);
    const on = page.locator('#questions-host .q-on');
    await expect(on.locator('li')).toHaveCount(20);
    await expect(on.locator('.q-done'), 'a Remove on every row').toHaveCount(20);
    await expect(on.locator('.q-done').first()).toHaveText('Remove');
    const [i, q] = [await page.locator('.q-list .q-item').first().boundingBox(), await on.boundingBox()];
    expect(i.y + i.height, 'the inbox ends where the queue starts or above it').toBeLessThanOrEqual(q.y + 1);
    expect(i.y, 'the inbox is on the first screen, not below 20 rows').toBeLessThan(devices['Pixel 7'].viewport.height);
    // Remove on the 5th row, not the first.
    await on.locator('li').nth(4).getByRole('button', { name: /^Remove/ }).tap();
    await expect.poll(() => posted).toEqual([104]);
    await expect(on.locator('li')).toHaveCount(19);
  });
  test('the lunch panel closes with Close, never Done', async ({ page }) => {
    await page.route('**/clock', r => r.fulfill({ json: { lunch: '2026-12-12T11:45:00Z', left: 6300 } }));
    await page.goto(`/watch#host=${encodeURIComponent(HOST_KEY)}`);
    const open = page.locator('.host-open');
    await open.tap();
    await expect(open).toHaveText('Close');
    await expect(page.getByRole('button', { name: 'Done', exact: true })).toHaveCount(0);
    await open.tap();
    await expect(open).toHaveText('Change lunch');
  });
});

test.describe('the big screen at 200 taxis', () => {
  test.use({ viewport: { width: 1920, height: 1080 } });
  async function screen(page, state) {
    await fakeMap(page);
    await page.route('**/state', r => r.fulfill({ json: state.v }));
    await page.goto(MAIN);
    await expect(page.locator('.fake-marker[data-title="Stoat 0"]')).toBeAttached();
  }
  test('past 100 taxis no delivery name is drawn; with a few taxis at most four are', async ({ page }) => {
    const st = { v: world(taxis(200)) };
    await screen(page, st);
    st.v = world(taxis(210));
    await page.waitForTimeout(3500); // two reads: the ten new taxis would each be named
    await expect(page.locator('.fake-label.taxi-name')).toHaveCount(0);
    st.v = world(taxis(20)); // a small room: ten arrive together, at most four are named
    await page.reload();
    await expect(page.locator('.fake-marker[data-title="Stoat 0"]')).toBeAttached();
    st.v = world(taxis(30));
    await expect(page.locator('.fake-label.taxi-name').first()).toBeVisible({ timeout: 8000 });
    expect(await page.locator('.fake-label.taxi-name').count()).toBeLessThanOrEqual(4);
  });
  test('a honk from all 200 turns at most 12 dots into vehicles; the banner still names them', async ({ page }) => {
    const st = { v: world(taxis(200)) };
    await screen(page, st);
    await page.waitForTimeout(3500);
    st.v = world(taxis(200, Object.fromEntries(Array.from({ length: 200 }, (_, i) => [i, { honk: 1 }]))));
    await expect(page.locator('#honk')).toContainText('198 more honk!', { timeout: 8000 });
    // The most dots that were vehicles at once, sampled over the honk's 3 s.
    const shapes = await page.evaluate(async () => {
      let max = 0;
      for (let i = 0; i < 30; i++) {
        max = Math.max(max, [...document.querySelectorAll('.fake-marker[data-title^="Stoat"]')].filter(e => e.dataset.shape !== 'circle').length);
        await new Promise(r => setTimeout(r, 100));
      }
      return max;
    });
    expect(shapes, 'vehicles on the map').toBeGreaterThan(0);
    expect(shapes).toBeLessThanOrEqual(12);
  });
});

test.describe('1280 x 720', () => {
  test.use({ viewport: { width: 1280, height: 720 } });
  test('the intro QR code is at least 200 px, and the question panel is under a quarter of the height', async ({ page }) => {
    await page.route('**/config', r => r.fulfill({ json: {} }));
    await page.route('**/state', r => r.fulfill({ json: world(taxis(30)) }));
    await page.goto(`/?code=${encodeURIComponent(JOIN_CODE)}#intro`);
    await page.evaluate(() => document.fonts.ready);
    expect((await page.locator('#room-qr').boundingBox()).width, 'QR width').toBeGreaterThanOrEqual(200);
    await page.goto(MAIN);
    await page.route('**/question', r => r.fulfill({ json: { id: 1, taxi: 'Eager Mantis', text: 'A long question about the prompts we use in step four of the guide, which goes on and on and on?',
      next: [1, 2, 3].map(i => ({ id: 1 + i, taxi: `Next ${i}`, text: `Question ${i} about the guide?` })) } }));
    await expect(page.locator('#question')).toBeVisible({ timeout: 8000 });
    const h = (await page.locator('#question').boundingBox()).height;
    expect(h, `the panel is ${Math.round(h)} px of 720`).toBeLessThan(720 * 0.25);
  });
});
