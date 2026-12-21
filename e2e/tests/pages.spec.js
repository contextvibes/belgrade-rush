// Every /workshop/ page, the big-screen map, the join page and the style page, screenshotted at phone, laptop and projector
// widths in both themes, for a page-by-page review against docs/style-guide.md. The screenshots land in e2e/screenshots/<local | host>/, which git ignores.
const { test, expect } = require('@playwright/test');
const fs = require('node:fs');
const path = require('node:path');

// The pages are read from the folder the referee embeds, so a page added there is
// screenshotted without a change here.
const WEB = path.resolve(__dirname, '../../cmd/referee/web');
const workshop = fs.readdirSync(path.join(WEB, 'workshop'))
  .filter(f => f.endsWith('.html'))
  .sort()
  .map(f => ({ name: `workshop-${f.replace(/\.html$/, '')}`, url: `/workshop/${f === 'index.html' ? '' : f}` }));
// The big screen opens only with the room's code in its address: JOIN_CODE, which the
// local referee is started with and a run against BASE_URL must give. Its pictures show that code and its QR code.
const SCREEN = `/?code=${encodeURIComponent(process.env.JOIN_CODE || '')}`;
// The big screen opens on its intro; #main opens its main screen, the map and the boards.
const PAGES = [...workshop, { name: 'big-screen-intro', url: SCREEN }, { name: 'big-screen', url: `${SCREEN}#main`, bigScreen: true },
  { name: 'join', url: '/join' }, { name: 'style', url: '/style/' }];

const WIDTHS = {
  phone: { width: 390, height: 844 },
  laptop: { width: 1440, height: 900 },
  projector: { width: 1920, height: 1080 },
};
const THEMES = { day: 'light', night: 'dark' }; // the device's setting; every page stays light

// One folder per referee: local, or the host of BASE_URL, so a live run keeps the local shots.
const HOST = process.env.BASE_URL ? new URL(process.env.BASE_URL).hostname : 'local';
const SHOTS = path.resolve(__dirname, '../screenshots', HOST);

for (const [theme, colorScheme] of Object.entries(THEMES)) {
  for (const [device, viewport] of Object.entries(WIDTHS)) {
    test.describe(`${device} ${theme}`, () => {
      test.use({ viewport, colorScheme });
      for (const p of PAGES) {
        test(`${p.name}`, async ({ page, baseURL }) => {
          const errors = [];
          const origin = new URL(baseURL).origin;
          page.on('pageerror', e => errors.push(`script error: ${e.message}`));
          page.on('requestfailed', r => {
            if (r.url().startsWith(origin)) errors.push(`request failed: ${r.url()}`);
          });
          page.on('response', r => {
            if (r.url().startsWith(origin) && r.status() >= 400) errors.push(`HTTP ${r.status()}: ${r.url()}`);
          });

          const resp = await page.goto(p.url, { waitUntil: 'networkidle' });
          expect(resp.status(), `${p.url} answers`).toBe(200);
          await page.evaluate(() => document.fonts.ready);
          if (p.bigScreen) {
            // The big screen is light whatever the device says.
            await expect(page.locator('html')).toHaveAttribute('data-theme', 'day');
            // Either the map has drawn or the page says why not (no Maps key on a local run).
            await page.waitForFunction(() =>
              document.querySelector('#map .gm-style') || getComputedStyle(document.getElementById('err')).display !== 'none');
          }
          const file = `${p.name}_${device}_${theme}.png`;
          await page.screenshot({ path: path.join(SHOTS, file), fullPage: true });
          test.info().annotations.push({ type: 'screenshot', description: `e2e/screenshots/${HOST}/${file}` });
          expect(errors, 'no failed request or script error on this origin').toEqual([]);
        });
      }
    });
  }
}
