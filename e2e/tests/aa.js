// WCAG AA, measured in the browser: every visible element with text of
// its own, its colour against the first opaque ground behind it. Large text (24 px, or 18.66 px
// bold) needs 3:1, the rest 4.5:1. A ground with an image or a gradient is not read: the pages
// have none.
const { expect } = require('@playwright/test');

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
    if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
    if (![...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim())) continue;
    const cs = getComputedStyle(el), px = parseFloat(cs.fontSize);
    const large = px >= 24 || (+cs.fontWeight >= 700 && px >= 18.66);
    out.push({ text: el.textContent.trim().slice(0, 24), ratio: Math.round(ratio(rgb(cs.color).slice(0, 3), ground(el)) * 100) / 100, need: large ? 3 : 4.5 });
  }
  return out;
}, root);

const lowest = list => list.reduce((m, x) => (x.ratio / x.need < m.ratio / m.need ? x : m));

// Every text under root meets AA; the count and the lowest are printed for the record.
async function expectAA(page, root, what) {
  const list = await audit(page, root);
  expect(list.length, `${what}: texts read`).toBeGreaterThan(0);
  const low = lowest(list);
  console.log(`${what}: ${list.length} texts, the lowest ${low.ratio}:1 ("${low.text}", needs ${low.need})`);
  for (const x of list) expect(x.ratio, `${what}: "${x.text}"`).toBeGreaterThanOrEqual(x.need);
  return low;
}

// The contrast of two CSS colours.
const contrast = (page, a, b) => page.evaluate(([a, b]) => {
  const rgb = s => (s.match(/[\d.]+/g) || []).map(Number);
  const lin = c => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; };
  const lum = ([r, g, b]) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
  const x = lum(rgb(a)), y = lum(rgb(b));
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}, [a, b]);

// The page's ground: the first opaque background from body up.
const pageGround = page => page.evaluate(() => {
  for (let e = document.body; e; e = e.parentElement) { const c = getComputedStyle(e).backgroundColor; if (c !== 'rgba(0, 0, 0, 0)') return c; }
  return 'rgb(255, 255, 255)';
});

module.exports = { audit, expectAA, contrast, pageGround };
