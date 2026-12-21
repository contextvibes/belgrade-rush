// The join page: from the QR link or typed, it shows a name
// the referee offered, with a re-roll, creates a hosted taxi, shows its name and token, and shows
// the same two again after a reload. Local only: the tests join with the room's code, and a live
// referee is not theirs to fill.
const { test, expect } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const FORM = /^[A-Z][a-z]+ [A-Z][a-z]+$/;

// The name the page offers once its GET /name has answered.
async function offered(page) {
  const out = page.locator('#name');
  await expect(out).toHaveText(FORM);
  return (await out.textContent()).trim();
}

test.describe('join page', () => {
  test.skip(!LOCAL, 'the join page tests create taxis: local only');
  // A phone first: the whole flow runs at a phone's width.
  test.use({ viewport: { width: 390, height: 844 } });

  test('the QR link fills the code; a join shows the name and no token; a reload shows the same', async ({ page, request }) => {
    await page.goto(`/join?code=${JOIN_CODE}`);
    await expect(page.locator('#code')).toHaveValue(JOIN_CODE);
    expect(new URL(page.url()).pathname, 'no redirect from /join').toBe('/join');

    const n = await offered(page);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#taxi-name')).toHaveText(n);
    const token = await page.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')).token);
    expect(token, 'the proof kept is the referee\'s 32 hex characters').toMatch(/^[0-9a-f]{32}$/);
    expect(await page.locator('body').innerText(), 'the proof is not on the screen').not.toContain(token);
    await expect(page.locator('#status')).toHaveText('On the big screen.');
    await page.screenshot({ path: 'screenshots/local/join-taxi_phone.png', fullPage: true });

    // The referee lists it, as a hosted taxi with no URL of its own.
    await expect.poll(async () => (await (await request.get('/state')).json()).vehicles.some(v => v.name === n),
      { message: 'the taxi is on /state' }).toBe(true);

    // Reload: the form stays hidden, the same name and token come back, and no second taxi is made.
    await page.reload();
    await expect(page.locator('#taxi')).toBeVisible();
    await expect(page.locator('#enter')).toBeHidden();
    await expect(page.locator('#taxi-name')).toHaveText(n);
    expect(await page.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')).token), 'the same proof is kept').toBe(token);
    const after = await (await request.get('/state')).json();
    expect(after.vehicles.filter(v => v.name === n).length, 'one taxi after the reload').toBe(1);

    // The guide's check is for the taxi you deploy yourself: a hosted taxi's name
    // is not filled into it.
    await page.goto('/workshop/04-join.html');
    await expect(page.locator('#car').getByLabel('Your vehicle name')).toHaveValue('');
  });

  test('a re-roll gives a new name, and the taxi gets the name that is shown', async ({ page }) => {
    await page.goto(`/join?code=${JOIN_CODE}`);
    const seen = [await offered(page)];
    for (let i = 0; i < 3; i++) {
      await page.getByRole('button', { name: 'Another name' }).click();
      await expect(page.locator('#name')).not.toHaveText(seen[seen.length - 1]);
      seen.push(await offered(page));
    }
    expect(new Set(seen).size, `four names shown: ${seen.join(', ')}`).toBe(4);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#taxi-name')).toHaveText(seen[3]);
  });

  test('there is no field to type a name into', async ({ page }) => {
    await page.goto(`/join?code=${JOIN_CODE}`);
    await offered(page);
    await expect(page.locator('#name')).not.toHaveAttribute('contenteditable', /.*/);
    expect(await page.locator('#name').evaluate(el => el.tagName), 'the offered name is an output, not an input').toBe('OUTPUT');
    await expect(page.locator('#again-name, #token')).toHaveCount(0);
  });

  test('a taken name is refused and the page offers another', async ({ page, browser }) => {
    await page.goto(`/join?code=${JOIN_CODE}`);
    const n = await offered(page);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#taxi-name')).toHaveText(n);
    // Another device: a fresh browser context holds none of the first one's storage. The
    // referee's first offer there is made to be the taken name.
    const other = await browser.newContext();
    try {
      const p2 = await other.newPage();
      let first = true;
      await p2.route('**/name', route => {
        if (first) { first = false; return route.fulfill({ status: 200, contentType: 'text/plain', body: n }); }
        return route.continue();
      });
      await p2.goto(`/join?code=${JOIN_CODE}`);
      await expect(p2.locator('#name')).toHaveText(n);
      await p2.getByRole('button', { name: 'Get my taxi' }).click();
      await expect(p2.locator('#msg')).toContainText('Someone took that name');
      await expect(p2.locator('#taxi')).toBeHidden();
      await expect(p2.locator('#name')).not.toHaveText(n);
      await expect(p2.locator('#name')).toHaveText(FORM);
    } finally {
      await other.close();
    }
  });

  test('a wrong code is refused with a message that says so', async ({ page, request }) => {
    await page.goto('/join');
    await expect(page.locator('#code')).toHaveValue('');
    const n = await offered(page);
    await page.locator('#code').fill(`${JOIN_CODE}-wrong`);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#msg')).toContainText('join code is not right');
    await expect(page.locator('#taxi')).toBeHidden();
    const state = await (await request.get('/state')).json();
    expect(state.vehicles.some(v => v.name === n), 'no taxi was made').toBe(false);
  });

  // A taxi kept in this browser, and what the referee says of it.
  const OLD = { id: 'v7', name: 'Gentle Stoat', token: 'a'.repeat(32), code: JOIN_CODE };
  const IN = 'You are in. Your taxi is on the big screen.';
  const GONE = 'Your taxi is gone. A new game has started, and your taxi is not in it.';
  const keep = (page, t = OLD) => page.addInitScript(v => { if (!localStorage.getItem('rush.taxi')) localStorage.setItem('rush.taxi', JSON.stringify(v)); }, t);
  const kept = page => page.evaluate(() => JSON.parse(localStorage.getItem('rush.taxi')));
  const car = { id: 'v7', name: OLD.name };

  test('a new game dropped the saved taxi: the page says so at the top, and one tap gets a new one', async ({ page, request }) => {
    await keep(page);
    await page.route('**/state', async r => { await new Promise(d => setTimeout(d, 300)); await r.continue(); });
    await page.goto('/join');
    await expect(page.locator('#taxi-lede')).toHaveText('Looking for your taxi.');
    await expect(page.locator('#gone-msg')).toHaveText(GONE);
    await expect(page.getByText(IN)).toBeHidden();
    expect(await kept(page), 'the saved taxi is kept until there is a new one').toEqual(OLD);
    const tap = page.getByRole('button', { name: 'Get a new taxi' });
    expect((await tap.boundingBox()).y, 'on the first screen of a phone').toBeLessThan(500);
    await page.screenshot({ path: 'screenshots/local/join-gone_phone.png', fullPage: true });
    await page.unroute('**/state');
    await tap.click();
    await expect(page.locator('#taxi-name')).not.toHaveText(OLD.name);
    await expect(page.locator('#taxi-lede')).toHaveText(IN);
    await expect(page.locator('#status')).toHaveText('On the big screen.');
    await expect(page.locator('#gone')).toBeHidden();
    await expect(page.locator('#watch')).toBeVisible();
    const now = await kept(page);
    expect(now.token).not.toBe(OLD.token);
    expect((await (await request.get('/state')).json()).vehicles.some(v => v.name === now.name), 'the new taxi is in the game').toBe(true);
  });

  test('a new game with a new code: the one tap lands on the form, which says what to mend', async ({ page }) => {
    await keep(page, { ...OLD, code: 'last-game' });
    await page.goto('/join');
    await page.getByRole('button', { name: 'Get a new taxi' }).click();
    await expect(page.locator('#msg')).toHaveText('That join code is not right. Read it again from the screen.');
    await expect(page.locator('#code')).toHaveValue('last-game');
    expect((await kept(page)).name, 'nothing is dropped').toBe(OLD.name);
    await page.locator('#code').fill(JOIN_CODE);
    await page.getByRole('button', { name: 'Get my taxi' }).click();
    await expect(page.locator('#taxi-lede')).toHaveText(IN);
  });

  test('a saved taxi the referee lists shows as before, a tick late too', async ({ page }) => {
    await keep(page);
    let n = 0;
    await page.route('**/state', r => r.fulfill({ json: { vehicles: ++n < 3 ? [] : [car] } }));
    await page.goto('/join');
    await expect(page.locator('#taxi-lede')).toHaveText(IN);
    await expect(page.locator('#status')).toHaveText('On the big screen.');
    await expect(page.locator('#gone')).toBeHidden();
    await expect(page.locator('#taxi-name')).toHaveText(OLD.name);
    expect(n, 'found on the third read, and not asked again').toBe(3);
  });

  for (const [how, answer] of [['is not there', r => r.abort()], ['answers 503', r => r.fulfill({ status: 503, body: 'no' })],
    ['is hidden by a sign-in page', r => r.fulfill({ contentType: 'text/html', body: '<html>wifi</html>' })], ['answers without cars', r => r.fulfill({ json: {} })]]) {
    test(`a referee that ${how} never costs the saved taxi`, async ({ page }) => {
      await keep(page);
      let up = false;
      await page.route('**/state', r => (up ? r.fulfill({ json: { vehicles: [car] } }) : answer(r)));
      await page.goto('/join');
      await expect(page.locator('#taxi-lede')).toHaveText('The game does not answer now. Try again in a moment.');
      await page.waitForTimeout(7000); // past three reads
      await expect(page.locator('#gone')).toBeHidden();
      await expect(page.locator('#taxi-name')).toHaveText(OLD.name);
      expect(await kept(page)).toEqual(OLD);
      up = true;
      await expect(page.locator('#taxi-lede')).toHaveText(IN, { timeout: 6000 });
    });
  }

  test('with the event log on, the form says what the guide says of it; off, it does not', async ({ page }) => {
    const line = "The game records your taxi's moves under its game name: its answer times, its fares and what it pays.";
    const config = rush => page.route('**/workshop/config.js', r => r.fulfill({ contentType: 'text/javascript', body: `window.RUSH = ${JSON.stringify(rush)};` }));
    await config({ game: 'X', events: 'on' });
    await page.goto('/join');
    await expect(page.getByText(line)).toBeVisible();
    await page.goto('/workshop/04-join.html');
    await expect(page.getByText(line)).toBeVisible();
    await page.unroute('**/workshop/config.js');
    await config({ game: 'X' });
    await page.goto('/join');
    await expect(page.locator('#name')).toHaveText(FORM);
    await expect(page.getByText(line)).toBeHidden();
  });
});
