// The guide follows the referee's switches: config.js says what is on, stood
// in for here, and each sentence about a switch shows only while that switch is on. And the home
// page's and the style page's row of figures: three, filling the row at every width.
const { test, expect } = require('@playwright/test');

const ON = { game: 'X', speed: '1.1 minus your answer time in seconds', speedFloor: '0.3', window: '30', events: 'on' };
const config = (page, rush) => page.route('**/workshop/config.js', r =>
  r.fulfill({ contentType: 'text/javascript', body: `window.RUSH = ${JSON.stringify(rush)};` }));
const text = async page => (await page.locator('#main').innerText()).replace(/\s+/g, ' ');

// page, the switch, what it says while that switch is on
const SAYS = [
  ['', 'speed', 'A fast answer earns more on each fare.'],
  ['', 'window', 'It ranks the points of the last 30 minutes.'],
  ['04-join.html', 'events', "The game records your taxi's moves under its game name: its answer times, its fares and what it pays."],
  ['05-tune.html', 'speed', 'each fare is multiplied by 1.1 minus your answer time in seconds. That factor never goes below 0.3.'],
  ['05-tune.html', 'speed', 'A faster car may take a passenger first, and each fare pays less'],
  ['day-board.html', 'speed', 'each fare is also multiplied by 1.1 minus your answer time in seconds. That factor never goes below 0.3.'],
  ['day-board.html', 'window', 'The big screen ranks the cars on Cloud Run by the points of the last 30 minutes.'],
  ['day-board.html', 'window', 'Points older than 30 minutes drop off the board.'],
  ['day-board.html', 'window', 'after 30 minutes in the game you are ranked on the same minutes as everyone.'],
  ['day-board.html', 'window', 'A car that loses more than it earns in those minutes shows a minus.'],
];
const OFF = [
  ['day-board.html', 'The big screen ranks every car on Cloud Run by its total score: the fares it earned, minus what it costs to run.'],
];

// All on, all off, and each alone: a page says what is on and nothing else.
for (const on of ['speed window events', '', 'speed', 'window', 'events']) {
  test(`the guide with on: ${on || 'nothing'}`, async ({ page }) => {
    const rush = { game: 'X' };
    for (const k of Object.keys(ON)) if (on.includes(k.replace('Floor', ''))) rush[k] = ON[k];
    await config(page, rush);
    for (const p of ['', '04-join.html', '05-tune.html', 'day-board.html']) {
      await page.goto('/workshop/' + p);
      const t = await text(page);
      for (const [where, sw, s] of SAYS.filter(x => x[0] === p)) {
        if (on.includes(sw)) expect(t, where).toContain(s); else expect(t, where).not.toContain(s);
      }
      for (const [, s] of OFF.filter(x => x[0] === p)) {
        if (on.includes('window')) expect(t).not.toContain(s); else expect(t).toContain(s);
      }
      expect(t).not.toMatch(/a speed factor|a floor|last few|older than a few|after a few/);
    }
  });
}

for (const [device, width] of [['phone', 390], ['small phone', 320], ['laptop', 1440], ['projector', 1920]]) {
  for (const url of ['/workshop/', '/style/']) {
    test(`three figures fill the row: ${url} on a ${device}`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto(url);
      await page.evaluate(() => document.fonts.ready);
      const r = await page.locator('.readout').first().evaluate(e => {
        const box = e.getBoundingClientRect(), b = [...e.children].map(c => c.getBoundingClientRect());
        return { n: b.length, tops: new Set(b.map(x => Math.round(x.top))).size, gap: Math.abs(box.right - b[b.length - 1].right),
          wide: Math.max(...b.map(x => x.width)) - Math.min(...b.map(x => x.width)),
          over: [...e.querySelectorAll('span, b')].filter(x => x.scrollWidth > x.clientWidth).length,
          lines: new Set([...e.querySelectorAll('span')].map(x => x.getBoundingClientRect().height)).size };
      });
      expect(r.n).toBe(3);
      expect(r.tops, 'one row').toBe(1);
      expect(r.gap, 'no empty place').toBeLessThan(1);
      expect(r.wide, 'equal boxes').toBeLessThan(1);
      expect(r.over, 'no label cut').toBe(0);
      expect(r.lines, 'labels on one line each').toBe(1);
    });
  }
}
