// The horns: eleven short sounds. Each has a recorded file in horns/
// (recorded or generated; horns/SOURCES.md), fetched when the page loads and decoded on the first click. Each also has a preset made here
// with Web Audio, which plays when a file has not loaded or will not decode: a honk is never silent. The referee deals each hosted taxi one of the eleven
// and /state names it (horn); /join and /watch play it on the Honk press, and the big screen plays it
// on a honk once the host has ticked its Sound on box. A browser lets a page make sound only after a
// click on it, so the first play() must come from a click. An unknown or missing horn plays the car.
window.RushHorn = (function () {
  // Each horn: oscillator pitches in Hz, a wave, a low-pass cut-off, an attack in s, the blasts as
  // [start, end] in s, and an optional glide, [time, pitch factor] pairs the pitches follow.
  // With notes, [start, end, pitch factor], a horn plays those instead of blasts: every pitch is multiplied
  // by the factor in that window, which has its own envelope (a tune, not one held sound).
  const HORNS = {
    car: { name: 'Car horn', freqs: [370, 466], wave: 'sawtooth', cut: 1800, attack: 0.015, blasts: [[0, 0.2], [0.3, 0.7]] },
    train: { name: 'Train horn', freqs: [277, 349, 415], wave: 'sawtooth', cut: 1500, attack: 0.08, blasts: [[0, 1.1]] },
    oldschool: { name: 'Old-school ah-oo-ga', freqs: [200, 201.5], wave: 'square', cut: 1400, attack: 0.03, blasts: [[0, 0.95]],
      glide: [[0, 1], [0.38, 2.1], [0.6, 2.1], [0.68, 1.5], [0.95, 1.45]] },
    truck: { name: 'Truck air horn', freqs: [147, 185, 220], wave: 'sawtooth', cut: 2200, attack: 0.04, blasts: [[0, 1.0]],
      glide: [[0, 0.9], [0.08, 1], [1.0, 1]] },
    ship: { name: "Ship's horn", freqs: [87, 88.5, 174], wave: 'sawtooth', cut: 600, attack: 0.2, blasts: [[0, 1.6]] },
    // "La Cucaracha" (traditional, public domain), the 10-note phrase C C C F A, twice: factors 1, 4/3 (F) and 5/3 (A), equal-tempered.
    musical: { name: 'Musical air horn', freqs: [261.63, 263.5, 523.25], wave: 'sawtooth', cut: 2500, attack: 0.015, blasts: [],
      notes: [[0.00, 0.14, 1.0], [0.17, 0.31, 1.0], [0.34, 0.48, 1.0], [0.51, 0.85, 1.3348], [0.88, 1.15, 1.6818],
        [1.22, 1.36, 1.0], [1.39, 1.53, 1.0], [1.56, 1.70, 1.0], [1.73, 2.07, 1.3348], [2.10, 2.45, 1.6818]] },
    scooter: { name: 'Scooter beep', freqs: [660, 664], wave: 'square', cut: 2400, attack: 0.008, blasts: [[0.0, 0.11], [0.18, 0.30]] },
    bus: { name: 'City bus horn', freqs: [220, 277.18], wave: 'sawtooth', cut: 1600, attack: 0.035, blasts: [[0.0, 0.85]] },
    clown: { name: 'Clown squeeze horn', freqs: [310, 465, 620], wave: 'sawtooth', cut: 2100, attack: 0.02, blasts: [[0.0, 0.28], [0.36, 0.66]],
      glide: [[0.00, 0.85], [0.12, 1.32], [0.28, 0.78], [0.36, 0.85], [0.49, 1.35], [0.66, 0.75]] },
    police: { name: 'Police chirp', freqs: [680, 683], wave: 'sine', cut: 3200, attack: 0.01, blasts: [[0.0, 0.24]], glide: [[0.00, 0.82], [0.24, 1.75]] },
    bike: { name: 'Bicycle bell', freqs: [2150, 3220, 4300], wave: 'triangle', cut: 4800, attack: 0.002, blasts: [[0.0, 0.14], [0.19, 0.42]] },
  };
  let ctx = null;
  let played = 0, last = '', via = ''; // horns started, the last one and whether it came from a file or the preset, for the tests
  const decoded = {}, ready = {}; // the buffers the files decode to, and a promise for each file asked for
  // The files are fetched at the first honk, never at load: a page that makes no sound costs no bytes
  // (the phone view keeps to its own files, the Maps key and /state). That honk's own file goes first.
  function load(c, k) {
    return ready[k] || (ready[k] = fetch('/horns/' + k + '.m4a').then(r => r.ok ? r.arrayBuffer() : null)
      .then(b => b && c.decodeAudioData(b)).then(buf => { if (buf) decoded[k] = buf; }).catch(() => {}));
  }

  function context() {
    const Ctx = window.AudioContext || window.webkitAudioContext;
    if (!Ctx) return null;
    if (!ctx) ctx = new Ctx();
    if (ctx.state === 'suspended') ctx.resume();
    return ctx;
  }

  function play(kind) {
    const key = HORNS[kind] ? kind : 'car', h = HORNS[key];
    played++; last = key;
    const c = context();
    if (!c) return false;
    const file = () => {
      const src = c.createBufferSource();
      src.buffer = decoded[key]; src.connect(c.destination); src.start();
      via = 'file';
    };
    if (decoded[key]) { file(); return true; }
    // Not decoded yet (the first honk of the page): give the file up to 0.7 s, then the preset.
    // A honk is never silent, and it is counted (played, last) at once.
    const wait = load(c, key);
    for (const k of Object.keys(HORNS)) load(c, k);
    Promise.race([wait, new Promise(r => setTimeout(r, 700))]).then(() => decoded[key] ? file() : synth(c, h));
    return true;
  }

  function synth(c, h) {
    via = 'preset';
    const t0 = c.currentTime + 0.02, LOUD = 0.22 / Math.sqrt(h.freqs.length / 2);
    const windows = h.notes || h.blasts; // notes: [start, end, pitch factor], each with its own voices
    const end = windows.reduce((m, w) => Math.max(m, w[1]), 0);
    const soft = c.createBiquadFilter();
    soft.type = 'lowpass'; soft.frequency.value = h.cut;
    soft.connect(c.destination);
    const gain = () => { const g = c.createGain(); g.gain.setValueAtTime(0, t0); g.connect(soft); return g; };
    const voices = (g, from, to, k, glide) => {
      for (const f of h.freqs) {
        const o = c.createOscillator();
        o.type = h.wave;
        if (glide) glide.forEach(([t, m], i) => i ? o.frequency.linearRampToValueAtTime(f * m, t0 + t) : o.frequency.setValueAtTime(f * m, t0 + t));
        else o.frequency.value = f * k;
        o.connect(g); o.start(t0 + from); o.stop(t0 + to + 0.05);
      }
    };
    const blast = (g, a, b) => {
      g.gain.setValueAtTime(0, t0 + a);
      g.gain.linearRampToValueAtTime(LOUD, t0 + a + h.attack);
      g.gain.setValueAtTime(LOUD, t0 + b - 0.04);
      g.gain.linearRampToValueAtTime(0, t0 + b);
    };
    if (h.notes) h.notes.forEach(([a, b, k]) => { const g = gain(); voices(g, a, b, k); blast(g, a, b); });
    else { const g = gain(); voices(g, 0, end, 1, h.glide); h.blasts.forEach(([a, b]) => blast(g, a, b)); }
  }

  const name = kind => (HORNS[kind] || HORNS.car).name;
  return { play, name, kinds: Object.keys(HORNS), get played() { return played; }, get last() { return last; }, get via() { return via; } };
})();
