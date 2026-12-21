// The game flow at room size: simulated players join with the room's join code, play and
// score, read back from the referee's own /state and from the guide's "Is my car
// answering?" panel, as an attendee would.
//
// Locally (no BASE_URL) the players are brains this test serves on http://localhost, which
// the referee admits only because playwright.config.js starts it with -local-brains.
//
// Against a given BASE_URL (the live referee) no brain of ours is reachable, and a join
// leaves names in that game's saved state: the test reads /state and /config only, unless
// SMOKE_JOIN=1, which joins PLAYERS hosted taxis (no URL) and checks they are on /state.
const { test, expect } = require('@playwright/test');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

// 30 is the room size the game is sized for.
const PLAYERS = Number(process.env.PLAYERS || 30);
const PLAY_SECONDS = Number(process.env.PLAY_SECONDS || 90);
const JOIN_CODE = process.env.JOIN_CODE || '';
const LOCAL = !process.env.BASE_URL;

// The referee takes only names it offers (GET /name): n distinct ones.
async function offeredNames(request, n) {
  const names = new Set();
  while (names.size < n) {
    const r = await request.get('/name');
    expect(r.status(), 'GET /name').toBe(200);
    names.add(await r.text());
  }
  return [...names];
}

// Two of the strategies cmd/bots uses, so the room is not all one kind.
function decide(i, req) {
  const here = req.passengers.filter(p => p.from === req.you.at);
  if (here.length) {
    const best = here.reduce((a, b) => (b.fare > a.fare ? b : a));
    return { action: 'pickup', passenger: best.id };
  }
  let best = '', bestV = 0;
  for (const p of req.passengers) {
    const t = req.travel_s[p.from];
    if (t === undefined) continue;
    const v = i % 2 ? 1 / (t + 1) : p.fare / (t + 5) / (1 + (req.rivals_at[p.from] || 0)); // nearest | greedy
    if (v > bestV) { best = p.from; bestV = v; }
  }
  return best ? { action: 'goto', landmark: best } : { action: 'wait' };
}

function serveBrains() {
  const server = http.createServer((req, res) => {
    const m = req.method === 'POST' && req.url.match(/^\/p\/(\d+)\/move$/);
    if (!m) { res.writeHead(404).end(); return; }
    let body = '';
    req.on('data', c => { body += c; });
    req.on('end', () => {
      try {
        const out = JSON.stringify(decide(Number(m[1]), JSON.parse(body)));
        res.writeHead(200, { 'Content-Type': 'application/json' }).end(out);
      } catch (e) { res.writeHead(400).end(); }
    });
  });
  return new Promise(resolve => server.listen(0, '127.0.0.1', () => resolve(server)));
}

async function state(request) {
  const r = await request.get('/state');
  expect(r.status(), 'GET /state').toBe(200);
  return r.json();
}

test.describe('game flow', () => {
  test.skip(!LOCAL, 'a full game needs brains the referee can reach: local only');

  test(`${PLAYERS} players join, play and score`, async ({ page, request }) => {
    test.setTimeout((PLAY_SECONDS + 120) * 1000);
    const brains = await serveBrains();
    const port = brains.address().port;
    try {
      // Join: every player registers with the room's code, as the guide's step 4 does, under a
      // name the referee offered.
      const NAMES = await offeredNames(request, PLAYERS);
      const joins = await Promise.all(Array.from({ length: PLAYERS }, (_, i) =>
        request.post('/register', { data: { name: NAMES[i], url: `http://localhost:${port}/p/${i}`, code: JOIN_CODE } })));
      const refused = joins.filter(r => r.status() !== 200).length;
      expect(refused, `joins refused of ${PLAYERS}`).toBe(0);
      const tokens = await Promise.all(joins.map(r => r.json()));
      expect(tokens.every(t => /^[0-9a-f]{32}$/.test(t.token)), 'every join got a token').toBe(true);

      // A wrong code is refused: the join code is what keeps the room's game the room's.
      const wrong = await request.post('/register', { data: { name: NAMES[0], url: `http://localhost:${port}/p/0`, code: `${JOIN_CODE}-wrong` } });
      expect(wrong.status(), 'a wrong join code').toBe(403);

      // Play: the referee asks every player about once a second; they drive and deliver.
      await page.waitForTimeout(PLAY_SECONDS * 1000);
      const s = await state(request);
      const ours = s.vehicles.filter(v => NAMES.includes(v.name));
      const asks = ours.reduce((n, v) => n + v.asks, 0);
      const missed = ours.reduce((n, v) => n + v.timeouts, 0);
      const scored = ours.filter(v => v.score > 0);
      const numbers = {
        players: PLAYERS, on_state: ours.length, play_seconds: PLAY_SECONDS, speedup: s.speedup, routes: s.routes,
        scored: scored.length, deliveries: ours.reduce((n, v) => n + v.deliveries, 0),
        total_score: ours.reduce((n, v) => n + v.score, 0), asks, missed_turns: missed,
        missed_pct: asks ? +(100 * missed / asks).toFixed(2) : null,
        mean_latency_ms: +(ours.reduce((n, v) => n + v.latency_ms, 0) / (ours.length || 1)).toFixed(2),
        top: [...ours].sort((a, b) => b.score - a.score).slice(0, 3).map(v => `${v.name} ${v.score}`),
      };
      const out = test.info().outputPath('game-numbers.json');
      fs.writeFileSync(out, JSON.stringify(numbers, null, 2));
      console.log(`game numbers: ${JSON.stringify(numbers)}`);

      expect(ours.length, 'every player is on the board').toBe(PLAYERS);
      expect(ours.every(v => v.asks > 0), 'the referee asked every player').toBe(true);
      expect(ours.every(v => v.timeouts < v.asks), 'every player answered in time at least once').toBe(true);
      // Score: the whole room plays, not one lucky car. 90 s of play at x20 is half an
      // hour of game time; most players deliver in it, and the bar is nine in ten.
      expect(scored.length, `players who scored, of ${PLAYERS}`).toBeGreaterThanOrEqual(Math.ceil(0.9 * PLAYERS));

      // The attendee's view: the guide's panel finds the top player and shows its score.
      const top = [...ours].sort((a, b) => b.score - a.score)[0];
      await page.goto('/workshop/04-join.html');
      const rail = page.locator('#car');
      await rail.getByLabel('Your vehicle name').fill(top.name);
      await rail.getByRole('button', { name: 'Check' }).click();
      await expect(rail.locator('.verdict')).toHaveText('Answering in time');
      await expect(rail.locator('.game')).toHaveText(new RegExp(`Game live · ${s.vehicles.length} cars`));
      const shown = Number(await rail.locator('[data-n=score]').textContent());
      expect(shown, `${top.name}'s score on the guide`).toBeGreaterThan(0);
    } finally {
      await new Promise(r => brains.close(r));
    }
  });
});

test.describe('live smoke', () => {
  test.skip(LOCAL, 'runs only against a given BASE_URL');

  test('the referee answers /state and /config', async ({ request }) => {
    const s = await state(request);
    for (const k of ['landmarks', 'vehicles', 'passengers', 'speedup', 'routes']) expect(s, `/state has ${k}`).toHaveProperty(k);
    console.log(`live: ${s.vehicles.length} cars, ${s.passengers.length} waiting, routes ${s.routes}, x${s.speedup}`);
    const c = await (await request.get('/config')).json();
    expect(Object.keys(c), '/config holds mapsKey only').toEqual(['mapsKey']);
  });

  test('hosted players join (SMOKE_JOIN=1 only)', async ({ request }) => {
    test.skip(process.env.SMOKE_JOIN !== '1', 'a join on a deployed referee needs SMOKE_JOIN=1 and its own go');
    const n = Number(process.env.PLAYERS || 1);
    const names = await offeredNames(request, n);
    for (const name of names) {
      const r = await request.post('/register', { data: { name, code: JOIN_CODE } });
      expect(r.status(), `join ${name}`).toBe(200);
    }
    const s = await state(request);
    expect(names.every(n => s.vehicles.some(v => v.name === n)), 'every smoke player on /state').toBe(true);
  });
});
