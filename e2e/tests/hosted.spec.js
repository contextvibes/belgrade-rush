// Hosted taxis: their own class on the big screen and on /watch,
// the strategy picker on /join and /watch, and parking when no page has the taxi open.
// /state is stood in for here; the referee's side is held by the Go tests in
// cmd/referee/hosted_test.go, and the real round trip by the last describe below.
const { test, expect } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
// The big screen opens only with the room's code in its address.
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}#main`; // the main screen, past the intro
// SHOT_TAG names a set of pictures, so a run on main and one on this branch sit side by side.
const TAG = process.env.SHOT_TAG || 'after';
const shot = name => `screenshots/local/hosted-${name}_${TAG}.png`;

const MINE = { id: 'v7', name: 'Brave Otter', token: '0123456789abcdef0123456789abcdef', code: JOIN_CODE };

// Four Cloud Run cars and 30 hosted taxis, one of them yours and one parked.
function state({ parkMine = false, parkOther = false, strategy = 'greedy' } = {}) {
  const own = ['Radiant Hedgehog', 'Quiet Falcon', 'Amber Lynx', 'Swift Marten'].map((name, i) => ({
    id: `c${i}`, name, class: 'own', lat: 45.81, lng: 15.98, score: 900 - 150 * i, deliveries: 40 - 5 * i,
    timeouts: 2, asks: 300, latency_ms: 120 + 20 * i, carrying: i % 2 === 0, private: i === 0,
    cost: { per_min: 25, band: 'near', factor: 1, over: false, readable: true },
  }));
  const hosted = Array.from({ length: 30 }, (_, i) => {
    const name = i === 7 ? MINE.name : i === 3 ? 'Sleepy Badger' : `Gentle Stoat ${i}`;
    return {
      id: i === 7 ? MINE.id : `h${i}`, name, class: 'hosted', lat: 45.81, lng: 15.98, score: 4700 - 120 * i,
      deliveries: 150 - 3 * i, timeouts: 0, asks: 400, latency_ms: 3, carrying: false,
      strategy: i === 7 ? strategy : 'greedy', ...((i === 3 && parkOther) || (i === 7 && parkMine) ? { parked: true } : {}),
    };
  });
  return {
    landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }], vehicles: [...own, ...hosted],
    passengers: [{ id: 'p1', from: 'a', to: 'a', fare: 10, expires_in_s: 30 }],
    speedup: 1, routes: 'google', traffic: 1.1, private_factor: 1.5,
  };
}

// A page with your taxi kept in this browser, as /join keeps it, and the referee stood in for.
async function standIn(page, s, calls = []) {
  await page.addInitScript(t => localStorage.setItem('rush.taxi', JSON.stringify(t)), MINE);
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: '' } }));
  await page.route('https://maps.googleapis.com/**', r => r.abort());
  await page.route('**/state', r => r.fulfill({ json: typeof s === 'function' ? s() : s }));
  for (const p of ['here', 'settings']) {
    await page.route(`**/${p}`, async r => {
      const body = r.request().postDataJSON();
      calls.push({ path: p, body });
      await (p === 'settings' ? r.fulfill({ json: { strategy: body.strategy } }) : r.fulfill({ status: 204 }));
    });
  }
  return calls;
}

// The room on the day, at its fullest: 12 Cloud Run cars on the window's board, every mark on, and 30 hosted taxis.
function fullRoom() {
  const s = state();
  s.window_min = 30; s.speed = { base: 1.2, slope: 0.5, floor: 0.5 };
  s.vehicles = s.vehicles.filter(v => v.class === 'hosted');
  for (let i = 0; i < 12; i++) {
    s.vehicles.push({ id: `c${i}`, name: i ? `Quiet Falcon ${i}` : 'Radiant Hedgehog', class: 'own', lat: 45.81, lng: 15.98,
      score: 900 - i, deliveries: 40, timeouts: 30, asks: 300, latency_ms: 302, carrying: false, private: true, leaf: true,
      speed_factor: 0.85, window: { points: 800 - i, rank: i + 1 }, cost: { per_min: 25, band: 'near', factor: 1, over: true, readable: true } });
  }
  s.vehicles.filter(v => v.class === 'hosted').forEach((v, i) => { v.window = { points: 4000 - i, rank: 20 + i }; });
  return s;
}

test.describe('hosted taxis: their own class', () => {
  test('the big screen ranks the Cloud Run cars, and lists the hosted taxis apart with their mark', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.route('**/clock', r => r.fulfill({ json: { length: 2700, left: 2000, running: true } })); // the host has started the clock: the ways in fold
    await standIn(page, state());
    await page.goto(SCREEN);
    await expect(page.locator('#board tr').first()).toContainText('Radiant Hedgehog');
    await expect(page.locator('#board tr')).toHaveCount(4);
    await expect(page.locator('#board')).not.toContainText('Gentle Stoat');
    await expect(page.locator('#board .hmark')).toHaveCount(0);
    await expect(page.locator('#hosted-board tr').first()).toContainText('Gentle Stoat 0');
    // With four Cloud Run cars the hosted list takes the room left.
    await page.waitForTimeout(700);
    const rows = await page.locator('#hosted-board tr').count();
    expect(rows, 'hosted rows').toBeGreaterThan(3);
    await expect(page.locator('#hosted-board .hmark')).toHaveCount(rows);
    await expect(page.locator('#n-cars')).toHaveText('4');
    await expect(page.locator('#n-hosted')).toHaveText('30');
  });

  test('at 1920 x 1080 the full room fits: the ranking, the hosted list, and the footer with the join code', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.route('**/clock', r => r.fulfill({ json: { length: 2700, left: 2000, running: true } })); // the host has started the clock
    await standIn(page, fullRoom());
    await page.goto(SCREEN);
    await expect(page.locator('#board tr').first()).toContainText('Radiant Hedgehog');
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(700); // a second read, after the fonts
    const m = await page.evaluate(() => {
      const box = id => document.getElementById(id).getBoundingClientRect();
      const side = document.getElementById('side');
      return { own: document.querySelectorAll('#board tr').length, hosted: document.querySelectorAll('#hosted-board tr').length,
        foot: box('foot').bottom, code: box('foot-code').bottom, over: side.scrollHeight - side.clientHeight };
    });
    console.log(`full room at 1920 x 1080: ${JSON.stringify(m)}`);
    expect(m.over, 'nothing runs off the panel').toBeLessThanOrEqual(0);
    expect(m.own, 'Cloud Run rows').toBeGreaterThanOrEqual(5);
    expect(m.hosted, 'hosted rows').toBeGreaterThanOrEqual(1);
    for (const k of ['foot', 'code']) expect(m[k], `${k} on screen`).toBeLessThanOrEqual(1080);
    await page.screenshot({ path: shot('big-screen-full_projector') });
  });

  test('/watch ranks your hosted taxi among the hosted taxis, with its mark', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await standIn(page, state());
    await page.goto('/watch');
    await expect(page.locator('#board-head')).toHaveText('Taxis like yours');
    await expect(page.locator('#you-rank')).toHaveText('8 of 30');
    await expect(page.locator('#board')).not.toContainText('Radiant Hedgehog');
    await expect(page.locator('#board tr.me')).toContainText(MINE.name);
    await expect(page.locator('#you-notes [data-line=hosted] .hmark'), 'no box with an H that nothing explains').toHaveCount(0);
    await expect(page.locator('#you-notes [data-line=hosted]')).toHaveText('Your taxi costs nothing to run. You are ranked only against taxis like yours.');
  });

  test('/watch with no taxi ranks the Cloud Run cars', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.route('**/config', r => r.fulfill({ json: { mapsKey: '' } }));
    await page.route('**/state', r => r.fulfill({ json: state() }));
    await page.goto('/watch');
    await expect(page.locator('#board-head')).toHaveText('Cloud Run cars');
    await expect(page.locator('#board tr')).toHaveCount(4);
    await expect(page.locator('#board tr').first()).toContainText('Radiant Hedgehog');
  });
});

const SENTENCES = {
  Greedy: 'Takes the passenger who pays best for the drive. Keeps away from stops where other taxis wait.',
  Nearest: 'Takes a passenger who waits here, or drives to the closest one.',
  Random: 'Takes any passenger here, or drives to any stop.',
  Sleepy: 'Drives like Greedy, but sometimes answers too slowly and loses that turn.',
};

test.describe('hosted taxis: the strategy picker', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  for (const where of ['/join', '/watch']) {
    test(`${where}: four strategies, the one the referee says is marked, and a choice posts the token and the strategy only`, async ({ page }) => {
      const calls = await standIn(page, state({ strategy: 'sleepy' }));
      await page.goto(where);
      const drive = page.locator('#drive');
      await expect(drive).toBeVisible();
      await expect(drive.locator('legend')).toHaveText('How your taxi drives');
      for (const [name, says] of Object.entries(SENTENCES)) {
        await expect(drive.locator('label').filter({ has: page.locator('b', { hasText: new RegExp(`^${name}$`) }) })).toContainText(says);
      }
      await expect(drive.getByRole('radio')).toHaveCount(4);
      await expect(drive.getByRole('radio', { name: /^Sleepy/ })).toBeChecked();
      await drive.getByRole('radio', { name: /^Nearest/ }).check();
      await expect(drive.locator('.msg')).toHaveText('Saved. Your taxi drives this way from its next turn.');
      await expect(drive.getByRole('radio', { name: /^Nearest/ })).toBeChecked();
      const sent = calls.filter(c => c.path === 'settings');
      expect(sent, 'one POST /settings').toHaveLength(1);
      expect(sent[0].body, 'the token and the strategy, nothing else').toEqual({ token: MINE.token, strategy: 'nearest' });
    });
  }

  test('/join: a refused token says so, and the mark goes back', async ({ page }) => {
    await standIn(page, state());
    await page.route('**/settings', r => r.fulfill({ status: 403, body: 'no taxi has that token' }));
    await page.goto('/join');
    const drive = page.locator('#drive');
    await drive.getByRole('radio', { name: /^Random/ }).click();
    await expect(drive.locator('.msg')).toHaveText('The game does not know this taxi any more. Dismiss it and get a new one.');
    await expect(drive.getByRole('radio', { name: /^Greedy/ })).toBeChecked();
  });

  test('/join and /watch: a Cloud Run car has no picker', async ({ page }) => {
    const s = state();
    s.vehicles.find(v => v.name === MINE.name).class = 'own';
    await standIn(page, s);
    for (const where of ['/join', '/watch']) {
      await page.goto(where);
      await expect(page.locator(where === '/join' ? '#status' : '#you-figs')).toBeVisible();
      await page.waitForTimeout(500);
      await expect(page.locator('#drive'), where).toBeHidden();
    }
  });
});

const PARKED = 'Your taxi is parked: no page had it open for 5 minutes. It drives again in a moment.';
// The page's own idea of whether it is in front: a background tab or a locked phone reads hidden.
const setHidden = (page, hidden) => page.evaluate(h => {
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => h });
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => (h ? 'hidden' : 'visible') });
  document.dispatchEvent(new Event('visibilitychange'));
}, hidden);

test.describe('hosted taxis: parked when no page has them open', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  for (const where of ['/join', '/watch']) {
    test(`${where} signals with the name and the token: at once on load, on coming back to the front, each minute while in front, never while hidden`, async ({ page }) => {
      await page.clock.install();
      const calls = await standIn(page, state());
      await page.goto(where);
      const here = () => calls.filter(c => c.path === 'here');
      await expect.poll(() => here().length, { message: 'a signal on load' }).toBe(1);
      expect(here()[0].body, 'the name and the token, nothing else').toEqual({ name: MINE.name, token: MINE.token });
      await page.clock.runFor(60_000);
      await expect.poll(() => here().length, { message: 'a signal a minute later' }).toBe(2);
      await setHidden(page, true);
      await page.clock.runFor(5 * 60_000);
      await page.waitForTimeout(200);
      expect(here().length, 'nothing while hidden').toBe(2);
      await setHidden(page, false);
      await expect.poll(() => here().length, { message: 'a signal at once on coming back' }).toBe(3);
    });
  }

  test('/join for a parked taxi says so, and says it is on the big screen once it drives again', async ({ page }) => {
    const game = { parked: true };
    await standIn(page, () => state({ parkMine: game.parked }));
    await page.goto('/join');
    await expect(page.locator('#taxi-lede')).toHaveText(PARKED);
    await expect(page.locator('#gone')).toBeHidden();
    await expect(page.locator('#taxi-name')).toHaveText(MINE.name);
        await page.screenshot({ path: shot('join-parked-now_phone'), fullPage: true });
    game.parked = false; // the signal brought it back
    await expect(page.locator('#taxi-lede')).toHaveText('You are in. Your taxi is on the big screen.');
    await expect(page.locator('#status')).toHaveText('On the big screen.');
  });

  test('/watch for your parked taxi says so, and leaves other parked taxis off the board and the count', async ({ page }) => {
    await standIn(page, state({ parkMine: true, parkOther: true }));
    await page.goto('/watch');
    await expect(page.locator('#you-state')).toHaveText(PARKED);
    await expect(page.locator('#board')).not.toContainText('Sleepy Badger');
    await expect(page.locator('#board tr.me')).toContainText(MINE.name);
    await expect(page.locator('#count')).toHaveText('Top 10 of 29 taxis.');
  });

  test('the big screen leaves a parked taxi off, and says how many are parked', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    const s = state();
    s.vehicles.filter(v => v.class === 'hosted').slice(0, 3).forEach(v => { v.parked = true; });
    await standIn(page, s);
    await page.goto(SCREEN);
    await expect(page.locator('#hosted-board tr').first()).toContainText('Sleepy Badger');
    await expect(page.locator('#hosted-board')).not.toContainText('Gentle Stoat 0');
    await expect(page.locator('#n-hosted')).toHaveText('27');
    await expect(page.locator('#hosted-sub')).toHaveText('No running cost: listed apart. 3 parked');
  });
});

test.describe('hosted taxis on the real referee', () => {
  test.skip(!LOCAL, 'creates taxis: local only');
  test.use({ viewport: { width: 390, height: 844 } });

  test('a taxi joined for real changes its strategy on /join, and /state says so', async ({ page, request }) => {
    await page.goto(`/join?code=${JOIN_CODE}`);
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    const name = (await page.locator('#name').textContent()).trim();
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    const drive = page.locator('#drive');
    await expect(drive.getByRole('radio', { name: /^Greedy/ })).toBeChecked();
    await drive.getByRole('radio', { name: /^Random/ }).check();
    await expect(drive.locator('.msg')).toHaveText('Saved. Your taxi drives this way from its next turn.');
    await expect.poll(async () => (await (await request.get('/state')).json()).vehicles.find(v => v.name === name).strategy,
      { message: 'the strategy on /state' }).toBe('random');
    const token = await page.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')).token);
    // Opening /watch signals the referee, which takes it.
    const signal = page.waitForResponse(r => r.url().endsWith('/here'));
    await page.goto('/watch');
    expect((await signal).status(), 'POST /here from /watch').toBe(204);
    const bad = await request.post('/settings', { data: { token: '0'.repeat(32), strategy: 'nearest' } });
    expect(bad.status(), 'a wrong token').toBe(403);
    const extra = await request.post('/settings', { data: { token, strategy: 'nearest', name } });
    expect(extra.status(), 'a field beside the token and the strategy').toBe(400);
    const odd = await request.post('/settings', { data: { token, strategy: 'teleport' } });
    expect(odd.status(), 'an unknown strategy').toBe(400);
  });
});

test.describe('hosted taxis: pictures', () => {
  test('the big screen at 1920 x 1080 with both classes', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await standIn(page, state());
    await page.goto(SCREEN);
    await expect(page.locator('#board tr').first()).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: shot('big-screen_projector') });
  });

  test('/join for your hosted taxi at 390', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await standIn(page, state());
    await page.goto('/join');
    await expect(page.locator('#status')).toHaveText('On the big screen.');
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: shot('join_phone'), fullPage: true });
  });

  test('/join for a parked taxi at 390', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await standIn(page, state({ parkMine: true }));
    await page.goto('/join');
    await expect(page.locator('#taxi-name')).toHaveText(MINE.name);
    await page.waitForTimeout(1500);
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: shot('join-parked_phone'), fullPage: true });
  });

  test('/watch for your hosted taxi at 390', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await standIn(page, state());
    await page.goto('/watch');
    await expect(page.locator('#you-figs')).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: shot('watch_phone'), fullPage: true });
  });

  test('the scoring page', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/workshop/day-board.html');
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: shot('scoring_laptop'), fullPage: true });
  });
});
