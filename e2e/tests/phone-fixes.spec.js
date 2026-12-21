// The phone page fixes, from a test run with simulated participants.
// On a Pixel 7, /state stood in for and the map the stand-in (fakemaps.js):
//   1. /watch: the map starts in the first screen, with the trip card above it, and what the card does
//      not need (the driving options, the notes) comes under the map;
//   2. plain words: no "dispatch", no "hosted", no arrow, the fare in points, the clock in 24 hours;
//   3. /join: after joining, the next step stands above the driving options; Dismiss says so;
//   4. a slow network: the name stands at once, and the lab, the horn and the ask form are fetched
//      only after the first read of /state has drawn the card;
//   5. the "+N" pop does not cover the header.
// Each test failed on the code before these fixes.
const { test, expect, devices } = require('@playwright/test');
const { fakeMap } = require('./fakemaps');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const { defaultBrowserType, ...PIXEL } = devices['Pixel 7'];

const STOPS = [
  ['kalemegdan', 'Kalemegdan', 44.8231, 20.4503], ['vuk', 'Vukov spomenik', 44.8055, 20.4785],
  ['ada', 'Ada Ciganlija', 44.7890, 20.4130], ['zemun', 'Zemun', 44.8480, 20.4110], ['slavija', 'Slavija', 44.8025, 20.4665],
].map(([id, name, lat, lng]) => ({ id, name, lat, lng }));
const ME = { id: 'v0', name: 'Brave Otter', token: 't'.repeat(32) };

function state(w) {
  const vehicles = [{ id: ME.id, name: ME.name, class: 'hosted', strategy: 'sleepy', lat: 44.82, lng: 20.456, score: w.score, deliveries: w.deliveries,
    timeouts: 0, asks: 10, latency_ms: 53, speed_factor: 1.05, carrying: false, ...w.you }];
  for (let i = 1; i < 6; i++) vehicles.push({ id: `v${i}`, name: `Taxi ${i}`, class: 'hosted', lat: 44.81, lng: 20.45, score: 10 * i, deliveries: i, timeouts: 0, asks: 5, latency_ms: 50, carrying: false });
  return { landmarks: STOPS, vehicles, passengers: [{ id: 'p2', from: 'vuk', to: 'ada', fare: 73, expires_in_s: 40 }],
    speedup: 20, routes: 'straight', traffic: 0, private_factor: 1.5, busy: { share: 1, orange_at: 6, red_at: 10 } };
}
const TO_PICKUP = { to: 'vuk', eta_s: 19, leg_s: 40 };

async function open(page, w, { hold = null } = {}) {
  await fakeMap(page);
  await page.route('**/state', async r => { if (hold) await hold; await r.fulfill({ json: state(w) }); });
  await page.route('**/here', r => r.fulfill({ status: 204 }));
  await page.addInitScript(t => localStorage.setItem('rush.taxi', JSON.stringify(t)), ME);
  await page.goto('/watch');
}

test.describe('/watch for your own taxi, on a Pixel 7', () => {
  test.use({ ...PIXEL, locale: 'en-US' });

  test('the trip card, then the map, in the first screen; the driving options come under the map', async ({ page }) => {
    await open(page, { score: 100, deliveries: 3, you: TO_PICKUP });
    await expect(page.locator('#live')).toHaveText('Live');
    const box = async sel => page.locator(sel).boundingBox();
    const view = page.viewportSize().height;
    const map = await box('#map');
    expect(map.y, 'the map starts in the first screen').toBeLessThan(view - 200);
    expect((await box('#trip')).y, 'the trip card is above the map').toBeLessThan(map.y);
    expect((await box('#honk-btn')).y, 'Honk is above the map').toBeLessThan(map.y);
    expect((await box('#drive')).y, 'the driving options are under the map').toBeGreaterThan(map.y + map.height - 1);
    expect((await box('#you-notes')).y, 'the notes are under the map').toBeGreaterThan(map.y + map.height - 1);
    await expect(page.locator('#lab-rows tr')).toHaveCount(1); // the strategy lab, fetched after the card, is in
    expect(await page.evaluate(() => document.documentElement.scrollWidth), 'the page does not run wider than the phone').toBeLessThanOrEqual(page.viewportSize().width);
    await page.screenshot({ path: 'screenshots/phone/watch-first-screen_phone.png' });
    await page.screenshot({ path: 'screenshots/phone/watch-full_phone.png', fullPage: true });
    // What stays: Ask a question beside Honk, big touch targets, no token on the page.
    const honk = await box('#honk-btn'), ask = await box('#ask-open');
    expect(Math.abs(honk.y - ask.y) < 2 && Math.abs(honk.height - ask.height) < 2, 'Ask a question beside Honk, the same size').toBe(true);
    expect(honk.height).toBeGreaterThanOrEqual(48);
    expect(await page.locator('body').innerText()).not.toContain(ME.token);
  });

  test('plain words: the trip line, the fare in points, the clock in 24 hours, no dispatch, no hosted', async ({ page }) => {
    const w = { score: 100, deliveries: 3, you: TO_PICKUP };
    await open(page, w);
    await expect(page.locator('#you-state')).toHaveText('Going to Vukov spomenik to pick up a passenger, then to Ada Ciganlija. Pays 73 points.');
    await expect(page.locator('#trip-eta')).toHaveText(/^Arrives in \d+ s, at \d\d:\d\d:\d\d$/);
    expect(await page.locator('#trip-eta').innerText(), 'no AM or PM').not.toMatch(/[AP]M/i);
    w.you = { carrying: true, to: 'ada', fare: 73, eta_s: 9, leg_s: 18 };
    await expect(page.locator('#you-state')).toHaveText('Carrying a passenger to Ada Ciganlija. Pays 73 points.', { timeout: 5000 });
    await expect(page.locator('#you-notes [data-line=speed]')).toHaveText('Your taxi answered in 53 ms, so each fare pays ×1.05. Faster answers pay more.');
    await expect(page.locator('#you-notes [data-line=hosted]')).toHaveText('Your taxi costs nothing to run. You are ranked only against taxis like yours.');
    await expect(page.locator('#drive').getByRole('radio', { name: /^Sleepy/ }).locator('..')).toContainText('Drives like Greedy, but sometimes answers too slowly and loses that turn.');
    for (const sel of ['#you', '#you-more', '#board-head']) {
      expect(await page.locator(sel).innerText(), `${sel} says no "dispatch"`).not.toMatch(/dispatch/i);
      expect(await page.locator(sel).innerText(), `${sel} says no "hosted"`).not.toMatch(/hosted/i);
    }
    expect(await page.locator('#you').innerText(), 'no arrow').not.toContain('→');
    await expect(page.locator('#board-head')).toHaveText('Taxis like yours');
  });

  test('the "+N" pop does not cover the header', async ({ page }) => {
    const w = { score: 100, deliveries: 3, you: { to: 'ada', carrying: true, fare: 30, eta_s: 9, leg_s: 18 } };
    await open(page, w);
    await expect(page.locator('#live')).toHaveText('Live');
    Object.assign(w, { score: 130, deliveries: 4, you: {} });
    await expect(page.locator('#pop')).toBeVisible({ timeout: 5000 });
    await page.waitForTimeout(400); // past the pop's opening movement
    const pop = await page.locator('#pop').boundingBox(), head = await page.locator('header.top').boundingBox();
    const overlap = pop.y < head.y + head.height && pop.y + pop.height > head.y;
    expect(overlap, `the pop (${JSON.stringify(pop)}) is clear of the header (${JSON.stringify(head)})`).toBe(false);
  });

  test('a slow network: the name stands before /state answers, and the lab, horn and ask form wait for the card', async ({ page }) => {
    const files = [];
    page.on('request', r => files.push(new URL(r.url()).pathname));
    let release; const hold = new Promise(ok => { release = ok; });
    const w = { score: 100, deliveries: 3, you: TO_PICKUP };
    await open(page, w, { hold });
    await expect(page.locator('#you-name')).toHaveText(ME.name);
    expect(files, 'before the first /state answer, none of the files that can wait').not.toEqual(expect.arrayContaining(['/watch/lab.js']));
    for (const late of ['/watch/lab.js', '/horn.js', '/join/ask.js']) expect(files, `${late} not asked for yet`).not.toContain(late);
    release();
    await expect(page.locator('#you-rank')).toHaveText(/^\d+ of \d+$/);
    await expect.poll(() => ['/watch/lab.js', '/horn.js'].every(f => files.includes(f)), { message: 'the lab and the horn come after the card' }).toBe(true);
    expect(files.indexOf('/watch/lab.js'), 'the lab after /state').toBeGreaterThan(files.indexOf('/state'));
    // The ask form is fetched when it is wanted, and opens.
    expect(files).not.toContain('/join/ask.js');
    await page.locator('#ask-open').click();
    await expect(page.locator('#ask-text')).toBeVisible();
    await expect(page.locator('#ask-text')).toBeFocused();
    expect(files).toContain('/join/ask.js');
    // And the strategy lab still draws once it has come.
    await expect(page.locator('#lab-rows tr')).toHaveCount(1);
  });
});

test.describe('/join on a Pixel 7', () => {
  test.use({ ...PIXEL, locale: 'en-US' });

  test('after joining the next step stands above the driving options; no laptop link; Dismiss says the taxi left', async ({ page }) => {
    await page.goto(`/join?code=${JOIN_CODE}`);
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    expect(await page.locator('#enter .lede').innerText(), 'the lede says no dispatch').not.toMatch(/dispatch/i);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#status')).toHaveText('On the big screen.');
    await expect(page.locator('#drive')).toBeVisible();
    const next = page.getByRole('link', { name: 'Watch your taxi on the map' });
    await expect(next).toBeVisible();
    await expect(next).toHaveAttribute('href', '/watch');
    const n = await next.boundingBox(), d = await page.locator('#drive').boundingBox(), h = await page.locator('#honk').boundingBox();
    expect(n.y, 'the next step is above the driving options').toBeLessThan(d.y);
    expect(n.y, 'and above Honk').toBeLessThan(h.y);
    expect(n.height).toBeGreaterThanOrEqual(48);
    await expect(page.locator('#next-step')).toContainText('Next');
    await expect(page.locator('#tally-laptop'), 'a phone is not sent to the laptop dashboard').toBeHidden();
    await page.screenshot({ path: 'screenshots/phone/join-after_phone.png', fullPage: true });
    page.once('dialog', d => d.accept());
    await page.getByRole('button', { name: 'Dismiss my taxi' }).click();
    await expect(page.locator('#msg')).toHaveText('Your taxi left the game.');
    await expect(page.getByRole('button', { name: 'Get my taxi' })).toBeVisible();
  });
});
