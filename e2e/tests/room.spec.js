// The room at its size with both classes: 30 hosted taxis, joined with
// no URL and driven by the hosted service playwright.config.js starts, and 3 taxis with their own URL,
// brains this test serves on http://localhost. They play, then /state gives each class's asks and
// missed turns, and the big screen is read at 1920 x 1080. Local only.
const { test, expect } = require('@playwright/test');
const http = require('node:http');
const fs = require('node:fs');

const HOSTED = Number(process.env.ROOM_HOSTED || 30);
const OWN = Number(process.env.ROOM_OWN || 3);
const SECONDS = Number(process.env.ROOM_SECONDS || 90);
// ROOM_HONK=1: every hosted taxi's owner honks as often as the referee takes it, once every 10 s,
// all at once, for the whole play. The numbers then show what the
// honks cost the game: a run without it and a run with it, side by side.
const HONK = process.env.ROOM_HONK === '1';
const JOIN_CODE = process.env.JOIN_CODE || '';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}#main`; // the main screen, past the intro

async function offeredNames(request, n) {
  const names = new Set();
  while (names.size < n) {
    const r = await request.get('/name');
    expect(r.status(), 'GET /name').toBe(200);
    names.add(await r.text());
  }
  return [...names];
}

// A greedy brain, for the taxis with their own URL.
function serveBrains() {
  const server = http.createServer((req, res) => {
    if (req.method !== 'POST' || !/^\/o\/\d+\/move$/.test(req.url)) { res.writeHead(404).end(); return; }
    let body = '';
    req.on('data', c => { body += c; });
    req.on('end', () => {
      try {
        const q = JSON.parse(body);
        const here = q.passengers.filter(p => p.from === q.you.at);
        let out = { action: 'wait' };
        if (here.length) out = { action: 'pickup', passenger: here.reduce((a, b) => (b.fare > a.fare ? b : a)).id };
        else {
          let best = '', bestV = 0;
          for (const p of q.passengers) {
            const t = q.travel_s[p.from];
            if (t === undefined) continue;
            const v = p.fare / (t + 5) / (1 + (q.rivals_at[p.from] || 0));
            if (v > bestV) { best = p.from; bestV = v; }
          }
          if (best) out = { action: 'goto', landmark: best };
        }
        res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify(out));
      } catch (e) { res.writeHead(400).end(); }
    });
  });
  return new Promise(resolve => server.listen(0, '127.0.0.1', () => resolve(server)));
}

const tally = vs => {
  const asks = vs.reduce((n, v) => n + v.asks, 0), missed = vs.reduce((n, v) => n + v.timeouts, 0);
  return { taxis: vs.length, asked: vs.filter(v => v.asks > 0).length, scored: vs.filter(v => v.score > 0).length,
    asks, missed_turns: missed, missed_pct: asks ? +(100 * missed / asks).toFixed(2) : null,
    classes: [...new Set(vs.map(v => v.class))] };
};

test.describe('the room, both classes', () => {
  test.skip(!!process.env.BASE_URL, 'joins taxis: local only');

  test(`${HOSTED} hosted taxis and ${OWN} with their own URL play; the big screen at 1920 x 1080`, async ({ page, request }) => {
    test.setTimeout((SECONDS + 120) * 1000);
    const brains = await serveBrains();
    try {
      const names = await offeredNames(request, HOSTED + OWN);
      const hosted = names.slice(0, HOSTED), own = names.slice(HOSTED);
      const joins = await Promise.all([
        ...hosted.map(name => request.post('/register', { data: { name, code: JOIN_CODE } })),
        ...own.map((name, i) => request.post('/register', { data: { name, url: `http://localhost:${brains.address().port}/o/${i}`, code: JOIN_CODE } })),
      ]);
      expect(joins.filter(r => r.status() !== 200).length, 'joins refused').toBe(0);

      const honks = { sent: 0, taken: 0, refused: {} };
      let honking = null;
      if (HONK) {
        const owners = await Promise.all(joins.slice(0, HOSTED).map(r => r.json()));
        const round = async () => {
          const rs = await Promise.all(owners.map(t => request.post('/honk', { data: { name: t.name, token: t.token } })));
          for (const r of rs) {
            honks.sent++;
            if (r.status() === 200) honks.taken++; else honks.refused[r.status()] = (honks.refused[r.status()] || 0) + 1;
          }
        };
        await round();
        honking = setInterval(round, 10_500);
      }
      await page.waitForTimeout(SECONDS * 1000);
      if (honking) clearInterval(honking);
      const s = await (await request.get('/state')).json();
      const h = s.vehicles.filter(v => hosted.includes(v.name)), o = s.vehicles.filter(v => own.includes(v.name));
      const numbers = { play_seconds: SECONDS, speedup: s.speedup, hosted: tally(h), own: tally(o), ...(HONK ? { honks } : {}) };

      await page.setViewportSize({ width: 1920, height: 1080 });
      await page.route('**/clock', r => r.fulfill({ json: { length: 2700, left: 2000, running: true } })); // the host has started the clock
      await page.goto(SCREEN);
      await expect(page.locator('#board tr').first()).toBeVisible();
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(1200); // a few reads after the fonts
      const screen = await page.evaluate(() => {
        const box = id => document.getElementById(id).getBoundingClientRect();
        const side = document.getElementById('side');
        const names = sel => [...document.querySelectorAll(sel)].map(td => td.textContent.trim());
        return { cloud_run: document.getElementById('n-cars').textContent, hosted: document.getElementById('n-hosted').textContent,
          own_rows: names('#board tr td:nth-child(2)'), hosted_rows: names('#hosted-board tr td:nth-child(2)'),
          foot_bottom: box('foot').bottom, code_bottom: box('foot-code').bottom, over: side.scrollHeight - side.clientHeight };
      });
      numbers.big_screen = screen;
      fs.writeFileSync(test.info().outputPath('room-numbers.json'), JSON.stringify(numbers, null, 2));
      console.log(`room numbers: ${JSON.stringify(numbers)}`);
      await page.screenshot({ path: `screenshots/local/hosted-room_projector_${process.env.SHOT_TAG || 'after'}.png` });

      expect(h.length, 'every hosted taxi on /state').toBe(HOSTED);
      if (HONK) expect(honks.taken, 'every honk taken: one per taxi per 10 s').toBe(honks.sent);
      expect(o.length, 'every own taxi on /state').toBe(OWN);
      expect(numbers.hosted.classes, 'the hosted class').toEqual(['hosted']);
      expect(numbers.own.classes, 'the own class').toEqual(['own']);
      expect(numbers.hosted.asked, 'every hosted taxi asked').toBe(HOSTED);
      expect(numbers.own.asked, 'every own taxi asked').toBe(OWN);
      expect(h.every(v => v.timeouts < v.asks) && o.every(v => v.timeouts < v.asks), 'every taxi answered in time at least once').toBe(true);
      expect(numbers.hosted.scored, 'hosted taxis that scored').toBeGreaterThanOrEqual(Math.ceil(0.9 * HOSTED));
      expect(screen.over, 'nothing runs off the panel').toBeLessThanOrEqual(0);
      for (const k of ['foot_bottom', 'code_bottom']) expect(screen[k], `${k} on screen`).toBeLessThanOrEqual(1080);
      expect(screen.own_rows.some(n => hosted.some(x => n.endsWith(x))), 'no hosted taxi in the ranking').toBe(false);
      expect(screen.hosted_rows.length, 'the hosted list').toBeGreaterThanOrEqual(1);
      expect(screen.hosted_rows.every(n => s.vehicles.some(v => v.class === 'hosted' && n.endsWith(v.name))), 'only hosted taxis in the hosted list').toBe(true);
    } finally {
      await new Promise(r => brains.close(r));
    }
  });
});
