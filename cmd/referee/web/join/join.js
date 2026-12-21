// The join page. It registers a hosted taxi (POST /register with no URL), keeps the name and
// the dispatch's proof in this browser, and shows them again on reload. The game's name comes from
// window.RUSH (/workshop/config.js); no page spells it out.
(function () {
  const KEY = 'rush.taxi';      // {id, name, token, code}: what this page keeps
  const NAME_KEY = 'rush.name'; // the guide's "Is my car answering?" reads this one
  const WAY_KEY = 'rush.way';   // a laptop's choice at the gate: hosted, own or phone
  const cfg = Object.assign({ game: 'City Rush' }, window.RUSH || {});
  const $ = id => document.getElementById(id);
  const params = new URLSearchParams(location.search);
  document.title = `Join · ${cfg.game}`;
  $('game').textContent = cfg.game;

  // A browser can refuse storage (private mode, blocked): the page still works, once.
  const store = {
    read() { try { return JSON.parse(localStorage.getItem(KEY)); } catch (e) { return null; } },
    write(t) { try { localStorage.setItem(KEY, JSON.stringify(t)); localStorage.setItem(NAME_KEY, t.name); return true; } catch (e) { return false; } },
    clear() { try { localStorage.removeItem(KEY); } catch (e) { /* nothing to clear */ } },
  };

  const say = (el, text, state) => { el.textContent = text; if (state) el.dataset.state = state; else delete el.dataset.state; };

  // The two ways in: this page is the phone's. A laptop (a mouse,
  // no touch screen) is told so; a phone or a tablet is not. A laptop at more than a phone's width
  // chooses at the gate before any form shows; a laptop window as narrow as a phone keeps
  // the note. A phone fails the first test, so it sees neither, and the page as before.
  const LAPTOP = matchMedia('(hover: hover) and (pointer: fine)').matches;
  const GATED = LAPTOP && matchMedia('(min-width: 641px)').matches;
  $('on-laptop').hidden = !LAPTOP || GATED;
  // On a gated laptop the hosted taxi has its own dashboard, so the card does not send it to the guide.
  // A phone has no use for the laptop's dashboard either: the link shows on a laptop as narrow as a phone only.
  if (!LAPTOP || GATED) $('tally-laptop').parentElement.hidden = true;
  const way = {
    read() { try { return localStorage.getItem(WAY_KEY) || ''; } catch (e) { return ''; } },
    write(w) { try { localStorage.setItem(WAY_KEY, w); } catch (e) { /* asked again next time */ } },
    clear() { try { localStorage.removeItem(WAY_KEY); } catch (e) { /* nothing to clear */ } },
  };

  // With the event log on, the form says so, in the words of the guide's step 4.
  $('events').hidden = !cfg.events;

  const IN = 'You are in. Your taxi is on the big screen.';
  const LOOKING = 'Looking for your taxi.';
  const AWAY = 'The game does not answer now. Try again in a moment.';
  const GONE = 'Your taxi is gone. A new game has started, and your taxi is not in it.'; // /watch says the same

  // joined: the referee has just given out this taxi. One kept from before is first looked for.
  let mine = null, drive = null, honk = null;
  // The signal that keeps a hosted taxi on the streets while this page is open (hosted.js).
  const here = window.RushHosted.keepHere(() => mine);
  const showTaxi = (t, kept, joined) => {
    mine = t;
    here();
    drive = window.RushHosted.picker($('drive'), t);
    honk = window.RushHosted.honker($('honk'), t);
    $('drive').hidden = $('honk').hidden = $('tally').hidden = true;
    $('enter').hidden = true; $('taxi').hidden = false;
    $('gate').hidden = $('by-phone').hidden = $('by-own').hidden = true;
    $('taxi-name').textContent = t.name;
    say($('status'), kept ? '' : 'This browser cannot keep your taxi, so it lasts for this page only.', kept ? '' : 'bad');
    document.title = `${t.name} · ${cfg.game}`;
    showGone(false);
    $('taxi-lede').textContent = joined ? IN : LOOKING;
    onBoard(t);
  };
  // The taxi's card: once a hosted taxi is found, its score and its
  // place in its class, read from GET /card every CARD_EVERY ms. A card read is about a hundred
  // bytes; /state is 40 kB at 120 taxis (a load check), so the card never reads it.
  // A page in the back reads nothing; a failed read keeps the last figures; a taxi the referee no
  // longer lists hides the card.
  const CARD_EVERY = 3000;
  const showCard = c => {
    $('tally').hidden = c.class !== 'hosted';
    $('tally-place').textContent = `${c.place} of ${c.of}`;
    $('tally-score-head').textContent = c.window_min ? `Last ${c.window_min} min` : 'Score';
    $('tally-score').textContent = c.window_min ? c.points : c.score;
  };
  async function card(t) {
    while (mine === t) {
      if (!document.hidden) {
        try {
          const r = await fetch(`/card?name=${encodeURIComponent(t.name)}`, { cache: 'no-store' });
          if (mine !== t) return;
          window.rushLunch?.(parseFloat(r.headers.get('X-Lunch-In'))); // clock.js: the countdown to lunch
          if (r.status === 404) $('tally').hidden = true;
          else if (r.ok) showCard(await r.json());
        } catch (e) { /* keep the last figures */ }
      }
      await new Promise(done => setTimeout(done, CARD_EVERY));
    }
  }
  const showGone = gone => {
    $('gone').hidden = !gone; $('taxi-lede').hidden = gone;
    $('watch').hidden = $('next-step').hidden = gone;
    if (gone) $('drive').hidden = $('honk').hidden = $('tally').hidden = $('dash-link').hidden = true;
    say($('gone-msg'), gone ? GONE : '', 'bad');
    if (gone) say($('status'), '', '');
  };
  const showForm = () => {
    mine = null; $('taxi').hidden = true; document.title = `Join · ${cfg.game}`;
    if (GATED && way.read() !== 'hosted') return showWay(way.read());
    $('enter').hidden = false; if (!offered) return roll();
  };

  // The gate, on a gated laptop only: no choice yet shows the three ways and no form; hosted
  // shows the form, with the way back; phone shows the QR code and joins nothing; own points to the
  // guide. Nothing is asked of the referee until hosted is chosen.
  function showWay(w) {
    if (!['hosted', 'own', 'phone'].includes(w)) w = '';
    $('gate').hidden = w !== '';
    $('enter').hidden = w !== 'hosted';
    $('choose-again').hidden = w !== 'hosted';
    $('by-phone').hidden = w !== 'phone';
    $('by-own').hidden = w !== 'own';
    if (w === 'hosted' && !offered) return roll();
    if (w === 'phone') return drawQr();
  }
  // The big screen's QR code (/qr.js), fetched only when a laptop asks for it: a phone loads
  // nothing new. It carries this page's address with the room's code, as the big screen's does.
  let qrLoad = null;
  const loadQr = () => qrLoad || (qrLoad = new Promise((ok, fail) => {
    const s = document.createElement('script');
    s.src = '/qr.js'; s.onload = ok; s.onerror = () => { qrLoad = null; fail(); };
    document.head.append(s);
  }));
  const QUIET = 4; // modules of quiet zone, as on the big screen
  async function drawQr() {
    const given = params.get('code') || '';
    $('by-phone-code').hidden = !!given;
    const code = (given || $('phone-code').value).trim();
    const link = `${location.origin}/join${code ? `?code=${encodeURIComponent(code)}` : ''}`;
    $('join-link').textContent = link;
    const svg = $('join-qr');
    try { await loadQr(); } catch (e) { svg.hidden = true; return; }
    const rows = qrMatrix(link);
    if (!rows) { svg.hidden = true; return; } // too long for the code: the address still stands
    const n = rows.length + 2 * QUIET;
    svg.hidden = false;
    svg.setAttribute('viewBox', `0 0 ${n} ${n}`);
    svg.querySelector('path').setAttribute('d', qrPath(rows, QUIET));
  }
  $('phone-code').addEventListener('input', drawQr);
  $('way-hosted').addEventListener('click', () => { way.write('hosted'); showWay('hosted'); });
  $('way-own').addEventListener('click', () => way.write('own')); // the link goes on to the guide
  // With the room's code in this page's address, the ways to the guide carry it (/w/<code>), so
  // the guide fills it into step 4's commands.
  if (params.get('code')) {
    const toGuide = `/w/${encodeURIComponent(params.get('code').trim())}`;
    document.querySelectorAll('a[href="/workshop/"]').forEach(a => { a.href = toGuide; });
  }
  $('way-phone').addEventListener('click', () => { way.write('phone'); showWay('phone'); });
  for (const b of document.querySelectorAll('[data-back]')) b.addEventListener('click', () => { way.clear(); showWay(''); });

  // The referee's own view: is this taxi on /state? A new game (-fresh) drops every taxi; a
  // normal restart keeps them. /state is built once a tick (a quarter second), so a taxi just
  // joined shows up a moment later: only MISSES answers in a row without it say it is gone.
  // A read that fails says nothing about the taxi. Nothing here drops the name and token kept
  // in this browser: only a new taxi, or "This is not my taxi", replaces them.
  const MISSES = 3;
  async function onBoard(t) {
    for (let missed = 0, wait = 1000; mine === t; await new Promise(done => setTimeout(done, wait))) {
      let cars;
      try {
        const r = await fetch('/state', { cache: 'no-store' });
        if (!r.ok) throw new Error(`GET /state ${r.status}`);
        cars = (await r.json()).vehicles;
        if (!Array.isArray(cars)) throw new Error('GET /state: no vehicles');
      } catch (e) {
        if (mine !== t) return;
        missed = 0; wait = 3000;
        if ($('gone').hidden) $('taxi-lede').textContent = AWAY;
        continue;
      }
      if (mine !== t) return;
      const v = cars.find(v => v.name === t.name);
      if (v) {
        showGone(false);
        // The picker is for a hosted taxi: a Cloud Run car taken back here has no settings.
        $('drive').hidden = $('honk').hidden = v.class !== 'hosted';
        $('dash-link').hidden = !GATED || v.class !== 'hosted';
        drive.set(v.strategy);
        honk.setHorn(v.horn);
        // Parked (no page had it open for 5 minutes): this page's signal brings it back within a
        // turn, so it is read again until it drives.
        if (v.parked) {
          missed = 0; wait = 1000;
          $('taxi-lede').textContent = window.RushHosted.PARKED;
          say($('status'), '', '');
          continue;
        }
        $('taxi-lede').textContent = IN;
        if (v.class === 'hosted') card(t);
        return say($('status'), 'On the big screen.', 'ok');
      }
      wait = 1000;
      if (++missed >= MISSES) { wait = 3000; if ($('gone').hidden) showGone(true); }
    }
  }

  // The code from the QR link (?code=...) fills the field; it stays editable.
  $('code').value = params.get('code') || '';
  $('phone-code').value = $('code').value;

  // The referee offers the name (GET /name) and takes no other: nobody types free text onto the
  // big screen. A re-roll asks again, and never shows the name it already shows.
  let offered = '';
  async function rollName(avoid) {
    for (let i = 0; i < 5; i++) {
      const r = await fetch('/name', { cache: 'no-store' });
      if (!r.ok) throw new Error(`GET /name ${r.status}`);
      const name = (await r.text()).trim();
      if (name && name !== avoid) return name;
    }
    throw new Error('GET /name gave no new name');
  }
  async function roll() {
    $('reroll').disabled = true;
    try { offered = await rollName(offered); $('name').textContent = offered; say($('msg'), '', ''); }
    catch (e) { say($('msg'), 'Could not get a name from the game. Check your connection and try again.', 'bad'); }
    finally { $('reroll').disabled = false; }
  }
  $('reroll').addEventListener('click', roll);

  const saved = store.read();
  if (saved && saved.name && saved.token) showTaxi(saved, true, false);
  else if (GATED) showWay(way.read());
  else roll();

  $('form').addEventListener('submit', async e => {
    e.preventDefault();
    const msg = $('msg'), go = $('go');
    // The name on the page, the one the referee offered.
    const code = $('code').value.trim(), name = offered;
    if (!code) return say(msg, 'Enter the join code from the screen.', 'bad');
    if (!name) return say(msg, 'The game has not given a name yet. Take another.', 'bad');
    go.disabled = true; say(msg, 'Joining…', '');
    try {
      const body = { name, code }; // no url: the taxi is hosted
      const r = await fetch('/register', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      if (r.status === 200) {
        const t = await r.json();
        const got = { id: t.id, name: t.name, token: t.token, code };
        const kept = store.write(got);
        say(msg, '', '');
        showTaxi(got, kept, true);
      } else if (r.status === 403) say(msg, 'That join code is not right. Read it again from the screen.', 'bad');
      else if (r.status === 409) {
        await roll(); say(msg, 'Someone took that name a moment ago. Here is another.', 'bad');
      } else if (r.status === 400) { await roll(); say(msg, 'The game would not take that name. Here is another.', 'bad'); }
      else say(msg, `The game said ${r.status}. Try again in a moment.`, 'bad');
    } catch (err) {
      say(msg, 'Could not reach the game. Check your connection and try again.', 'bad');
    } finally { go.disabled = false; }
  });

  // One tap: a new name, with the code this browser has. It goes through the form, so a refusal
  // (a new game can have a new code) lands there, with its words and the field to mend it.
  $('again').addEventListener('click', async () => {
    const code = params.get('code') || mine.code || '';
    if (GATED) way.write('hosted'); // a new hosted taxi is this laptop's choice
    $('again').disabled = true;
    try {
      $('code').value = code;
      offered = '';
      await showForm();
      if (offered) $('form').requestSubmit();
    } finally { $('again').disabled = false; }
  });

  // Dismiss: the dispatch takes the taxi off the game and the board, proven by
  // the proof this browser keeps; then the page forgets it, and the next "Get my taxi" is a new one.
  $('dismiss').addEventListener('click', async () => {
    if (!confirm('Dismiss your taxi? It leaves the game and the map, and you can get a new one.')) return;
    const t = mine;
    $('dismiss').disabled = true;
    try {
      const out = await window.RushHosted.dismiss(t);
      if (out === 'error') return say($('status'), 'Could not reach the game. Your taxi is still here: try again.', 'bad');
      store.clear(); showForm();
      say($('msg'), 'Your taxi left the game.', 'ok');
    } finally { $('dismiss').disabled = false; }
  });
})();
