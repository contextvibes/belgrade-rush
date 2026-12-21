// A QR code of our own, so the big screen draws the room's join address with no other host and
// no library. ISO/IEC 18004: byte mode, error correction L,
// versions 1 to 9, which holds 230 bytes. Level L, the lowest, because the code is shown on a
// clean screen and never printed or scuffed: it buys a smaller code, so larger modules. qrMatrix(text) gives the modules, a row a list of
// true (dark) and false; null when the text is longer than that. qrPath(rows, quiet) gives one
// SVG path of the dark modules, moved in by the quiet zone. Numbers only go into the path:
// nothing of the text is ever written as markup.
function qrMatrix(text) {
  const data = [...new TextEncoder().encode(text)];
  // a version: error-correction codewords a block, blocks, data codewords a block, blocks holding one more
  // (level L; a version's rows sum to its codewords: 26, 44, 70, 100, 134, 172, 196, 242, 292)
  const V = [null, [7, 1, 19, 0], [10, 1, 34, 0], [15, 1, 55, 0], [20, 1, 80, 0], [26, 1, 108, 0],
    [18, 2, 68, 0], [20, 2, 78, 0], [24, 2, 97, 0], [30, 2, 116, 0]];
  const ALIGN = [null, [], [6, 18], [6, 22], [6, 26], [6, 30], [6, 34], [6, 22, 38], [6, 24, 42], [6, 26, 46]];
  let ver = 0, cap = 0;
  for (let v = 1; v < V.length && !ver; v++) {
    cap = V[v][1] * V[v][2] + V[v][3] * (V[v][2] + 1);
    if (data.length + 2 <= cap) ver = v; // 4 bits of mode and 8 of count: two codewords, rounded up
  }
  if (!ver) return null;
  const [ecLen, b1, d1, b2] = V[ver];

  // the data codewords: mode, count, the bytes, the terminator, then the two pad bytes in turn
  const bits = [];
  const put = (val, n) => { for (let i = n - 1; i >= 0; i--) bits.push((val >> i) & 1); };
  put(4, 4); put(data.length, 8); data.forEach(b => put(b, 8));
  for (let i = 0; i < 4 && bits.length < cap * 8; i++) bits.push(0);
  while (bits.length % 8) bits.push(0);
  const cw = [];
  for (let i = 0; i < bits.length; i += 8) cw.push(parseInt(bits.slice(i, i + 8).join(''), 2));
  for (let pad = 0xEC; cw.length < cap; pad ^= 0xEC ^ 0x11) cw.push(pad);

  // Reed-Solomon over GF(256), polynomial 0x11D
  const EXP = [], LOG = [];
  for (let i = 0, x = 1; i < 255; i++) { EXP[i] = x; LOG[x] = i; x <<= 1; if (x & 256) x ^= 0x11D; }
  const mul = (a, b) => a && b ? EXP[(LOG[a] + LOG[b]) % 255] : 0;
  let gen = [1];
  for (let i = 0; i < ecLen; i++) {
    const next = new Array(gen.length + 1).fill(0);
    gen.forEach((g, j) => { next[j] ^= g; next[j + 1] ^= mul(g, EXP[i]); });
    gen = next;
  }
  const ecc = block => {
    const rem = new Array(ecLen).fill(0);
    for (const b of block) {
      const f = b ^ rem.shift(); rem.push(0);
      for (let j = 0; j < ecLen; j++) rem[j] ^= mul(gen[j + 1], f);
    }
    return rem;
  };
  const blocks = [];
  for (let i = 0, at = 0; i < b1 + b2; i++) { const len = d1 + (i >= b1 ? 1 : 0); blocks.push(cw.slice(at, at + len)); at += len; }
  const eccs = blocks.map(ecc), out = [];
  for (let i = 0; i <= d1; i++) blocks.forEach(b => { if (i < b.length) out.push(b[i]); });
  for (let i = 0; i < ecLen; i++) eccs.forEach(e => out.push(e[i]));

  // the fixed patterns; fn marks a module the data and the mask leave alone
  const n = 17 + 4 * ver, m = [], fn = [];
  for (let y = 0; y < n; y++) { m.push(new Array(n).fill(false)); fn.push(new Array(n).fill(false)); }
  const set = (x, y, dark) => { m[y][x] = !!dark; fn[y][x] = true; };
  for (let i = 8; i < n - 8; i++) { set(i, 6, i % 2 === 0); set(6, i, i % 2 === 0); }
  for (const [cx, cy] of [[3, 3], [n - 4, 3], [3, n - 4]]) {
    for (let dy = -4; dy <= 4; dy++) for (let dx = -4; dx <= 4; dx++) {
      const x = cx + dx, y = cy + dy, d = Math.max(Math.abs(dx), Math.abs(dy));
      if (x >= 0 && y >= 0 && x < n && y < n) set(x, y, d !== 2 && d !== 4);
    }
  }
  for (const ay of ALIGN[ver]) for (const ax of ALIGN[ver]) {
    if ((ax === 6 && ay === 6) || (ax === 6 && ay === n - 7) || (ax === n - 7 && ay === 6)) continue;
    for (let dy = -2; dy <= 2; dy++) for (let dx = -2; dx <= 2; dx++) set(ax + dx, ay + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
  }
  if (ver >= 7) {
    let rem = ver;
    for (let i = 0; i < 12; i++) rem = (rem << 1) ^ ((rem >> 11) * 0x1F25);
    const info = (ver << 12) | rem;
    for (let i = 0; i < 18; i++) { const a = n - 11 + i % 3, b = Math.floor(i / 3), bit = (info >> i) & 1; set(a, b, bit); set(b, a, bit); }
  }
  // the format bits: level L (01) and the mask, with their own error correction
  const format = mask => {
    const lm = (1 << 3) | mask;
    let rem = lm;
    for (let i = 0; i < 10; i++) rem = (rem << 1) ^ ((rem >> 9) * 0x537);
    const f = ((lm << 10) | rem) ^ 0x5412, bit = i => (f >> i) & 1;
    for (let i = 0; i <= 5; i++) set(8, i, bit(i));
    set(8, 7, bit(6)); set(8, 8, bit(7)); set(7, 8, bit(8));
    for (let i = 9; i < 15; i++) set(14 - i, 8, bit(i));
    for (let i = 0; i < 8; i++) set(n - 1 - i, 8, bit(i));
    for (let i = 8; i < 15; i++) set(8, n - 15 + i, bit(i));
    set(8, n - 8, true);
  };
  format(0); // reserves the format modules before the data goes in

  // the data, in two-module columns from the right, up then down
  for (let right = n - 1, i = 0; right >= 1; right -= 2) {
    if (right === 6) right = 5;
    for (let vert = 0; vert < n; vert++) for (let j = 0; j < 2; j++) {
      const x = right - j, y = ((right + 1) & 2) === 0 ? n - 1 - vert : vert;
      if (!fn[y][x] && i < out.length * 8) { m[y][x] = ((out[i >> 3] >> (7 - (i & 7))) & 1) === 1; i++; }
    }
  }

  // the mask: the one of the eight with the lowest penalty
  const MASKS = [(x, y) => (x + y) % 2, (x, y) => y % 2, (x, y) => x % 3, (x, y) => (x + y) % 3,
    (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2, (x, y) => x * y % 2 + x * y % 3,
    (x, y) => (x * y % 2 + x * y % 3) % 2, (x, y) => ((x + y) % 2 + x * y % 3) % 2];
  const flip = k => { for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) if (!fn[y][x] && MASKS[k](x, y) === 0) m[y][x] = !m[y][x]; };
  const penalty = () => {
    let p = 0, dark = 0;
    const lines = [];
    for (let i = 0; i < n; i++) { lines.push(m[i]); lines.push(m.map(row => row[i])); }
    for (const line of lines) {
      for (let i = 0, run = 1; i < n; i++, run++) {
        if (i + 1 < n && line[i + 1] === line[i]) continue;
        if (run >= 5) p += run - 2;
        run = 0;
      }
      const s = line.map(v => v ? 1 : 0).join('');
      for (const pat of ['10111010000', '00001011101']) for (let at = s.indexOf(pat); at >= 0; at = s.indexOf(pat, at + 1)) p += 40;
    }
    for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) {
      if (m[y][x]) dark++;
      if (x + 1 < n && y + 1 < n && m[y][x] === m[y][x + 1] && m[y][x] === m[y + 1][x] && m[y][x] === m[y + 1][x + 1]) p += 3;
    }
    return p + 10 * Math.floor(Math.abs(dark * 20 / (n * n) - 10));
  };
  let best = 0, least = Infinity;
  for (let k = 0; k < 8; k++) {
    format(k); flip(k);
    const p = penalty();
    if (p < least) { least = p; best = k; }
    flip(k);
  }
  format(best); flip(best);
  return m;
}

function qrPath(rows, quiet) {
  let d = '';
  rows.forEach((row, y) => row.forEach((dark, x) => { if (dark) d += `M${x + quiet} ${y + quiet}h1v1h-1z`; }));
  return d;
}
