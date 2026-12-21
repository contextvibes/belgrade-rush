// The home page between a phone and a laptop: the
// drawn map keeps its laptop size, and the car readout comes after the last section, where a
// visitor may have a car to ask about.
const { test, expect } = require('@playwright/test');
const path = require('node:path');
const SHOTS = path.resolve(__dirname, '../screenshots', process.env.BASE_URL ? new URL(process.env.BASE_URL).hostname : 'local');

const open = async (page, width) => {
  await page.setViewportSize({ width, height: 900 });
  await page.goto('/workshop/');
  await page.evaluate(() => document.fonts.ready);
};
const ART = 520; // --art in tokens.css

for (const width of [641, 768, 1024, 1099]) {
  test(`at ${width} px the drawn map is no wider than on a laptop, and the page does not scroll sideways`, async ({ page }) => {
    await open(page, width);
    expect(await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--art')))).toBe(ART);
    const map = await page.locator('.hero .map').boundingBox();
    expect(map.width).toBeLessThanOrEqual(ART);
    expect(map.height).toBeLessThanOrEqual(ART * 440 / 560 + 1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: path.join(SHOTS, `home-top_${width}.png`) });
  });
}
test('on a phone the drawn map takes the column, as before', async ({ page }) => {
  await open(page, 390);
  const map = await page.locator('.hero .map').boundingBox(), hero = await page.locator('.hero').boundingBox();
  expect(Math.round(map.width)).toBe(Math.round(hero.width));
});
test('on a laptop the drawn map has its own column, as before', async ({ page }) => {
  await open(page, 1440);
  expect((await page.locator('.hero .map').boundingBox()).width).toBe(ART);
});

// Where the readout stands, on the page and in the order a keyboard meets it.
const place = page => page.evaluate(() => {
  const rail = document.getElementById('car'), box = e => e.getBoundingClientRect();
  const parts = [...document.querySelectorAll('main > *')].map(e => e.id === 'car' ? 'car' : e.className.split(' ')[0] || e.tagName.toLowerCase());
  const refs = box(document.querySelector('.refs')), agenda = box(document.getElementById('agenda-head')), after = box(document.getElementById('after-head'));
  return { parts, top: box(rail).top, left: box(rail).left, refsBottom: refs.bottom, agendaTop: agenda.top, afterTop: after.top, agendaRight: agenda.right,
    footTop: box(document.querySelector('footer')).top, bottom: box(rail).bottom };
});
for (const width of [390, 768, 1099]) {
  test(`at ${width} px the car readout comes after the last section of the home page`, async ({ page }) => {
    await open(page, width);
    const p = await place(page);
    expect(p.parts).toEqual(['hero', 'readout', 'wide', 'content', 'content', 'wide', 'car', 'foot']);
    expect(p.top, 'under the reference cards').toBeGreaterThanOrEqual(p.refsBottom);
    expect(p.bottom, 'above the footer').toBeLessThanOrEqual(p.footTop);
    expect(p.afterTop, '"After your 30 minutes" follows the agenda, nothing between').toBeLessThan(p.top);
  });
}
test('at 1100 px and wider the car readout stands beside the agenda, as before', async ({ page }) => {
  for (const width of [1100, 1440, 1920]) {
    await open(page, width);
    const p = await place(page);
    expect(p.parts, `${width} px`).toEqual(['hero', 'readout', 'wide', 'content', 'car', 'content', 'wide', 'foot']);
    expect(p.left, `${width} px: to the right of the agenda`).toBeGreaterThanOrEqual(p.agendaRight);
    expect(Math.abs(p.top - p.agendaTop), `${width} px: level with the agenda`).toBeLessThanOrEqual(40);
  }
});
test('the readout moves when the window is made narrow or wide, and keeps what was typed', async ({ page }) => {
  await open(page, 1440);
  await page.locator('#car input').fill('Quiet Otter');
  await page.setViewportSize({ width: 800, height: 900 });
  await expect.poll(async () => (await place(page)).parts.indexOf('car')).toBe(6);
  await expect(page.locator('#car input')).toHaveValue('Quiet Otter');
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect.poll(async () => (await place(page)).parts.indexOf('car')).toBe(4);
});
test('on a step the readout keeps its place under the text at every width', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/workshop/04-join.html');
  expect(await page.evaluate(() => [...document.querySelectorAll('main > *')].map(e => e.id || e.className.split(' ')[0]))).toEqual(['content', 'car', 'foot']);
});
