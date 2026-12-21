// Generated names: the referee offers a name
// at GET /name, a re-roll gives a new one, POST /register takes only a name of that form, and
// the guide's curl steps use a name from GET /name. Local only: the tests join with the room's code.
const { test, expect } = require('@playwright/test');

const LOCAL = !process.env.BASE_URL;
const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const FORM = /^[A-Z][a-z]+ [A-Z][a-z]+$/;

test.describe('generated names', () => {
  test.skip(!LOCAL, 'these tests create taxis: local only');

  test('GET /name offers a name of the form, and asking again gives another', async ({ request }) => {
    const names = new Set();
    for (let i = 0; i < 12; i++) {
      const r = await request.get('/name');
      expect(r.status(), 'GET /name').toBe(200);
      const name = await r.text();
      expect(name, 'a name of the form "Adjective Noun"').toMatch(FORM);
      expect(name.length, 'a name fits the 24 characters register allows').toBeLessThanOrEqual(24);
      names.add(name);
    }
    expect(names.size, 'twelve asks give more than one name').toBeGreaterThan(1);
  });

  test('a register with a free-text name is 400; an offered name joins; the same name is 409', async ({ request }) => {
    for (const free of ['phone', 'Player-001', 'quick otter', 'Quick Otter Extra', '<b>Hi</b>']) {
      const r = await request.post('/register', { data: { name: free, code: JOIN_CODE } });
      expect(r.status(), `free text ${JSON.stringify(free)}`).toBe(400);
    }
    // Nor does a hosted taxi's free text reach /state.
    const before = await (await request.get('/state')).json();
    expect(before.vehicles.some(v => v.name === 'phone'), 'no free-text taxi on /state').toBe(false);

    const name = await (await request.get('/name')).text();
    const ok = await request.post('/register', { data: { name, code: JOIN_CODE } });
    expect(ok.status(), `an offered name ${name}`).toBe(200);
    const { token } = await ok.json();
    expect((await request.post('/register', { data: { name, code: JOIN_CODE } })).status(), 'the same name, no token').toBe(409);
    const again = await request.post('/register', { data: { name, code: JOIN_CODE, token } });
    expect(again.status(), 'the same name with its token').toBe(200);
    expect((await again.json()).token).toBe(token);
  });

  test("the guide's join step gets its name from /name", async ({ page }) => {
    await page.goto('/workshop/04-join.html');
    const steps = await page.locator('pre code').first().textContent();
    expect(steps, 'the register command asks /name first').toMatch(/NAME=\$\(curl -s http:\/\/localhost:\d+\/name\)/);
    expect(steps, 'and registers with that name').toContain(`"name":"'"$NAME"'"`);
    expect(steps, 'no typed name left').not.toContain('YOUR-NAME');
  });
});
