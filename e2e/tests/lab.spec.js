// The strategy lab: under "How your taxi drives" on /watch, a table
// of what each choice did, built in the browser from the /state the page already reads. The first
// two tests stand in for /state and move the page's clock by hand; the last joins a real taxi on
// the local referee, switches it, and prints the table.
const { test, expect } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const MINE = { id: 'v7', name: 'Brave Otter', token: '0123456789abcdef0123456789abcdef', code: JOIN_CODE };
const T0 = new Date('2026-12-12T10:00:00Z');

// Your hosted taxi and five others: three on Greedy, two on Nearest, one parked on Random.
function room() {
  const v = (id, name, strategy, score, extra = {}) => ({ id, name, class: 'hosted', lat: 44.77, lng: 20.47, score, deliveries: 10,
    timeouts: 0, asks: 100, latency_ms: 3, carrying: false, strategy, ...extra });
  return {
    landmarks: [{ id: 'a', name: 'A', lat: 44.77, lng: 20.47 }], passengers: [], speedup: 1, routes: 'straight', traffic: 1, private_factor: 1.5,
    vehicles: [v(MINE.id, MINE.name, 'greedy', 100), v('h1', 'Gentle Stoat', 'greedy', 200), v('h2', 'Amber Lynx', 'greedy', 300),
      v('h3', 'Quiet Falcon', 'greedy', 400), v('h4', 'Swift Marten', 'nearest', 500), v('h5', 'Calm Heron', 'nearest', 600),
      v('h6', 'Sleepy Badger', 'random', 50, { parked: true })],
  };
}

async function standIn(page, s, paths) {
  await page.addInitScript(t => localStorage.setItem('rush.taxi', JSON.stringify(t)), MINE);
  page.on('request', r => paths.add(new URL(r.url()).pathname));
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: '' } }));
  await page.route('https://maps.googleapis.com/**', r => r.abort());
  await page.route('**/clock', r => r.fulfill({ json: { length: 2700, left: 2000, running: true } }));
  await page.route('**/state', r => r.fulfill({ json: s }));
  await page.route('**/here', r => r.fulfill({ status: 204 }));
  // The referee takes the choice; its next /state says the taxi drives it.
  await page.route('**/settings', r => {
    const want = r.request().postDataJSON().strategy;
    s.vehicles[0].strategy = want;
    return r.fulfill({ json: { strategy: want } });
  });
}

const cells = row => row.locator('td').allTextContents();

test.describe('the strategy lab on /watch', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('a row fills as the taxi drives; a switch freezes it and starts another; a reload keeps both; no new read', async ({ page }) => {
    const s = room(), paths = new Set();
    // The page's clock stands still and moves only when told: one fastForward, one read of /state.
    await page.clock.install({ time: T0 });
    await page.clock.pauseAt(new Date(T0.getTime() + 1000));
    await standIn(page, s, paths);
    await page.goto('/watch');
    const lab = page.locator('#lab'), rows = lab.locator('#lab-rows tr');
    await expect(lab).toBeVisible();
    await expect(lab.locator('.label')).toHaveText('What each choice did');
    await expect(rows).toHaveCount(1);

    // A minute on Greedy: 6 fares, 60 points, 60 turns, 2 missed.
    const me = s.vehicles[0];
    Object.assign(me, { score: 160, deliveries: 16, asks: 160, timeouts: 2, latency_ms: 4 });
    await page.clock.fastForward(60_000);
    await expect.poll(() => cells(rows.nth(0))).toEqual(['GreedyNow', '1.0', '6', '60.0', '3%', '4']);

    // The room's line beside each choice: you and three others on Greedy, two on Nearest; the
    // parked Random taxi is not counted, so Random has no line, nor does Sleepy.
    const roomLine = v => page.locator(`#drive small.room[data-strategy=${v}]`);
    await expect(roomLine('greedy')).toHaveText('4 taxis drive this way now.');
    await expect(roomLine('nearest')).toHaveText('2 taxis drive this way now.');
    await expect(roomLine('random')).toBeHidden();
    await expect(roomLine('sleepy')).toBeHidden();

    // The switch: Greedy's row freezes, Nearest's starts, too early to say. The 1.6 s up to the
    // read that sees Nearest still count for Greedy (60 points in 61.6 s).
    await page.locator('#drive').getByRole('radio', { name: /^Nearest/ }).check();
    await expect(page.locator('#drive .msg')).toHaveText('Saved. Your taxi drives this way from its next turn.');
    await page.clock.fastForward(1_600);
    await expect(rows).toHaveCount(2);
    await expect.poll(() => cells(rows.nth(0))).toEqual(['Greedy', '1.0', '6', '58.4', '3%', '4']);
    await expect.poll(() => cells(rows.nth(1))).toEqual(['NearestNow', '0.0', '0', 'too early', '–', '–']);

    // Two minutes on Nearest: you +10, the five others on the streets +30 each.
    me.score += 10; me.deliveries += 1; me.asks += 120;
    for (const v of s.vehicles.slice(1)) if (!v.parked) v.score += 30;
    await page.clock.fastForward(120_000);
    await expect.poll(() => cells(rows.nth(1))).toEqual(['NearestNow', '2.0', '1', 'too early', '0%', '4']);
    await expect(page.locator('#lab-since')).toHaveText('Since you switched to Nearest, 2 min ago: your taxi +10 points; a typical one of the other 5 taxis +30.');
    await expect(page.locator('#lab-sleepy')).toBeHidden();
    await expect(lab, 'no strategy is called best').not.toContainText(/best/i);

    // A reload keeps the tally: it lives in this browser, by the taxi's id.
    await page.reload();
    await page.clock.fastForward(1_600);
    await expect(rows).toHaveCount(2);
    await expect.poll(() => cells(rows.nth(0))).toEqual(['Greedy', '1.0', '6', '58.4', '3%', '4']);

    // Sleepy brings its one sentence.
    await page.locator('#drive').getByRole('radio', { name: /^Sleepy/ }).check();
    await page.clock.fastForward(1_600);
    await expect(rows).toHaveCount(3);
    await expect(page.locator('#lab-sleepy')).toHaveText('Sleepy is slow on purpose: about 4 turns in 10 are too late (over 800 ms), and you lose that turn. On Cloud Run, --min-instances 1 keeps a car awake.');
    await expect(page.locator('#lab-sleepy code')).toHaveText('--min-instances 1');
    await lab.scrollIntoViewIfNeeded();
    await page.screenshot({ path: 'screenshots/local/watch-lab_phone.png', fullPage: true });
    console.log(`lab tally in localStorage, 3 rows, 5 other taxis: ${await page.evaluate(() => localStorage.getItem('rush.lab').length)} B`);

    // The lab reads nothing of its own: the page asked only what it asked before.
    expect([...paths].filter(p => !p.startsWith('/fonts/') && !/\.(js|css|html)$/.test(p) && p !== '/watch').sort(),
      'the reads and posts of /watch').toEqual(['/clock', '/config', '/here', '/settings', '/state']);
  });

  test('parked time and a long gap count nowhere; a new taxi starts afresh', async ({ page }) => {
    const paths = new Set();
    await standIn(page, room(), paths);
    await page.goto('/watch');
    await expect(page.locator('#lab')).toBeVisible();
    const out = await page.evaluate(() => {
      const L = window.RushLab, s = { vehicles: [] };
      const v = (o = {}) => ({ id: 'v7', class: 'hosted', strategy: 'greedy', score: 0, deliveries: 0, asks: 0, timeouts: 0, latency_ms: 3, ...o });
      let t = L.step(null, s, v(), 0);
      t = L.step(t, s, v({ score: 10, deliveries: 1, asks: 40 }), 60_000);         // a minute driving
      t = L.step(t, s, v({ score: 10, deliveries: 1, asks: 40, parked: true }), 120_000); // parks
      t = L.step(t, s, v({ score: 10, deliveries: 1, asks: 40 }), 400_000);        // back: the parked span counts nowhere
      t = L.step(t, s, v({ score: 90, deliveries: 9, asks: 400 }), 1_000_000);     // 10 min with no read: nowhere
      const kept = { ...t.rows[0] };
      const fresh = L.step(t, s, v({ id: 'v8', score: 5 }), 1_001_000);
      return { kept, fresh: fresh.rows.length, freshFares: fresh.rows[0].fares };
    });
    expect(out.kept).toMatchObject({ strategy: 'greedy', ms: 60_000, fares: 1, points: 10, asks: 40 });
    expect(out.fresh).toBe(1);
    expect(out.freshFares).toBe(0);
  });
});

test.describe('the strategy lab against the local referee', () => {
  test.skip(!LOCAL, 'joins a taxi: local only');
  // LAB_DRIVE_MS: how long the taxi drives on each strategy, 20 s unless set.
  const DRIVE = Number(process.env.LAB_DRIVE_MS || 20_000);
  test.setTimeout(60_000 + 2 * DRIVE);

  test('a real hosted taxi: the table after a switch', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/join?code=${JOIN_CODE}`);
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#status')).toHaveText('On the big screen.');
    await page.goto('/watch');
    const rows = page.locator('#lab-rows tr');
    await expect(rows).toHaveCount(1);
    await page.waitForTimeout(DRIVE);
    await page.locator('#drive').getByRole('radio', { name: /^Nearest/ }).check();
    await expect(rows).toHaveCount(2, { timeout: 10_000 });
    await page.waitForTimeout(DRIVE);
    const table = await rows.evaluateAll(trs => trs.map(tr => [...tr.cells].map(c => c.textContent).join(' | ')));
    console.log(`lab after a switch:\n  Style | Minutes | Fares | Points a minute | Late | Reply ms\n  ${table.join('\n  ')}\n  ${await page.locator('#lab-since').textContent()}`);
    await expect(rows.nth(0).locator('td').first()).toHaveText('Greedy');
    await expect(rows.nth(1).locator('td').first()).toHaveText('NearestNow');
  });
});
