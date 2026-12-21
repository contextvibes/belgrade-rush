// The join page on emulated devices (the part a machine can do):
// from the QR link a taxi is created, the same name and token are shown after a reload, nothing
// runs off the screen, and what a thumb must hit is big enough and what an input shows does not
// make a phone zoom. Playwright's Chromium takes a device's screen, pixel ratio, touch and user
// agent; it is not Safari, not a phone's keyboard, and not a camera scanning a QR code. A check on a
// real phone and laptop is what this does not replace.
// Local only: the tests join with the room's code.
const { test, expect, devices } = require('@playwright/test');
const fs = require('node:fs');
const path = require('node:path');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const FORM = /^[A-Z][a-z]+ [A-Z][a-z]+$/;
const SHOTS = path.resolve(__dirname, '../screenshots/local/devices');

// A descriptor names its own browser (iPhone: WebKit); only Chromium is installed, so keep the
// screen, pixel ratio, touch and user agent and drop the browser.
const emulate = name => { const { defaultBrowserType, ...rest } = devices[name]; return rest; };

const DEVICES = [
  { id: 'iphone-13', label: 'iPhone 13', use: emulate('iPhone 13'), touch: true },
  { id: 'pixel-7', label: 'Pixel 7', use: emulate('Pixel 7'), touch: true },
  { id: 'ipad-mini', label: 'iPad Mini', use: emulate('iPad Mini'), touch: true },
  { id: 'laptop', label: 'laptop 1440 x 900', use: { viewport: { width: 1440, height: 900 } }, touch: false },
];

// The least a thumb can be asked to hit (Apple's guideline is 44 points, WCAG 2.5.8 asks 24 CSS px).
const TAP = 44;

for (const d of DEVICES) {
  test.describe(`join page on ${d.label}`, () => {
    test.skip(!LOCAL, 'the device tests create taxis: local only');
    test.use(d.use);

    test('QR link, a taxi, a reload, and the page fits the screen', async ({ page }) => {
      const act = loc => (d.touch ? loc.tap() : loc.click());
      fs.mkdirSync(SHOTS, { recursive: true });

      await page.goto(`/join?code=${JOIN_CODE}`);
      // A laptop chooses first (laptop-gate.spec.js); a phone or a tablet does not.
      if (!d.touch) await act(page.locator('#way-hosted'));
      await expect(page.locator('#code')).toHaveValue(JOIN_CODE);
      await expect(page.locator('#name')).toHaveText(FORM);
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: path.join(SHOTS, `${d.id}_form.png`), fullPage: true });

      // Nothing runs off the screen sideways, and an input is big enough that iOS does not zoom.
      const fit = await page.evaluate(() => ({
        scroll: document.documentElement.scrollWidth, width: document.documentElement.clientWidth,
        inputs: [...document.querySelectorAll('input')].map(i => parseFloat(getComputedStyle(i).fontSize)),
      }));
      expect(fit.scroll, `page ${fit.scroll} px wide on a ${fit.width} px screen`).toBeLessThanOrEqual(fit.width);
      expect(Math.min(...fit.inputs), 'smallest input text, px (under 16 makes iOS zoom in)').toBeGreaterThanOrEqual(16);

      // The things a thumb hits are tall enough.
      if (d.touch) {
        for (const target of [page.locator('#reroll'), page.locator('#go')]) {
          const box = await target.boundingBox();
          expect(box.height, `${await target.evaluate(e => e.id || e.tagName)} is ${box.height} px tall`).toBeGreaterThanOrEqual(TAP);
        }
      }

      // Re-roll by touch or click, then join with the name shown.
      const first = (await page.locator('#name').textContent()).trim();
      await act(page.getByRole('button', { name: 'Another name' }));
      await expect(page.locator('#name')).not.toHaveText(first);
      const n = (await page.locator('#name').textContent()).trim();
      await act(page.getByRole('button', { name: 'Get my taxi' }));
      await expect(page.locator('#taxi-name')).toHaveText(n);
      const token = await page.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')).token);
      expect(token, 'the proof kept is 32 hex characters').toMatch(/^[0-9a-f]{32}$/);
      expect(await page.locator('body').innerText(), 'the proof is not on the screen').not.toContain(token);
      await expect(page.locator('#status')).toHaveText('On the big screen.');

      await page.screenshot({ path: path.join(SHOTS, `${d.id}_taxi.png`), fullPage: true });
      if (d.touch) {
        for (const target of [page.locator('#dismiss')]) {
          const b = await target.boundingBox();
          expect(b.height, `${await target.evaluate(e => e.id)} is ${b.height} px tall`).toBeGreaterThanOrEqual(TAP);
        }
      }

      // Reload: the same name.
      await page.reload();
      await expect(page.locator('#taxi-name')).toHaveText(n);
      const after = await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);
      expect(after, 'no sideways scroll after the reload').toBe(true);
    });
  });
}
