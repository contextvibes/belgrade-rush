// How many map loads a page makes, against a local referee, with the
// Maps script replaced by the e2e stand-in (e2e/tests/fakemaps.js): Google's script is never
// fetched and no key is used. A map load, as the Maps cap counts it, is a new google.maps.Map on a
// page (docs/hosting.md, Keys and costs); this counts both the script fetches and the Map constructions.
//
//   node cmd/loadcheck/maps.js http://127.0.0.1:18080 [seconds a page stays open, default 120]
//
// CODE: the referee's join code, which the big screen needs in its address (run.sh's: load).
// ONLY: run only the pages whose name starts with it, e.g. ONLY=big.
//
// Playwright comes from e2e/node_modules (e2e/run.sh installs it), or PW_MODULES=<node_modules>.
const path = require('path');
const pwDir = process.env.PW_MODULES || path.join(__dirname, '../../e2e/node_modules');
const { chromium } = require(path.join(pwDir, '@playwright/test'));
const { FAKE_MAPS } = require('../../e2e/tests/fakemaps.js');

const base = process.argv[2] || 'http://127.0.0.1:18080';
const open = Number(process.argv[3] || 120) * 1000;
if (!/^http:\/\/(127\.0\.0\.1|localhost)[:/]/.test(base)) throw new Error('a local referee only');

(async () => {
  const browser = await chromium.launch();
  const results = [];
  async function run(name, pathname, act, viewport = { width: 390, height: 844 }) {
    if (process.env.ONLY && !name.startsWith(process.env.ONLY)) return;
    const ctx = await browser.newContext({ viewport });
    const errors = [];
    let scripts = 0, maps = 0, states = 0;
    await ctx.exposeBinding('__countMap', () => { maps++; });
    await ctx.route('**/config', r => r.fulfill({ json: { mapsKey: 'stand-in' } }));
    await ctx.route('https://maps.googleapis.com/**', r => {
      scripts++;
      r.fulfill({ contentType: 'text/javascript',
        body: FAKE_MAPS.replace('constructor(el, o) {', 'constructor(el, o) { window.__countMap();') });
    });
    ctx.on('request', q => { if (q.url().endsWith('/state')) states++; });
    const page = await ctx.newPage();
    page.on('pageerror', e => errors.push(String(e.message).slice(0, 120)));
    await page.goto(base + pathname);
    await act(page);
    results.push({ page: name, path: pathname, open_s: open / 1000, script_fetches: scripts, map_loads: maps, state_reads: states, page_errors: errors.slice(0, 3) });
    await ctx.close();
  }
  // A phone put away and taken out: the page goes hidden and comes back, as on a locked screen.
  const hide = async (page, hidden) => page.evaluate(h => {
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => h });
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => (h ? 'hidden' : 'visible') });
    document.dispatchEvent(new Event('visibilitychange'));
  }, hidden);
  const wait = ms => new Promise(r => setTimeout(r, ms));

  await run('/watch, open', '/watch/', async p => { await wait(open); });
  await run('/watch, locked and unlocked 4 times', '/watch/', async p => {
    for (let i = 0; i < 4; i++) { await wait(open / 8); await hide(p, true); await wait(open / 8); await hide(p, false); }
  });
  await run('/watch, reloaded once', '/watch/', async p => { await wait(open / 2); await p.reload(); await wait(open / 2); });
  await run('big screen, 1920x1080', '/?code=' + encodeURIComponent(process.env.CODE || 'load'), async p => { await wait(open); }, { width: 1920, height: 1080 });
  await run('/join', '/join/', async p => { await wait(open / 4); });
  await browser.close();
  for (const r of results) console.log(JSON.stringify(r));
})().catch(e => { console.error(e); process.exit(1); });
