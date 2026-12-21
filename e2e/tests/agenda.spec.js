// The home agenda's starts: a table with a column a start, and on the
// session's day the start that is on, by the session's clock and not the browser's. The local
// referee is started with one session, 12:00 for 45 minutes, on 2026-12-12 in Europe/Belgrade
// (playwright.config.js); swapStarts puts other starts into config.js to hold the table for more than one.
const { test, expect } = require('@playwright/test');
const path = require('node:path');
const SHOTS = path.resolve(__dirname, '../screenshots', process.env.BASE_URL ? new URL(process.env.BASE_URL).hostname : 'local');

const open = async (page, at) => {
  await page.clock.install({ time: new Date(at) });
  await page.goto('/workshop/');
};
const cells = page => page.locator('.starts tbody tr').evaluateAll(rows => rows.map(r =>
  [r.querySelector('.rstop').textContent, r.querySelector('strong').textContent, (r.querySelector('a') || { getAttribute: () => '' }).getAttribute('href'),
    ...[...r.querySelectorAll('td')].map(c => c.textContent)].join(' | ')));
// Which start is marked: its head (words and aria-current) and its cells have to agree.
const marked = page => page.locator('.starts').evaluate(t => ({
  heads: [...t.querySelectorAll('thead th[aria-current=time]')].map(h => h.innerText.replace(/\s+/g, ' ').toLowerCase()),
  cells: [...new Set([...t.querySelectorAll('td.on')].map(c => +c.dataset.start + 1))],
}));
const swapStarts = (page, to) => page.route('**/workshop/config.js', async r => {
  const body = await (await r.fetch()).text();
  if (!body.includes('"starts":"12:00"')) throw new Error('config.js has no starts: start the referee with -event-starts 12:00');
  await r.fulfill({ contentType: 'text/javascript', body: `${body}window.RUSH.starts = ${JSON.stringify(to.join(','))};\n` });
});

test('the agenda gives each step its time in each start', async ({ page }) => {
  await open(page, '2026-12-03T10:00:00Z');
  expect(await cells(page)).toEqual([
    '1 | Claim your credit | 01-credit.html | 12:00',
    '2 | Set up your project | 02-setup.html | 12:08',
    '3 | Deploy the stock car | 03-deploy.html | 12:18',
    '4 | Join the game | 04-join.html | 12:24',
    ' | Your taxi is on the streets |  | 12:30',
  ]);
  const sub = page.locator('#agenda-head .sub');
  await expect(sub).toHaveText('One session, at 12:00. It takes 45 minutes.', { useInnerText: true });
  // One session, 12:00. No time is set for the game to stop (CREDIT.gameEnds is empty), so the page names none.
  const whole = await page.locator('main').innerText();
  expect(whole, 'the page names a time the game stops').not.toContain('The game and this guide stop at');
  for (const gone of ['11:30', 'Three starts']) expect(whole, `the page still says ${gone}`).not.toContain(gone);
  // The local referee gives no -credit-lasts, so the page names no length for the credit.
  expect(whole, 'the page names a length for the credit nobody set').not.toContain('Your credit lasts');
  // The agenda holds steps only; the pages off the route stay one click away, in the menu and on
  // the cards, each under one name.
  await expect(page.locator('#agenda li .rstop')).toHaveText(['5', '6']);
  await expect(page.locator('#agenda li .when b')).toHaveText(['later', 'later']);
  const menu = page.locator('#more-pages a');
  await expect(menu).toHaveText(['Dispatch and taxi', 'Write a car', 'Scoring', 'Help', 'Glossary']);
  expect(await menu.evaluateAll(l => l.map(a => a.getAttribute('href')))).toEqual(['referee-and-taxi.html', 'own-car.html', 'day-board.html', 'troubleshooting.html', 'glossary.html']);
  await expect(page.locator('.refs a[href="own-car.html"] h3')).toHaveText('Write your own car→');
  await expect(page.locator('main a[href="day-board.html"]')).toHaveCount(1);
  await expect(page.locator('main a[href="own-car.html"]')).toHaveCount(1);
  await expect(page.locator('.refs a[href="referee-and-taxi.html"] h3')).toHaveText('The dispatch and your taxi→');
  await expect(page.locator('main a[href="referee-and-taxi.html"]')).toHaveCount(1);
});

// How long the credit lasts is the referee's -credit-lasts, through config.js: set, the home page
// and step 1 say it; step 1 says where to look either way.
test('the credit lasts as long as the setting says', async ({ page }) => {
  await page.route('**/workshop/config.js', async r => {
    const body = await (await r.fetch()).text();
    await r.fulfill({ contentType: 'text/javascript', body: `${body}window.RUSH.creditLasts = '6 hours';\n` });
  });
  await open(page, '2026-12-03T10:00:00Z');
  await expect(page.locator('main')).toContainText('Your credit lasts 6 hours from when you claim it.', { useInnerText: true });
  await page.goto('/workshop/01-credit.html');
  await expect(page.locator('main')).toContainText('Your credit lasts 6 hours from when you claim it. The claim page says when yours ends.', { useInnerText: true });
});
test('without the setting, step 1 sends attendees to the claim page', async ({ page }) => {
  await page.goto('/workshop/01-credit.html');
  const main = page.locator('main');
  await expect(main).not.toContainText('Your credit lasts', { useInnerText: true });
  await expect(main).toContainText('The credit must be used before it expires. The claim page says when yours ends.', { useInnerText: true });
});

// The referee's service account, which every deploy passes (RUSH_REFEREE_SA), is what steps 3
// and 5 tell attendees to grant: the real account, never the placeholder.
test('steps 3 and 5 name the referee\'s service account', async ({ page }) => {
  const SA = 'referee@rush-test.iam.gserviceaccount.com';
  await page.route('**/workshop/config.js', async r => {
    const body = await (await r.fetch()).text();
    await r.fulfill({ contentType: 'text/javascript', body: `${body}window.RUSH.refereeSa = '${SA}';\n` });
  });
  for (const [step, role] of [['03-deploy.html', 'roles/run.viewer'], ['05-tune.html', 'roles/run.invoker']]) {
    await page.goto(`/workshop/${step}`);
    const code = (await page.locator('pre code').allTextContents()).join('\n');
    expect(code, `${step} grants the account ${role}`).toContain(`--member "serviceAccount:${SA}" \\\n  --role ${role}`);
    expect(code, `${step} still shows the placeholder`).not.toContain('REFEREE-ACCOUNT-ON-THE-SCREEN');
  }
});

// Staying on: the page says until when a seat is kept, from the
// last start, and uses no word it did not give: no "talk", no "slot", no "90 minutes", no "if there are seats".
test('staying on: the seat is kept until the session ends', async ({ page }) => {
  await open(page, '2026-12-03T10:00:00Z');
  const after = page.locator('main > .content').nth(1);
  await expect(after.locator('.sub')).toHaveText('If you want more, you choose.');
  await expect(after.locator('h3 + p').first()).toHaveText(/^Keep your seat until 12:45 and go on: tune your\s+car in step 5, ask Gemini for advice in step 6, or write your own car\.$/);
  for (const gone of ['skip one talk', 'next slot', '90 minutes', 'as long as there are seats']) await expect(page.locator('main')).not.toContainText(gone);
});
test('staying on, with other starts: the time follows them', async ({ page }) => {
  await swapStarts(page, ['11:30', '12:15']);
  await open(page, '2026-12-03T10:00:00Z');
  await expect(page.locator('main > .content').nth(1).locator('h3 + p').first()).toContainText('Keep your seat until 13:00 and go on');
  await expect(page.locator('#agenda-head .sub')).toHaveText('Two starts: 11:30 and 12:15. Each takes 45 minutes. Join any one.', { useInnerText: true });
});
test('staying on, with no guided starts: no time is given', async ({ page }) => {
  await swapStarts(page, []);
  await open(page, '2026-12-03T10:00:00Z');
  await expect(page.locator('main > .content').nth(1).locator('h3 + p').first()).toContainText('Keep your seat and go on: tune', { useInnerText: true });
});

// The session's zone is an hour ahead of UTC on the day.
const CASES = [
  ['the day before', '2026-12-11T10:45:00Z', '', 0],
  ['the last second of the day before', '2026-12-11T22:59:59Z', '', 0],
  ['the first second of the day', '2026-12-11T23:00:00Z', 'The session starts at 12:00.', 0],
  ['just before the session', '2026-12-12T10:59:59Z', 'The session starts at 12:00.', 0],
  ['the session starts', '2026-12-12T11:00:00Z', 'The session is on now.', 1],
  ['the last second of the session', '2026-12-12T11:44:59Z', 'The session is on now.', 1],
  ['after the session', '2026-12-12T11:45:00Z', 'The session is over. These pages stay, for working on your own.', 0],
  ['the day after', '2026-12-12T23:00:00Z', '', 0],
];
for (const timezoneId of ['Europe/Belgrade', 'America/Los_Angeles', 'Pacific/Auckland']) {
  test.describe(`a browser in ${timezoneId}`, () => {
    test.use({ timezoneId });
    for (const [name, at, line, on] of CASES) {
      test(name, async ({ page }) => {
        await open(page, at);
        await expect(page.locator('.starts')).toBeVisible();
        const now = page.locator('.starts-now');
        if (line) await expect(now).toHaveText(line); else await expect(now).toBeHidden();
        expect(await marked(page)).toEqual(on ? { heads: ['session on now'], cells: [on] } : { heads: [], cells: [] });
      });
    }
  });
}

// "Start" is a guided start and nothing else: the route's first stop is the home page and says so.
test('the first stop of the route is named Home, on the day too', async ({ page }) => {
  await open(page, '2026-12-12T11:05:00Z');
  await expect(page.locator('.strip a.home')).toHaveText('Home');
  await expect(page.locator('.starts-now')).toHaveText('The session is on now.');
  await page.goto('/workshop/01-credit.html');
  await expect(page.locator('.pn .prev b')).toHaveText('Home');
});

test('a gap between two starts says the next one', async ({ page }) => {
  await swapStarts(page, ['11:00', '12:15']);
  await open(page, '2026-12-12T11:05:00Z');
  await expect(page.locator('.starts-now')).toHaveText('Next start 12:15.');
  expect(await marked(page)).toEqual({ heads: [], cells: [] });
});

test('the line follows the clock while the page is open', async ({ page }) => {
  await open(page, '2026-12-12T11:44:50Z');
  await expect(page.locator('.starts-now')).toHaveText('The session is on now.');
  await page.clock.runFor(25000);
  await expect(page.locator('.starts-now')).toHaveText('The session is over. These pages stay, for working on your own.');
  expect(await marked(page)).toEqual({ heads: [], cells: [] });
});

const OLD = ['start', '+8 min', '+18 min', '+24 min', '+30 min', 'later', 'later'];
test('no starts brings back the agenda of one start', async ({ page }) => {
  await swapStarts(page, []);
  await open(page, '2026-12-12T11:05:00Z');
  await expect(page.locator('.starts, .starts-now')).toHaveCount(0);
  await expect(page.locator('#agenda .when b')).toHaveText(OLD);
  await expect(page.locator('#agenda-head [data-unless=starts]')).toBeVisible();
  await expect(page.locator('#agenda-head [data-if=starts]')).toBeHidden();
});

test('GUIDE_START (-guide-start) wins over the starts', async ({ page }) => {
  await page.route('**/workshop/config.js', r => r.fulfill({ contentType: 'text/javascript', body: "window.RUSH = { start: '10:00' };" }));
  await open(page, '2026-12-12T11:05:00Z');
  await expect(page.locator('.starts, .starts-now')).toHaveCount(0);
  await expect(page.locator('#agenda .when b')).toHaveText(['10:00', '10:08', '10:18', '10:24', '10:30', ...OLD.slice(5)]);
});

// Readable at every width: the page never scrolls sideways, and neither does the table in it.
for (const [device, viewport] of Object.entries({ phone: { width: 390, height: 844 }, laptop: { width: 1440, height: 900 }, projector: { width: 1920, height: 1080 } })) {
  for (const colorScheme of ['light', 'dark']) {
    for (const [name, at] of [['on', '2026-12-12T11:10:00Z'], ['off', '2026-12-03T10:00:00Z']]) {
      test(`the agenda fits a ${device}, ${colorScheme}, highlight ${name}`, async ({ page }) => {
        await page.setViewportSize(viewport);
        await page.emulateMedia({ colorScheme });
        await open(page, at);
        await page.evaluate(() => document.fonts.ready);
        const over = sel => page.locator(sel).first().evaluate(e => e.scrollWidth - e.clientWidth);
        expect(await over('html')).toBeLessThanOrEqual(0);
        expect(await over('.content .table')).toBeLessThanOrEqual(0);
        await page.locator('#agenda-head').evaluate(e => e.scrollIntoView({ behavior: 'instant' }));
        await page.screenshot({ path: path.join(SHOTS, `agenda-${name}_${device}_${colorScheme}.png`) });
      });
    }
  }
}

// The route down the step column: four legs, each in the colour the same leg has in the top bar, none
// after the last row. The bar's first leg runs from Home to stop 1; the table starts at stop 1, so its
// legs are the bar's second to fifth.
// each from the middle of one ring to the middle of the next.
const legs = page => page.locator('.starts tbody tr').evaluateAll(rows => rows.map((r, i) => {
  const th = r.querySelector('th'), s = getComputedStyle(th, '::before');
  if (s.display === 'none' || s.content === 'none') return null;
  const mid = b => [b.left + b.width / 2, b.top + b.height / 2], box = th.getBoundingClientRect();
  const a = mid(r.querySelector('.rstop').getBoundingClientRect()), b = mid(rows[i + 1].querySelector('.rstop').getBoundingClientRect());
  const x = box.left + parseFloat(s.left) + parseFloat(s.width) / 2, y = box.top + parseFloat(s.top);
  return { colour: s.backgroundColor, off: Math.max(Math.abs(x - a[0]), Math.abs(x - b[0]), Math.abs(y - a[1]), Math.abs(y + parseFloat(s.height) - b[1])) };
}));
for (const [device, width] of [['phone', 390], ['laptop', 1440], ['projector', 1920]]) {
  test(`the route runs down the step column, ${device}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await open(page, '2026-12-03T10:00:00Z');
    const bar = await page.locator('.strip .leg').evaluateAll(l => l.slice(0, 5).map(e => getComputedStyle(e).backgroundColor));
    expect(bar).toEqual(['rgb(66, 133, 244)', 'rgb(234, 67, 53)', 'rgb(251, 188, 4)', 'rgb(52, 168, 83)', 'rgb(66, 133, 244)']);
    const got = await legs(page);
    expect(got.map(l => l && l.colour)).toEqual([...bar.slice(1), null]);
    // and the drawn map agrees: its second leg, from stop 1 to stop 2, is the bar's second
    const map = await page.locator('.map .legs path').evaluateAll(l => l.slice(0, 5).map(e => getComputedStyle(e).stroke));
    expect(map).toEqual(bar);
    for (const l of got.slice(0, 4)) expect(l.off, 'px from the middle of a ring').toBeLessThanOrEqual(2);
  });
}
test('with forced colours the route is still drawn', async ({ page }) => {
  await page.emulateMedia({ forcedColors: 'active' });
  await open(page, '2026-12-12T11:10:00Z');
  const got = await legs(page);
  const ground = await page.locator('body').evaluate(e => getComputedStyle(e).backgroundColor);
  expect(got.slice(0, 4).every(l => l && l.colour !== ground)).toBe(true);
  await page.locator('#agenda-head').evaluate(e => e.scrollIntoView({ behavior: 'instant' }));
  await page.screenshot({ path: path.join(SHOTS, 'agenda-on_laptop_forced-colours.png') });
});
