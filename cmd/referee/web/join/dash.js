// A hosted taxi's dashboard. It shows the taxi this browser keeps
// (rush.taxi, written by the join page) from GET /dash?name=..., one read every DASH_EVERY ms while
// the page is in front, and never /state: a read is about 2 kB, /state 40 kB at 120 taxis
// (a load check). It signals the referee as the join page does, so the taxi drives
// while this page is open, and has the taxi's picker and horn (hosted.js).
(function () {
  const KEY = 'rush.taxi';
  const DASH_EVERY = 3000;
  const cfg = Object.assign({ game: 'City Rush' }, window.RUSH || {});
  const $ = id => document.getElementById(id);
  const set = (id, text) => { $(id).textContent = text; };
  const clock = iso => new Date(iso).toLocaleTimeString([], { hour12: false });
  $('game').textContent = cfg.game;

  let t = null;
  try { t = JSON.parse(localStorage.getItem(KEY)); } catch (e) { /* no storage: no taxi */ }
  const none = text => {
    $('board').hidden = true; $('none').hidden = false; $('dash-sub').hidden = true;
    set('none-msg', text);
  };
  if (!t || !t.name || !t.token) return none('This browser has no taxi. Get one on the join page.');

  document.title = `${t.name} · ${cfg.game}`;
  set('dash-name', t.name);
  window.RushHosted.keepHere(() => t);
  const drive = window.RushHosted.picker($('drive'), t);
  const honk = window.RushHosted.honker($('honk'), t);
  $('dismiss').addEventListener('click', async () => {
    if (!confirm('Dismiss your taxi? It leaves the game and the map, and you can get a new one.')) return;
    if (await window.RushHosted.dismiss(t) === 'error') return alert('Could not reach the dispatch. Your taxi is still here: try again.');
    location.href = '/join';
  });

  const row = (cells, mark) => {
    const tr = document.createElement('tr');
    cells.forEach((c, i) => {
      const td = document.createElement('td');
      td.textContent = c;
      if (mark && i === mark.col) td.className = mark.name;
      tr.append(td);
    });
    return tr;
  };
  const answerText = (a, missed) => {
    if (missed) return `no valid answer: ${missed}`;
    if (a.action === 'pickup') return `pick up ${a.passenger || ''}`;
    if (a.action === 'goto') return `go to ${a.landmark || ''}`;
    return a.action || '?';
  };

  function paint(d) {
    $('none').hidden = true; $('board').hidden = false; $('dash-sub').hidden = false;
    set('dash-sub', d.parked ? window.RushHosted.PARKED
      : `${d.asked} asks so far. It drives the ${d.strategy} way.`);
    set('d-score', d.score);
    set('d-points', d.window_min ? `${d.points} points in the last ${d.window_min} min` : '');
    set('d-place', `#${d.place}`);
    set('d-of', `of ${d.of} hosted ${d.of === 1 ? 'taxi' : 'taxis'}${d.window_min ? ', by the window' : ''}`);
    set('d-fares', d.deliveries);
    set('d-answers', `${d.asked - d.missed} / ${d.asked}`);
    const why = Object.keys(d.why || {}).sort().map(k => `${k} ${d.why[k]}`).join(', ');
    set('d-answer-note', d.missed ? `valid; missed ${why}` : 'valid');
    set('d-latency', Math.round(d.latency_ms));
    drive.set(d.strategy);
    honk.setHorn(d.horn);

    const ev = $('d-events');
    ev.replaceChildren();
    (d.recent || []).slice().reverse().forEach(e => {
      const miss = e.kind === 'missed';
      ev.append(row([clock(e.at), miss ? 'no valid answer' : 'fare delivered', e.what], { col: 2, name: miss ? 'bad' : 'ok' }));
    });
    if (!ev.children.length) ev.append(row(['Nothing yet.'], { col: 0, name: 'none' }));

    const asks = $('d-asks');
    asks.replaceChildren();
    (d.asks || []).forEach(a => asks.append(row([clock(a.at), a.landmark, `${a.passengers} passengers`,
      answerText(a.answer, a.missed), a.ms.toFixed(1)], a.missed ? { col: 3, name: 'bad' } : null)));
    if (!asks.children.length) asks.append(row(['None yet.'], { col: 0, name: 'none' }));
  }

  // A read that fails keeps the last figures; a taxi the referee does not list as hosted (a new
  // game, or a car with its own address) says so and points to the join page.
  async function tick() {
    for (;;) {
      if (!document.hidden) {
        try {
          const r = await fetch(`/dash?name=${encodeURIComponent(t.name)}`, { cache: 'no-store' });
          window.rushLunch?.(parseFloat(r.headers.get('X-Lunch-In'))); // clock.js: the countdown to lunch
          if (r.status === 404) none('The dispatch does not list this taxi as a hosted taxi now. A new game may have started: get a new taxi on the join page.');
          else if (r.ok) paint(await r.json());
        } catch (e) { /* keep the last figures */ }
      }
      await new Promise(done => setTimeout(done, DASH_EVERY));
    }
  }
  tick();
})();
