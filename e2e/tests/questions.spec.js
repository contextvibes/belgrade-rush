// Questions from the room and the host console: a taxi holder asks on
// /join; the question shows first, and only, in the host's inbox on /watch with the host key; Add to
// screen moves it to the big screen's queue, Dismiss drops it, and either takes it off the phone
// The big screen shows the first added large and the next small beneath it; Done in the
// phone's "On screen" part moves the queue on. With the host key the phone is a console: no map, no
// taxi line, the live line and the lunch on top. The referee's side (the token, the minute, the
// length, the totals, the queue, every refusal without the host key) is held by
// cmd/referee/questions_test.go; this is the round trip on the local referee, with the tests' own
// host key (playwright.config.js), and the console on a phone.
const { test, expect, devices } = require('@playwright/test');
const path = require('path');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const HOST_KEY = process.env.HOST_KEY || 'e2e-host-key';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}#main`; // the main screen, past the intro
const TAG = process.env.SHOT_TAG || 'after';
const shot = name => `screenshots/local/questions-${name}_${TAG}.png`;
const PHONE = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };
// Optional pictures: the host phone as a Pixel 7, the big screen with
// a queue of 3. REPORT_DIR, when set, takes a copy outside the repo; the repo keeps no picture.
const REPORT = process.env.REPORT_DIR;
const toReport = async (page, name, opts = {}) => { if (REPORT) await page.screenshot({ path: path.join(REPORT, name), ...opts }); };

// Counts what the phone loads that only the game view needs: the maps config, the Maps script.
async function countMaps(page) {
  const n = { config: 0, script: 0 };
  await page.route('**/config', r => { n.config++; return r.fulfill({ json: { mapsKey: 'stand-in' } }); });
  await page.route('https://maps.googleapis.com/**', r => { n.script++; return r.fulfill({ contentType: 'text/javascript', body: '' }); });
  return n;
}

// A question that would run code if any page set it as markup.
const EVIL = '<img src=x onerror="window.__pwned=1"><script>window.__pwned=2</script> & <b>bold</b>?';

// Joins a taxi on a phone page and gives back its name.
async function join(page) {
  await page.goto(`/join?code=${JOIN_CODE}`);
  await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
  const name = (await page.locator('#name').textContent()).trim();
  await page.getByRole('button', { name: 'Get my taxi' }).click();
  await expect(page.locator('#taxi')).toBeVisible();
  return name;
}

// Watches a page for markup that ran: a dialog, or the flag the EVIL text sets.
function guard(page) {
  const seen = { dialogs: 0 };
  page.on('dialog', d => { seen.dialogs++; d.dismiss(); });
  return { seen, pwned: () => page.evaluate(() => window.__pwned) };
}

test.describe('questions on the real referee', () => {
  test.skip(!LOCAL, 'creates a taxi and asks: local only');

  // Ask a question sits next to Honk on the phone's taxi page.
  test('/watch: Ask a question sits beside Honk, the same size, and a question asked there reaches the host inbox', async ({ browser }) => {
    const askCtx = await browser.newContext(PHONE);
    const hostCtx = await browser.newContext(PHONE);
    try {
      const page = await askCtx.newPage();
      const name = await join(page);
      await page.goto('/watch');
      const honk = page.locator('#honk-btn'), open = page.locator('#ask-open');
      await expect(open).toBeVisible();
      const [h, a] = [await honk.boundingBox(), await open.boundingBox()];
      expect(a.height, 'touch target >= 48 px').toBeGreaterThanOrEqual(48);
      expect(a.width, 'touch target >= 48 px').toBeGreaterThanOrEqual(48);
      expect(Math.abs(a.height - h.height), 'the same height as Honk').toBeLessThan(1);
      expect(Math.abs(a.width - h.width), 'the same width as Honk').toBeLessThan(1);
      expect(Math.abs(a.y - h.y), 'on the same row as Honk').toBeLessThan(1);
      await expect(page.locator('#ask-panel')).toBeHidden();
      await toReport(page, 'pixel7-watch-honk-and-ask.png', { fullPage: true });
      await open.click();
      const box = page.locator('#ask-panel #ask');
      await expect(box).toBeVisible();
      await box.getByLabel('Ask the host a question').fill('Is lunch at one?');
      const posted = page.waitForResponse(r => r.url().endsWith('/ask'));
      await box.getByRole('button', { name: 'Send my question' }).click();
      expect((await posted).status(), 'POST /ask from /watch').toBe(200);
      await expect(page.locator('#ask-done')).toBeVisible();
      await expect(page.locator('#ask-panel'), 'back to the taxi').toBeHidden();
      await expect(honk).toBeVisible();

      const host = await hostCtx.newPage();
      await host.goto(`/watch#host=${encodeURIComponent(HOST_KEY)}`);
      const item = host.locator('#questions-host .q-list .q-item').filter({ has: host.locator('.q-taxi', { hasText: name }) });
      await expect(item.locator('.q-text')).toHaveText('Is lunch at one?');
    } finally { await askCtx.close(); await hostCtx.close(); }
  });

  // The hosted taxi's own pages say nothing of a phone (the laptop gate's phone way, and the guide, do).
  test('a laptop at the hosted taxi pages reads no "phone" or "pocket"', async ({ browser }) => {
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    try {
      const page = await ctx.newPage();
      await page.goto(`/join?code=${JOIN_CODE}`);
      await page.locator('#way-hosted').click(); // a laptop chooses its way first
      await page.getByRole('button', { name: 'Get my taxi' }).click();
      await expect(page.locator('#taxi')).toBeVisible();
      const texts = [];
      const read = () => page.evaluate(() => document.body.innerText + ' ' +
        [...document.querySelectorAll('[aria-label],[title],[placeholder]')].map(e => `${e.ariaLabel || ''} ${e.title || ''} ${e.placeholder || ''}`).join(' '));
      texts.push(['/join taxi', await read()]);
      for (const p of ['/watch', '/join/dash.html']) {
        await page.goto(p); await expect(page.locator('#ask-open, #board tr, #board')).not.toHaveCount(0);
        await page.waitForTimeout(1500);
        texts.push([p, await read()]);
      }
      await page.evaluate(() => { const o = document.getElementById('ask-open'); if (o) o.click(); });
      await page.goto('/watch'); await page.waitForTimeout(1500);
      texts.push(['/watch', await read()]);
      for (const [where, t] of texts) expect(t, where).not.toMatch(/phone|pocket/i);
      await page.goto('/watch'); await page.waitForTimeout(1500);
      await toReport(page, 'laptop-1440-watch.png', { fullPage: true });
    } finally { await ctx.close(); }
  });

  test('a question goes to the host first, to the big screen only when the host adds it, and off it on Done', async ({ browser }) => {
    const askCtx = await browser.newContext(PHONE);
    const hostCtx = await browser.newContext(PHONE);
    const screenCtx = await browser.newContext({ viewport: { width: 1920, height: 1080 } });
    try {
      const phone = await askCtx.newPage();
      const name = await join(phone);
      const box = phone.locator('#ask');
      await expect(box).toBeVisible();
      await box.getByLabel('Ask the host a question').fill(EVIL);
      const posted = phone.waitForResponse(r => r.url().endsWith('/ask'));
      await box.getByRole('button', { name: 'Send my question' }).click();
      expect((await posted).status(), 'POST /ask from /join').toBe(200);
      await expect(box.locator('.msg')).toHaveText('Sent. The host reads it first.');

      // The big screen shows nothing until the host picks.
      const screen = await screenCtx.newPage();
      const sg = guard(screen);
      await screen.goto(SCREEN);
      await screen.waitForResponse(r => r.url().endsWith('/question'));
      await expect(screen.locator('#question')).toBeHidden();

      // The host's console, on a phone, with the host key in the fragment.
      const host = await hostCtx.newPage();
      const hg = guard(host);
      const maps = await countMaps(host);
      await host.goto(`/watch#host=${encodeURIComponent(HOST_KEY)}`);
      expect(host.url(), 'the key is taken out of the address').not.toContain(HOST_KEY);
      const inbox = host.locator('#questions-host');
      await expect(inbox).toBeVisible();
      const item = inbox.locator('.q-list .q-item').filter({ has: host.locator('.q-taxi', { hasText: name }) });
      await expect(item.locator('.q-taxi')).toHaveText(name);
      await expect(item.locator('.q-text')).toHaveText(EVIL);
      expect(await item.locator('img, script, b b').count(), 'the inbox holds no markup from the question').toBe(0);

      // Add to screen: off the phone's inbox, into "On screen" with Remove, and onto the big screen.
      await item.getByRole('button', { name: /^Add .* to the big screen$/ }).tap();
      await expect(item).toHaveCount(0);
      const on = inbox.locator('.q-on');
      await expect(on.locator('.q-on-label')).toHaveText(/^On screen$/i);
      await expect(on.locator('.q-on-now .q-text')).toHaveText(EVIL);
      const banner = screen.locator('#question');
      await expect(banner).toBeVisible({ timeout: 8000 });
      await expect(banner).toHaveText(`${name} asks: ${EVIL}`);
      expect(await banner.locator('img, script').count(), 'the big screen holds no markup from the question').toBe(0);
      await screen.screenshot({ path: shot('banner') });

      // Done takes it off the big screen, and "On screen" goes with the empty queue.
      await on.getByRole('button', { name: /^Remove/ }).tap();
      await expect(on).toBeHidden();
      await expect(banner).toBeHidden({ timeout: 8000 });
      expect(maps, 'the console loads no map').toEqual({ config: 0, script: 0 });

      expect(await sg.pwned(), 'nothing ran on the big screen').toBeUndefined();
      expect(await hg.pwned(), 'nothing ran on the host console').toBeUndefined();
      expect(sg.seen.dialogs + hg.seen.dialogs, 'no dialog opened').toBe(0);

      // One question a minute: the page says when to try again.
      await box.getByLabel('Ask the host a question').fill('And a second one?');
      await box.getByRole('button', { name: 'Send my question' }).click();
      await expect(box.locator('.msg')).toHaveText(/^One question a minute: try again in \d+ s\.$/);
    } finally {
      await askCtx.close(); await hostCtx.close(); await screenCtx.close();
    }
  });

  // The host's phone during the session: light, read at arm's length, the countdown to lunch on top, one hand.
  test('the host console on a phone: light, large, one question a card, add and dismiss, On screen above, lunch on top', async ({ browser, request }) => {
    const LONG = 'Why does the referee price a fare by the minute, and what happens to my score when my answer is slow, or when the region I picked is far from the referee, or the model I picked thinks too long?'.padEnd(200, '?').slice(0, 200);
    const texts = ['Can my taxi see the other taxis?', LONG, 'Is the map live?'];
    const ids = [];
    for (const text of texts) { // three taxis ask, through the referee as /join does
      const name = (await (await request.get('/name')).text()).trim();
      const t = await (await request.post('/register', { data: { name, code: JOIN_CODE } })).json();
      const r = await request.post('/ask', { data: { name: t.name, token: t.token, text } });
      expect(r.status(), `ask "${text.slice(0, 20)}"`).toBe(200);
      ids.push((await r.json()).id);
    }
    expect(LONG.length, 'the longest a question can be').toBe(200);
    const ctx = await browser.newContext({ ...PHONE, colorScheme: 'dark' }); // a phone in dark mode
    try {
      const host = await ctx.newPage();
      const maps = await countMaps(host);
      // Lunch still to come, whatever day the run is on: the local referee's lunch is on a fixed day
      // long past (playwright.config.js), where the label reads "Lunch!" and has no figure to size.
      // The countdown itself, both sides of lunch, is lunch.spec.js's.
      await host.route('**/clock', r => r.request().method() === 'GET'
        ? r.fulfill({ json: { lunch: '2026-12-12T11:45:00Z', left: 1500 } }) : r.continue());
      await host.goto(`/watch#host=${encodeURIComponent(HOST_KEY)}`);
      const view = host.locator('#host-view');
      const items = host.locator('#questions-host .q-list .q-item');
      await expect(items.filter({ hasText: 'Is the map live?' })).toBeVisible();

      // Light, from the tokens' light values, on a dark-mode phone; the contrast of the question text.
      const colours = await host.locator('#questions-host .q-list .q-text').first().evaluate(e => {
        const rgb = c => c.match(/\d+(\.\d+)?/g).slice(0, 3).map(Number);
        const lum = c => { const [r, g, b] = rgb(c).map(v => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
        const item = e.closest('.q-item');
        const fg = getComputedStyle(e).color, bg = getComputedStyle(item).backgroundColor;
        const [a, b] = [lum(fg), lum(bg)].sort((x, y) => y - x);
        const taxi = item.querySelector('.q-taxi');
        return { fg, bg, ratio: (a + 0.05) / (b + 0.05), page: getComputedStyle(document.getElementById('host-view')).backgroundColor,
          bar: getComputedStyle(document.getElementById('clock-host')).backgroundColor, scheme: getComputedStyle(document.getElementById('host-view')).colorScheme,
          text: parseFloat(getComputedStyle(e).fontSize), taxi: parseFloat(getComputedStyle(taxi).fontSize),
          lh: parseFloat(getComputedStyle(e).lineHeight) / parseFloat(getComputedStyle(e).fontSize),
          taxiAbove: taxi.getBoundingClientRect().bottom <= e.getBoundingClientRect().top + 1,
          shadows: [...document.querySelectorAll('#host-view, #host-view *')].filter(n => { const c = getComputedStyle(n); return c.boxShadow !== 'none' || c.backgroundImage !== 'none'; }).length };
      });
      console.log(`host view: question ${colours.fg} on ${colours.bg}, contrast ${colours.ratio.toFixed(1)}:1; text ${colours.text} px, line height ${colours.lh.toFixed(2)}; taxi ${colours.taxi} px; page ${colours.page}, bar ${colours.bar}, scheme ${colours.scheme}`);
      expect(colours.scheme, 'the host block is light whatever the device').toBe('light');
      expect(colours.bg, 'a card is white').toBe('rgb(255, 255, 255)');
      expect(colours.bar, 'the bar is white').toBe('rgb(255, 255, 255)');
      expect(colours.ratio, 'high contrast: at least 7:1 (WCAG AAA)').toBeGreaterThanOrEqual(7);
      expect(colours.text, 'the question is at least 20 px').toBeGreaterThanOrEqual(20);
      expect(colours.lh, 'a generous line height').toBeGreaterThanOrEqual(1.5);
      expect(colours.taxi, 'the taxi name is smaller').toBeLessThan(colours.text);
      expect(colours.taxiAbove, 'the taxi name sits above the question').toBe(true);
      expect(colours.shadows, 'no shadows or gradients in the host block').toBe(0);

      // Host mode: no game view. No header, no map, no "Looking for your taxi", no board; no map loaded.
      for (const sel of ['header.top', 'main', '#map', '#you-name', '#board', '#find', '#join']) {
        await expect(host.locator(sel), `${sel} is not on the host's phone`).toBeHidden();
      }
      for (const t of ['Looking for your taxi', 'No taxi on this device']) await expect(host.getByText(t), `"${t}" is not on the host's phone`).toBeHidden();
      // (0) The live line: taxis on the streets, and the rush if there is one.
      const live = host.locator('#host-live');
      await expect(live).toHaveText(/^\d+ taxis?( · rush at .+)?$/);

      // One question a card, each 56 px or more, one column, newest first, each with its two buttons.
      const list = await host.locator('#questions-host .q-list').boundingBox();
      const n = await items.count();
      for (let i = 0; i < n; i++) {
        const b = await items.nth(i).boundingBox();
        expect(b.height, `card ${i + 1} is at least 56 px tall`).toBeGreaterThanOrEqual(56);
        expect(Math.round(b.width), `card ${i + 1} takes the list's width: one column`).toBe(Math.round(list.width));
        for (const name of [/^Add .* to the big screen$/, /^Dismiss /]) {
          const btn = items.nth(i).getByRole('button', { name });
          expect((await btn.boundingBox()).height, `card ${i + 1}: ${name} is a tap target of 48 px or more`).toBeGreaterThanOrEqual(48);
        }
      }
      const order = await items.evaluateAll(bs => bs.map(b => +b.dataset.id));
      expect(order.slice(0, 3), 'newest first').toEqual([...ids].reverse());
      await expect(host.locator('.q-count')).toHaveText(`${n} waiting`);
      const long = items.filter({ hasText: LONG.slice(0, 40) });
      expect((await long.boundingBox()).height, 'the 200-character question wraps').toBeGreaterThan(120);
      expect(await host.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'no sideways scroll').toBe(true);

      // Add the long one: off the inbox, into "On screen" under it, with Remove; one fewer waiting.
      await long.getByRole('button', { name: /^Add / }).tap();
      await expect(long).toHaveCount(0);
      const on = host.locator('#questions-host .q-on');
      await expect(on.locator('.q-on-now .q-text')).toHaveText(LONG);
      await expect(host.locator('.q-count')).toHaveText(`${n - 1} waiting`);
      const [pin, first] = [await on.boundingBox(), await items.first().boundingBox()];
      expect(pin.y, 'On screen sits under the inbox, so a long queue never buries it').toBeGreaterThan(first.y);
      const done = on.getByRole('button', { name: /^Remove/ });
      expect((await done.boundingBox()).height, 'Remove is a tap target of 48 px or more').toBeGreaterThanOrEqual(48);

      // Dismiss one: off the inbox, and not on the big screen's queue either: gone.
      const map = items.filter({ hasText: 'Is the map live?' });
      await map.getByRole('button', { name: /^Dismiss / }).tap();
      await expect(map).toHaveCount(0);
      await expect(host.locator('.q-count')).toHaveText(`${n - 2} waiting`);
      await expect(on.locator('li')).toHaveCount(1);
      const after = await (await request.get('/questions', { headers: { 'X-Host-Key': HOST_KEY } })).json();
      expect(after.questions.map(q => q.id), 'the dismissed one is gone from the inbox').not.toContain(ids[2]);
      expect(after.queue.map(q => q.id), 'the queue holds only the added one').toEqual([ids[1]]);

      // (1) The countdown to lunch: large, on top, and still there when the list is scrolled.
      const lunch = host.locator('#clock-host .host-lunch');
      await expect(lunch).toHaveText(/^2[45] min to lunch$/);
      const big = await lunch.locator('.lunch-n').evaluate(e => parseFloat(getComputedStyle(e).fontSize));
      expect(big, 'the time left is large').toBeGreaterThanOrEqual(48);
      const [lv, lb] = [await live.boundingBox(), await lunch.boundingBox()];
      expect(lv.y, 'the live line sits above the lunch').toBeLessThan(lb.y);
      await host.screenshot({ path: shot('host-view-light') });
      await host.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
      const bar = await host.locator('#clock-host').boundingBox();
      if (await host.evaluate(() => window.scrollY) > 0) expect(Math.round(bar.y), 'the lunch bar stays at the top while the list scrolls').toBe(0);
      await expect(lunch).toBeInViewport();
      // (3) Keep screen on, at the foot, under the questions.
      const wake = host.locator('#host-wake, #host-wake-note').locator('visible=true');
      expect((await wake.boundingBox()).y, 'Keep screen on sits under the questions').toBeGreaterThan((await host.locator('#questions-host').boundingBox()).y);

      // The lunch control only after a deliberate tap; then five minutes each way, tap targets of 48 px.
      const moves = host.locator('#lunch-moves');
      await expect(moves).toBeHidden();
      await host.getByRole('button', { name: 'Change lunch' }).tap();
      await expect(moves).toBeVisible();
      for (const name of ['−5 min', '+5 min', 'Back to the set time']) {
        const b = moves.getByRole('button', { name });
        expect((await b.boundingBox()).height, `${name}: a tap target`).toBeGreaterThanOrEqual(48);
      }
      await host.locator('#clock-host').getByRole('button', { name: 'Close', exact: true }).tap(); // not Done: the queue's button was Done
      await expect(moves).toBeHidden();

      await done.tap();
      await expect(on).toBeHidden();
      expect(maps, 'the console loads no map').toEqual({ config: 0, script: 0 });
    } finally {
      await ctx.close();
    }
  });

  // The report's pictures: the console as a Pixel 7 with an inbox and a queue of 3, and the big
  // screen with that queue (stubbed reads, so the pictures are the same on every run).
  const QUEUE = [
    { id: 4, taxi: 'Eager Mantis', text: 'Why does a fare pay less when my answer is slow? Is it the model or the region?' },
    { id: 2, taxi: 'Fuzzy Wren', text: 'Can my taxi see the other taxis?' },
    { id: 5, taxi: 'Calm Heron', text: 'Does a hosted taxi cost me anything?' }];
  const INBOX = [
    { id: 7, taxi: 'Quick Ocelot', text: 'Is the map live, or does it lag behind the referee?' },
    { id: 6, taxi: 'Brave Otter', text: 'Which region is closest to Belgrade?' }];

  test('a picture of the host console on a Pixel 7: the live line, lunch, a queue of 3, two waiting', async ({ browser }) => {
    const { defaultBrowserType, ...pixel } = devices['Pixel 7'];
    const ctx = await browser.newContext(pixel);
    try {
      const host = await ctx.newPage();
      await host.addInitScript(() => Object.defineProperty(Navigator.prototype, 'wakeLock', { configurable: true,
        get: () => ({ request: async () => Object.assign(new EventTarget(), { release: async () => {} }) }) }));
      await host.route('**/clock', r => r.fulfill({ json: { lunch: '2026-12-12T11:45:00Z', left: 1260 } }));
      await host.route('**/state', r => r.fulfill({ json: { vehicles: [...Array(142)].map((_, i) => ({ id: `v${i}`, name: `T${i}` }))
        .concat([{ id: 'p', name: 'Parked', parked: true }]), passengers: [], rush: { stop: 's', name: 'Slavija' } } }));
      await host.route('**/questions', r => r.fulfill({ json: { questions: INBOX, queue: QUEUE } }));
      await host.goto(`/watch#host=${encodeURIComponent(HOST_KEY)}`);
      await expect(host.locator('#host-live')).toHaveText('142 taxis · rush at Slavija');
      await expect(host.locator('.q-on li')).toHaveCount(3);
      await expect(host.locator('.q-on .q-done'), 'a Remove on every queued row').toHaveCount(3);
      await expect(host.locator('.q-on-now .q-taxi')).toHaveText('Eager Mantis');
      await expect(host.locator('.q-count')).toHaveText('2 waiting');
      await expect(host.locator('#clock-host .host-lunch')).toHaveText('21 min to lunch');
      await expect(host.getByRole('switch', { name: 'Keep screen on' })).toBeChecked();
      await host.evaluate(() => document.fonts.ready);
      await host.screenshot({ path: shot('host-console') });
      await toReport(host, 'host-phone-pixel7.png');
      await toReport(host, 'host-phone-pixel7-full.png', { fullPage: true });
    } finally {
      await ctx.close();
    }
  });

  test('the big screen shows the queue: the first large, "2 more" small beneath it, and Done moves it on', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    let queue = QUEUE.slice();
    await page.route('**/question', r => r.fulfill({ json: queue.length ? { ...queue[0], next: queue.slice(1) } : {} }));
    await page.goto(SCREEN);
    const q = page.locator('#question');
    await expect(q.locator('.q-first')).toHaveText('Eager Mantis asks: Why does a fare pay less when my answer is slow? Is it the model or the region?');
    await expect(q.locator('.q-more')).toHaveText('2 more');
    await expect(q.locator('.q-next li')).toHaveText(['Fuzzy Wren: Can my taxi see the other taxis?', 'Calm Heron: Does a hosted taxi cost me anything?']);
    const size = sel => q.locator(sel).first().evaluate(e => parseFloat(getComputedStyle(e).fontSize));
    expect(await size('.q-first'), 'the first is large').toBeGreaterThan(await size('.q-next li') * 1.5);
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: shot('big-screen-queue') });
    await toReport(page, 'big-screen-queue-of-3.png');

    queue = queue.slice(1); // Done on the first: the next moves up
    await expect(q.locator('.q-first')).toHaveText('Fuzzy Wren asks: Can my taxi see the other taxis?', { timeout: 8000 });
    await expect(q.locator('.q-more')).toHaveText('1 more');
    queue = queue.slice(1);
    await expect(q.locator('.q-more')).toHaveCount(0, { timeout: 8000 });
    await expect(q.locator('.q-first')).toHaveText('Calm Heron asks: Does a hosted taxi cost me anything?');
    queue = [];
    await expect(q).toBeHidden({ timeout: 8000 });
  });

  test('a participant\'s phone is unchanged: the game view, no console, no inbox, no live line', async ({ browser }) => {
    const ctx = await browser.newContext(PHONE);
    try {
      const page = await ctx.newPage();
      await page.addInitScript(() => sessionStorage.removeItem('rush-host-key'));
      const maps = await countMaps(page);
      await page.goto('/watch');
      await expect(page.locator('header.top')).toBeVisible();
      await expect(page.locator('main')).toBeVisible();
      await expect(page.locator('#you-name')).toHaveText(/^(Looking for your taxi|No taxi on this device)$/);
      await expect(page.locator('#board-head')).toBeVisible();
      await expect(page.locator('#map')).toBeVisible();
      await expect.poll(() => maps.config, 'the game view loads its map').toBeGreaterThan(0);
      for (const sel of ['#clock-host', '#questions-host', '#host-live', '#host-wake', '#host-wake-note']) {
        await expect(page.locator(sel), `${sel} is the host's only`).toBeHidden();
      }
      expect(await page.evaluate(() => window.rushHost), 'watch.js runs').toBeUndefined();
      expect(await page.evaluate(() => [...document.styleSheets].some(s => (s.href || '').endsWith('/watch/questions.css'))), 'no console stylesheet').toBe(false);
    } finally {
      await ctx.close();
    }
  });

  test('without the host key there is no inbox, and the referee refuses the inbox, add, dismiss and done', async ({ browser, request }) => {
    const ctx = await browser.newContext(PHONE);
    try {
      const page = await ctx.newPage();
      await page.goto('/watch');
      await expect(page.locator('#questions-host')).toBeHidden();
      const wrong = await ctx.newPage(); // a new page: a change of fragment alone does not reload
      await wrong.goto('/watch#host=wrong-key');
      await expect(wrong.locator('#questions-host .q-said')).toHaveText('wrong or missing host key');
      await expect(wrong.locator('#questions-host .q-list .q-item')).toHaveCount(0);
    } finally {
      await ctx.close();
    }
    for (const key of [undefined, 'wrong-key']) {
      const headers = key ? { 'X-Host-Key': key } : {};
      expect((await request.get('/questions', { headers })).status(), `GET /questions, key ${key}`).toBe(403);
      for (const what of ['add', 'dismiss', 'done']) {
        expect((await request.post(`/questions/${what}`, { headers, data: { id: 1 } })).status(), `${what}, key ${key}`).toBe(403);
      }
    }
    expect((await request.post('/ask', { data: { name: 'Nobody Here', token: 'x'.repeat(32), text: 'hi' } })).status(),
      'a question with no taxi behind it').toBe(403);
  });
});
