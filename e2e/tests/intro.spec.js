// The big screen's intro. The host opens the big
// screen once, full screen, and the room sees the intro first: a title, the saying and the trade
// (fast, cheap, good) playing by itself at the saying's size, the QR code of the join page large enough for the back
// row, what scanning does, the address on one line, the join code under both, and one button, Next. Next asks, in a
// pop-up, whether everyone is ready; staying keeps the intro, going on shows the main screen, the
// map and the boards, with one small line for the address and the join code and no QR code. The
// intro loads no map: each map load counts against the daily Maps cap. A reload keeps the screen
// that was showing, and the host can go back to the intro.
const { test, expect, devices } = require('@playwright/test');
const { FAKE_MAPS } = require('./fakemaps');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}`;
const emulate = name => { const { defaultBrowserType, ...rest } = devices[name]; return rest; };
const state = () => ({ grid: { w: 400, h: 300 }, speedup: 20, routes: 'google', passengers: [],
  landmarks: [{ id: 'a', name: 'A', lat: 44.81, lng: 20.46 }, { id: 'b', name: 'B', lat: 44.82, lng: 20.47 }],
  vehicles: Array.from({ length: 20 }, (_, i) => ({ id: 'v' + i, name: `Car ${String(i + 1).padStart(2, '0')}`, lat: 44.81, lng: 20.46,
    score: 4000 - i, deliveries: 3, timeouts: 0, asks: 30, latency_ms: 120, carrying: false })) });

// Every map load this page makes: a read of /config (which carries the Maps key) and the Maps
// script itself, both stood in for. A page that loads no map makes neither.
async function countMaps(page) {
  const n = { config: 0, script: 0 };
  await page.route('**/config', r => { n.config++; return r.fulfill({ json: { mapsKey: 'stand-in' } }); });
  await page.route('https://maps.googleapis.com/**', r => { n.script++; return r.fulfill({ contentType: 'text/javascript', body: FAKE_MAPS }); });
  await page.route('**/state', r => r.fulfill({ json: state() }));
  return n;
}

test.describe('the big screen at 1920 x 1080', () => {
  test.use({ viewport: { width: 1920, height: 1080 } });

  test('opens on the intro: the title, the trade, the QR code, the address and the join code, one button, and no map', async ({ page, baseURL }) => {
    const maps = await countMaps(page);
    await page.goto(SCREEN);
    const intro = page.locator('#intro');
    await expect(intro).toBeVisible();
    await expect(page.locator('#main')).toBeHidden();
    // The title, "Your taxi, one city", and the saying under it.
    await expect(intro.locator('h1')).toHaveText('Your taxi, one city');
    await expect(intro.locator('.say p').first()).toHaveText('Fast, cheap, good: pick two.');
    await expect(intro.getByRole('switch')).toHaveText(['Fast', 'Cheap', 'Good']); // the switches' order
    // What scanning does, with the join page's own button label.
    await expect(intro.locator('#scan-steps')).toHaveText('Scan → Get my taxi → find your dot on the map');
    await expect(intro.locator('#intro-game')).toHaveText(await page.evaluate(() => (window.RUSH && window.RUSH.game) || 'City Rush'));
    await expect(intro.locator('#room-qr')).toBeVisible();
    await expect(intro.locator('#room-code')).toHaveText(JOIN_CODE);
    await expect(intro.locator('.qr-code')).toHaveText(`Join code: ${JOIN_CODE}`);
    await expect(intro.locator('#join')).toHaveText(`${new URL(baseURL).host}/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);
    await expect(intro.getByRole('button')).toHaveCount(1);
    await expect(intro.getByRole('button')).toHaveText('Next');
    await page.evaluate(() => document.fonts.ready);
    const m = await page.evaluate(() => {
      const box = sel => document.querySelector(sel).getBoundingClientRect();
      return { qr: box('#room-qr'), code: parseFloat(getComputedStyle(document.getElementById('room-code')).fontSize), next: box('#intro-next'),
        line: box('#intro .qr-code'), trade: box('#intro .trade'), trio: parseFloat(getComputedStyle(document.querySelector('#intro .trade button')).fontSize),
        saying: parseFloat(getComputedStyle(document.querySelector('#intro .say p')).fontSize), phone: box('#way-phone'), laptop: box('#way-laptop') };
    });
    console.log(`intro at 1920 x 1080: QR code ${m.qr.width} px, join code ${m.code} px`);
    // From the back row: the QR code takes a large part of the screen, the code is headline size.
    // The join code's line under it takes some of the height: 400 px is 10 px a module.
    expect(m.qr.width, 'the QR code, in px').toBeGreaterThanOrEqual(400);
    expect(m.code, 'the join code, in px').toBeGreaterThanOrEqual(48);
    // The switches are decoration: the saying's size, not the title's.
    expect(m.trio, 'cheap, fast and good, at the saying\'s size').toBe(m.saying);
    expect(m.qr.top, 'the QR code under the trade, not over it').toBeGreaterThanOrEqual(m.trade.bottom);
    // One join code for both ways: under both cards, centred across them.
    expect(m.line.top, 'the join code under the cards').toBeGreaterThanOrEqual(Math.max(m.phone.bottom, m.laptop.bottom));
    expect(Math.abs((m.line.left + m.line.right) / 2 - (m.phone.left + m.laptop.right) / 2), 'the join code centred under both cards, in px').toBeLessThanOrEqual(2);
    for (const b of [m.qr, m.line, m.next]) expect(b.bottom, 'on screen').toBeLessThanOrEqual(1080);
    await page.waitForTimeout(2000); // several reads of /state: the map would have started by now
    expect(maps, 'no map loaded while the intro shows').toEqual({ config: 0, script: 0 });
  });

  test('Next asks if everyone is ready; staying keeps the intro, going on shows the main screen and loads the map once', async ({ page }) => {
    const maps = await countMaps(page);
    await page.goto(SCREEN);
    const ready = page.locator('#ready');
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(ready).toBeVisible();
    await expect(ready.locator('#ready-say')).toHaveText('Everyone buckled in? This driver stops for no one.');
    await expect(ready.getByRole('button')).toHaveText(['Hold the cab', 'Start the meter']);
    console.log(`the pop-up: ${JSON.stringify(await ready.innerText())}`);

    await ready.getByRole('button', { name: 'Hold the cab' }).click();
    await expect(ready).toBeHidden();
    await expect(page.locator('#intro')).toBeVisible();
    await expect(page.locator('#main')).toBeHidden();
    expect(maps, 'staying loads no map').toEqual({ config: 0, script: 0 });

    await page.getByRole('button', { name: 'Next' }).click();
    await ready.getByRole('button', { name: 'Start the meter' }).click();
    await expect(page.locator('#intro')).toBeHidden();
    await expect(page.locator('#main')).toBeVisible();
    await expect(page.locator('#board tr').first()).toBeVisible();
    await expect.poll(() => maps.script, 'the map loads when the main screen shows').toBe(1);
    // The main screen: no QR code, one small line with the address and the join code.
    const foot = page.locator('#foot');
    await expect(page.locator('#main #room-qr')).toHaveCount(0);
    await expect(page.locator('#room-qr')).toBeHidden();
    await expect(foot.locator('#foot-join')).toHaveText(await page.locator('#join').textContent());
    await expect(foot.locator('#foot-code')).toHaveText(JOIN_CODE);
    const line = await page.evaluate(() => {
      const b = document.querySelector('#foot .line').getBoundingClientRect(), f = document.getElementById('foot-code');
      return { height: b.height, bottom: b.bottom, px: parseFloat(getComputedStyle(f).fontSize) };
    });
    console.log(`the main screen's line: ${JSON.stringify(line)}`);
    expect(line.height, 'one line').toBeLessThanOrEqual(2 * line.px);
    expect(line.bottom, 'on screen').toBeLessThanOrEqual(1080);

    // Back to the intro and on again: the map already loaded stays; none loads again.
    await page.getByRole('button', { name: 'Intro' }).click();
    await expect(page.locator('#intro')).toBeVisible();
    await expect(page.locator('#main')).toBeHidden();
    await page.getByRole('button', { name: 'Next' }).click();
    await ready.getByRole('button', { name: 'Start the meter' }).click();
    await expect(page.locator('#main')).toBeVisible();
    await page.waitForTimeout(1500);
    expect(maps, 'one map load for the page').toEqual({ config: 1, script: 1 });
  });

  test('a reload keeps the screen that was showing, and the host can go back to the intro', async ({ page }) => {
    const maps = await countMaps(page);
    await page.goto(SCREEN);
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Start the meter' }).click();
    await expect(page.locator('#main')).toBeVisible();

    await page.reload(); // mid-game: the room is not sent back to the intro
    await expect(page.locator('#main')).toBeVisible();
    await expect(page.locator('#intro')).toBeHidden();
    await expect(page.locator('#board tr').first()).toBeVisible();

    await page.getByRole('button', { name: 'Intro' }).click();
    await expect(page.locator('#intro')).toBeVisible();
    await page.reload();
    await expect(page.locator('#intro')).toBeVisible();
    await expect(page.locator('#main')).toBeHidden();
    const before = maps.script;
    await page.waitForTimeout(1500);
    expect(maps.script, 'the intro after a reload loads no map').toBe(before);
  });

  test('the countdown to lunch shows on the intro and the main screen, and the host\'s buttons move it', async ({ page }) => {
    let left = 3000, key = '';
    await countMaps(page);
    await page.route('**/clock', r => r.fulfill({ json: { lunch: '2026-12-12T11:45:00Z', left } }));
    await page.route('**/clock/later', r => { key = r.request().headers()['x-host-key'] || ''; left += 300; return r.fulfill({ json: { lunch: '2026-12-12T11:50:00Z', left } }); });
    await page.goto(`${SCREEN}#host=intro-test`);
    await expect(page.locator('#intro')).toBeVisible();
    await expect(page.locator('#intro-lunch')).toHaveText('50 min to lunch');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Start the meter' }).click();
    await expect(page.locator('#session-clock')).toHaveText('50 min to lunch');
    await expect(page.locator('#clock-host')).toBeVisible();
    await expect(page.locator('#clock-host button[data-move=start]')).toHaveCount(0);
    await page.locator('#clock-host button[data-move=later]').click();
    await expect(page.locator('#session-clock')).toHaveText('55 min to lunch');
    expect(key, 'the host key went with the move').toBe('intro-test');
  });

  test('a picked question shows on the main screen, not over the intro', async ({ page }) => {
    await countMaps(page);
    await page.route('**/question', r => r.fulfill({ json: { id: 3, taxi: 'Radiant Hedgehog', text: 'Is a region near the referee always faster?' } }));
    await page.goto(SCREEN);
    await expect(page.locator('#intro')).toBeVisible();
    await page.waitForTimeout(1000); // a read of /question
    await expect(page.locator('#question')).toBeHidden();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Start the meter' }).click();
    await expect(page.locator('#question')).toBeVisible();
    await expect(page.locator('#question')).toContainText('Radiant Hedgehog asks: Is a region near the referee always faster?');
  });

  test('#main in the address opens the main screen, #intro the intro', async ({ page }) => {
    await countMaps(page);
    await page.goto(`${SCREEN}#main`);
    await expect(page.locator('#main')).toBeVisible();
    await expect(page.locator('#intro')).toBeHidden();
    await expect(page).toHaveURL(new RegExp(`\\?code=${JOIN_CODE}$`)); // the address is the room's again
    await page.goto(`${SCREEN}#intro`);
    await expect(page.locator('#intro')).toBeVisible();
  });
});

// The intro from the back of a 200-person room: two equal cards with
// aligned heads and lines, the address on one line however long the host, the join code once in
// large type, and nothing the room reads under 32 px at 1920 x 1080. The same layout at 1280 x 720,
// scaled with the screen (--intro-type), all on screen.
const DAY_HOST = 'rush-room-1.example.com'; // a made-up custom host, 23 bytes: the longest the laptop card is held to
async function readIntro(page) {
  await page.evaluate(() => document.fonts.ready);
  return page.evaluate(day => {
    const box = sel => document.querySelector(sel).getBoundingClientRect();
    const join = document.getElementById('join');
    const real = { text: join.textContent, px: parseFloat(getComputedStyle(join).fontSize), h: join.getBoundingClientRect().height, fits: join.scrollWidth <= join.clientWidth };
    join.textContent = day; dispatchEvent(new Event('resize')); // a long custom host, fitted as a deploy's would be
    const dayJoin = { px: parseFloat(getComputedStyle(join).fontSize), h: join.getBoundingClientRect().height, fits: join.scrollWidth <= join.clientWidth };
    const texts = [...document.querySelectorAll('#intro *')].filter(el => el.getClientRects().length &&
      [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()))
      .map(el => ({ what: el.textContent.trim().slice(0, 30), px: parseFloat(getComputedStyle(el).fontSize), bottom: el.getBoundingClientRect().bottom }));
    const base = sel => { const r = document.createRange(); r.selectNodeContents(document.querySelector(sel)); return r.getBoundingClientRect().bottom; };
    return { real, dayJoin, texts, title: parseFloat(getComputedStyle(document.querySelector('#intro h1')).fontSize),
      phone: box('#way-phone'), laptop: box('#way-laptop'), qr: box('#room-qr'),
      heads: [base('#way-phone .way-head'), base('#way-laptop .way-head')], says: [base('#way-phone .way-say'), base('#way-laptop .way-say')],
      code: parseFloat(getComputedStyle(document.getElementById('room-code')).fontSize) };
  }, DAY_HOST);
}
for (const [w, h, least] of [[1920, 1080, 32], [1280, 720, 32 * 1280 / 1920]]) {
  test.describe(`the intro for the room at ${w} x ${h}`, () => {
    test.use({ viewport: { width: w, height: h } });
    test('two equal cards, the address on one line, the join code large, nothing small', async ({ page }) => {
      await countMaps(page);
      await page.goto(SCREEN);
      await expect(page.locator('#intro')).toBeVisible();
      const m = await readIntro(page);
      console.log(`the intro at ${w} x ${h}: ${JSON.stringify({ qr: m.qr.width, card: m.phone.width, address: m.dayJoin.px, code: m.code,
        least: Math.min(...m.texts.map(t => t.px)) })}`);
      // Two equal cards, phone left and laptop right, tops, heads and lines aligned.
      expect(Math.abs(m.phone.width - m.laptop.width), 'the cards\' widths differ by, in px').toBeLessThanOrEqual(1);
      expect(m.phone.top, 'the cards\' tops').toBe(m.laptop.top);
      expect(m.phone.height, 'the cards\' heights').toBe(m.laptop.height);
      expect(m.heads[0], 'the heads on one line').toBe(m.heads[1]);
      expect(m.says[0], 'the lines under them on one line').toBe(m.says[1]);
      // The address on one line, never broken at the hyphen, as large as the card allows.
      for (const [name, j] of [['this host', m.real], [DAY_HOST, m.dayJoin]]) {
        expect(j.fits, `${name}: the address fits its card`).toBe(true);
        expect(j.h, `${name}: the address on one line`).toBeLessThan(2 * j.px);
      }
      expect(m.dayJoin.px, `${DAY_HOST}, in px`).toBeGreaterThanOrEqual(least * 1.5);
      // The QR code and the address are the largest things after the title.
      expect(m.real.px, 'the address no larger than the title').toBeLessThanOrEqual(m.title);
      expect(m.code, 'the join code at the title\'s size').toBe(m.title);
      // Nothing the room reads under 32 px at 1920 x 1080 (at 1280 x 720, the same in proportion), and all of it on screen.
      for (const t of m.texts) {
        expect(t.px, `"${t.what}", in px`).toBeGreaterThanOrEqual(least - 0.05);
        expect(t.bottom, `"${t.what}" on screen`).toBeLessThanOrEqual(h);
      }
      expect(m.qr.bottom, 'the QR code on screen').toBeLessThanOrEqual(h);
    });
  });
}

// A phone that opens the big screen by its address (no participant page links there) lands on the
// main screen, not on an intro meant for the room.
test.describe('the big screen on a phone', () => {
  test.use(emulate('iPhone 13'));
  test('opens on the main screen', async ({ page }) => {
    await countMaps(page);
    await page.goto(SCREEN);
    await expect(page.locator('#main')).toBeVisible();
    await expect(page.locator('#intro')).toBeHidden();
    await expect(page.locator('#board tr').first()).toBeVisible();
  });
});
