// Step 6's prompts, so it is clear which parts to fill in:
// every placeholder is a bracketed, highlighted <mark class="ph">, and the copied text keeps the brackets
// of what the guide does not know. What it does know (the region from its config; the car's name, score,
// fares, answer time and missed turns once "Is my car answering?" has found it) is filled in.
const { test, expect } = require('@playwright/test');
const { expectAA } = require('./aa');

const STATE = { vehicles: [
  { id: 'b', name: 'Zed', class: 'own', score: 321, deliveries: 7, latency_ms: 45, asks: 20, timeouts: 3 },
] };
const config = (page, rush) => page.route('**/workshop/config.js', r =>
  r.fulfill({ contentType: 'text/javascript', body: `window.RUSH = ${JSON.stringify(rush)};` }));
const prompt = async (page, i) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.locator('.code').nth(i).hover();
  await page.locator('.code .copy').nth(i).click();
  return page.evaluate(() => navigator.clipboard.readText());
};

test('an unfilled prompt copies with every placeholder in brackets, and each is marked', async ({ page }) => {
  await page.route('**/state', r => r.fulfill({ json: { vehicles: [] } }));
  await config(page, { game: 'X' });
  await page.goto('/workshop/06-ai.html');
  const first = await prompt(page, 0);
  for (const k of ['NAME', 'CPU', 'MEMORY', 'MAX', 'REGION', 'SCORE', 'FARES', 'MS', 'PERCENT']) expect(first).toContain(`[${k}]`);
  const second = await prompt(page, 1);
  for (const k of ['SETTING', 'OLD', 'NEW', 'PERCENT BEFORE', 'PERCENT AFTER', 'SCORE BEFORE', 'SCORE AFTER', 'MINUTES']) expect(second).toContain(`[${k}]`);
  const third = await prompt(page, 2);
  expect(third).toContain('in [LANGUAGE], with a Dockerfile');
  expect(third).toContain('"name": "YOUR-NAME"');
  // every bracketed capital run in a prompt is a mark, and a line above each says to fill it in
  const runs = await page.locator('.code pre code').evaluateAll(cs => cs.map(c => (c.textContent.match(/\[[A-Z][A-Z -]*\]/g) || []).length));
  expect(runs.slice(0, 3)).toEqual([9, 8, 1]); expect(runs[3]).toBe(0);
  expect(await page.locator('.code pre code mark.ph').count()).toBe(18);
  const lines = page.locator('p.fill-line');
  await expect(lines).toHaveCount(3);
  for (let i = 0; i < 3; i++) await expect(lines.nth(i)).toContainText('Fill in the [highlighted]');
  await expect(lines.nth(2)).toContainText('LANGUAGE');
  await expect(lines.nth(2)).toContainText('The JSON example stays as it is');
  await expectAA(page, 'main .content', 'step 6, unfilled');
});

test('what the guide knows is filled in, the rest stays bracketed', async ({ page }) => {
  await page.route('**/state', r => r.fulfill({ json: STATE }));
  await config(page, { game: 'X', region: 'europe-west1' });
  await page.addInitScript(() => localStorage.setItem('rush.car', 'Zed'));
  await page.goto('/workshop/06-ai.html');
  await expect(page.locator('#car .verdict')).toContainText("Missing turns");
  const first = await prompt(page, 0);
  expect(first).toContain('My service: Zed.');
  expect(first).toContain('region europe-west1.');
  expect(first).toContain('score 321, fares 7, answer time 45 ms, missed turns 15 %.');
  for (const k of ['CPU', 'MEMORY', 'MAX']) expect(first).toContain(`[${k}]`);
  for (const k of ['NAME', 'REGION', 'SCORE', 'FARES', 'MS', 'PERCENT']) expect(first).not.toContain(`[${k}]`);
  expect(await prompt(page, 1)).toContain('[SCORE BEFORE]');
  await expect(page.locator('mark.ph.filled')).toHaveCount(6);
  await expectAA(page, 'main .content', 'step 6, filled');
  // a name that is not registered takes the car's fill back; the region stays
  await page.locator('#car input').fill('Nobody');
  await page.locator('#car button').click();
  await expect(page.locator('mark.ph.filled')).toHaveCount(1);
  expect(await prompt(page, 0)).toContain('My service: [NAME].');
});
