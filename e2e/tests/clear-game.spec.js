// Clear the game: the host console removes every taxi behind a confirm that names the count; questions and lunch stay;
// a participant's page then says its taxi is gone. The referee's half is cmd/referee/clear_test.go.
const { test, expect, devices } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const HOST_KEY = process.env.HOST_KEY || 'e2e-host-key';
const { defaultBrowserType, ...PIXEL } = devices['Pixel 7'];
test.use(PIXEL);
test.skip(!LOCAL, 'this test removes every taxi: local only');

const count = async request => (await (await request.get('/state')).json()).vehicles.length;

test('Clear the game: the confirm names the count, Keep them keeps, Remove removes every taxi, the participant sees it gone, the clock stays', async ({ browser, request }) => {
  // Two participants and a taxi from the API.
  const phone = await browser.newPage();
  await phone.goto(`/join?code=${JOIN_CODE}`);
  await phone.getByRole('button', { name: 'Get my taxi' }).click();
  await expect(phone.locator('#taxi-name')).toBeVisible();
  const name = (await (await request.get('/name')).text()).trim();
  const r = await request.post('/register', { data: { name, url: '', code: JOIN_CODE } });
  expect(r.status()).toBe(200);
  await expect.poll(() => count(request), { message: '/state is a copy built each tick' }).toBeGreaterThanOrEqual(2);
  const n = await count(request);

  const host = await browser.newPage();
  await host.goto(`/watch#host=${encodeURIComponent(HOST_KEY)}`);
  const open = host.getByRole('button', { name: 'Clear the game' });
  await expect(open).toBeVisible();
  const [o, f] = [await open.boundingBox(), await host.locator('.host-foot').boundingBox()];
  expect(o.y, 'set apart, under Keep screen on').toBeGreaterThan(f.y + f.height);
  expect(o.height, 'a thumb target').toBeGreaterThanOrEqual(48);

  // The confirm names the count; Keep them changes nothing.
  await open.tap();
  await expect(host.locator('#clear-q')).toHaveText(`Remove all ${n} taxis?`);
  await host.getByRole('button', { name: 'Keep them' }).tap();
  await expect(host.locator('#clear-ask')).toBeHidden();
  expect(await count(request), 'nothing removed by Keep them').toBe(n);

  // Remove: every taxi is gone, the host is told how many.
  const lunch = await (await request.get('/clock')).json();
  await open.tap();
  await host.getByRole('button', { name: `Remove all ${n}` }).tap();
  await expect(host.locator('#clear-said')).toHaveText(`Removed ${n} taxis.`);
  await expect.poll(() => count(request)).toBe(0);
  expect((await (await request.get('/clock')).json()).lunch, 'the lunch clock stays').toBe(lunch.lunch);

  // The participant's /watch says its taxi is gone, with the way to a new one.
  await phone.goto('/watch');
  await expect(phone.locator('#you-state')).toContainText('Your taxi is gone', { timeout: 15000 });
  await expect(phone.locator('#join')).toHaveText('Get a new taxi');
  await host.close(); await phone.close();
});

test('Clear the game is refused without the host key', async ({ request }) => {
  const a = await request.post('/game/clear');
  expect(a.status()).toBe(403);
  const b = await request.post('/game/clear', { headers: { 'X-Host-Key': 'wrong' } });
  expect(b.status()).toBe(403);
});

test('a participant page without the host key has no Clear the game', async ({ page }) => {
  await page.goto('/watch');
  await expect(page.locator('#host-clear')).toBeHidden();
});
