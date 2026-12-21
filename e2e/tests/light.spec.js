// The light big screen, in the style of normal Google Maps ("Google's plain look"). The big screen, intro and main, is light whatever the device says; the map
// is Google's standard map (no colour style, no map id); every text on it meets WCAG AA on what is
// behind it; a taxi's colour keeps 3:1 against white on the board and the map; the QR code stays
// dark on light with its quiet zone. The stand-in map draws no tiles: its ground is the page's own
// light grey, so what the real tiles do to the markers is not measured here.
const { test, expect } = require('@playwright/test');
const { FAKE_MAPS } = require('./fakemaps');

const JOIN_CODE = process.env.JOIN_CODE || 'e2e';
const SCREEN = `/?code=${encodeURIComponent(JOIN_CODE)}`;
// The stand-in map, which also keeps the options the page made the map with.
const RECORDING = FAKE_MAPS.replace('window.__mapsReady();',
  'const M0 = window.google.maps.Map; window.google.maps.Map = class extends M0 { constructor(e, o) { super(e, o); window.__mapOptions = o; } }; window.__mapsReady();');

// 34 taxis with ordinary names, so the colours cover many hues; honks[id] is a honk count.
const NAMES = ['Radiant Hedgehog', 'Quiet Falcon', 'Amber Lynx', 'Swift Marten', 'Gentle Stoat', 'Brave Otter', 'Lucky Heron', 'Calm Badger',
  'Bold Puffin', 'Sunny Gecko', 'Rapid Ibex', 'Clever Crane', 'Mellow Tapir', 'Jolly Newt', 'Keen Osprey', 'Witty Lemur', 'Noble Bison',
  'Happy Koala', 'Frosty Moose', 'Proud Walrus', 'Zesty Finch', 'Merry Quail', 'Shy Ocelot', 'Tidy Wombat', 'Wild Jackal', 'Fair Dingo',
  'Kind Raven', 'Neat Hyena', 'Vivid Egret', 'Hardy Mink', 'Lively Yak', 'Sly Fox', 'Grand Eel', 'Spry Kudu'];
const state = (honks = {}) => ({ grid: { w: 400, h: 300 }, speedup: 20, routes: 'google', passengers: [{ from: 'a' }, { from: 'a' }],
  landmarks: [{ id: 'a', name: 'Kalemegdan', lat: 44.823, lng: 20.450 }, { id: 'b', name: 'Slavija', lat: 44.802, lng: 20.466 }],
  vehicles: NAMES.map((name, i) => ({ id: 'v' + i, name, class: i < 8 ? 'own' : 'hosted', lat: 44.80 + 0.0007 * i, lng: 20.45 + 0.0005 * i,
    score: 4000 - 90 * i, deliveries: 30 - (i % 9), timeouts: 0, asks: 300, latency_ms: 120, carrying: i % 3 === 0, private: i === 0,
    horn: 'car', ...(honks['v' + i] ? { honk: honks['v' + i] } : {}),
    ...(i < 8 ? { cost: { per_min: 25, band: 'near', factor: 1, over: false, readable: true } } : {}) })) });

// Every element with text of its own under root, visible: its colour against the first opaque
// ground behind it, and what WCAG AA asks (3 for large text, 4.5 for the rest).
const audit = (page, root) => page.evaluate(sel => {
  const rgb = s => (s.match(/[\d.]+/g) || []).map(Number);
  const lin = c => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; };
  const lum = ([r, g, b]) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
  const ground = el => {
    for (let e = el; e; e = e.parentElement) { const c = rgb(getComputedStyle(e).backgroundColor); if (c.length === 3 || c[3] > 0.9) return c.slice(0, 3); }
    return [255, 255, 255];
  };
  const out = [];
  for (const el of document.querySelectorAll(`${sel}, ${sel} *`)) {
    if (!el.checkVisibility()) continue;
    if (![...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim())) continue;
    const cs = getComputedStyle(el), px = parseFloat(cs.fontSize);
    const large = px >= 24 || (+cs.fontWeight >= 700 && px >= 18.66);
    out.push({ text: el.textContent.trim().slice(0, 24), ratio: Math.round(ratio(rgb(cs.color).slice(0, 3), ground(el)) * 100) / 100, need: large ? 3 : 4.5 });
  }
  return out;
}, root);
const lowest = list => list.reduce((m, x) => (x.ratio / x.need < m.ratio / m.need ? x : m));
const expectAA = (list, what) => {
  expect(list.length, `${what}: texts read`).toBeGreaterThan(0);
  const low = lowest(list);
  console.log(`${what}: ${list.length} texts, the lowest ${low.ratio}:1 ("${low.text}", needs ${low.need})`);
  for (const x of list) expect(x.ratio, `${what}: "${x.text}"`).toBeGreaterThanOrEqual(x.need);
};
const contrast = (page, a, b) => page.evaluate(([a, b]) => {
  const rgb = s => (s.match(/[\d.]+/g) || []).map(Number);
  const lin = c => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; };
  const lum = ([r, g, b]) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
  const x = lum(rgb(a)), y = lum(rgb(b));
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}, [a, b]);

async function room(page) {
  const now = { honks: {} };
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stand-in' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: RECORDING }));
  await page.route('**/state', r => r.fulfill({ json: state(now.honks) }));
  await page.route('**/question', r => r.fulfill({ json: { id: 3, taxi: 'Radiant Hedgehog', text: 'Is a region near the referee always faster?' } }));
  return now;
}

test.describe('the light big screen at 1920 x 1080', () => {
  test.use({ viewport: { width: 1920, height: 1080 }, colorScheme: 'dark' }); // the device says dark; the screen stays light

  test('the intro is light, its texts meet AA, and the QR code is dark on light with its quiet zone', async ({ page }) => {
    await room(page);
    await page.goto(SCREEN);
    await expect(page.locator('#intro')).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'day');
    const look = await page.evaluate(() => {
      const cs = sel => getComputedStyle(document.querySelector(sel));
      return { bg: cs('body').backgroundColor, ink: cs('#intro h1').color, btn: cs('#intro-next').backgroundColor, btnInk: cs('#intro-next').color,
        on: Object.fromEntries([...document.querySelectorAll('#intro .trade button')].map(b => {
          const t = b.querySelector('.track'), was = b.classList.contains('on'); t.style.transition = 'none'; b.classList.add('on'); const c = getComputedStyle(t).backgroundColor; b.classList.toggle('on', was); t.style.transition = ''; return [b.dataset.pick, c];
        })) };
    });
    console.log(`the intro: ${JSON.stringify(look)}`);
    expect(look.bg, 'a white page').toBe('rgb(255, 255, 255)');
    expect(look.ink, 'Google\'s dark grey text').toBe('rgb(32, 33, 36)');
    expect(look.btn, 'Google blue').toBe('rgb(26, 115, 232)');
    expect(look.btnInk).toBe('rgb(255, 255, 255)');
    // Each switch on in its own Google colour: Fast red, Cheap blue, Good green.
    expect(look.on, 'an on switch in its own colour').toEqual({ fast: 'rgb(234, 67, 53)', cheap: 'rgb(66, 133, 244)', good: 'rgb(52, 168, 83)' });
    expectAA(await audit(page, '#intro'), 'the intro');
    const qr = await page.evaluate(() => {
      const svg = document.getElementById('room-qr'), n = +svg.getAttribute('viewBox').split(' ')[2], box = svg.querySelector('path').getBBox();
      return { n, x: box.x, y: box.y, right: box.x + box.width, bottom: box.y + box.height,
        ground: getComputedStyle(svg.querySelector('.q-ground')).fill, dark: getComputedStyle(svg.querySelector('.q-dark')).fill };
    });
    const r = await contrast(page, qr.ground, qr.dark);
    console.log(`the QR code: ${qr.dark} on ${qr.ground}, ${r.toFixed(2)}:1; modules from ${qr.x} to ${qr.right} of ${qr.n}`);
    expect(r, 'dark modules on a light ground').toBeGreaterThanOrEqual(15);
    for (const k of ['x', 'y']) expect(qr[k], 'a quiet zone of 4 modules').toBeGreaterThanOrEqual(4);
    for (const k of ['right', 'bottom']) expect(qr[k]).toBeLessThanOrEqual(qr.n - 4);
    await page.screenshot({ path: 'screenshots/local/light-intro_projector.png' });
  });

  test('the main screen is light on the standard Google map; the board, the banners and the taxis read', async ({ page }) => {
    const now = await room(page);
    await page.goto(`${SCREEN}#main`);
    await expect(page.locator('#board tr').first()).toBeVisible();
    await expect(page.locator('#question')).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'day');
    // The board rows a 1920x1080 screen shows whole, for the record: 8 before the mark.
    const rows = await page.evaluate(() => {
      const clip = el => { let b = innerHeight; for (let e = el.parentElement; e; e = e.parentElement) { const o = getComputedStyle(e).overflowY; if (o !== 'visible') b = Math.min(b, e.getBoundingClientRect().bottom); } return b; };
      return [...document.querySelectorAll('#board tr')].filter(r => { const x = r.getBoundingClientRect(); return x.height > 0 && x.top >= 0 && x.bottom <= clip(r) + 0.5; }).length;
    });
    console.log(`board rows shown whole at 1920x1080: ${rows}`);
    // The standard map: no map id, and no rule that colours; the rules left only hide.
    const opts = await page.evaluate(() => window.__mapOptions);
    console.log(`the map's options: ${JSON.stringify(opts.styles)}`);
    expect(opts.mapId, 'no map id').toBeUndefined();
    for (const rule of opts.styles || []) expect(rule.stylers, `${JSON.stringify(rule)} only hides`).toEqual([{ visibility: 'off' }]);
    // The panel: white cards with a soft shadow on a light grey stage (#F4F5F7).
    expect(await page.evaluate(() => ({ stage: getComputedStyle(document.getElementById('side')).backgroundColor,
      cards: [...new Set([...document.querySelectorAll('#side > .card')].map(e => getComputedStyle(e).backgroundColor))] })), 'white cards on the stage')
      .toEqual({ stage: 'rgb(244, 245, 247)', cards: ['rgb(255, 255, 255)'] });

    // A honk: the banner, and the taxi as its horn's vehicle, outlined in ink.
    now.honks = { v5: 1 };
    await expect(page.locator('#honk')).toHaveText(/Brave Otter honks!/);
    const horn = await page.locator('.fake-marker[data-title="Brave Otter"]').evaluate(e => ({ fill: e.dataset.shape, stroke: e.querySelector('path') && getComputedStyle(e.querySelector('path')).stroke }));
    console.log(`the honking taxi: ${JSON.stringify(horn)}`);
    expectAA(await audit(page, '#side'), 'the board');
    expectAA(await audit(page, '#question'), 'the picked question');
    expectAA(await audit(page, '#honk'), 'the honk');
    expectAA(await audit(page, '#foot'), 'the line');
    // The landmarks' names: ink with a white halo, on the map's ground.
    const label = await page.locator('.lm-label').first().evaluate(e => getComputedStyle(e).color);
    const mapGround = await page.locator('#map').evaluate(e => getComputedStyle(e).backgroundColor);
    const lr = await contrast(page, label, mapGround);
    console.log(`a landmark's name: ${label} on ${mapGround}, ${lr.toFixed(2)}:1`);
    expect(lr).toBeGreaterThanOrEqual(4.5);

    // Each taxi's colour keeps 3:1 against white, on the board and on the map.
    const swatches = await page.locator('#side .car').evaluateAll(l => l.map(e => getComputedStyle(e).backgroundColor));
    const dots = await page.locator('#map .fake-marker').evaluateAll(l => l.map(e => getComputedStyle(e).borderTopColor).filter(c => c !== 'rgba(0, 0, 0, 0)'));
    const ratios = [];
    for (const c of [...swatches, ...dots]) ratios.push(await contrast(page, c, 'rgb(255, 255, 255)'));
    console.log(`taxi colours: ${swatches.length} swatches and ${dots.length} dots, the lowest ${Math.min(...ratios).toFixed(2)}:1 against white`);
    expect(swatches.length).toBeGreaterThan(10);
    for (const r of ratios) expect(r, 'a taxi colour against white').toBeGreaterThanOrEqual(3);
    await page.screenshot({ path: 'screenshots/local/light-main_projector.png' });
  });
});

test.describe('the light big screen in the 800 px layout', () => {
  test.use({ viewport: { width: 800, height: 900 }, colorScheme: 'dark' });

  test('the main screen is light and its texts meet AA', async ({ page }) => {
    await room(page);
    await page.goto(`${SCREEN}#main`);
    await expect(page.locator('#board tr').first()).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe('rgb(255, 255, 255)');
    expectAA(await audit(page, '#side'), 'the board at 800 px');
    await page.screenshot({ path: 'screenshots/local/light-main_800.png', fullPage: true });
  });
});
