// The host's phone stays awake while it presents, as a navigation app's does, and only the
// host's screen does. /watch asks for a Screen Wake Lock only with the host key; a
// switch turns it off; with no API or a refusal, a note says the screen may lock. navigator.wakeLock
// is stubbed here, so each request and release is counted.
const { test, expect } = require('@playwright/test');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const HOST_KEY = process.env.HOST_KEY || 'e2e-host-key';
const PHONE = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };

// mode: 'grant', 'refuse' or 'missing'.
const stubWake = (page, mode) => page.addInitScript(m => {
  window.__wake = { requests: 0, releases: 0, last: null };
  if (m === 'missing') { delete Navigator.prototype.wakeLock; return; }
  const api = {
    request: async type => {
      window.__wake.requests++;
      if (m === 'refuse') throw new DOMException('battery saver', 'NotAllowedError');
      const s = new EventTarget();
      s.type = type; s.released = false;
      s.release = async () => { if (s.released) return; s.released = true; window.__wake.releases++; s.dispatchEvent(new Event('release')); };
      window.__wake.last = s;
      return s;
    },
  };
  Object.defineProperty(Navigator.prototype, 'wakeLock', { get: () => api, configurable: true });
}, mode);
const wake = page => page.evaluate(() => ({ requests: window.__wake.requests, releases: window.__wake.releases }));

test.describe('keep the host\'s screen on', () => {
  test.use(PHONE);

  test('asked once with the host key, again when the page shows, and let go when switched off', async ({ page }) => {
    await stubWake(page, 'grant');
    await page.goto(`/watch#host=${HOST_KEY}`);
    const sw = page.getByRole('switch', { name: 'Keep screen on' });
    await expect(sw).toBeVisible();
    await expect(sw).toBeChecked();
    await expect.poll(() => wake(page)).toEqual({ requests: 1, releases: 0 });
    expect(await page.evaluate(() => window.__wake.last.type)).toBe('screen');

    // The browser drops the lock when the page is hidden; on show it is asked again.
    await page.evaluate(() => window.__wake.last.release());
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await expect.poll(() => wake(page)).toEqual({ requests: 2, releases: 1 });

    await sw.tap();
    await expect(sw).not.toBeChecked();
    await expect.poll(() => wake(page)).toEqual({ requests: 2, releases: 2 });
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await page.waitForTimeout(300);
    expect(await wake(page), 'switched off: a page that shows again asks nothing').toEqual({ requests: 2, releases: 2 });
    await expect(page.locator('#host-wake-note')).toBeHidden();
  });

  for (const [what, mode] of [['refused (a battery saver)', 'refuse'], ['missing from the browser', 'missing']]) {
    test(`a wake lock ${what} shows the note, not a switch`, async ({ page }) => {
      await stubWake(page, mode);
      await page.goto(`/watch#host=${HOST_KEY}`);
      await expect(page.locator('#host-wake-note')).toHaveText('Screen may lock: set Auto-Lock to Never');
      await expect(page.locator('#host-wake-note')).toBeVisible();
      await expect(page.getByRole('switch', { name: 'Keep screen on' })).toBeHidden();
    });
  }

  for (const [what, path] of [['/watch without the host key', '/watch'], ['the big screen', `/?code=${JOIN_CODE}#main`],
    ['the join page', `/join?code=${JOIN_CODE}`], ['the hosted dashboard', '/join/dash.html']]) {
    test(`${what} never asks`, async ({ page }) => {
      await page.addInitScript(() => sessionStorage.removeItem('rush-host-key'));
      await stubWake(page, 'grant');
      await page.goto(path);
      await page.waitForTimeout(1500);
      expect(await wake(page)).toEqual({ requests: 0, releases: 0 });
      await expect(page.locator('#host-wake')).toHaveCount(path === '/watch' ? 1 : 0);
      if (path === '/watch') await expect(page.locator('#host-wake')).toBeHidden();
    });
  }
});
