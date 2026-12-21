// The room's two ways in. A room can mix up the
// phone's way in (a hosted taxi from the QR code) with the laptop's (deploy your own taxi from the
// guide). The big screen shows the two apart, each with its mark and its words, and the laptop's
// needs no phone: an address to type. The page each lands on says so when the other device lands
// on it, and links the other way in.
// Playwright's Chromium takes a phone's touch and screen; it is not a real phone.
const { test, expect, devices } = require('@playwright/test');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}`;
const emulate = name => { const { defaultBrowserType, ...rest } = devices[name]; return rest; };
const LAPTOP = { viewport: { width: 1440, height: 900 } };

test.describe('the big screen', () => {
  // The two ways in are on the intro, side by side: the room joins
  // from the first screen, and the main screen keeps the address and the join code in one line.
  test('at 1920 x 1080 the intro shows two ways in, phone and laptop, apart and on screen', async ({ page, baseURL }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.goto(SCREEN);
    await page.evaluate(() => document.fonts.ready);
    const phone = page.locator('#intro #way-phone'), laptop = page.locator('#intro #way-laptop');
    await expect(phone).toBeVisible();
    await expect(laptop).toBeVisible();
    await expect(phone.locator('.way-head')).toHaveText('Phone');
    await expect(phone).toContainText('Scan: a hosted taxi in a minute');
    await expect(laptop.locator('.way-head')).toHaveText('Laptop');
    await expect(laptop).toContainText('Follow the guide: your own taxi on Cloud Run');
    // The QR code is the phone's alone; the laptop's way is an address, typed.
    await expect(phone.locator('#room-qr')).toBeVisible();
    await expect(laptop.locator('#room-qr')).toHaveCount(0);
    await expect(laptop.locator('#join')).toHaveText(`${new URL(baseURL).host}/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);
    const m = await page.evaluate(() => {
      const box = sel => document.querySelector(sel).getBoundingClientRect();
      const px = sel => parseFloat(getComputedStyle(document.querySelector(sel)).fontSize);
      return { phone: box('#way-phone'), laptop: box('#way-laptop'), qr: box('#room-qr'),
        head: px('#way-phone .way-head'), say: px('#way-laptop .way-say'),
        marks: document.querySelectorAll('#intro .way-head svg').length };
    });
    console.log(`two ways at 1920 x 1080: ${JSON.stringify({ head: m.head, say: m.say, qr: m.qr.width, phone: m.phone.width, laptop: m.laptop.width })}`);
    expect(m.marks, 'a drawn mark for each way').toBe(2);
    expect(m.laptop.left, 'the laptop beside the phone, apart').toBeGreaterThanOrEqual(m.phone.right);
    for (const b of [m.phone, m.laptop, m.qr]) expect(b.bottom, 'on screen').toBeLessThanOrEqual(1080);
    // From the back of a room: the names at the section-head size, the lines at body size or more.
    expect(m.head, 'the name of a way, in px').toBeGreaterThanOrEqual(22);
    expect(m.say, 'the line under a way, in px').toBeGreaterThanOrEqual(16);
    expect(m.qr.width, 'the QR code, in px').toBeGreaterThanOrEqual(180);
  });
});

// The ways no longer fold while the session clock runs: the
// main screen holds one line whatever the clock says, so the board has the same rows either way.
test.describe('the big screen and the session clock', () => {
  const full = () => ({ grid: { w: 400, h: 300 }, speedup: 20, routes: 'google', passengers: [], landmarks: [{ id: 'a', name: 'A', lat: 45.81, lng: 15.98 }],
    vehicles: Array.from({ length: 30 }, (_, i) => ({ id: 'v' + i, name: `Car ${String(i + 1).padStart(2, '0')}`, lat: 45.81, lng: 15.98, score: 4000 - i,
      deliveries: 3, timeouts: 0, asks: 30, latency_ms: 120, carrying: false })) });
  const read = page => page.evaluate(() => ({ rows: document.querySelectorAll('#board tr').length,
    over: document.getElementById('side').scrollHeight - document.getElementById('side').clientHeight }));

  test('the main screen\'s line and rows stay the same, two days to lunch or five minutes', async ({ page }) => {
    let left = 164700; // 45 h 45 min: the longest the countdown reads
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.route('**/config', r => r.fulfill({ json: { mapsKey: '' } }));
    await page.route('**/state', r => r.fulfill({ json: full() }));
    await page.route('**/clock', r => r.fulfill({ json: { lunch: '2026-12-12T11:45:00Z', left } }));
    await page.goto(`${SCREEN}#main`);
    await expect(page.locator('#session-clock')).toHaveText('45 h 45 min to lunch');
    await page.waitForTimeout(700);
    const ready = await read(page);
    left = 300; // the host moves lunch, or the event day comes; every screen reads it within a few seconds
    await expect(page.locator('#session-clock')).toHaveText('5 min to lunch', { timeout: 5000 });
    await page.waitForTimeout(700);
    const run = await read(page);
    console.log(`board rows at 1920 x 1080: ${ready.rows} at 45 h 45 min, ${run.rows} at 5 min`);
    expect(run.rows, 'the same rows').toBe(ready.rows);
    expect(run.over, 'nothing runs off the panel').toBeLessThanOrEqual(0);
    await expect(page.locator('#foot-code')).toHaveText(JOIN_CODE);
  });
});

test.describe('the join page, the phone\'s way in', () => {
  test.describe('on a laptop', () => {
    test.use(LAPTOP);
    // A laptop chooses at a gate (laptop-gate.spec.js) in place of
    // the note; a laptop window as narrow as a phone keeps the note.
    test('says it is the phone\'s way in and links the guide', async ({ page }) => {
      await page.goto(`/join?code=${encodeURIComponent(JOIN_CODE)}`);
      const gate = page.locator('#gate');
      await expect(gate).toBeVisible();
      await expect(gate).toContainText('This is the phone\'s way in');
      await expect(gate.locator('#way-own')).toHaveAttribute('href', `/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);
    });
    test('as narrow as a phone, keeps the note that links the guide', async ({ page }) => {
      await page.setViewportSize({ width: 600, height: 900 });
      await page.goto(`/join?code=${encodeURIComponent(JOIN_CODE)}`);
      const note = page.locator('#on-laptop');
      await expect(note).toBeVisible();
      await expect(note).toContainText('On a laptop?');
      await expect(note.locator('a')).toHaveAttribute('href', `/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);
      await expect(page.locator('#form')).toBeVisible();
    });
  });
  test.describe('on a phone', () => {
    test.use(emulate('iPhone 13'));
    test('says nothing about laptops', async ({ page }) => {
      await page.goto(`/join?code=${encodeURIComponent(JOIN_CODE)}`);
      await expect(page.locator('#form')).toBeVisible();
      await expect(page.locator('#on-laptop')).toBeHidden();
    });
  });
});

test.describe('the guide, the laptop\'s way in', () => {
  test.describe('on a phone', () => {
    test.use(emulate('iPhone 13'));
    test('says the deploy needs a laptop and links the join page', async ({ page }) => {
      await page.goto('/workshop/');
      const note = page.locator('#on-phone');
      await expect(note).toBeVisible();
      await expect(note).toContainText('needs a laptop');
      await note.locator('a').click();
      await expect(page).toHaveURL(/\/join$/);
      await expect(page.locator('#form')).toBeVisible();
    });
  });
  test.describe('on a laptop', () => {
    test.use(LAPTOP);
    test('says nothing about phones', async ({ page }) => {
      await page.goto('/workshop/');
      await expect(page.locator('h1')).toBeVisible();
      await expect(page.locator('#on-phone')).toBeHidden();
    });
  });
});
