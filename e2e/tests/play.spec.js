// Fast, cheap, good playing by itself on the intro: every couple of seconds the one that
// is off flips on and the one on longest flips off, so never more than
// two are on. A click still works. It sends nothing, it stops once the main screen shows, and a
// viewer who asks for less motion sees two on, still. The main screen has no switches.
// The page's clock is Playwright's, so each step is a known number of milliseconds.
const { test, expect } = require('@playwright/test');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}`;
const PLAY = 3200; // the page's step, in ms: 3 s or more
const state = () => ({ grid: { w: 400, h: 300 }, speedup: 20, routes: 'google', passengers: [], landmarks: [{ id: 'a', name: 'A', lat: 44.81, lng: 20.46 }],
  vehicles: [{ id: 'v0', name: 'Car 01', lat: 44.81, lng: 20.46, score: 10, deliveries: 1, timeouts: 0, asks: 3, latency_ms: 120, carrying: false }] });
const on = (page, where) => page.locator(`${where} [role=switch][aria-checked=true]`).allTextContents();

test.describe('the intro\'s three at 1920 x 1080', () => {
  test.use({ viewport: { width: 1920, height: 1080 } });
  test.beforeEach(async ({ page }) => {
    await page.clock.install();
    await page.route('**/config', r => r.fulfill({ json: { mapsKey: '' } }));
    await page.route('**/state', r => r.fulfill({ json: state() }));
  });

  test('play by themselves: one flips on, the one on longest flips off, never more than two on', async ({ page }) => {
    await page.goto(SCREEN);
    await expect(page.locator('#intro')).toBeVisible();
    const seen = [await on(page, '#intro')];
    for (let i = 0; i < 6; i++) { await page.clock.runFor(PLAY); seen.push(await on(page, '#intro')); }
    console.log(`the intro's three, a step every ${PLAY} ms: ${JSON.stringify(seen)}`);
    expect(seen).toEqual([
      ['Fast', 'Cheap'], ['Cheap', 'Good'], ['Fast', 'Good'], ['Fast', 'Cheap'],
      ['Cheap', 'Good'], ['Fast', 'Good'], ['Fast', 'Cheap'],
    ]);
  });

  test('a click still works, and the play goes on from it', async ({ page }) => {
    await page.goto(SCREEN);
    const intro = page.locator('#intro');
    await intro.getByRole('switch', { name: 'Fast' }).click();
    expect(await on(page, '#intro'), 'fast clicked off').toEqual(['Cheap']);
    await page.clock.runFor(PLAY - 100);
    expect(await on(page, '#intro'), 'a click starts the count again').toEqual(['Cheap']);
    await page.clock.runFor(100);
    expect(await on(page, '#intro'), 'the next step turns on the first one off').toEqual(['Fast', 'Cheap']);
    await intro.getByRole('switch', { name: 'Good' }).click();
    expect(await on(page, '#intro'), 'good on: cheap, on longest, flips off').toEqual(['Fast', 'Good']);
  });

  test('the play sends nothing', async ({ page }) => {
    const asked = [];
    page.on('request', r => { const u = new URL(r.url()); if (!['/state', '/clock', '/question', '/net'].includes(u.pathname)) asked.push(u.pathname); });
    await page.goto(SCREEN);
    await expect(page.locator('#intro')).toBeVisible();
    await page.waitForLoadState('networkidle');
    asked.length = 0; // the page's own load
    await page.clock.runFor(PLAY * 5);
    await intro(page).getByRole('switch', { name: 'Good' }).click();
    await page.clock.runFor(PLAY * 2);
    expect(asked, 'requests during the play, besides the big screen\'s own reads of /state, /clock, /question and /net').toEqual([]);
  });

  test('no play once the main screen shows, and the main screen has no switches', async ({ page }) => {
    await page.goto(SCREEN);
    await page.clock.runFor(PLAY); // one step: cheap and good
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Start the meter' }).click();
    await expect(page.locator('#main')).toBeVisible();
    const left = await on(page, '#intro');
    const timers = await page.evaluate(() => playing);
    await page.clock.runFor(PLAY * 4);
    expect(timers, 'no timer left for the play').toBeNull();
    expect(await on(page, '#intro'), 'the intro\'s three, still').toEqual(left);
    // The main screen keeps it simple: no switches there at all.
    await expect(page.locator('#main [role=switch], #pick')).toHaveCount(0);
    // Back on the intro the play starts again.
    await page.getByRole('button', { name: 'Intro' }).click();
    await page.clock.runFor(PLAY);
    expect(await on(page, '#intro')).not.toEqual(left);
  });
});

test.describe('the intro\'s three for a viewer who asks for less motion', () => {
  test.use({ viewport: { width: 1920, height: 1080 }, reducedMotion: 'reduce' });

  test('stay still with two on, and a click still works', async ({ page }) => {
    await page.clock.install();
    await page.route('**/config', r => r.fulfill({ json: { mapsKey: '' } }));
    await page.route('**/state', r => r.fulfill({ json: state() }));
    await page.goto(SCREEN);
    await expect(page.locator('#intro')).toBeVisible();
    await page.clock.runFor(PLAY * 5);
    expect(await on(page, '#intro'), 'two on, still').toEqual(['Fast', 'Cheap']);
    expect(await page.evaluate(() => playing), 'no timer').toBeNull();
    await page.locator('#intro').getByRole('switch', { name: 'Good' }).click();
    expect(await on(page, '#intro')).toEqual(['Cheap', 'Good']);
    await page.clock.runFor(PLAY * 3);
    expect(await on(page, '#intro'), 'still after a click').toEqual(['Cheap', 'Good']);
  });
});

const intro = page => page.locator('#intro');
