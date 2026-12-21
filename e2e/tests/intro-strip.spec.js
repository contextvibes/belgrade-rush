// The intro's taxi strip: a few icons and no sound. While the host talks over the intro, the room
// sees itself fill up: one icon per taxi on the streets, in the foot row's left cell, and the count
// by Next. A honk during the intro bounces that taxi's icon and names it for about a second, and
// plays nothing, whatever Sound on says; a storm of honks is a ripple of at most about four bounces
// a second. At Next the strip goes with the intro and the map's banner takes over; back on the intro
// it is there again. The cards and the QR code keep the size they have without it.
const { test, expect } = require('@playwright/test');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const INTRO = `/?code=${encodeURIComponent(JOIN_CODE)}#intro`;
const HORNS = ['car', 'train', 'oldschool', 'truck', 'ship'];

// n hosted taxis and two Cloud Run cars; honks[id] is a taxi's honk count; one parked taxi, not on
// the streets, so not in the strip.
function room(n, honks = {}) {
  const own = ['Radiant Hedgehog', 'Quiet Falcon'].map((name, i) => ({ id: `c${i}`, name, class: 'own', lat: 45.8, lng: 15.95,
    score: 900, deliveries: 4, timeouts: 0, asks: 30, latency_ms: 120, carrying: false }));
  const hosted = Array.from({ length: n - 2 }, (_, i) => ({ id: `h${i}`, name: `Gentle Stoat ${i}`, class: 'hosted', lat: 45.79, lng: 15.94,
    score: 400 - i, deliveries: 3, timeouts: 0, asks: 30, latency_ms: 3, carrying: false, horn: HORNS[i % 5],
    ...(honks[`h${i}`] ? { honk: honks[`h${i}`] } : {}) }));
  const parked = { id: 'p0', name: 'Sleepy Mole', class: 'hosted', parked: true, lat: 45.79, lng: 15.94, score: 0, deliveries: 0,
    timeouts: 0, asks: 0, latency_ms: 3, carrying: false, horn: 'ship' };
  return { landmarks: [{ id: 'a', name: 'Trg', lat: 45.79, lng: 15.94 }, { id: 'b', name: 'Most', lat: 45.83, lng: 16.01 }],
    vehicles: [...own, ...hosted, parked], passengers: [], speedup: 1, routes: 'google' };
}

// The intro on a stood-in /state of n taxis; the returned object's honks change the next reads.
async function introOn(page, n) {
  const now = { n, honks: {} };
  await page.route('**/config', r => r.fulfill({ json: {} }));
  await page.route('**/state', r => r.fulfill({ json: room(now.n, now.honks) }));
  await page.goto(INTRO);
  await expect(page.locator('#intro')).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  return now;
}

const geometry = page => page.evaluate(() => {
  const box = el => { const r = el.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }; };
  const q = s => document.querySelector(s);
  const icons = [...document.querySelectorAll('#room-flow .rt')];
  return { qr: box(q('#room-qr')), foot: box(q('#intro .foot')), code: box(q('#intro .qr-code')), next: box(q('#intro-next')),
    count: box(q('#room-count')), room: box(q('#room')), more: q('#room-more').hidden ? null : q('#room-more').textContent,
    shown: icons.filter(el => !el.hidden).map(box), all: icons.length, phone: box(q('#way-phone')) };
});

test.describe('the intro taxi strip at 1920 x 1080', () => {
  test.use({ viewport: { width: 1920, height: 1080 } });

  test('one icon per taxi on the streets and the count, in the foot row, the layout unmoved', async ({ page }) => {
    // The layout with no taxis, to hold the strip's against.
    const now = await introOn(page, 2);
    await expect(page.locator('#room-count')).toHaveText('3 taxis ready');
    const empty = await geometry(page);
    now.n = 30;
    await expect(page.locator('#room-count')).toHaveText('31 taxis ready'); // the parked taxi is counted (fix-host): a locked phone is still in the room
    await expect(page.locator('#room-flow .rt')).toHaveCount(30);
    const m = await geometry(page);
    console.log(`the strip at 30 taxis: icon ${m.shown[0].width} px, cell ${Math.round(m.room.width)} x ${Math.round(m.room.height)}`);
    expect(m.shown, 'all 30 shown').toHaveLength(30);
    expect(m.more, 'no "+N" at 30').toBeNull();
    expect(m.shown[0].width, 'an icon at 30 taxis, in px').toBeGreaterThanOrEqual(24);
    // Each taxi is its horn's vehicle in its map colour; a Cloud Run car is the car.
    const first = await page.evaluate(() => { const el = document.querySelector('#room-flow .rt[data-id="h1"] path');
      return { d: el.getAttribute('d'), car: window.RushVehicles.train, fill: el.getAttribute('fill') }; });
    expect(first.d, 'h1 is a train').toBe(first.car);
    expect(first.fill, 'in a colour').toMatch(/^hsl\(/);
    // In the foot row, clear of the join code and Next, and the cards and the QR code where they were.
    for (const b of m.shown) {
      expect(b.left, 'an icon inside the foot').toBeGreaterThanOrEqual(m.foot.left - 0.5);
      expect(b.right, 'an icon left of the join code').toBeLessThanOrEqual(m.code.left);
      expect(b.top, 'an icon inside the foot row').toBeGreaterThanOrEqual(m.foot.top - 0.5);
      expect(b.bottom, 'an icon inside the foot row').toBeLessThanOrEqual(m.foot.bottom + 0.5);
    }
    expect(m.count.left, 'the count right of the join code').toBeGreaterThanOrEqual(m.code.right);
    expect(m.count.right, 'the count left of Next').toBeLessThanOrEqual(m.next.left);
    expect(m.foot, 'the foot row unmoved').toEqual(empty.foot);
    expect(m.qr, 'the QR code unmoved').toEqual(empty.qr);
    expect(m.phone, 'the cards unmoved').toEqual(empty.phone);
    expect(m.qr.width, 'the QR code\'s floor').toBeGreaterThanOrEqual(400);
  });

  test('220 taxis: smaller icons and "+N", never past the foot row', async ({ page }) => {
    const now = await introOn(page, 2);
    const empty = await geometry(page);
    now.n = 220;
    await expect(page.locator('#room-count')).toHaveText('221 taxis ready');
    await expect(page.locator('#room-flow .rt')).toHaveCount(220);
    const m = await geometry(page);
    console.log(`the strip at 220 taxis: ${m.shown.length} icons of ${m.shown[0].width} px, then ${m.more}`);
    expect(m.more, '"+N" names the rest').toBe(`+${220 - m.shown.length}`);
    expect(m.shown[0].width, 'an icon at its least, in px').toBeGreaterThanOrEqual(16);
    for (const b of m.shown) {
      expect(b.right, 'an icon left of the join code').toBeLessThanOrEqual(m.code.left);
      expect(b.bottom, 'an icon inside the foot row').toBeLessThanOrEqual(m.foot.bottom + 0.5);
      expect(b.top, 'an icon inside the foot row').toBeGreaterThanOrEqual(m.foot.top - 0.5);
    }
    expect(m.room.right, 'the strip left of the join code').toBeLessThanOrEqual(m.code.left);
    expect(m.foot, 'the foot row unmoved').toEqual(empty.foot);
    expect(m.qr, 'the QR code unmoved').toEqual(empty.qr);
  });

  test('a honk on the intro bounces the taxi\'s icon and names it, plays no sound, and the map\'s banner takes over at Next', async ({ page }) => {
    const now = await introOn(page, 30);
    await expect(page.locator('#room-flow .rt')).toHaveCount(30);
    // Sound on, as the host may have left it: the intro still plays nothing.
    await page.evaluate(() => { document.getElementById('sound').checked = true; });
    const played = await page.evaluate(() => window.RushHorn.played);
    now.honks = { h3: 1 };
    const icon = page.locator('#room-flow .rt[data-id="h3"]');
    await expect(icon).toHaveClass(/bounce/);
    await expect(icon.locator('.said')).toHaveText('Gentle Stoat 3');
    expect(await icon.evaluate(el => getComputedStyle(el).animationName), 'it bounces').toBe('rt-bounce');
    expect(await page.screenshot({ path: `screenshots/local/intro-strip-bounce_${process.env.SHOT_TAG || 'after'}.png` })).toBeTruthy();
    await expect(page.locator('#honk')).toBeHidden();
    // About a second later the name goes.
    await expect(icon.locator('.said')).toHaveCount(0, { timeout: 2500 });
    await expect(icon).not.toHaveClass(/bounce/);
    expect(await page.evaluate(() => window.RushHorn.played), 'no horn played on the intro').toBe(played);

    // Next: the strip goes with the intro; a honk now is the map's banner, with its sound.
    await page.locator('#intro-next').click();
    await page.locator('#ready-go').click();
    await expect(page.locator('#room')).toBeHidden();
    await page.waitForTimeout(700); // one poll read on the main screen, with no honk
    await expect(page.locator('#honk'), 'no banner left over from the intro\'s honk').toBeHidden();
    now.honks = { h3: 1, h4: 1 };
    await expect(page.locator('#honk')).toHaveText('📯 Gentle Stoat 4 honks!');
    expect(await page.evaluate(() => window.RushHorn.played), 'the map plays the horn').toBe(played + 1);
    // Back to the intro: the strip is there again.
    await page.locator('#to-intro').click();
    await expect(page.locator('#room-flow .rt').first()).toBeVisible();
    await expect(page.locator('#room-count')).toHaveText('31 taxis ready');
  });

  test('a honk storm is a ripple: about four bounces a second, the rest dropped, no sound', async ({ page }) => {
    const now = await introOn(page, 60);
    await expect(page.locator('#room-flow .rt')).toHaveCount(60);
    await page.evaluate(() => { document.getElementById('sound').checked = true; });
    const played = await page.evaluate(() => window.RushHorn.played);
    // 40 taxis honk in one read.
    now.honks = Object.fromEntries(Array.from({ length: 40 }, (_, i) => [`h${i}`, 1]));
    await expect.poll(() => page.evaluate(() => window.RushRoom.dropped)).toBeGreaterThan(0);
    const t0 = await page.evaluate(() => window.RushRoom.bounced);
    await page.waitForTimeout(2000);
    const r = await page.evaluate(() => ({ bounced: window.RushRoom.bounced, dropped: window.RushRoom.dropped }));
    console.log(`a storm of 40 honks: ${r.bounced} bounced, ${r.dropped} dropped`);
    expect(r.bounced, 'bounces in all').toBeLessThanOrEqual(6);
    expect(r.bounced + r.dropped, 'every honk bounced or dropped').toBe(40);
    expect(r.bounced - t0, 'bounces in the 2 s after the read').toBeLessThanOrEqual(9);
    expect(await page.evaluate(() => window.RushHorn.played), 'no horn played on the intro').toBe(played);
  });
});

test.describe('the intro taxi strip with less motion', () => {
  test.use({ viewport: { width: 1920, height: 1080 }, reducedMotion: 'reduce' });
  test('a honk rings the icon in place of the bounce', async ({ page }) => {
    const now = await introOn(page, 30);
    await expect(page.locator('#room-flow .rt')).toHaveCount(30);
    now.honks = { h5: 1 };
    const icon = page.locator('#room-flow .rt[data-id="h5"]');
    await expect(icon).toHaveClass(/bounce/);
    await expect(icon.locator('.said')).toHaveText('Gentle Stoat 5');
    const look = await icon.evaluate(el => ({ animation: getComputedStyle(el).animationName, outline: getComputedStyle(el).outlineStyle }));
    expect(look.animation, 'no bounce').toBe('none');
    expect(look.outline, 'a ring').toBe('solid');
  });
});
