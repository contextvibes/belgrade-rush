// The top bar counts the steps of the 30-minute start, the number the home page and the host give
// ("Steps 04", "Four steps, 30 minutes"); the two steps after it are not in the count.
const { test, expect } = require('@playwright/test');

test.use({ viewport: { width: 1440, height: 900 } });
const done = { total: 2, ticked: [0, 1] };
const tick = (page, ids) => page.addInitScript(([list, value]) => {
  for (const id of list) localStorage.setItem('rush.w.' + id, value);
}, [ids, JSON.stringify(done)]);

test('nothing ticked: none of the four is done', async ({ page }) => {
  await page.goto('/workshop/');
  await expect(page.locator('.strip .count')).toHaveText('0 of 4 done');
  await expect(page.locator('.strip')).toHaveAttribute('aria-label', 'The 4 steps of the 30-minute start, and 2 for after it');
  await expect(page.locator('.readout b').first()).toHaveText('04');
});

test('the four steps of the start ticked: four of four', async ({ page }) => {
  await tick(page, ['credit', 'setup', 'deploy', 'join']);
  await page.goto('/workshop/');
  await expect(page.locator('.strip .count')).toHaveText('4 of 4 done');
  await expect(page.locator('.strip a.done')).toHaveCount(4);
});

// Someone who ticked steps 5 and 6 before this change keeps both: the stops stay green and say
// done, and the count never passes four.
test('steps 5 and 6 ticked from before: their stops stay done, the count stays of four', async ({ page }) => {
  await tick(page, ['credit', 'tune', 'ai']);
  await page.goto('/workshop/');
  await expect(page.locator('.strip .count')).toHaveText('1 of 4 done');
  await expect(page.locator('.strip a.later.done')).toHaveCount(2);
  await expect(page.locator('.strip a.later').first()).toHaveAttribute('aria-label', 'Step 5: Trade cheap, fast and good, after the 30-minute start, done');

  await tick(page, ['setup', 'deploy', 'join']);
  await page.reload();
  await expect(page.locator('.strip .count')).toHaveText('4 of 4 done');
  await expect(page.locator('.strip a.done')).toHaveCount(6);
});

test('a step says which of the four it is; a later step says only its number', async ({ page }) => {
  await page.goto('/workshop/04-join.html');
  await expect(page.locator('.step-head .meta')).toHaveText('Step 4 of 4 · 6 min');
  await page.goto('/workshop/05-tune.html');
  await expect(page.locator('.step-head .meta')).toHaveText('Step 5 · about 8 min · after the 30-minute start');
});
