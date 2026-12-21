// The countdown to lunch: every screen the room sees reads "NN min to
// lunch", from the seconds the referee says are left, never from the device's own clock or zone.
// It is a label: at and after lunch it reads "Lunch!" and the game goes on. The host moves lunch
// five minutes at a time, or back to the set time (-lunch), only with the host key. The referee's side (the
// default, the moves, the restart, every refusal) is held by cmd/referee/clock_test.go.
//
// The fixed clock here is the referee's answer: GET /clock (and the X-Lunch-In header of /card) is
// stubbed with the seconds left, so the text is the same whenever the test runs.
const { test, expect } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const HOST_KEY = process.env.HOST_KEY || 'e2e-host-key';
const INTRO = `/?code=${encodeURIComponent(JOIN_CODE)}`;
const SCREEN = `${INTRO}#main`;
const TAG = process.env.SHOT_TAG || 'after';
const shot = name => `screenshots/local/lunch-${name}_${TAG}.png`;
const PHONE = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };
const LUNCH = '2026-12-12T11:45:00Z';

// The referee says `left` seconds to lunch; every page that reads /clock gets that.
const stub = async (page, left) => {
  const box = { left, reads: 0 };
  await page.route('**/clock', r => { box.reads++; return r.fulfill({ json: { lunch: LUNCH, left: box.left } }); });
  return box;
};

// Every room-facing page and the label it shows the countdown in.
const PAGES = [
  ['the big screen, intro', INTRO, '#intro-lunch'],
  ['the big screen, main', SCREEN, '#session-clock'],
  ['the phone view, /watch', '/watch', '#session-clock'],
  ['the join page', `/join?code=${JOIN_CODE}`, '#lunch'],
  ['the hosted dashboard', '/join/dash.html', '#lunch'],
];

test.describe('the countdown to lunch', () => {
  test('every room-facing page shows the same minutes, whatever the device\'s clock and zone', async ({ browser }) => {
    // A device a year off, in the furthest zone from Belgrade.
    const ctx = await browser.newContext({ timezoneId: 'Pacific/Kiritimati' });
    for (const [what, path, label] of PAGES) {
      const page = await ctx.newPage();
      await page.clock.setFixedTime(new Date('2027-12-01T03:00:00Z'));
      await stub(page, 25 * 60 - 10);
      await page.goto(path);
      await expect(page.locator(label), what).toHaveText('25 min to lunch');
      await expect(page.locator(label), what).toBeVisible();
      console.log(`${what}: "${await page.locator(label).textContent()}" (device at 2027-12-01, Pacific/Kiritimati)`);
      await page.close();
    }
    await ctx.close();
  });

  test('above 99 minutes it reads hours and minutes; at and after lunch, "Lunch!", and the game goes on', async ({ page }) => {
    const box = await stub(page, 164700);
    let states = 0;
    page.on('response', r => { if (new URL(r.url()).pathname === '/state') states++; });
    await page.goto(SCREEN);
    const label = page.locator('#session-clock');
    for (const [left, want] of [[164700, '45 h 45 min to lunch'], [6000, '1 h 40 min to lunch'], [5940, '99 min to lunch'],
      [61, '2 min to lunch'], [30, '1 min to lunch'], [0, 'Lunch!'], [-600, 'Lunch!']]) {
      box.left = left;
      await expect(label, `${left} s left`).toHaveText(want, { timeout: 5000 });
    }
    // Ten minutes after lunch: the board still reads /state, and nothing on the screen stopped.
    const before = states;
    await page.waitForTimeout(3000);
    expect(states, 'the big screen keeps reading the game after lunch').toBeGreaterThan(before);
    await expect(page.locator('#main')).toBeVisible();
  });

  test('the join page reads /clock once, and its card\'s reads carry the countdown on: no new poll', async ({ page }) => {
    const box = await stub(page, 1500);
    let cards = 0;
    await page.addInitScript(() => localStorage.setItem('rush.taxi', JSON.stringify({ name: 'Lunch Tester', token: 't' })));
    await page.route('**/card?*', r => { cards++; return r.fulfill({ headers: { 'X-Lunch-In': String(600 - cards) }, json: { class: 'hosted', score: 0, place: 1, of: 1 } }); });
    await page.route('**/state', r => r.fulfill({ json: { vehicles: [{ name: 'Lunch Tester', class: 'hosted' }] } }));
    await page.goto(`/join?code=${JOIN_CODE}`);
    await expect(page.locator('#lunch')).toHaveText('10 min to lunch', { timeout: 8000 });
    await page.waitForTimeout(7000);
    expect(box.reads, 'GET /clock reads on the join page').toBe(1);
    expect(cards, 'the card kept its own reads').toBeGreaterThan(1);
  });
});

test.describe('the host moves lunch on the real referee', () => {
  test.skip(!LOCAL, 'moves the referee\'s lunch: local only');
  test.afterAll(async ({ request }) => {
    await request.post('/clock/reset', { headers: { 'X-Host-Key': HOST_KEY } });
  });

  test('only with the host key; the move reaches an open big screen within its reads', async ({ browser, request }) => {
    for (const move of ['earlier', 'later', 'reset']) {
      for (const headers of [{}, { 'X-Host-Key': 'wrong-key' }]) {
        const r = await request.post(`/clock/${move}`, { headers });
        expect(r.status(), `POST /clock/${move} with ${JSON.stringify(headers)}`).toBe(403);
      }
    }
    expect((await (await request.get('/clock')).json()).lunch, 'a refused move moved nothing').toBe(LUNCH);

    const screen = await browser.newPage();
    await screen.goto(SCREEN);
    const label = screen.locator('#session-clock');
    await expect(label).toHaveText(/ min to lunch$|^Lunch!$/);

    const ctx = await browser.newContext(PHONE);
    const host = await ctx.newPage();
    await host.goto(`/watch#host=${HOST_KEY}`);
    expect(new URL(host.url()).hash, 'the key left the address').toBe('');
    const panel = host.locator('#clock-host');
    await expect(panel).toBeVisible();
    await expect(panel.locator('button[data-move=start]')).toHaveCount(0);
    await host.getByRole('button', { name: 'Change lunch' }).tap(); // the moves open on a deliberate tap
    await host.getByRole('button', { name: '+5 min' }).tap();
    await expect.poll(async () => (await (await request.get('/clock')).json()).lunch).toBe('2026-12-12T11:50:00Z');
    await expect(panel.locator('.clock-at')).toHaveText(/^Lunch: \w{3} \d\d:\d\d$/);
    const want = async () => {
      const v = await (await request.get('/clock')).json();
      const min = Math.ceil(v.left / 60);
      return min <= 0 ? 'Lunch!' : min <= 99 ? `${min} min to lunch` : `${Math.floor(min / 60)} h ${String(min % 60).padStart(2, '0')} min to lunch`;
    };
    await expect.poll(async () => (await label.textContent()) === await want(), { timeout: 5000, message: 'the big screen took the move within its reads' }).toBe(true);
    await host.screenshot({ path: shot('host-phone'), fullPage: false });
    await screen.screenshot({ path: shot('big-screen') });
    await host.getByRole('button', { name: 'Back to the set time' }).tap();
    await expect.poll(async () => (await (await request.get('/clock')).json()).lunch).toBe(LUNCH);

    // Without the key, /watch has no buttons.
    const plain = await browser.newPage();
    await plain.goto('/watch');
    await expect(plain.locator('#session-clock')).toHaveText(/ min to lunch$|^Lunch!$/);
    await expect(plain.locator('#clock-host')).toBeHidden();
    await ctx.close();
  });
});
