// The strategy lab: under "How your taxi drives" on /watch, a small
// table of what each choice did for your hosted taxi. It is built in this browser from the /state
// this page already reads, so it adds nothing to the poll: no new field, no new request. A switch
// is the picker's own POST /settings.
//
// Each read of /state adds the change since the read before (total score, not the window's points,
// so old minutes falling off the window do not read as losses; fares; turns; missed turns) to the
// row of the strategy the taxi drove at the read before. A strategy change seen in /state starts a
// new row and freezes the old one, so a pick made on /join counts too. Time with the taxi parked,
// or a gap longer than parking takes, counts nowhere. The tally is kept in localStorage by taxi
// id, so a reload keeps it and a new taxi starts afresh.
//
// It shows counts and leaves the verdict to the reader: no row is marked better than another.
window.RushLab = (function () {
  const KEY = 'rush.lab';
  const EARLY = 5;               // fares before a row shows points a minute
  const GAP = 5 * 60 * 1000;     // a longer gap between reads counts nowhere (the taxi parks after 5 min)
  const ROWS = 12;               // the oldest rows drop after this many switches
  const ROOM = 2;                // a choice's room line shows from this many taxis driving it
  const names = Object.fromEntries(window.RushHosted.STRATEGIES.map(([v, n]) => [v, n]));
  const nameOf = s => names[s] || s;

  const load = () => { try { return JSON.parse(localStorage.getItem(KEY)); } catch (e) { return null; } };
  const save = t => { try { localStorage.setItem(KEY, JSON.stringify(t)); } catch (e) { /* the tally lives for this page only */ } };

  const hostedOthers = (s, v) => s.vehicles.filter(u => u.class === 'hosted' && !u.parked && u.id !== v.id);
  const row = (strategy, now) => ({ strategy, from: now, ms: 0, fares: 0, points: 0, asks: 0, missed: 0, lat: 0 });
  // The scores at a switch, for "since you switched": your taxi's and every other hosted taxi's.
  const base = (s, v, now) => ({ at: now, me: v.score, others: Object.fromEntries(hostedOthers(s, v).map(u => [u.id, u.score])) });
  const mark = (v, now) => ({ strategy: v.strategy, score: v.score, deliveries: v.deliveries, asks: v.asks, timeouts: v.timeouts, parked: !!v.parked, at: now });

  // step(t, s, v, now) is the tally after one read: s the /state, v your taxi in it.
  function step(t, s, v, now) {
    if (!t || t.id !== v.id || v.asks < t.last.asks || v.deliveries < t.last.deliveries) {
      return { id: v.id, rows: [row(v.strategy, now)], base: null, last: mark(v, now) };
    }
    const cur = t.rows[t.rows.length - 1], was = t.last, dt = now - was.at;
    if (!was.parked && !v.parked && dt > 0 && dt <= GAP) {
      cur.ms += dt;
      cur.fares += v.deliveries - was.deliveries;
      cur.points += v.score - was.score;
      cur.asks += v.asks - was.asks;
      cur.missed += v.timeouts - was.timeouts;
    }
    if (v.latency_ms && v.strategy === cur.strategy) cur.lat = v.latency_ms;
    if (v.strategy && v.strategy !== cur.strategy) {
      t.rows.push(row(v.strategy, now));
      if (t.rows.length > ROWS) t.rows.splice(0, t.rows.length - ROWS);
      t.base = base(s, v, now);
    }
    t.last = mark(v, now);
    return t;
  }

  const median = xs => { if (!xs.length) return 0; const a = [...xs].sort((x, y) => x - y), m = a.length >> 1; return a.length % 2 ? a[m] : Math.round((a[m - 1] + a[m]) / 2); };
  const signed = n => (n >= 0 ? `+${n}` : `${n}`);
  const mins = ms => (ms < 10 * 60 * 1000 ? (ms / 60000).toFixed(1) : String(Math.round(ms / 60000)));

  // "Since you switched": your taxi's points since the last switch, against the middle of the
  // other hosted taxis over the same minutes. Only taxis on the streets at the switch and now count.
  function since(t, s, v, now) {
    if (!t.base || t.rows.length < 2) return '';
    const b = t.base, deltas = [];
    for (const u of hostedOthers(s, v)) if (u.id in b.others) deltas.push(u.score - b.others[u.id]);
    if (deltas.length < 2) return '';
    const ago = Math.max(0, Math.round((now - b.at) / 60000));
    return `Since you switched to ${nameOf(t.rows[t.rows.length - 1].strategy)}, ${ago} min ago: your taxi ${signed(v.score - b.me)} points; a typical one of the other ${deltas.length} taxis ${signed(median(deltas))}.`;
  }

  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };

  // box(box) fills box and gives back update(s, v), called with each read of /state.
  function box(box) {
    const head = el('p', 'label', 'What each choice did');
    const sinceP = el('p', 'since'); sinceP.id = 'lab-since';
    const table = el('table');
    const thead = el('thead'), tr = el('tr');
    for (const h of ['Style', 'Minutes', 'Fares', 'Points a minute', 'Late', 'Reply ms']) tr.append(el('th', '', h));
    thead.append(tr);
    const body = el('tbody'); body.id = 'lab-rows';
    table.append(thead, body);
    const note = el('p', 'hint', `Points a minute shows from ${EARLY} fares: before that it is too early to say. Late is the share of turns where your taxi answered too slowly. Reply ms is how fast it answers, on average; it takes about 10 turns to settle after a switch.`);
    const sleepy = el('p', 'hint', 'Sleepy is slow on purpose: about 4 turns in 10 are too late (over 800 ms), and you lose that turn. On Cloud Run, ');
    sleepy.append(el('code', '', '--min-instances 1'), ' keeps a car awake.');
    sleepy.id = 'lab-sleepy';
    box.replaceChildren(head, sinceP, table, note, sleepy);

    let t = load();
    return function update(s, v, now = Date.now()) {
      t = step(t, s, v, now);
      save(t);
      body.replaceChildren(...t.rows.map((r, i) => {
        const now_ = i === t.rows.length - 1;
        const tr = el('tr', now_ ? 'now' : '');
        const name = el('td', '', nameOf(r.strategy));
        if (now_) name.append(el('span', 'tag', 'Now'));
        tr.append(name,
          el('td', '', mins(r.ms)),
          el('td', '', r.fares),
          el('td', r.fares < EARLY ? 'early' : '', r.fares < EARLY ? 'too early' : (r.points / (r.ms / 60000)).toFixed(1)),
          el('td', '', r.asks ? `${Math.round(100 * r.missed / r.asks)}%` : '–'),
          el('td', '', r.lat ? String(Math.round(r.lat)) : '–'));
        return tr;
      }));
      sinceP.textContent = since(t, s, v, now);
      sleepy.hidden = !t.rows.some(r => r.strategy === 'sleepy');
    };
  }

  // room(s): how many hosted taxis on the streets drive each strategy now, for the picker's lines.
  function room(s) {
    const n = {};
    for (const u of s.vehicles) if (u.class === 'hosted' && !u.parked && u.strategy) n[u.strategy] = (n[u.strategy] || 0) + 1;
    return Object.fromEntries(Object.entries(n).filter(([, c]) => c >= ROOM));
  }

  return { box, step, since, room, KEY };
})();
