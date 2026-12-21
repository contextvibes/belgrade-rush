// Dismiss my taxi, and no token on the screen: the browser keeps the taxi, and a Dismiss takes it
// off the game and the map. The proof stays in the page's storage (rush.taxi) and goes to the referee on /settings, /here,
// /honk and /dismiss; it is never shown. Dismiss takes the taxi off the game and the board. The
// referee's half is cmd/referee/dismiss_test.go.
const { test, expect, devices } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const { defaultBrowserType, ...PIXEL } = devices['Pixel 7'];
test.use(PIXEL);
test.skip(!LOCAL, 'these tests create and dismiss taxis: local only');

const proof = page => page.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')).token);
const listed = async (request, name) => (await (await request.get('/state')).json()).vehicles.some(v => v.name === name);
async function join(page) {
  await page.goto(`/join?code=${JOIN_CODE}`);
  await expect(page.locator('#name')).toHaveText(/^[A-Z][a-z]+ [A-Z][a-z]+$/);
  const name = (await page.locator('#name').textContent()).trim();
  await page.getByRole('button', { name: 'Get my taxi' }).click();
  await expect(page.locator('#taxi-name')).toHaveText(name);
  return name;
}

test('Dismiss my taxi: after a confirm the taxi leaves the game and the board, the page forgets it, the next one is new', async ({ page, request }) => {
  const name = await join(page);
  const token = await proof(page);
  await expect.poll(() => listed(request, name), { message: 'on /state after the join' }).toBe(true);
  const button = page.getByRole('button', { name: 'Dismiss my taxi' });
  expect((await button.boundingBox()).height, 'a thumb can hit it').toBeGreaterThanOrEqual(44);

  // Cancel the confirm: nothing happens.
  page.once('dialog', d => d.dismiss());
  await button.click();
  await expect(page.locator('#taxi')).toBeVisible();
  expect(await listed(request, name), 'still on /state after a cancelled confirm').toBe(true);

  // Accept it.
  const posted = page.waitForResponse(r => r.url().endsWith('/dismiss'));
  page.once('dialog', d => d.accept());
  await button.click();
  expect((await posted).status(), 'POST /dismiss').toBe(204);
  await expect(page.locator('#enter')).toBeVisible();
  await expect(page.locator('#taxi')).toBeHidden();
  await expect.poll(() => listed(request, name), { message: 'gone from /state (a copy built each tick)' }).toBe(false);
  expect(await page.evaluate(() => localStorage.getItem('rush.taxi')), 'the page forgot it').toBeNull();
  await page.reload();
  await expect(page.locator('#enter')).toBeVisible();

  // The board has no row for it either.
  await page.goto('/watch');
  await expect(page.locator('#board')).not.toContainText(name);

  // The next "Get my taxi" is a new taxi, not the old one.
  const next = await join(page);
  expect(await proof(page), 'a new proof').not.toBe(token);
  await expect.poll(() => listed(request, next), { message: 'the new taxi is on /state' }).toBe(true);
});

test('the proof is refused when it is wrong, and the taxi stays', async ({ page, request }) => {
  const name = await join(page);
  const wrong = await request.post('/dismiss', { data: { name, token: '0'.repeat(32) } });
  expect(wrong.status(), 'a wrong proof').toBe(403);
  await expect.poll(() => listed(request, name), { message: 'still on /state (a copy built each tick)' }).toBe(true);
});

test('a browser that cannot keep the taxi says so in one plain line, and the taxi lives for the page', async ({ page }) => {
  await page.addInitScript(() => {
    Storage.prototype.setItem = () => { throw new Error('storage is blocked'); };
  });
  await join(page);
  await expect(page.locator('#status')).toHaveText('This browser cannot keep your taxi, so it lasts for this page only.');
  expect(await page.locator('body').innerText()).not.toMatch(/token/i);
});

test('no participant page says "token" or offers to take a taxi back', async ({ page }) => {
  await join(page);
  const t = await proof(page);
  for (const p of ['/join', '/watch', '/join/dash.html']) {
    await page.goto(p);
    await page.waitForTimeout(1200);
    const text = await page.evaluate(() => document.body.innerText);
    expect(text, p).not.toMatch(/token|take your taxi back|joined before/i);
    expect(text, p).not.toContain(t);
  }
});
