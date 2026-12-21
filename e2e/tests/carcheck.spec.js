// "Is my car answering?" is for the car a person deploys, not for a hosted taxi, and the two are kept
// apart in the browser's storage: a hosted taxi's name gets one plain line,
// and the join page's stored name does not fill the guide's box.
const { test, expect } = require('@playwright/test');

const STATE = { vehicles: [
  { id: 'a', name: 'Phone', class: 'hosted', score: 5, deliveries: 1, latency_ms: 3, asks: 4, timeouts: 0 },
  { id: 'b', name: 'Car', class: 'own', score: 9, deliveries: 2, latency_ms: 40, asks: 4, timeouts: 0 },
] };

test('a hosted taxi is refused, an own taxi is read, and the join page\'s name is not used', async ({ page }) => {
  await page.route('**/state', r => r.fulfill({ json: STATE }));
  await page.addInitScript(() => localStorage.setItem('rush.name', 'Phone'));
  await page.goto('/workshop/01-credit.html');
  const input = page.locator('#car input');
  await expect(input).toHaveValue('');
  await input.fill('phone');
  await page.locator('#car button').click();
  await expect(page.locator('#car .verdict')).toContainText('That is a hosted taxi; this check is for the taxi you deploy yourself.');
  await expect(page.locator('#car .nums')).toBeHidden();
  await input.fill('Car');
  await page.locator('#car button').click();
  await expect(page.locator('#car .verdict')).toContainText('Answering in time');
  expect(await page.evaluate(() => localStorage.getItem('rush.car'))).toBe('Car');
});
