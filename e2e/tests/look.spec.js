// The look's own checks, on the style page (/style/), which draws every part of the guide, and on the
// pages a rule here is about. docs/style-guide.md has the rules.
const { test, expect } = require('@playwright/test');

// With forced colours the browser drops every fill. The route is still drawn, in the top bar and down
// the agenda's list, and a done stop and the stop you are on still differ from an open one.
test('with forced colours the route and its states are still drawn', async ({ page }) => {
  await page.emulateMedia({ forcedColors: 'active' });
  await page.goto('/style/');
  const ground = await page.locator('body').evaluate(e => getComputedStyle(e).backgroundColor);
  const bg = (sel, pseudo) => page.locator(sel).evaluateAll((els, p) => els.map(e => getComputedStyle(e, p || undefined).backgroundColor), pseudo);
  const legs = await bg('.strip .leg');
  expect(legs).toHaveLength(7);
  for (const c of [...legs, ...await bg('.strip .end'), ...await bg('.line li.done', '::before'), ...await bg('.line li.now', '::before'),
    ...await bg('.line .terminus .rstop')]) expect(c, 'a leg or the end of the line').not.toBe(ground);
  const open = (await bg('.strip a:not(.done):not([aria-current]):not(.home)'))[0];
  const done = (await bg('.strip a.done'))[0], here = (await bg('.strip a[aria-current]'))[0];
  expect(open, 'an open stop keeps the ground').toBe(ground);
  expect(done, 'a done stop has a fill').not.toBe(ground);
  expect(here, 'the stop you are on has a fill').not.toBe(ground);
  expect(done, 'done and current differ').not.toBe(here);
  for (const sel of ['.strip a.done', '.strip a[aria-current]', '.line .done .rstop', '.starts .done .rstop']) {
    const [b, c] = await page.locator(sel).first().evaluate(e => [getComputedStyle(e).backgroundColor, getComputedStyle(e).color]);
    expect(c, `${sel}: its number reads on its fill`).not.toBe(b);
  }
});

// A chip of inline code stays whole on one line and inside its column, on every page of the guide and
// at a phone's two widths. A chip too long for that belongs in a command block.
const fs = require('node:fs');
const path = require('node:path');
const GUIDE = fs.readdirSync(path.resolve(__dirname, '../../cmd/referee/web/workshop')).filter(f => f.endsWith('.html')).sort()
  .map(f => `/workshop/${f === 'index.html' ? '' : f}`);
for (const width of [360, 390]) {
  test(`inline code stays whole and in its column at ${width} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    let chips = 0;
    for (const url of [...GUIDE, '/style/']) {
      await page.goto(url, { waitUntil: 'networkidle' });
      await page.evaluate(() => document.fonts.ready);
      const r = await page.evaluate(() => {
        document.querySelectorAll('details').forEach(d => { d.open = true; });
        const out = { chips: 0, cut: [], over: [], html: document.documentElement.scrollWidth - document.documentElement.clientWidth };
        document.querySelectorAll(':not(pre) > code').forEach(c => {
          const rects = c.getClientRects();
          if (!rects.length) return;
          out.chips++;
          if (rects.length > 1) out.cut.push(c.textContent);
          let host = c.parentElement;
          while (getComputedStyle(host).display === 'inline') host = host.parentElement;
          if (c.getBoundingClientRect().right > host.getBoundingClientRect().right + 0.5) out.over.push(c.textContent);
        });
        return out;
      });
      chips += r.chips;
      expect(r.cut, `${url}: chips cut over two lines`).toEqual([]);
      expect(r.over, `${url}: chips that run out of their column`).toEqual([]);
      expect(r.html, `${url}: the page scrolls sideways`).toBeLessThanOrEqual(0);
    }
    expect(chips, 'the test found the chips').toBeGreaterThan(50);
  });
}

// On a phone a start's head keeps to two lines ("Start 2" over "on now" or its time), with a start on
// and with none on, and the table still fits the page: nothing scrolls sideways.
for (const width of [360, 390]) for (const [state, at] of [['a start on', '2026-12-12T11:10:00Z'], ['no start on', '2026-12-03T10:00:00Z']]) {
  test(`a start's head is two lines at ${width} px, with ${state}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    await page.clock.install({ time: new Date(at) });
    await page.goto('/workshop/', { waitUntil: 'networkidle' });
    await page.evaluate(() => document.fonts.ready);
    const r = await page.evaluate(() => {
      // the lines of text in a head: the tops of its text's own boxes, not of the elements around them
      const lines = el => { const tops = new Set(), w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
        for (let n = w.nextNode(); n; n = w.nextNode()) { const g = document.createRange(); g.selectNodeContents(n);
          for (const q of g.getClientRects()) if (q.width > 0) tops.add(Math.round(q.top)); }
        return tops.size; };
      const over = el => el.scrollWidth - el.clientWidth;
      const heads = [...document.querySelectorAll('.starts thead th')].filter(h => h.textContent.trim());
      return { heads: heads.map(h => [h.innerText.replace(/\s+/g, ' '), lines(h)]), on: document.querySelectorAll('.starts thead .on').length,
        html: over(document.documentElement), table: over(document.querySelector('.starts').parentElement),
        right: Math.max(...heads.map(h => h.getBoundingClientRect().right)), view: document.documentElement.clientWidth };
    });
    expect(r.heads.length, 'the starts have heads').toBeGreaterThanOrEqual(1);
    expect(r.on, state).toBe(state === 'a start on' ? 1 : 0);
    for (const [text, n] of r.heads) expect(n, `"${text}" takes ${n} lines`).toBeLessThanOrEqual(2);
    expect(r.html, 'the page scrolls sideways').toBeLessThanOrEqual(0);
    expect(r.table, 'the table scrolls sideways').toBeLessThanOrEqual(0);
    expect(r.right, 'a head runs out of the page').toBeLessThanOrEqual(r.view);
  });
}
