// The phone view: the map, the leaderboard, and your own taxi found from what /join kept in
// this browser. It reads /state, the same bytes the big screen reads (the referee builds them
// once a tick and serves them without the game lock), only more slowly.
// The game's name comes from window.RUSH (/workshop/config.js); no page spells it out.
//
// Room for what waits on this page, each a place in the markup and a function here:
//   - the lock: a mark in a row's .badges, a line
//     in #you-notes and in #foot-notes;
//   - the cost, band and ceiling: three lines in #you-notes, a mark in .badges, a
//     line in #foot-cost.
(function () {
  if (window.rushHost) return; // the host's console (questions.js): no map, no taxi, no /state poll here
  const KEY = 'rush.taxi';          // {id, name, token}: what /join keeps (web/join/join.js)
  const POLL = 1500;                // ms between /state reads; the big screen asks every 500
  const POLL_MAX = 8000;            // the longest wait after failed reads
  const TOP = 10;                   // rows listed before your own, which is pinned below them
  const cfg = Object.assign({ game: 'City Rush' }, window.RUSH || {});
  const $ = id => document.getElementById(id);
  document.title = `Watch · ${cfg.game}`;
  $('game').textContent = cfg.game;

  // /watch?timing=1 prints, at the foot of the page, how long after the page began the board
  // and then the map first came up, by the page's own clock, so a phone's time to its first
  // map can be read off its screen, for a check on a slow phone network. Without it nothing shows.
  const marks = {};
  const stamp = key => {
    if (marks[key] != null) return;
    marks[key] = performance.now();
    if (!new URLSearchParams(location.search).has('timing')) return;
    const s = k => (marks[k] != null ? `${(marks[k] / 1000).toFixed(1)} s` : 'not yet');
    $('timing').textContent = `From the start of this page: board ${s('board')}, map ${s('map')}.`;
    $('timing').hidden = false;
  };

  // Colours come from tokens.css. A probe element resolves a token to the page's current
  // theme as #rrggbb, the form Google's map styles take.
  const token = name => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const probe = document.body.appendChild(document.createElement('i'));
  const colour = name => {
    probe.style.color = `var(${name})`;
    const rgb = getComputedStyle(probe).color.match(/\d+/g).slice(0, 3);
    return '#' + rgb.map(n => (+n).toString(16).padStart(2, '0')).join('');
  };
  // The same colour for a name as the big screen gives it (index.html, shade): one hue each, as light
  // as it can be while it keeps 3.2:1 against white.
  const SAT = 70, shades = new Map();
  const shade = h => {
    if (shades.has(h)) return shades.get(h);
    const ch = (n, l) => { const k = (n + h / 30) % 12, a = SAT / 100 * Math.min(l, 1 - l); return l - a * Math.max(-1, Math.min(k - 3, 9 - k, 1)); };
    const lin = c => c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    let l = 50;
    for (; l > 20; l--) {
      const L = l / 100, y = 0.2126 * lin(ch(0, L)) + 0.7152 * lin(ch(8, L)) + 0.0722 * lin(ch(4, L));
      if (1.05 / (y + 0.05) >= 3.2) break;
    }
    const c = `hsl(${h},${SAT}%,${l}%)`;
    shades.set(h, c);
    return c;
  };
  const hue = name => { let h = 0; for (const c of name) h = (h * 31 + c.codePointAt(0)) >>> 0; return shade(h % 360); };
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };

  // Who you are here: the taxi /join kept. A browser can refuse storage; then you are a
  // watcher, and the board still reads. Names are unique in a game (a second is refused), so
  // the name finds your taxi; the token proves it is yours and is never shown here.
  function whoAmI() {
    try { const t = JSON.parse(localStorage.getItem(KEY)); return t && t.name ? t : null; } catch (e) { return null; }
  }
  const me = whoAmI();
  // The card comes first on a slow network: your name stands at once, from what /join kept here,
  // and what can wait (the strategy lab, the horn's sound, the ask form and its style) is fetched
  // after the first read of /state has drawn the card (afterCard, below).
  if (me) $('you-name').textContent = me.name;
  const lazy = (() => {
    const done = {};
    return src => done[src] || (done[src] = new Promise(ok => {
      const e = src.endsWith('.css') ? Object.assign(document.createElement('link'), { rel: 'stylesheet', href: src })
        : Object.assign(document.createElement('script'), { src, async: true });
      e.onload = e.onerror = ok;
      document.head.appendChild(e);
    }));
  })();
  // The strategy picker, for your own hosted taxi: it needs the token /join kept.
  const drive = me && me.token ? window.RushHosted.picker($('drive'), me) : null;
  // The Honk button, for the same taxi: it needs the token too.
  const honk = drive ? window.RushHosted.honker($('honk'), me) : null;
  // "Ask a question", beside Honk, the same size and style: it opens the join page's ask form
  // (/join/ask.js, POST /ask) under the buttons; after a send it closes and says so.
  if (honk) {
    const open = document.createElement('button');
    open.type = 'button'; open.className = 'btn honk-btn'; open.id = 'ask-open';
    open.textContent = '❓ Ask a question'; open.setAttribute('aria-controls', 'ask-panel'); open.setAttribute('aria-expanded', 'false');
    const box = $('honk'); box.insertBefore(open, $('honk-btn').nextSibling); box.classList.add('has-ask');
    const panel = $('ask-panel'), done = $('ask-done');
    const set = on => { panel.hidden = !on; open.setAttribute('aria-expanded', String(on)); if (on) { done.hidden = true; const t = $('ask-text'); if (t) t.focus(); } };
    // The form's script and style come after the card: a tap before they are here waits for them.
    open.addEventListener('click', async () => {
      const opening = panel.hidden;
      if (opening) { panel.hidden = false; await Promise.all([lazy('/join/ask.css'), lazy('/join/ask.js')]); }
      set(opening);
    });
    $('ask-cancel').addEventListener('click', () => { set(false); open.focus(); });
    $('ask').addEventListener('ask:sent', () => { set(false); done.hidden = false; setTimeout(() => { done.hidden = true; }, 8000); });
  }
  // The strategy lab, under the picker: built from each /state read.
  let lab = null;
  // The signal that keeps your hosted taxi on the streets while this page is open (hosted.js).
  window.RushHosted.keepHere(() => me);

  // ---- the board ---------------------------------------------------------------------------

  // With the window on (rolling.go), the board ranks by the points of the last minutes: the referee
  // gives each car its points and its place, and the total goes in small type under the name.
  const points = v => v.window ? v.window.points : v.score;
  const scoreHead = s => s.window_min ? `Last ${s.window_min} min` : 'Score';

  let last = null;                  // the last /state, for the map's second half to read
  // Two classes: hosted taxis, and Cloud Run cars with their own
  // URL. The board ranks one class, yours: a phone with no taxi, or a Cloud Run one, sees the cars.
  const isHosted = v => v.class === 'hosted';
  const myClass = s => { const v = me && s.vehicles.find(v => v.name === me.name); return !!v && isHosted(v); };
  function rows(s) {
    const hosted = myClass(s);
    // A parked taxi is off the board (park.go), unless it is yours: this page brings it back.
    return s.vehicles.filter(v => isHosted(v) === hosted && (!v.parked || (me && v.name === me.name)))
      .sort((a, b) => a.window && b.window ? a.window.rank - b.window.rank : b.score - a.score || a.name.localeCompare(b.name))
      .map((v, i) => ({ v, rank: i + 1 }));
  }

  // The lock: the big screen's mark, beside a taxi the referee has proven private.
  // /state carries "private": true on it only while the proof holds, and drops it when the
  // proof is lost, so the lock is drawn from each read and never kept.
  function lock() {
    const m = el('span', 'lock');
    m.setAttribute('role', 'img');
    m.setAttribute('aria-label', 'proven private');
    m.innerHTML = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4.5 7V5a3.5 3.5 0 0 1 7 0v2h.5a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1zm1.75 0h3.5V5a1.75 1.75 0 0 0-3.5 0z"/></svg>';
    return m;
  }
  const factor = s => s.private_factor || 1;

  // The mark for a taxi over the ceiling, the big screen's: it keeps paying its
  // cost and earns no fares. /state carries cost.over on it only while it is over, so the
  // mark is drawn from each read and never kept.
  function over() {
    const m = el('span', 'over');
    m.setAttribute('role', 'img');
    m.setAttribute('aria-label', 'over the ceiling, not earning');
    m.innerHTML = '<svg viewBox="0 0 16 16" aria-hidden="true"><path fill-rule="evenodd" d="M8 1a7 7 0 1 0 0 14A7 7 0 0 0 8 1zM4 7h8v2H4z"/></svg>';
    return m;
  }

  // The no-read mark, the big screen's: an eye struck through, beside
  // a car whose read the API refused. Drawn from each read, as the over mark is.
  const noGrant = v => !!(v.cost && v.cost.no_grant);
  function noread() {
    const m = el('span', 'noread');
    m.setAttribute('role', 'img');
    m.setAttribute('aria-label', 'the game cannot read this car');
    m.innerHTML = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M1.3 2.7 2.7 1.3l12 12-1.4 1.4-2.2-2.2A7.6 7.6 0 0 1 8 13c-4 0-6.5-3.4-7-5 .3-1 1.3-2.6 2.9-3.8zM8 3c4 0 6.5 3.4 7 5-.2.7-.8 1.8-1.7 2.8L5.2 3.6A7.3 7.3 0 0 1 8 3z"/></svg>';
    return m;
  }

  // The command that fixes it: the guide's own, 03-deploy.html "Let the dispatch read your settings",
  // with the dispatch's service account from config.js.
  const grantCommand = () => 'gcloud run services add-iam-policy-binding my-taxi \\\n' +
    `  --member "serviceAccount:${cfg.refereeSa || 'THE_DISPATCH_SERVICE_ACCOUNT'}" \\\n` +
    '  --role roles/run.viewer';

  // The warning box on your own taxi's card, while the game cannot read your car.
  function drawNoGrant(v) {
    const on = !!(v && noGrant(v));
    $('nogrant').hidden = !on;
    if (!on) return;
    $('nogrant-how').textContent = `So your car pays ${v.cost.per_min} points a minute, as if at the ceiling, and its score falls while it drives. Run this in Cloud Shell, in the project your car runs in:`;
    $('nogrant-cmd').textContent = grantCommand();
  }

  // The marks beside a name: the lock, and the over-the-ceiling mark. The board holds one class, and
  // its head names it, so a row carries no hosted mark; your own hosted taxi's note does.
  const badges = v => [...(v.private ? [lock()] : []), ...(v.cost && v.cost.over ? [over()] : []), ...(noGrant(v) ? [noread()] : [])];

  // Your taxi's cost, band and ceiling state: three lines drawn afresh from each
  // read. A taxi the referee does not price (hosted, or not read yet) has none.
  function costLines(c) {
    const line = (what, ...parts) => { const li = el('li'); li.dataset.line = what; li.append(...parts); return li; };
    const ceiling = c.over
      ? line('ceiling', over(), `Ceiling: over it (${c.why}). Your taxi keeps paying and earns no fares until it is back under.`)
      : c.readable
        ? line('ceiling', 'Ceiling: under it. Your taxi earns its fares.')
        : line('ceiling', 'Ceiling: your service could not be read, so you pay as if at it. Your taxi still earns.');
    return [
      line('cost', `Cost: ${c.per_min} points a minute.`),
      line('band', `Band: ${c.band}${c.factor !== 1 ? ` (×${c.factor} of the full price)` : ' (the full price)'}.`),
      ceiling,
    ];
  }

  function row(v, rank, mine) {
    const tr = el('tr', mine ? 'me' : rank === 1 ? 'top1' : '');
    if (mine) tr.setAttribute('aria-current', 'true');
    tr.append(el('td'), el('td'), el('td', '', points(v)), el('td', '', v.deliveries));
    tr.children[0].append(el('span', 'rank', rank));
    const who = el('span', 'who'), car = el('span', 'car');
    car.style.background = hue(v.name);
    const mark = el('span', 'badges');
    mark.append(...badges(v));
    who.append(car, el('span', 'name', v.name), mark);
    if (mine) who.append(el('span', 'tag', 'You'));
    if (v.window) who.append(el('span', 'total', `Total ${v.score}`));
    tr.children[1].append(who);
    return tr;
  }

  function drawBoard(s, all) {
    const hosted = myClass(s);
    $('board-head').textContent = hosted ? 'Taxis like yours' : 'Cloud Run cars';
    $('score-head').textContent = scoreHead(s);
    const out = [];
    const mineRow = me && all.find(r => r.v.name === me.name);
    for (const r of all.slice(0, TOP)) out.push(row(r.v, r.rank, r === mineRow));
    if (mineRow && mineRow.rank > TOP) {
      if (mineRow.rank > TOP + 1) { const g = el('tr', 'gap'), td = el('td', '', '…'); td.colSpan = 4; g.append(td); out.push(g); }
      out.push(row(mineRow.v, mineRow.rank, true));
    }
    $('board').replaceChildren(...out);
    $('count').textContent = all.length > TOP ? `Top ${TOP} of ${all.length} ${hosted ? 'taxis' : 'cars'}` + (mineRow && mineRow.rank > TOP ? ', and yours.' : '.') : '';
  }

  // ---- your taxi ---------------------------------------------------------------------------

  // As on /join: a taxi just joined is on /state a tick later, so only MISSES answers in a row
  // without yours say it is gone. A failed read draws nothing, and nothing here drops what /join kept.
  const MISSES = 3;
  const GONE = 'Your taxi is gone. A new game has started, and your taxi is not in it.'; // /join says the same
  let missed = 0;
  // The strategy lab: its script comes after the card, so it draws from the next read, or at once when it lands.
  function drawLab(s, v) {
    if (!window.RushLab) return;
    drive.room(window.RushLab.room(s));
    if (!lab) lab = window.RushLab.box($('lab'));
    lab(s, v);
  }
  function drawYou(s, all) {
    const mineRow = me && all.find(r => r.v.name === me.name);
    // A line about your taxi, drawn afresh from each read: the lock while the proof holds.
    const note = [];
    if (mineRow && isHosted(mineRow.v)) {
      const li = el('li');
      li.append('Your taxi costs nothing to run. You are ranked only against taxis like yours.');
      li.dataset.line = 'hosted';
      note.push(li);
    }
    if (mineRow && mineRow.v.private) {
      const li = el('li');
      li.append(lock(), `Your taxi is proven private. Each fare ×${factor(s)}.`);
      note.push(li);
    }
    // With the window on: the card's figure is the window's points, so the total gets a line.
    if (mineRow && mineRow.v.window) {
      const li = el('li', '', `Total score: ${mineRow.v.score}. Your place counts only the last ${s.window_min} minutes.`);
      li.dataset.line = 'total';
      note.push(li);
    }
    // With the speed factor on: what your answer time does to each fare.
    if (mineRow && mineRow.v.speed_factor) {
      const li = el('li', '', `Your taxi answered in ${mineRow.v.latency_ms} ms, so each fare pays ×${mineRow.v.speed_factor}. Faster answers pay more.`);
      li.dataset.line = 'speed';
      note.push(li);
    }
    if (mineRow && mineRow.v.cost) note.push(...costLines(mineRow.v.cost));
    drawNoGrant(mineRow && mineRow.v);
    $('you-notes').replaceChildren(...note);
    $('drive').hidden = $('honk').hidden = $('lab').hidden = !(drive && mineRow && isHosted(mineRow.v));
    if ($('honk').hidden) { $('ask-panel').hidden = true; $('ask-done').hidden = true; }
    if (!$('drive').hidden) {
      drive.set(mineRow.v.strategy); honk.setHorn(mineRow.v.horn);
      drawLab(s, mineRow.v);
    }
    $('you-figs').hidden = !mineRow;
    $('find').hidden = !mineRow;
    $('join').hidden = !!mineRow;
    if (!mineRow || mineRow.v.parked) { $('trip').hidden = $('nudge').hidden = true; trail = null; }
    if (!me) {
      $('you-name').textContent = 'No taxi on this device';
      $('you-state').textContent = 'Join to get a taxi. You can still watch the game from here.';
      return;
    }
    $('you-name').textContent = me.name;
    missed = mineRow ? 0 : missed + 1;
    const gone = missed >= MISSES;
    $('join').textContent = gone ? 'Get a new taxi' : 'Join the game';
    if (!mineRow) {
      $('join').hidden = !gone;
      $('you-state').textContent = gone ? GONE : 'Looking for your taxi.';
      return;
    }
    const v = mineRow.v;
    $('you-rank').textContent = `${mineRow.rank} of ${all.length}`;
    $('you-score-head').textContent = scoreHead(s);
    $('you-score').textContent = points(v);
    $('you-fares').textContent = v.deliveries;
    $('you-state').textContent = v.parked ? window.RushHosted.PARKED : tripLine(s, v);
    if (!v.parked) { drawLeg(v); drawNudge(s, v); }
    popIf(s, v);
  }

  // ---- the trip card and the rush nudge ---------------------------------------

  const stop = (s, id) => s.landmarks.find(l => l.id === id);
  const stopName = (s, id) => (stop(s, id) || { name: id }).name;
  // Where an empty taxi heads, the referee does not know whom it will take: a taxi drives to a stop
  // and boards someone waiting there when it arrives (game.go, "pickup" needs p.From == v.At). So the
  // card names the best fare waiting at that stop now, the one greedy, the default, would take.
  const bestAt = (s, id) => s.passengers.filter(p => p.from === id).sort((a, b) => b.fare - a.fare || a.id.localeCompare(b.id))[0];
  // Plain words for a hall of second-language readers:
  // where the taxi goes, what it does there, and what the fare pays, in points.
  const pays = n => `Pays ${n} ${n === 1 ? 'point' : 'points'}.`;
  function tripLine(s, v) {
    if (v.carrying) return `Carrying a passenger${v.to ? ' to ' + stopName(s, v.to) : ''}.${v.fare ? ' ' + pays(v.fare) : ''}`;
    if (v.to) {
      const p = bestAt(s, v.to);
      return p ? `Going to ${stopName(s, v.to)} to pick up a passenger, then to ${stopName(s, p.to)}. ${pays(p.fare)}`
        : `Going to ${stopName(s, v.to)} to look for a passenger.`;
    }
    return 'No passenger on board.';
  }

  // The leg's bar: set to where /state says the taxi is, then run to full in the seconds left, so it
  // moves smoothly between reads with no timer of its own.
  const clockTime = t => new Date(t).toLocaleTimeString([], { hourCycle: 'h23', hour: '2-digit', minute: '2-digit', second: '2-digit' });
  function drawLeg(v) {
    const leg = v.leg_s, eta = Math.max(0, v.eta_s || 0);
    if (!v.to || !leg) { $('trip').hidden = true; return; }
    $('trip').hidden = false;
    const done = Math.min(100, Math.max(0, (1 - eta / leg) * 100)), f = $('trip-fill');
    f.style.transition = 'none';
    f.style.width = `${done}%`;
    void f.offsetWidth; // the jump lands before the run starts
    f.style.transition = `width ${eta}s linear`;
    f.style.width = '100%';
    $('trip-bar').setAttribute('aria-valuenow', Math.round(done));
    $('trip-eta').textContent = `Arrives ${eta < 1 ? 'now' : `in ${Math.ceil(eta)} s, at ${clockTime(Date.now() + eta * 1000)}`}`;
  }

  // The pop: on each delivery, what it earned and where. Your score and fares counted at the read
  // before; the drop-off is where that read had you heading. A vibration where the phone has one.
  let was = null;
  function popIf(s, v) {
    const before = was;
    was = { deliveries: v.deliveries, score: v.score, to: v.to };
    if (!before || v.deliveries <= before.deliveries) return;
    const gain = v.score - before.score, at = before.to ? ` at ${stopName(s, before.to)}` : '';
    const p = $('pop');
    p.hidden = true;
    p.textContent = `${gain >= 0 ? '+' : ''}${gain}${at}`;
    void p.offsetWidth; // a second pop restarts the animation
    p.hidden = false;
    clearTimeout(popIf.t);
    popIf.t = setTimeout(() => { p.hidden = true; }, 2700);
    if (navigator.vibrate) try { navigator.vibrate(60); } catch (e) { /* refused: no matter */ }
  }

  // The nudge: how far the rush is from your taxi. The estimate is the game's own for a street it
  // has no route for (routes.go): a straight line at 25 km/h, in game time, then divided by
  // /state's speedup into the seconds a phone sees. Real streets are longer, so it is a floor.
  const CROW_KMH = 25;
  const metres = (a, b) => {
    const R = 6371000, r = x => x * Math.PI / 180, dp = r(b.lat - a.lat), dl = r(b.lng - a.lng);
    const h = Math.sin(dp / 2) ** 2 + Math.cos(r(a.lat)) * Math.cos(r(b.lat)) * Math.sin(dl / 2) ** 2;
    return 2 * R * Math.asin(Math.sqrt(h));
  };
  const span = sec => sec < 90 ? `${Math.max(1, Math.round(sec))} s` : `${Math.round(sec / 60)} min`;
  function drawNudge(s, v) {
    const r = s.rush, at = r && stop(s, r.stop);
    if (!at) { $('nudge').hidden = true; return; }
    const sec = metres(v, at) / (CROW_KMH / 3.6) / (s.speedup || 1);
    $('nudge-head').textContent = v.to === r.stop || sec < 1
      ? `Rush at ${r.name}, and your taxi is ${v.to === r.stop ? 'heading there' : 'there'}`
      : `Rush at ${r.name}, ~${span(sec)} from you`;
    $('nudge-how').textContent = `Ends in ${span(r.ends_in_s)}. Straight line at ${CROW_KMH} km/h, game time ×${s.speedup || 1}; streets are longer.`;
    $('nudge-tip').textContent = myClass(s)
      ? 'Tip: none of these strategies aims at rushes. A change of strategy could chase them.'
      : 'Tip: your car\'s strategy decides where it goes. One that chases rushes could earn more.';
    $('nudge').hidden = false;
  }

  function drawNotes(s) {
    // What the lock means, once for every taxi: the line the big screen carries in its footer.
    const fn = $('foot-notes');
    fn.replaceChildren(lock(), `Proven private: a Cloud Run car only the dispatch may call. Each fare ×${factor(s)}.`);
    // What the cost and the over mark mean, once for every taxi: the big screen's footer lines.
    $('foot-cost').replaceChildren(over(),
      'Over the ceiling: the car keeps paying its cost and earns no fares until it is back under. A Cloud Run car pays points a minute for its vCPU, memory and instances, by its region band (near, Europe, far).');
    // The lock and the ceiling are a Cloud Run car's: a phone with a hosted taxi is not told of them.
    $('foot-notes').hidden = $('foot-cost').hidden = myClass(s);
    $('notes').textContent =
      `Streets and travel times: ${s.routes}${s.traffic ? `, traffic now ×${s.traffic} of free flow` : ''}. ` +
      'A filled dot on the map is a car with a passenger.';
  }

  // ---- the map -----------------------------------------------------------------------------

  const fail = msg => { const e = $('err'); e.textContent = msg; e.hidden = false; e.parentElement.classList.add('nomap'); };
  let map = null, cars = new Map(), stops = new Map(), mapFirst = true;
  // Your own taxi's way: one line from it to where
  // it heads (and on to the drop-off of the best fare there, while it goes to a pickup), two rings for
  // the pickup and the drop-off. Only your taxi: one Polyline and two Markers, drawn from /state.
  let line = null, pins = null, trail = null, follow = false;

  // Google's standard map, as on the big screen: no colour style and
  // no map id; the rules left only hide.
  const mapStyles = () => [
    { featureType: 'poi', stylers: [{ visibility: 'off' }] },
    { featureType: 'transit', stylers: [{ visibility: 'off' }] },
    // The city's own name lay under the taxis, as on the big screen; the districts stay.
    { featureType: 'administrative.locality', elementType: 'labels', stylers: [{ visibility: 'off' }] },
  ];

  async function loadMaps() {
    const cfgRes = await (await fetch('/config')).json();
    if (!cfgRes.mapsKey) throw new Error('This dispatch has no Maps key, so there is no map. The board below still updates.');
    window.gm_authFailure = () => fail('Google Maps rejected the key. The board below still updates.');
    await new Promise((ok, bad) => {
      window.__mapsReady = ok;
      const s = document.createElement('script');
      s.src = `https://maps.googleapis.com/maps/api/js?key=${encodeURIComponent(cfgRes.mapsKey)}&v=weekly&loading=async&callback=__mapsReady`;
      s.onerror = () => bad(new Error('The map did not load. The board below still updates.'));
      document.head.appendChild(s);
    });
  }

  function makeMap(s) {
    map = new google.maps.Map($('map'), {
      center: s.landmarks[0] || { lat: 0, lng: 0 }, zoom: 13, disableDefaultUI: true,
      gestureHandling: 'cooperative',   // one finger scrolls the page; two move the map
      backgroundColor: colour('--surface-2'), styles: mapStyles(), // the ground until the tiles come
    });
    if (s.landmarks.length > 1) {
      const box = new google.maps.LatLngBounds();
      s.landmarks.forEach(l => box.extend(l));
      map.fitBounds(box, parseInt(token('--s-5'), 10));
    }
    google.maps.event.addListenerOnce(map, 'tilesloaded', () => stamp('map'));
    // A drag of the map is a wish to look elsewhere: following stops.
    if (google.maps.event.addListener) google.maps.event.addListener(map, 'dragstart', () => { if (follow) setFollow(false); });
  }

  const carIcon = (name, carrying, mine) => ({
    path: google.maps.SymbolPath.CIRCLE, scale: mine ? 9 : carrying ? 7 : 5,
    fillColor: hue(name), fillOpacity: carrying || mine ? 1 : 0.2,
    strokeColor: mine ? colour('--ink') : hue(name), strokeWeight: mine ? 3 : 2,
    labelOrigin: new google.maps.Point(0, -2.4),
  });
  // A stop's dot, as on the big screen (index.html, stopIcon): it grows with the passengers waiting,
  // up to 15, and is ink, orange and red by the lines /state sends (busy, rush.go:
  // relative to a stop's share of the target). An older referee sends none: 6 and 10.
  const stopColour = (n, b) => colour(n >= b.red_at ? '--red' : n >= b.orange_at ? '--orange' : '--ink');
  const stopIcon = (n, b) => ({
    path: google.maps.SymbolPath.CIRCLE, scale: 4 + Math.min(n, 15) * 1.5,
    fillColor: stopColour(n, b), fillOpacity: n ? 0.95 : 0.25, strokeColor: stopColour(n, b), strokeWeight: 1,
  });

  // A rush (rush.go): while /state has one, a banner over the map's top names its stop.
  function drawRush(s) {
    const el = $('rush');
    if (!s.rush) { el.hidden = true; return; }
    el.textContent = `Rush at ${s.rush.name}!`;
    el.hidden = false;
  }

  function drawMap(s) {
    if (!map) return;
    const waiting = {};
    for (const p of s.passengers) waiting[p.from] = (waiting[p.from] || 0) + 1;
    const b = s.busy || { orange_at: 6, red_at: 10 }, lines = `${b.orange_at}/${b.red_at}`;
    for (const l of s.landmarks) {
      const n = waiting[l.id] || 0;
      let st = stops.get(l.id);
      if (!st) { st = { n: -1, marker: new google.maps.Marker({ map, position: l, zIndex: 1, title: l.name }) }; stops.set(l.id, st); }
      if (st.n !== n || st.lines !== lines) { st.n = n; st.lines = lines; st.marker.setIcon(stopIcon(n, b)); }
    }
    const now = performance.now();
    const onStreets = s.vehicles.filter(v => !v.parked); // a parked taxi is off the map too
    for (const v of onStreets) {
      const mine = !!me && v.name === me.name;
      const pos = { lat: v.lat, lng: v.lng };
      let c = cars.get(v.id);
      if (!c) {
        c = { from: pos, to: pos, cur: pos, t0: now, carrying: null,
              marker: new google.maps.Marker({ map, position: pos, title: v.name, zIndex: mine ? 100 : 10 }) };
        cars.set(v.id, c);
      }
      c.from = c.cur; c.to = pos; c.t0 = now; c.mine = mine;
      if (c.carrying !== v.carrying) { c.carrying = v.carrying; c.marker.setIcon(carIcon(v.name, v.carrying, mine)); }
      if (mine && !c.labelled) { c.labelled = true; c.marker.setLabel({ text: 'You', color: colour('--ink'), fontSize: token('--t-2'), fontWeight: '700' }); }
    }
    const here = new Set(onStreets.map(v => v.id));
    for (const [id, c] of cars) if (!here.has(id)) { c.marker.setMap(null); cars.delete(id); }
    drawRoute(s, onStreets.find(v => me && v.name === me.name));
  }

  const ring = (cssVar, scale) => ({ path: google.maps.SymbolPath.CIRCLE, scale, fillOpacity: 0, strokeColor: colour(cssVar), strokeWeight: 4 });
  function drawRoute(s, v) {
    if (!pins) {
      pins = { pickup: new google.maps.Marker({ map, position: s.landmarks[0], zIndex: 50, title: 'Pickup', visible: false }),
               dropoff: new google.maps.Marker({ map, position: s.landmarks[0], zIndex: 50, title: 'Drop-off', visible: false }) };
      pins.pickup.setIcon(ring('--blue', 16)); pins.dropoff.setIcon(ring('--green', 16));
    }
    const show = (m, l) => { if (l) m.setPosition(l); if (m.setVisible) m.setVisible(!!l); m.shown = !!l; };
    trail = null;
    let pick = null, drop = null;
    if (v && v.to) {
      if (v.carrying) drop = stop(s, v.to);
      else { pick = stop(s, v.to); const p = bestAt(s, v.to); drop = p ? stop(s, p.to) : null; }
      trail = [pick, drop].filter(Boolean).map(l => ({ lat: l.lat, lng: l.lng }));
    }
    show(pins.pickup, pick); show(pins.dropoff, drop);
    $('follow').hidden = !v;
    if (!v && follow) setFollow(false);
    if (google.maps.Polyline && !line) {
      line = new google.maps.Polyline({ map, clickable: false, zIndex: 40, strokeColor: hue(me ? me.name : ''), strokeOpacity: 0.9, strokeWeight: 5 });
    }
    paintTrail();
    const c = v && cars.get(v.id);
    if (follow && c) map.panTo(c.to);
  }
  // The line starts at your taxi as it is drawn, so it shortens as the taxi moves along it.
  function paintTrail() {
    if (!line) return;
    const c = trail && [...cars.values()].find(c => c.mine);
    line.setPath(c ? [c.cur, ...trail] : []);
  }

  function setFollow(on) {
    follow = on;
    $('follow').setAttribute('aria-pressed', String(on));
    $('follow').textContent = on ? 'Following my taxi' : 'Follow my taxi';
    const c = [...cars.values()].find(c => c.mine);
    if (on && map && c) { if (map.getZoom && map.getZoom() < 14) map.setZoom(15); map.panTo(c.cur); }
  }
  $('follow').addEventListener('click', () => setFollow(!follow));

  // A car moves from where it was to where /state says it is, over one poll.
  function frame() {
    const now = performance.now();
    for (const c of cars.values()) {
      const f = Math.min(1, (now - c.t0) / pollWait);
      c.cur = { lat: c.from.lat + (c.to.lat - c.from.lat) * f, lng: c.from.lng + (c.to.lng - c.from.lng) * f };
      c.marker.setPosition(c.cur);
    }
    paintTrail();
    requestAnimationFrame(frame);
  }

  $('find').addEventListener('click', () => {
    if (!me) return;
    $('map').scrollIntoView({ block: 'start' });
    const c = [...cars.values()].find(c => c.mine);
    if (map && c) { map.setZoom(15); map.panTo(c.cur); }
    document.querySelector('#board tr.me')?.scrollIntoView({ block: 'nearest' });
  });

  // ---- the poll ----------------------------------------------------------------------------

  const live = (state, text) => { const e = $('live'); e.dataset.state = state; e.textContent = text; };
  let pollWait = POLL, timer = 0;

  function apply(s) {
    last = s;
    const all = rows(s);
    drawYou(s, all);
    drawBoard(s, all);
    drawNotes(s);
    stamp('board');
    drawMap(s);
    drawRush(s);
    $('you-more').hidden = !($('you-notes').children.length || !$('drive').hidden || !$('nudge').hidden || !$('lab').hidden);
    if (!mapStarted) { afterCard(); startMap(); }
  }
  // After the first card: the files that can wait. The horn's sound and the lab need the taxi's token.
  function afterCard() {
    lazy('/horn.js');
    if (honk) lazy('/join/ask.css');
    if (drive) lazy('/watch/lab.js').then(() => {
      const m = last && me && rows(last).find(r => r.v.name === me.name);
      if (m && isHosted(m.v) && !$('drive').hidden) drawLab(last, m.v);
    });
  }

  async function poll() {
    timer = 0;
    if (document.hidden) return;      // a hidden tab asks nothing; visibilitychange asks at once
    try {
      const r = await fetch('/state', { cache: 'no-store' });
      if (!r.ok) throw new Error(`GET /state ${r.status}`);
      apply(await r.json());
      pollWait = POLL;
      live('ok', 'Live');
    } catch (e) {
      pollWait = Math.min(pollWait * 2, POLL_MAX);
      live('bad', 'Reconnecting');
    }
    timer = setTimeout(poll, pollWait);
  }
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && !timer) poll();
  });

  // The board runs first and never waits for the map: a phone on a poor connection reads the
  // scores while Google's script loads, or without it. The map starts after the first /state,
  // which it needs for the landmarks.
  let mapStarted = false;
  async function startMap() {
    mapStarted = true;
    try {
      await loadMaps();
      makeMap(last);
      drawMap(last);
      requestAnimationFrame(frame);
    } catch (e) { fail(e.message); }
  }
  poll();
})();
