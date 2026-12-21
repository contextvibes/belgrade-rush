// Every page the room sees is light, in Google's plain look. Each page is opened with the device set to
// dark, and is still light: a white page, Google's dark grey text, Google blue buttons, and every
// text at WCAG AA on what is behind it. The command blocks and the car readout keep their dark
// panel, a part of the guide's light look before (docs/style-guide.md); their texts are read too.
// The phone view's map is Google's standard map, as the big screen's.
const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');
const { FAKE_MAPS } = require('./fakemaps');
const { expectAA, pageGround } = require('./aa');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const HOST_KEY = process.env.HOST_KEY || 'e2e-host-key';
const WEB = path.resolve(__dirname, '../../cmd/referee/web');
const GUIDE = fs.readdirSync(path.join(WEB, 'workshop')).filter(f => f.endsWith('.html')).sort();
const PHONE = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true, colorScheme: 'dark' };
const LAPTOP = { viewport: { width: 1440, height: 900 }, colorScheme: 'dark' };
const SHOT = name => `screenshots/local/light-${name}.png`;
const RECORDING = FAKE_MAPS.replace('window.__mapsReady();',
  'const M0 = window.google.maps.Map; window.google.maps.Map = class extends M0 { constructor(e, o) { super(e, o); window.__mapOptions = o; } }; window.__mapsReady();');

async function light(page, what) {
  await page.evaluate(() => document.fonts.ready);
  expect(await pageGround(page), `${what}: a white page`).toBe('rgb(255, 255, 255)');
  expect(await page.evaluate(() => getComputedStyle(document.body).color), `${what}: Google's dark grey text`).toBe('rgb(32, 33, 36)');
  return expectAA(page, 'body', what);
}
const blue = async (page, sel, what) => {
  const b = await page.locator(sel).first().evaluate(e => [getComputedStyle(e).backgroundColor, getComputedStyle(e).color]);
  expect(b, `${what}: a Google blue button with white text`).toEqual(['rgb(26, 115, 232)', 'rgb(255, 255, 255)']);
};

test.describe('the guide, with the device set to dark', () => {
  test.use(LAPTOP);
  for (const f of GUIDE) {
    test(`/workshop/${f} is light`, async ({ page }) => {
      await page.goto(`/workshop/${f === 'index.html' ? '' : f}`);
      await light(page, `/workshop/${f}`);
      if (f === 'index.html') await page.screenshot({ path: SHOT('workshop-index_laptop'), fullPage: true });
    });
  }
});

test.describe('the join page, the phone card, the dashboard and the phone view', () => {
  test.skip(!LOCAL, 'these make a taxi: local only');

  test('the join page on a laptop: the gate is light', async ({ browser }) => {
    const ctx = await browser.newContext(LAPTOP);
    const page = await ctx.newPage();
    try {
      await page.goto(`/join?code=${JOIN_CODE}`);
      await expect(page.locator('#gate')).toBeVisible();
      await light(page, 'the laptop gate');
      await page.locator('#way-phone').click();
      await expect(page.locator('#join-qr path')).toHaveAttribute('d', /^M/);
      await light(page, 'the gate\'s phone choice');
      await page.screenshot({ path: SHOT('join-gate_laptop'), fullPage: true });
    } finally { await ctx.close(); }
  });

  test('on a phone: the join page, the phone card, the hosted dashboard, the phone view and the host view are light', async ({ browser }) => {
    const ctx = await browser.newContext(PHONE);
    const page = await ctx.newPage();
    try {
      await page.goto(`/join?code=${JOIN_CODE}`);
      await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
      await light(page, 'the join page');
      await blue(page, '#go', 'Get my taxi');
      await page.screenshot({ path: SHOT('join_phone'), fullPage: true });

      await page.getByRole('button', { name: 'Get my taxi' }).click();
      await expect(page.locator('#taxi-name')).toBeVisible();
      await light(page, 'the phone card');
      await page.screenshot({ path: SHOT('phone-card_phone'), fullPage: true });
      // A question for the host's list, from this taxi.
      const box = page.locator('#ask');
      await box.getByLabel('Ask the host a question').fill('Is a region near the referee always faster?');
      await box.getByRole('button', { name: 'Send my question' }).click();
      await expect(box.locator('.msg')).toHaveText('Sent. The host reads it first.');

      await page.goto('/join/dash.html');
      await expect(page.locator('#board')).toBeVisible();
      await light(page, 'the hosted dashboard');
      await page.screenshot({ path: SHOT('hosted-dash_phone'), fullPage: true });

      await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stand-in' } }));
      await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: RECORDING }));
      await page.goto('/watch');
      await page.waitForFunction(() => window.__mapOptions);
      await light(page, 'the phone view');
      const opts = await page.evaluate(() => window.__mapOptions);
      expect(opts.mapId, 'no map id').toBeUndefined();
      for (const rule of opts.styles || []) expect(rule.stylers, `${JSON.stringify(rule)} only hides`).toEqual([{ visibility: 'off' }]);
      await page.screenshot({ path: SHOT('watch_phone'), fullPage: true });

      await page.goto('about:blank'); // a fresh load: the page reads the key from its address on load
      await page.goto(`/watch#host=${HOST_KEY}`);
      await expect(page.locator('#clock-host')).toBeVisible();
      await expect(page.locator('#questions-host')).toContainText('Is a region near the referee always faster?');
      await light(page, 'the host view');
      await page.screenshot({ path: SHOT('watch-host_phone'), fullPage: true });
    } finally { await ctx.close(); }
  });
});

// The favicon: every page the referee serves names the icons, and each
// answers 200 with an image type and a day's cache.
test.describe('the icon', () => {
  const SCREEN = `/?code=${JOIN_CODE}`;
  const PAGES = [...GUIDE.map(f => `/workshop/${f === 'index.html' ? '' : f}`), SCREEN, '/join', '/join/dash.html', '/watch', '/style/'];
  for (const url of PAGES) {
    test(`${url} names the icons, and each answers`, async ({ page, request }) => {
      await page.goto(url);
      const hrefs = await page.locator('head link[rel=icon], head link[rel=apple-touch-icon]').evaluateAll(ls => ls.map(l => l.getAttribute('href')));
      expect(hrefs).toEqual(['/icons/icon-32.png', '/icons/icon-16.png', '/icons/icon-48.png', '/icons/icon-192.png', '/icons/apple-touch-icon.png']);
      for (const h of [...hrefs, '/favicon.ico']) {
        const r = await request.get(h);
        expect(r.status(), h).toBe(200);
        expect(r.headers()['content-type'], h).toMatch(/^image\//);
        expect(r.headers()['cache-control'], h).toBe('public, max-age=86400');
        expect((await r.body()).length, `${h}: under 60 KB`).toBeLessThan(60 * 1024);
      }
    });
  }
});
