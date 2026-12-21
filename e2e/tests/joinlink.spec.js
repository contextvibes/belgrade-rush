// The laptop's way in with the room's code.
//
// The big screen gives a laptop <host>/w/<join code>. Opened once, it keeps the code in the
// browser, and the guide's step 4 puts it into the register block in place of the question, so
// nobody types it in Cloud Shell. These tests open that address on the local referee, take the
// register block as the copy button hands it over, and run it in bash against the same referee:
// the right code joins; a wrong one, or none, is still refused; an empty code is not sent. The
// block registers a hosted taxi (CAR_URL empty), so no car service is needed. The shell half
// without a browser is cmd/referee/joinlink_test.go.
const { test, expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';

// The register block as the page shows it, run in bash with the given answers on standard input.
async function runRegisterBlock(page, answers) {
  const block = await page.locator('pre code', { hasText: '/register' }).first().textContent();
  const out = execFileSync('bash', ['-c', `${block}\necho DONE`], {
    input: answers, env: { ...process.env, CAR_URL: '' }, encoding: 'utf8', timeout: 20000,
  });
  return { block, out };
}

test.describe('the laptop address carries the join code to step 4', () => {
  test.skip(!LOCAL, 'registers taxis: only against the local referee');

  test('the big screen gives a laptop the address with the code in it', async ({ page }) => {
    await page.goto(`/?code=${encodeURIComponent(JOIN_CODE)}`);
    const host = new URL(page.url()).host;
    await expect(page.locator('#join')).toHaveText(`${host}/w/${JOIN_CODE}`);
  });

  test('opened from the address, step 4 holds the code and joins without typing it', async ({ page }) => {
    await page.goto(`/w/${encodeURIComponent(JOIN_CODE)}`);
    await expect(page).toHaveURL(/\/workshop\/$/);
    await page.goto('/workshop/04-join.html');
    const { block, out } = await runRegisterBlock(page, '\n'); // Enter: join with the name given
    expect(block).toContain(`CODE='${JOIN_CODE}'`);
    expect(block).not.toContain('read -r CODE');
    expect(out).toMatch(/"token":"[^"]+"/);
    await expect(page.locator('[data-if="codeKnown"]').first()).toBeVisible();
    await page.screenshot({ path: 'screenshots/joinlink/04-join-code-filled.png', fullPage: true });
  });

  test('a wrong code from the address is still refused', async ({ page }) => {
    await page.goto('/w/not-the-code');
    await page.goto('/workshop/04-join.html');
    const { block, out } = await runRegisterBlock(page, '\n');
    expect(block).toContain("CODE='not-the-code'");
    expect(out).toContain('wrong or missing join code');
    expect(out).not.toContain('"token"');
  });

  test('a missing code is still refused by the referee', async ({ request }) => {
    const name = await (await request.get('/name')).text();
    const r = await request.post('/register', { data: { name, url: '' } });
    expect(r.status()).toBe(403);
    expect(await r.text()).toContain('wrong or missing join code');
  });

  test('without the address, step 4 asks for the code, and an empty one is not sent', async ({ page }) => {
    await page.goto('/workshop/04-join.html');
    const { block, out } = await runRegisterBlock(page, '\n'); // Enter in place of the code
    expect(block).toContain("printf 'Join code: '; read -r CODE");
    expect(out).toContain('Nothing sent. Run it all again for another name.');
    expect(out).not.toContain('wrong or missing join code');
    await expect(page.locator('[data-unless="codeKnown"]').first()).toBeVisible();
  });

  test('the join page opened with the code sends a laptop on to the guide with it', async ({ page }) => {
    await page.goto(`/join?code=${encodeURIComponent(JOIN_CODE)}`);
    await expect(page.locator('#way-own')).toHaveAttribute('href', `/w/${JOIN_CODE}`);
    await expect(page.locator('#by-own a.btn')).toHaveAttribute('href', `/w/${JOIN_CODE}`);
  });

  test('n passes on the name, and nothing is sent', async ({ page }) => {
    await page.goto(`/w/${encodeURIComponent(JOIN_CODE)}`);
    await page.goto('/workshop/04-join.html');
    const { out } = await runRegisterBlock(page, 'n\n');
    expect(out).toContain('Nothing sent. Run it all again for another name.');
    expect(out).not.toContain('"token"');
  });
});
