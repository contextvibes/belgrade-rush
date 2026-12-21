// The honk: the owner of a hosted taxi presses Honk on /join or /watch;
// the big screen shows "📯 <name> honks!" over the map and makes the taxi's dot throb for about 3 s,
// and plays the horn once its Sound on box is ticked. The referee's side (200, 403, 429) is held by
// cmd/referee/honk_test.go; the first describe here is the real round trip on the local referee.
//
// The e2e referee has no Maps key, so the big screen would show its notice in place of the map. To
// see the honk on the map, these tests serve a stand-in for the Maps script (fakemaps.js).
const { test, expect } = require('@playwright/test');
const { fakeMap } = require('./fakemaps');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}#main`; // the main screen, past the intro
const TAG = process.env.SHOT_TAG || 'after';
const shot = name => `screenshots/local/honk-${name}_${TAG}.png`;

// What a taxi's marker shows: 'circle', or the name of the horn whose vehicle it is.
const shapeOf = (page, name) => page.evaluate(n => {
  const shape = document.querySelector(`.fake-marker[data-title="${n}"]`).dataset.shape;
  return Object.keys(window.RushVehicles).find(k => window.RushVehicles[k] === shape) || shape;
}, name);

test.describe('the honk on the real referee', () => {
  test.skip(!LOCAL, 'creates a taxi: local only');

  test('a honk from /join makes the big screen show the banner and the pulse', async ({ browser, request }) => {
    const phoneCtx = await browser.newContext({ viewport: { width: 390, height: 844 } });
    const screenCtx = await browser.newContext({ viewport: { width: 1920, height: 1080 } });
    try {
      const phone = await phoneCtx.newPage();
      await phone.goto(`/join?code=${JOIN_CODE}`);
      await expect(phone.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
      const name = (await phone.locator('#name').textContent()).trim();
      await phone.getByRole('button', { name: 'Get my taxi' }).click();
      const button = phone.getByRole('button', { name: '📯 Honk' });
      await expect(button).toBeVisible();

      const screen = await screenCtx.newPage();
      await fakeMap(screen);
      await screen.goto(SCREEN);
      const dot = screen.locator(`.fake-marker[data-title="${name}"]`);
      await expect(dot).toBeAttached();
      expect(await shapeOf(screen, name), 'a dot before the honk').toBe('circle');
      await expect(screen.locator('#honk')).toBeHidden();
      await expect(screen.locator('#sound')).not.toBeChecked();
      await screen.locator('#sound').check(); // so the screen plays the taxi's horn too

      const posted = phone.waitForResponse(r => r.url().endsWith('/honk'));
      await button.click();
      expect((await posted).status(), 'POST /honk from /join').toBe(200);
      expect(await phone.evaluate(() => window.RushHorn.played), 'the horn on the phone, on the press').toBe(1);
      await expect(phone.locator('#honk .msg')).toHaveText('Honked. The big screen shows it.');
      await expect(phone.locator('#honk-btn')).toBeDisabled();
      await expect(phone.locator('#honk-btn')).toHaveText(/^📯 Honk again in \d+ s$/);

      await expect(screen.locator('#honk')).toHaveText(`📯 ${name} honks!`);
      const horn = (await (await request.get('/state')).json()).vehicles.find(v => v.name === name).horn;
      await expect.poll(() => shapeOf(screen, name), { message: 'the marker is the vehicle of the taxi\'s horn' }).toBe(HORNS.includes(horn) ? horn : 'car'); // the six newer horns have no vehicle picture yet: the car
      // About 3 s later the banner goes and the marker is a dot again.
      await expect(screen.locator('#honk')).toBeHidden({ timeout: 6000 });
      await expect.poll(() => shapeOf(screen, name), { message: 'a dot again after the honk', timeout: 6000 }).toBe('circle');

      // The referee's side, read through the real server: 429 within 10 s, 403 for a wrong token.
      const token = await phone.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')).token);
      const again = await request.post('/honk', { data: { name, token } });
      expect(again.status(), 'a second honk within 10 s').toBe(429);
      expect(Number(again.headers()['retry-after']), 'Retry-After').toBeGreaterThan(0);
      const wrong = await request.post('/honk', { data: { name, token: '0'.repeat(32) } });
      expect(wrong.status(), 'a wrong token').toBe(403);
      const s = await (await request.get('/state')).json();
      const mine = s.vehicles.find(v => v.name === name);
      expect(mine.honk, 'the count on /state').toBe(1);
      // The sound named is the taxi's own: one of the eleven, on the phone and on the big screen.
      expect(['car', 'train', 'oldschool', 'truck', 'ship', 'musical', 'scooter', 'bus', 'clown', 'police', 'bike'], 'a horn from the eleven').toContain(mine.horn);
      expect(await phone.evaluate(() => window.RushHorn.last), 'the phone played the taxi\'s horn').toBe(mine.horn);
      expect(await screen.evaluate(() => window.RushHorn.last), 'the big screen played the taxi\'s horn').toBe(mine.horn);
      await expect(phone.locator('#honk .horn')).toHaveText(`Your horn: ${await phone.evaluate(h => window.RushHorn.name(h), mine.horn)}.`);
    } finally {
      await phoneCtx.close(); await screenCtx.close();
    }
  });
});

// ---- stood in: the referee is a function of the test ------------------------------------------

// The five horns that have a vehicle picture on the big screen; the other six show the car (index.html).
const HORNS = ['car', 'train', 'oldschool', 'truck', 'ship'];
const MINE_HORN = HORNS[7 % 5]; // oldschool, as room() deals it
const MINE = { id: 'v7', name: 'Brave Otter', token: '0123456789abcdef0123456789abcdef', code: JOIN_CODE };

// Four Cloud Run cars and 30 hosted taxis, one of them yours; honks[id] is a taxi's honk count.
function room(honks = {}) {
  const own = ['Radiant Hedgehog', 'Quiet Falcon', 'Amber Lynx', 'Swift Marten'].map((name, i) => ({
    id: `c${i}`, name, class: 'own', lat: 45.80 + 0.004 * i, lng: 15.95 + 0.01 * i, score: 900 - 150 * i, deliveries: 40 - 5 * i,
    timeouts: 2, asks: 300, latency_ms: 120 + 20 * i, carrying: i % 2 === 0, private: i === 0,
    cost: { per_min: 25, band: 'near', factor: 1, over: false, readable: true },
  }));
  const hosted = Array.from({ length: 30 }, (_, i) => {
    const id = i === 7 ? MINE.id : `h${i}`;
    return { id, name: i === 7 ? MINE.name : `Gentle Stoat ${i}`, class: 'hosted', lat: 45.79 + 0.0012 * i, lng: 15.94 + 0.0021 * ((i * 7) % 30),
      score: 4700 - 120 * i, deliveries: 150 - 3 * i, timeouts: 0, asks: 400, latency_ms: 3, carrying: i % 3 === 0, strategy: 'greedy', horn: HORNS[i % 5],
      ...(honks[id] ? { honk: honks[id] } : {}) };
  });
  return {
    landmarks: [{ id: 'a', name: 'Trg', lat: 45.79, lng: 15.94 }, { id: 'b', name: 'Most', lat: 45.83, lng: 16.01 }],
    vehicles: [...own, ...hosted], passengers: [{ id: 'p1', from: 'a', to: 'b', fare: 10, expires_in_s: 30 }],
    speedup: 1, routes: 'google', traffic: 1.1, private_factor: 1.5,
  };
}

// The big screen on a stood-in /state the test changes through the returned object.
async function screenOn(page) {
  const now = { honks: {} };
  await fakeMap(page);
  await page.route('**/state', r => r.fulfill({ json: room(now.honks) }));
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto(SCREEN);
  await expect(page.locator('#board tr').first()).toBeVisible();
  await expect(page.locator(`.fake-marker[data-title="${MINE.name}"]`)).toBeAttached();
  return now;
}

// A phone page with your taxi kept, as /join keeps it, and /honk answering as the test says.
async function phoneOn(page, honk = () => ({ status: 200, json: { honk: 1 } })) {
  const posts = [];
  await page.addInitScript(t => localStorage.setItem('rush.taxi', JSON.stringify(t)), MINE);
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: '' } }));
  await page.route('https://maps.googleapis.com/**', r => r.abort());
  await page.route('**/state', r => r.fulfill({ json: room() }));
  await page.route('**/here', r => r.fulfill({ status: 204 }));
  await page.route('**/honk', r => { posts.push(r.request().postDataJSON()); const a = honk(); return r.fulfill(a); });
  await page.setViewportSize({ width: 390, height: 844 });
  return posts;
}

test.describe('the honk: the big screen', () => {
  test('a reload honks nothing: the counts of the first read are taken as heard', async ({ page }) => {
    await fakeMap(page);
    await page.route('**/state', r => r.fulfill({ json: room({ [MINE.id]: 4, h1: 2 }) }));
    await page.goto(SCREEN);
    await expect(page.locator('#board tr').first()).toBeVisible();
    await page.waitForTimeout(1500);
    await expect(page.locator('#honk')).toBeHidden();
  });

  test('a burst of honks is one line, never a wall', async ({ page }) => {
    const now = await screenOn(page);
    now.honks = { [MINE.id]: 1 };
    await expect(page.locator('#honk')).toHaveText(`📯 ${MINE.name} honks!`);
    // Five more while that banner shows: the next banner names them in one line.
    now.honks = { [MINE.id]: 1, h1: 1, h2: 1, h3: 1, h4: 1, h5: 1 };
    await expect(page.locator('#honk')).toHaveText('📯 Gentle Stoat 1, Gentle Stoat 2 and 3 more honk!', { timeout: 6000 });
    await expect(page.locator('#honk')).toHaveCount(1);
    await expect(page.locator('#honk')).toBeHidden({ timeout: 6000 });
  });

  test('Sound on is off at load; ticking it plays the horn once, and then each banner plays it', async ({ page }) => {
    const now = await screenOn(page);
    const sound = page.getByRole('checkbox', { name: 'Sound on' });
    await expect(sound).not.toBeChecked();
    now.honks = { [MINE.id]: 1 };
    await expect(page.locator('#honk')).toHaveText(`📯 ${MINE.name} honks!`);
    expect(await page.evaluate(() => window.RushHorn.played), 'no sound while it is off').toBe(0);
    await expect(page.locator('#honk')).toBeHidden({ timeout: 6000 });
    await sound.check();
    expect(await page.evaluate(() => window.RushHorn.played), 'the click plays the horn once').toBe(1);
    now.honks = { [MINE.id]: 2 };
    await expect(page.locator('#honk')).toHaveText(`📯 ${MINE.name} honks!`);
    await expect.poll(() => page.evaluate(() => window.RushHorn.played)).toBe(2);
    expect(await page.evaluate(() => window.RushHorn.last), 'the taxi\'s own horn').toBe(MINE_HORN);
  });

  test('picture: 1920 x 1080 during a honk, with Sound on', async ({ page }) => {
    const now = await screenOn(page);
    await page.getByRole('checkbox', { name: 'Sound on' }).check();
    await page.evaluate(() => document.fonts.ready);
    now.honks = { [MINE.id]: 1 };
    await expect(page.locator('#honk')).toHaveText(`📯 ${MINE.name} honks!`);
    await expect.poll(() => shapeOf(page, MINE.name)).toBe(MINE_HORN);
    await page.screenshot({ path: shot('big-screen_projector') });
  });

  // One picture for each of the five with a vehicle: Gentle Stoat i has HORNS[i % 5] in room().
  for (const [i, horn] of HORNS.entries()) {
    test(`picture: 1920 x 1080, the ${horn} on the map during a honk`, async ({ page }) => {
      const now = await screenOn(page);
      await page.evaluate(() => document.fonts.ready);
      const name = `Gentle Stoat ${i}`;
      now.honks = { [`h${i}`]: 1 };
      await expect(page.locator('#honk')).toHaveText(`📯 ${name} honks!`);
      await expect.poll(() => shapeOf(page, name)).toBe(horn);
      await page.screenshot({ path: shot(`vehicle-${horn}_projector`) });
      await expect.poll(() => shapeOf(page, name), { timeout: 6000 }).toBe('circle');
    });
  }
});

test.describe('the honk: the phone', () => {
  for (const where of ['/join', '/watch']) {
    test(`${where}: Honk plays the horn, posts the name and the token, and waits 10 s`, async ({ page }) => {
      const posts = await phoneOn(page);
      await page.goto(where);
      const button = page.locator('#honk-btn');
      await expect(button).toHaveText('📯 Honk');
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: shot(`${where.slice(1)}_phone`), fullPage: true });
      await button.click();
      await expect(page.locator('#honk .msg')).toHaveText('Honked. The big screen shows it.');
      expect(posts, 'one POST /honk with the name and the token only').toEqual([{ name: MINE.name, token: MINE.token }]);
      expect(await page.evaluate(() => window.RushHorn.played), 'the horn').toBe(1);
      expect(await page.evaluate(() => window.RushHorn.last), 'the taxi\'s own horn').toBe(MINE_HORN);
      await expect(page.locator('#honk .horn')).toHaveText('Your horn: Old-school ah-oo-ga.');
      await expect(button).toBeDisabled();
      await expect(button).toHaveText(/^📯 Honk again in (10|9) s$/);
    });
  }

  test('/watch: a 429 says when to try again; a 403 says the token is not known', async ({ page }) => {
    let answer = { status: 429, headers: { 'Retry-After': '6' }, body: 'one honk per 10s' };
    await phoneOn(page, () => answer);
    await page.goto('/watch');
    await page.locator('#honk-btn').click();
    await expect(page.locator('#honk .msg')).toHaveText('One honk per 10 seconds. Try again in 6 s.');
    await expect(page.locator('#honk-btn')).toBeDisabled();
    await expect(page.locator('#honk-btn')).toBeEnabled({ timeout: 8000 });
    answer = { status: 403, body: 'no taxi has that token' };
    await page.locator('#honk-btn').click();
    await expect(page.locator('#honk .msg')).toHaveText('The game does not know this taxi any more. Dismiss it and get a new one.');
    await expect(page.locator('#honk-btn')).toBeEnabled();
  });

  test('a Cloud Run car has no Honk button', async ({ page }) => {
    await phoneOn(page);
    await page.route('**/state', r => { const s = room(); s.vehicles.find(v => v.id === MINE.id).class = 'own'; return r.fulfill({ json: s }); });
    for (const where of ['/join', '/watch']) {
      await page.goto(where);
      await expect(page.locator(where === '/join' ? '#status' : '#you-figs')).toBeVisible();
      await expect(page.locator('#honk')).toBeHidden();
    }
  });
});

// The follow-up ("Follow-up PR"): Honk in reach on a phone, and a phone
// with a hosted taxi is not told of the lock and the ceiling, which are a Cloud Run car's.
test.describe('the honk: in reach on the phone', () => {
  for (const where of ['/join', '/watch']) {
    test(`${where}: Honk and its horn line sit above "How your taxi drives"`, async ({ page }) => {
      await phoneOn(page);
      await page.goto(where);
      await expect(page.locator('#honk-btn')).toBeVisible();
      await expect(page.locator('#drive legend')).toBeVisible();
      const y = async sel => (await page.locator(sel).boundingBox()).y;
      expect(await y('#honk .horn'), 'the horn line above the picker').toBeLessThan(await y('#drive legend'));
      expect(await y('#honk-btn'), 'the button above the picker').toBeLessThan(await y('#drive legend'));
    });
  }

  test('/watch: the lock and ceiling lines are gone for a hosted taxi, and there for a Cloud Run car', async ({ page }) => {
    await phoneOn(page);
    await page.goto('/watch');
    await expect(page.locator('#you-figs')).toBeVisible();
    await expect(page.locator('#foot-notes')).toBeHidden();
    await expect(page.locator('#foot-cost')).toBeHidden();
    const shown = await page.locator('#foot').evaluate(e => e.innerText);
    expect(shown, 'the footer as shown').not.toContain('Proven private');
    expect(shown, 'the footer as shown').not.toContain('Over the ceiling');
    await page.screenshot({ path: shot('watch-hosted_phone'), fullPage: true });

    await page.route('**/state', r => { const s = room(); s.vehicles.find(v => v.id === MINE.id).class = 'own'; return r.fulfill({ json: s }); });
    await page.goto('/watch');
    await expect(page.locator('#foot-notes')).toBeVisible();
    await expect(page.locator('#foot-notes')).toContainText('Proven private');
    await expect(page.locator('#foot-cost')).toContainText('Over the ceiling');
  });
});

// The recorded horns: each of the eleven is a file in web/horns/ and also a preset made in the browser.
// A page fetches the files at load and decodes them on its first click; a honk with no decoded file
// plays the preset, so it is never silent. RushHorn.via says which one the last honk was.
test.describe('the honk: recorded horns', () => {
  const KEYS = ['car', 'train', 'oldschool', 'truck', 'ship', 'musical', 'scooter', 'bus', 'clown', 'police', 'bike'];

  test('every horn has a recorded file, served small, and a preset', async ({ page, request }) => {
    await phoneOn(page);
    await page.goto('/watch');
    await page.waitForFunction(() => window.RushHorn); // /watch fetches horn.js after the card
    expect(await page.evaluate(() => window.RushHorn.kinds), 'the horns the page knows').toEqual(KEYS);
    for (const k of KEYS) {
      const r = await request.get(`/horns/${k}.m4a`);
      expect(r.status(), `/horns/${k}.m4a`).toBe(200);
      const n = (await r.body()).length;
      expect(n, `${k}.m4a bytes`).toBeGreaterThan(2000);
      expect(n, `${k}.m4a bytes`).toBeLessThan(25 * 1024);
    }
  });

  test('a honk plays a sound for every horn: the file once decoded, the preset until then', async ({ page }) => {
    await phoneOn(page);
    const asked = [];
    page.on('request', r => { if (r.url().includes('/horns/')) asked.push(r.url()); });
    await page.goto('/watch');
    await page.waitForTimeout(500);
    expect(asked, 'the page fetches no horn before a honk').toEqual([]);
    const played = await page.evaluate(() => window.RushHorn.played);
    for (const k of KEYS) {
      const r = await page.evaluate(kind => ({ ok: window.RushHorn.play(kind), last: window.RushHorn.last }), k);
      expect(r.ok, `${k} plays`).toBe(true);
      expect(r.last, 'last').toBe(k);
      // The first honk waits up to 0.7 s for its file, so say which it was only once it has sounded.
      await expect.poll(() => page.evaluate(() => window.RushHorn.via), { timeout: 3000, message: `${k} sounded` }).toMatch(/^(file|preset)$/);
    }
    expect(await page.evaluate(() => window.RushHorn.played), 'played counts each').toBe(played + KEYS.length);
    // Playwright's Chromium may lack AAC; where it decodes, the file is what plays.
    const decodes = await page.evaluate(async () => {
      const b = await (await fetch('/horns/car.m4a')).arrayBuffer();
      try { await new AudioContext().decodeAudioData(b); return true; } catch { return false; }
    });
    if (decodes) {
      expect(await page.evaluate(() => { window.RushHorn.play('musical'); return window.RushHorn.via; }), 'a later honk plays the file').toBe('file');
    } else {
      console.log('this Chromium cannot decode AAC: the presets played');
    }
  });
});
