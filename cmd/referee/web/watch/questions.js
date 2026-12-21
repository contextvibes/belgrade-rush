// The host console on /watch, for the host's phone while
// presenting. Only in a browser given the host key (/watch#host=<key>): clock.js keeps the key for
// this tab and takes it out of the address; this reads it from there and sends it in a header.
// Without the host key it stops at once: no read, no stylesheet, and the participant's page is
// left exactly as it is.
//
// With the key the page is a console, not a game view: the host's phone needs no map and no
// "no taxi" notice, only the time to lunch, its moves, and a live count. So, top to bottom: one live line ("142 taxis · rush at Slavija", from /state), the
// time to lunch large with its moves (clock.js), the questions, and Keep screen on at the foot.
// The game view (header, map, your taxi, the board) is hidden, and watch.js does not run
// (window.rushHost), so the host's phone loads no map and reads /state only for the live line.
//
// The questions. Each question in the inbox has Add to screen and Dismiss; either takes
// it off the phone. The big screen shows the added ones as a queue, first added large. A small
// "On screen" part, under the inbox, lists that queue with a Remove on every row, so the host can
// move on or take a wrong Add back. The queue sits under the inbox so it never buries it. Every question is set as text, never as markup. The
// inbox is read every 4 s while the page is visible, by this device only.
(function () {
  const READ = 4000;   // ms between reads of /questions
  const LIVE = 5000;   // ms between reads of /state for the live line
  const box = document.getElementById('questions-host');
  if (!box) return;
  const KEY = 'rush-host-key';
  const m = location.hash.match(/(?:^#|&)host=([^&]+)/);
  if (m) sessionStorage.setItem(KEY, decodeURIComponent(m[1]));
  const hostKey = sessionStorage.getItem(KEY) || '';
  if (!hostKey) return;

  // Host mode: the game view goes, and watch.js stands down (it checks window.rushHost).
  window.rushHost = true;
  for (const el of document.querySelectorAll('body > header.top, body > main')) el.hidden = true;
  document.title = 'Host';
  // The console's look, fetched only here: a participant's phone loads this script and nothing more.
  const css = document.createElement('link');
  css.rel = 'stylesheet'; css.href = '/watch/questions.css';
  document.head.append(css);

  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
  const button = (cls, text, label) => { const b = el('button', cls, text); b.type = 'button'; if (label) b.setAttribute('aria-label', label); return b; };

  // (0) The live line: taxis on the streets (parked hosted taxis left out), and the rush if any.
  const live = document.getElementById('host-live');
  async function readLive() {
    if (live && !document.hidden) {
      try {
        const r = await fetch('/state', { cache: 'no-store' });
        if (r.ok) {
          const s = await r.json();
          const n = (s.vehicles || []).filter(v => !v.parked).length;
          live.textContent = `${n} ${n === 1 ? 'taxi' : 'taxis'}` + (s.rush && s.rush.name ? ` · rush at ${s.rush.name}` : '');
          live.dataset.state = 'ok';
        } else { live.textContent = 'The dispatch did not answer.'; live.dataset.state = 'bad'; }
      } catch (e) { live.textContent = 'The dispatch did not answer.'; live.dataset.state = 'bad'; }
      live.hidden = false;
    }
    setTimeout(readLive, LIVE);
  }
  readLive();

  // (2) The questions: "On screen" (the big screen's queue), then the inbox.
  const on = el('section', 'q-on');
  on.setAttribute('aria-label', 'On the big screen');
  const onHead = el('h2', 'q-on-label', 'On screen');
  const onList = el('ol', 'q-on-list');
  on.append(onHead, onList);
  on.hidden = true;
  const head = el('div', 'q-head');
  const count = el('span', 'q-count');
  head.append(el('h2', null, 'Questions'), count);
  const said = el('p', 'q-said'); said.setAttribute('role', 'status');
  const list = el('ul', 'q-list');
  const none = el('p', 'q-none', 'No questions yet. They show here first, and only here.');
  box.replaceChildren(head, said, none, list, on); // the inbox first, the queue under it: a long queue never buries the inbox
  box.hidden = false;

  let gen = 0; // bumped by each move, so a read that started before it is not drawn over it
  function draw(v) {
    const qs = v.questions || []; // the inbox, newest first, from the referee
    const queue = v.queue || [];  // on the big screen, first added first
    count.textContent = `${qs.length} waiting`;
    none.hidden = qs.length > 0;
    on.hidden = queue.length === 0;
    onList.replaceChildren(...queue.map((q, i) => {
      const li = el('li', i === 0 ? 'q-on-now' : 'q-on-next');
      li.dataset.id = q.id;
      li.append(el('b', 'q-taxi', q.taxi), el('span', 'q-text', q.text));
      // A remove on every row, not only the first: a wrong Add is taken back from wherever it stands.
      const done = button('q-done', 'Remove', `Remove ${q.taxi}'s question from the big screen`);
      done.addEventListener('click', () => move('done', q.id, li));
      li.append(done);
      return li;
    }));
    list.replaceChildren(...qs.map(q => {
      const li = el('li', 'q-item');
      li.dataset.id = q.id;
      const add = button('q-add', 'Add to screen', `Add ${q.taxi}'s question to the big screen`);
      const drop = button('q-dismiss', 'Dismiss', `Dismiss ${q.taxi}'s question`);
      add.addEventListener('click', () => move('add', q.id, li));
      drop.addEventListener('click', () => move('dismiss', q.id, li));
      const row = el('div', 'q-moves');
      row.append(add, drop);
      li.append(el('b', 'q-taxi', q.taxi), el('span', 'q-text', q.text), row);
      return li;
    }));
  }
  async function move(what, id, li) {
    gen++;
    said.textContent = '';
    for (const b of li.querySelectorAll('button')) b.disabled = true;
    try {
      const r = await fetch(`/questions/${what}`, { method: 'POST', headers: { 'X-Host-Key': hostKey, 'Content-Type': 'application/json' },
        body: JSON.stringify({ id }) });
      if (r.ok) { gen++; draw(await r.json()); return; }
      said.textContent = (await r.text()).trim();
    } catch (e) { said.textContent = 'The dispatch did not answer.'; }
    for (const b of li.querySelectorAll('button')) b.disabled = false;
  }
  async function read() {
    if (!document.hidden) {
      const at = gen;
      try {
        const r = await fetch('/questions', { cache: 'no-store', headers: { 'X-Host-Key': hostKey } });
        if (r.ok) { const v = await r.json(); if (at === gen) { draw(v); said.textContent = ''; } }
        else said.textContent = (await r.text()).trim();
      } catch (e) { /* referee restarting: keep the last list */ }
    }
    setTimeout(read, READ);
  }
  read();

  // (4) Clear the game: removes every taxi, hosted and own, behind a confirm that names the count.
  // The count is read just before the confirm shows.
  // Questions and the lunch clock stay. POST /game/clear, with the host key.
  const clr = document.getElementById('host-clear');
  if (clr) {
    const [open, ask, q, yes, no, said2] = ['clear-open', 'clear-ask', 'clear-q', 'clear-yes', 'clear-no', 'clear-said'].map(id => document.getElementById(id));
    let n = 0;
    const plural = k => `${k} ${k === 1 ? 'taxi' : 'taxis'}`;
    const close = () => { ask.hidden = true; open.hidden = false; yes.disabled = no.disabled = false; };
    open.addEventListener('click', async () => {
      said2.textContent = '';
      try {
        const r = await fetch('/state', { cache: 'no-store' });
        n = r.ok ? ((await r.json()).vehicles || []).length : 0;
      } catch (e) { said2.textContent = 'The dispatch did not answer.'; return; }
      if (!n) { said2.textContent = 'No taxis to remove.'; return; }
      q.textContent = n === 1 ? 'Remove the 1 taxi?' : `Remove all ${n} taxis?`;
      yes.textContent = n === 1 ? 'Remove it' : `Remove all ${n}`;
      open.hidden = true; ask.hidden = false;
    });
    no.addEventListener('click', close);
    yes.addEventListener('click', async () => {
      yes.disabled = no.disabled = true;
      try {
        const r = await fetch('/game/clear', { method: 'POST', headers: { 'X-Host-Key': hostKey } });
        if (r.ok) { const v = await r.json(); said2.textContent = `Removed ${plural(v.removed)}.`; }
        else said2.textContent = (await r.text()).trim();
      } catch (e) { said2.textContent = 'The dispatch did not answer.'; }
      close();
    });
    clr.hidden = false;
  }

  // (3) The host's phone stays awake while it presents. A Screen Wake Lock, only here, with
  // the host key: the big screen, the join page and /watch without the key never ask for one. On by
  // default; the switch turns it off. The browser drops the lock when the page is hidden, so it is
  // asked again when the page shows. With no API, or a refusal (a battery saver), the switch gives
  // way to a note that says the screen may lock.
  const wake = document.getElementById('host-wake');
  const note = document.getElementById('host-wake-note');
  if (wake && note) {
    const sw = wake.querySelector('input');
    let lock = null;
    const cannot = () => { wake.hidden = true; note.hidden = false; };
    async function hold() {
      if (!sw.checked || document.hidden || lock) return;
      if (!('wakeLock' in navigator)) { cannot(); return; }
      try {
        lock = await navigator.wakeLock.request('screen');
        lock.addEventListener('release', () => { lock = null; });
      } catch (e) { cannot(); }
    }
    const drop = () => { if (lock) { lock.release(); lock = null; } };
    sw.addEventListener('change', () => { if (sw.checked) hold(); else drop(); });
    document.addEventListener('visibilitychange', () => { if (!document.hidden) hold(); });
    addEventListener('pagehide', drop);
    wake.hidden = false;
    hold();
  }
})();
