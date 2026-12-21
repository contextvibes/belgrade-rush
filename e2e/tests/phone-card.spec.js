// The phone's taxi card and the big screen's bandwidth. A phone that
// joins sees its hosted taxi's place in its class and its score, and the laptop's way in, read from
// GET /card, never /state once the taxi is found. The big screen shows what the referee sends,
// beside the session clock. Local only: the test joins with the room's code.
const { test, expect } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';

test.describe('phone card and bandwidth', () => {
  test.skip(!LOCAL, 'the card test creates a taxi: local only');

  test('a joined phone shows its card from /card, and reads no /state after', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const reads = [];
    page.on('request', r => { const u = new URL(r.url()); if (u.pathname === '/state' || u.pathname === '/card') reads.push(u.pathname); });
    await page.goto(`/join?code=${JOIN_CODE}`);
    await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#status')).toHaveText('On the big screen.');

    const card = page.locator('#tally');
    await expect(card).toBeVisible();
    await expect(page.locator('#tally-place')).toHaveText(/^\d+ of \d+$/);
    await expect(page.locator('#tally-score')).toHaveText(/^\d+$/);
    const laptop = card.getByRole('link', { name: 'Deploy on a laptop for the full dashboard' });
    await expect(laptop).toHaveAttribute('href', `/w/${encodeURIComponent(process.env.JOIN_CODE || 'e2e')}`);

    // Two card reads after the taxi was found, and no /state among them.
    const found = reads.lastIndexOf('/state');
    await expect.poll(() => reads.slice(found + 1).filter(p => p === '/card').length,
      { message: 'the card reads /card', timeout: 10_000 }).toBeGreaterThanOrEqual(2);
    expect(reads.slice(found + 1), 'no /state read once the taxi is found').not.toContain('/state');
    await card.scrollIntoViewIfNeeded();
    await page.screenshot({ path: 'screenshots/local/join-card_phone.png', fullPage: true });
  });

  test('the big screen shows what the referee sends, beside the clock', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.goto(`/?code=${JOIN_CODE}#main`); // the main screen, past the intro
    const net = page.locator('.session #net');
    await expect(net).toBeVisible();
    await expect(net.locator('span').first()).toHaveText(/^Sending \d+\.\d Mbit\/s$/);
    await expect(net.locator('span').last()).toHaveText(/^\d+(\.\d)? MB so far$/);
    // The countdown to lunch fills in from its first read of /clock: measure it filled.
    await expect(page.locator('#session-clock')).toHaveText(/ to lunch$|^Lunch!$/);
    // In the clock's own row, left of it, so the board keeps its rows: at 1920 and at 1280 x 720.
    for (const [width, height] of [[1920, 1080], [1280, 720]]) {
      await page.setViewportSize({ width, height });
      const [clock, figure] = await Promise.all([page.locator('#session-clock').boundingBox(), net.boundingBox()]);
      expect(figure.y + figure.height, `at ${width}: the figure ends within the clock's row`).toBeLessThanOrEqual(clock.y + clock.height + 1);
      expect(figure.x + figure.width, `at ${width}: the figure is left of the clock`).toBeLessThanOrEqual(clock.x);
    }
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.screenshot({ path: 'screenshots/local/big-screen-net_1920.png' });
  });
});
