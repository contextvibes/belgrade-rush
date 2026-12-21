// The workshop guide. One list of pages below drives the top bar's route, the agenda, the
// step heads and prev/next, so a step is renamed or retimed in one place.
// The session takes 45 minutes. Its first 30 cover the steps with a minute (min); the steps
// without one are for the last 15 minutes, and for whoever finishes later from these pages.
// Per-session values come from window.RUSH (config.js, written by the referee from its
// flags); every one has a fallback. The game's name is one of them: no page spells it out.
(function () {
  const PAGES = [
    { id: 'home', href: './', title: 'Home' },
    { id: 'credit', n: 1, href: '01-credit.html', title: 'Claim your credit', min: 0, dur: 8, svc: [['Billing', 'yellow']],
      desc: 'Sign in, open the claim link, and get the credit that pays for today.' },
    { id: 'setup', n: 2, href: '02-setup.html', title: 'Set up your project', min: 8, dur: 10, svc: [['Cloud Shell', '']],
      desc: 'Open Cloud Shell, make a project, link your credit, and switch on Cloud Run.' },
    { id: 'deploy', n: 3, href: '03-deploy.html', title: 'Deploy the stock car', min: 18, dur: 6, svc: [['Cloud Run', ''], ['IAM', 'red']],
      desc: 'One command puts a ready-made taxi brain on Cloud Run. Then let the dispatch read its settings.' },
    { id: 'join', n: 4, href: '04-join.html', title: 'Join the game', min: 24, dur: 6, svc: [['Dispatch', 'green']],
      desc: 'Register with the dispatch, find your taxi on the big screen, and watch your own traffic.' },
    { id: 'tune', n: 5, href: '05-tune.html', title: 'Trade cheap, fast and good', dur: 8, svc: [['Cloud Run', '']],
      desc: 'Change one setting: CPU, memory, instances, region, or who may call your car. See what it does to your score.' },
    { id: 'ai', n: 6, href: '06-ai.html', title: 'Ask Gemini for advice', dur: 7, svc: [['Gemini', 'yellow']],
      desc: 'Optional: copy a prompt into Google AI Studio for advice on your settings, or for a car of your own.' },
    { id: 'how', href: 'referee-and-taxi.html', title: 'The dispatch and your taxi', short: 'Dispatch and taxi' },
    { id: 'own', href: 'own-car.html', title: 'Write your own car', short: 'Write a car', mark: '+', svc: [['Cloud Build', '']] },
    { id: 'day', href: 'day-board.html', title: 'How the day is scored', short: 'Scoring', mark: '★' },
    { id: 'help', href: 'troubleshooting.html', title: 'When it goes wrong', short: 'Help' },
    { id: 'glossary', href: 'glossary.html', title: 'Glossary', short: 'Glossary' },
  ];
  const STEPS = PAGES.filter(p => p.n);
  const TIMED = STEPS.filter(p => p.min != null);   // the 30-minute start
  const START_MIN = 30;                             // the steps end here: the taxi is on the streets
  const SESSION_MIN = 45;                           // a start's length: the room's time
  const here = PAGES.find(p => p.id === document.body.dataset.page) || PAGES[0];

  const cfg = Object.assign({ game: 'City Rush', start: null, referee: location.origin, region: null, image: null, refereeSa: null, creditUrl: null,
    creditLasts: '', speed: '', speedFloor: '', window: '', events: '', day: '', utc: '', starts: '' }, window.RUSH || {});
  // The credit's hours: when its claim window opens and how long it lasts from the claim, and when the game and this
  // guide stop (the service scales down then, whatever the session's times). How long it lasts is the referee's
  // -credit-lasts (config.js); the other two are set here. An empty string hides the sentence that says it.
  const CREDIT = { opens: '', lasts: cfg.creditLasts, gameEnds: '' };
  // The guided starts: their day, its offset from UTC in the session's zone on that day, and the
  // clock time of each (one or more), from the referee's -event-day, -event-zone and -event-starts
  // (config.js). None set brings back the agenda of one start. -guide-start (GUIDE_START), when set, wins.
  const STARTS = { day: cfg.day, utc: cfg.utc, at: cfg.starts ? cfg.starts.split(',') : [] };
  const $ = (s, el) => (el || document).querySelector(s);
  const $$ = (s, el) => [...(el || document).querySelectorAll(s)];
  const make = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
  const GLYPH = '<svg class="glyph" viewBox="0 0 36 16" aria-hidden="true"><path class="g-case" d="M6 8 H30"/><path class="g-line" d="M6 8 H30"/><circle cx="6" cy="8" r="4.5"/><circle cx="30" cy="8" r="4.5"/></svg>';

  // clock times from the session start
  let startAt = null;
  if (cfg.start) {
    const m = /^(\d{1,2}):(\d{2})$/.exec(cfg.start);
    startAt = m ? new Date(new Date().setHours(+m[1], +m[2], 0, 0)) : new Date(cfg.start);
    if (isNaN(startAt)) startAt = null;
  }
  const starts = startAt ? [] : STARTS.at;
  const COUNT = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six'];
  // a clock time some minutes after a start
  const plus = (s, min) => { const m = +s.slice(0, 2) * 60 + +s.slice(3) + min; return [m / 60 | 0, m % 60].map(x => String(x).padStart(2, '0')).join(':'); };

  // The room's join code, kept in this browser by /w/<code> (web/w/index.html):
  // step 4 fills it into its commands in place of the question, so nobody types it in Cloud Shell.
  // Only a plain code: it goes into a shell command in single quotes.
  const roomCode = (() => {
    try { const c = localStorage.getItem('rush.code') || ''; return /^[A-Za-z0-9_-]{1,64}$/.test(c) ? c : ''; } catch (e) { return ''; }
  })();

  // per-session values in text, links and commands
  const fills = {
    codeKnown: roomCode ? 'yes' : '',
    game: cfg.game,
    referee: cfg.referee.replace(/\/$/, ''),
    region: cfg.region || 'REGION-ON-THE-SCREEN',
    image: cfg.image || 'STOCK-IMAGE-ON-THE-SCREEN',
    refereeSa: cfg.refereeSa || 'REFEREE-ACCOUNT-ON-THE-SCREEN',
    creditUrl: cfg.creditUrl || '',
    // the referee's switches, empty while off: a sentence about one is in data-if
    speed: cfg.speed, speedFloor: cfg.speedFloor, window: cfg.window, events: cfg.events,
    creditOpens: CREDIT.opens,
    creditLasts: CREDIT.lasts,
    gameEnds: CREDIT.gameEnds,
    starts: !starts.length ? '' : starts.length === 1 ? `One session, at ${starts[0]}. It takes ${SESSION_MIN} minutes.`
      : `${COUNT[starts.length] || starts.length} starts: ${starts.slice(0, -1).join(', ')} and ${starts[starts.length - 1]}. Each takes ${SESSION_MIN} minutes. Join any one.`,
    // when the last guided start ends, and with it the room's time: whoever stays on has a seat until then
    startsEnd: starts.length ? plus(starts[starts.length - 1], SESSION_MIN) : '',
  };
  $$('[data-fill]').forEach(el => {
    const v = fills[el.dataset.fill];
    if (!v) return;
    if (el.tagName === 'A') { el.href = v; el.textContent = v.replace(/^https?:\/\//, ''); } else el.textContent = v;
  });
  $$('[data-if]').forEach(el => { el.hidden = !fills[el.dataset.if]; });
  $$('[data-unless]').forEach(el => { el.hidden = !!fills[el.dataset.unless]; });
  // (only a block that has a fill: assigning textContent would flatten a placeholder mark in the others)
  $$('pre code').forEach(el => { if (el.textContent.includes('{{')) el.textContent = el.textContent.replace(/\{\{(\w+)\}\}/g, (m, k) => fills[k] || m); });
  // With the room's code known, step 4's question for it becomes the code itself. The register block
  // still lets a person pass on the name it was given: n leaves the code empty, and nothing is sent.
  const ASK_CODE = "printf 'Join code: '; read -r CODE";
  if (roomCode) $$('pre code').forEach(el => {
    if (!el.textContent.includes(ASK_CODE)) return;
    el.textContent = el.textContent.replace(ASK_CODE, el.textContent.includes('/name)')
      ? `CODE='${roomCode}'\n  printf 'Enter to join, n for another name: '; read -r ANSWER\n  [ "$ANSWER" = n ] && CODE=`
      : `CODE='${roomCode}'`);
  });
  document.title = `${document.title} · ${cfg.game}`;

  const hhmm = min => new Date(startAt.getTime() + min * 60000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });
  const clock = min => startAt ? hhmm(min) : (min === 0 ? 'start' : `+${min} min`);
  const nowStep = () => {
    if (!startAt) return null;
    const m = (Date.now() - startAt.getTime()) / 60000;
    return TIMED.find(s => m >= s.min && m < s.min + s.dur) || null;
  };

  // progress: a step is done when every task on its page is ticked
  const KEY = 'rush.w.';
  const read = id => { try { return JSON.parse(localStorage.getItem(KEY + id)) || null; } catch (e) { return null; } };
  const isDone = id => { const r = read(id); return !!r && r.total > 0 && r.ticked.length === r.total; };

  // top bar: the name, the route with a stop a step, the other pages
  const skip = make('a', 'skip', 'Skip to the page'); skip.href = '#main';
  const top = make('header', 'top');
  const brand = make('a', 'brand'); brand.href = './'; brand.innerHTML = GLYPH; brand.appendChild(make('span', null, cfg.game));
  const strip = make('nav', 'strip'); strip.setAttribute('aria-label', `The ${TIMED.length} steps of the 30-minute start, and ${STEPS.length - TIMED.length} for after it`);
  const stops = new Map();
  PAGES.filter(p => p === PAGES[0] || p.n).forEach(p => {
    if (p.n) strip.appendChild(make('i', 'leg'));
    const a = make('a', p.n ? (p.min == null ? 'later' : null) : 'home'); a.href = p.href;
    if (p.n) { a.appendChild(make('b', null, p.n)); a.title = p.title; stops.set(p.id, a); } else a.textContent = p.title;
    if (p === here) a.setAttribute('aria-current', 'page');
    strip.appendChild(a);
  });
  strip.appendChild(make('i', 'leg'));
  const end = make('span', 'end'); end.setAttribute('aria-hidden', 'true');
  const count = make('span', 'count');
  strip.append(end, count);
  const tools = make('div', 'tools');
  const links = make('nav', 'links'); links.id = 'more-pages'; links.setAttribute('aria-label', 'More pages');
  PAGES.filter(p => p.short).forEach(p => {
    const a = make('a', null, p.short); a.href = p.href;
    if (p === here) a.setAttribute('aria-current', 'page');
    links.appendChild(a);
  });
  const more = make('button', 'more', 'More'); more.type = 'button';
  more.setAttribute('aria-expanded', 'false'); more.setAttribute('aria-controls', 'more-pages');
  tools.append(links, more);
  top.append(brand, strip, tools);
  document.body.prepend(skip, top);
  const setOpen = open => { top.classList.toggle('open', open); more.setAttribute('aria-expanded', open); };
  more.addEventListener('click', () => setOpen(!top.classList.contains('open')));
  document.addEventListener('keydown', e => { if (e.key === 'Escape') setOpen(false); });

  function paint() {
    // the count is of the start's steps, the number the home page and the host give; a later step
    // that is done turns its own stop green and is not counted
    const done = TIMED.filter(s => isDone(s.id)).length;
    count.textContent = `${done} of ${TIMED.length} done`;
    stops.forEach((a, id) => {
      const s = STEPS.find(x => x.id === id), d = isDone(id);
      a.classList.toggle('done', d);
      a.setAttribute('aria-label', `Step ${s.n}: ${s.title}${s.min == null ? ', after the 30-minute start' : ''}${d ? ', done' : ''}`);
    });
    $$('.line li[data-id], .starts tr[data-id]').forEach(el => el.classList.toggle('done', isDone(el.dataset.id)));
  }
  function markNow() {
    const s = nowStep();
    stops.forEach((a, id) => a.classList.toggle('now', !!s && id === s.id));
    $$('.line li[data-id]').forEach(li => li.classList.toggle('now', !!s && li.dataset.id === s.id));
  }

  // which guided start is on: by the session's own clock, whatever the browser's time zone, and on
  // its day only. It marks a start, never a person's step.
  const startsNow = make('p', 'starts-now'); startsNow.setAttribute('role', 'status');
  function markStart() {
    if (!starts.length) return;
    const now = Date.now(), at = starts.map(s => Date.parse(`${STARTS.day}T${s}:00${STARTS.utc}`));
    const midnight = Date.parse(`${STARTS.day}T00:00:00${STARTS.utc}`);
    const today = now >= midnight && now < midnight + 24 * 3600000;
    const on = today ? at.findIndex(t => now >= t && now < t + SESSION_MIN * 60000) : -1;
    const next = at.findIndex(t => t > now);
    const one = starts.length === 1;
    const line = !today ? '' : on >= 0 ? (one ? 'The session is on now.' : `Start ${on + 1} is on now.`)
      : next >= 0 ? (one ? `The session starts at ${starts[next]}.` : `Next start ${starts[next]}.`)
      : (one ? 'The session is over. These pages stay, for working on your own.' : 'The guided starts are over. These pages stay, for working on your own.');
    if (startsNow.textContent !== line) startsNow.textContent = line;
    startsNow.hidden = !line;
    $$('.starts [data-start]').forEach(c => {
      const is = +c.dataset.start === on;
      c.classList.toggle('on', is);
      if (c.tagName === 'TH') { if (is) c.setAttribute('aria-current', 'time'); else c.removeAttribute('aria-current'); $('i', c).hidden = !is; }
    });
  }

  // step head, from the page list
  const head = $('.step-head');
  if (head) {
    head.appendChild(make('span', 'rstop', here.n || here.mark || '·'));
    const meta = [];
    if (here.n) meta.push(here.min != null ? `Step ${here.n} of ${TIMED.length}` : `Step ${here.n}`);
    if (here.n && here.min != null && startAt) meta.push(`${hhmm(here.min)}–${hhmm(here.min + here.dur)}`);
    if (here.dur) meta.push(here.min != null ? `${here.dur} min` : `about ${here.dur} min`);
    if (here.n && here.min == null) meta.push('after the 30-minute start');
    if (!here.n) meta.push('all day');
    head.appendChild(make('span', 'meta', meta.join(' · ')));
    (here.svc || []).forEach(([name, c]) => head.appendChild(make('span', `tag svc ${c}`, name)));
  }

  // the home agenda: the timed steps as a table, a column a start, then the route's later stops;
  // without STARTS the whole agenda is the route, one stop a step
  const agenda = $('#agenda');
  if (agenda) {
    const row = (p, cls) => {
      const li = make('li', cls); li.dataset.id = p.id;
      const a = make('a'); a.href = p.href;
      const when = make('span', 'when');
      when.appendChild(make('b', null, p.min != null ? clock(p.min) : 'later'));
      when.appendChild(make('i', null, p.min != null ? `${p.dur} min` : `about ${p.dur} min`));
      const what = make('span', 'what');
      const t = make('strong', null, p.title);
      what.append(t, make('span', 'desc', p.desc));
      a.append(make('span', 'rstop', p.n), when, what);
      li.appendChild(a); return li;
    };
    if (starts.length) {
      const table = make('table', 'starts'), thead = make('thead'), tbody = make('tbody'), hr = make('tr');
      const col = (tag, i, text) => { const c = make(tag, null, text); c.dataset.start = i; return c; };
      const th = make('th', null, 'Step'); th.scope = 'col'; hr.appendChild(th);
      starts.forEach((s, i) => { const h = col('th', i, starts.length === 1 ? 'Session' : `Start ${i + 1}`); h.scope = 'col'; h.appendChild(make('i', null, 'on now')); hr.appendChild(h); });
      const line = (first, min, id) => {
        const tr = make('tr'), h = make('th'); h.scope = 'row'; h.appendChild(first); tr.appendChild(h);
        if (id) tr.dataset.id = id; else tr.className = 'terminus';
        starts.forEach((s, i) => tr.appendChild(col('td', i, plus(s, min))));
        tbody.appendChild(tr);
      };
      TIMED.forEach(p => {
        const a = make('a'), what = make('span', 'what'); a.href = p.href;
        what.append(make('strong', null, p.title), make('span', 'desc', p.desc));
        a.append(make('span', 'rstop', p.n), what); line(a, p.min, p.id);
      });
      const box = make('div'), tt = make('span', 'what'), ts = make('span', 'rstop'); ts.setAttribute('aria-hidden', 'true');
      tt.appendChild(make('strong', null, 'Your taxi is on the streets')); box.append(ts, tt); line(box, START_MIN);
      thead.appendChild(hr); table.append(thead, tbody);
      const wrap = make('div', 'table'); wrap.appendChild(table);
      agenda.before(startsNow, wrap);
    } else {
      TIMED.forEach(p => agenda.appendChild(row(p)));
      const term = make('li', 'terminus'); const box = make('div');
      const tw = make('span', 'when'); tw.appendChild(make('b', null, clock(START_MIN)));
      const tt = make('span', 'what'); tt.appendChild(make('strong', null, 'Your taxi is on the streets. The 30-minute start ends here.'));
      const ts = make('span', 'rstop'); ts.setAttribute('aria-hidden', 'true');
      box.append(ts, tw, tt); term.appendChild(box); agenda.appendChild(term);
    }
    // the agenda is the steps; the pages off the route are in the menu and on the cards below it
    STEPS.filter(p => p.min == null).forEach(p => agenda.appendChild(row(p, 'rest')));
  }

  // tasks on this page
  const boxes = $$('.tasks input[type=checkbox]');
  if (boxes.length) {
    const saved = read(here.id);
    boxes.forEach((b, i) => {
      b.checked = !!saved && saved.ticked.includes(i);
      b.addEventListener('change', () => {
        localStorage.setItem(KEY + here.id, JSON.stringify({ total: boxes.length, ticked: boxes.map((x, j) => x.checked ? j : -1).filter(j => j >= 0) }));
        paint();
      });
    });
    if (!saved || saved.total !== boxes.length) localStorage.setItem(KEY + here.id, JSON.stringify({ total: boxes.length, ticked: saved ? saved.ticked.filter(i => i < boxes.length) : [] }));
  }
  const tick = () => { markNow(); markStart(); };
  paint(); tick(); setInterval(tick, 20000);

  // tabs
  $$('.tabs').forEach(tabs => {
    const btns = $$('.tab', tabs), panels = $$('.panel', tabs);
    const pick = i => btns.forEach((b, j) => { b.setAttribute('aria-selected', i === j); b.tabIndex = i === j ? 0 : -1; panels[j].hidden = i !== j; });
    btns.forEach((b, i) => {
      b.setAttribute('role', 'tab'); b.type = 'button';
      b.addEventListener('click', () => { pick(i); localStorage.setItem('rush.tab.' + tabs.dataset.tabs, i); });
      b.addEventListener('keydown', e => {
        const k = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (!k) return;
        const n = (i + k + btns.length) % btns.length; pick(n); btns[n].focus();
      });
    });
    const keep = +localStorage.getItem('rush.tab.' + tabs.dataset.tabs) || 0;
    pick(keep < btns.length ? keep : 0);
  });

  // prev / next
  const content = $('.content'), main = $('.main');
  const at = PAGES.indexOf(here);
  if (here.id !== 'home') {
    const pn = make('nav', 'pn'); pn.setAttribute('aria-label', 'Previous and next');
    const link = (p, cls, label) => { const a = make('a', cls); a.href = p.href; a.append(make('small', null, label), make('b', null, p.n ? `${p.n}. ${p.title}` : p.title)); return a; };
    if (at > 0) pn.appendChild(link(PAGES[at - 1], 'prev', '← Previous'));
    if (at < PAGES.length - 1) pn.appendChild(link(PAGES[at + 1], 'next', 'Next →'));
    content.appendChild(pn);
  }

  // copy buttons
  $$('.code').forEach(box => {
    const b = make('button', 'copy', 'Copy'); b.type = 'button';
    b.addEventListener('click', async () => {
      try { await navigator.clipboard.writeText($('code', box).textContent); b.textContent = 'Copied'; b.classList.add('ok'); }
      catch (e) { b.textContent = 'Select it'; }
      setTimeout(() => { b.textContent = 'Copy'; b.classList.remove('ok'); }, 1500);
    });
    box.appendChild(b);
  });

  // is my car answering? On every page, beside the text; it reads the referee's own /state.
  const rail = make('aside', 'rail'); rail.id = 'car'; rail.setAttribute('aria-label', 'Is my car answering?');
  rail.innerHTML = `<div class="check"><span class="game">Game: checking</span>
    <h3>Is my car answering?</h3>
    <p>Type the name you registered with. This is the dispatch's own view, so it is the truth.</p>
    <form><input autocomplete="off" placeholder="Your vehicle name" aria-label="Your vehicle name"><button type="submit">Check</button></form>
    <div class="verdict" data-state="" role="status"><i></i><span>Not checked yet</span></div>
    <div class="nums" hidden><div><b data-n="score">0</b><span>Score</span></div><div><b data-n="trips">0</b><span>Fares</span></div>
    <div><b data-n="ms">0</b><span>Answer ms</span></div><div><b data-n="miss">0%</b><span>Missed turns</span></div></div></div>`;
  // Beside the text on a wide window. Under 1100 px the page is one column and the readout follows the
  // text; on the home page that is after the last section, where a visitor may have a car to ask about,
  // and not between the agenda and what comes after it. It is moved, not reordered by CSS, so the
  // order on the page is the order a keyboard and a screen reader meet.
  const narrow = matchMedia('(max-width: 1099px)');
  const placeRail = () => {
    const parts = $$('.main > section, .main > .content');
    const last = here.id === 'home' && narrow.matches ? parts[parts.length - 1] : content;
    if (last.nextElementSibling !== rail) last.after(rail);
  };
  placeRail(); narrow.addEventListener('change', placeRail);
  const input = $('input', rail), game = $('.game', rail), nums = $('.nums', rail);
  // Its own key, 'rush.car': the join page keeps a hosted taxi's name under its own key, and this check is
  // only for the taxi you deploy yourself, so the two names never mix.
  input.value = localStorage.getItem('rush.car') || '';
  const verdict = (s, t) => {
    const v = $('.verdict', rail); v.dataset.state = s; $('span', v).textContent = t;
  };
  let last = null;
  const show = () => {
    if (!last) {
      game.classList.remove('live'); game.textContent = 'Game: not reachable';
      verdict('', input.value ? 'The dispatch is not reachable from here' : 'Not checked yet');
      nums.hidden = true; fillPrompts(null); return;
    }
    game.classList.add('live'); game.textContent = `Game live · ${last.vehicles.length} cars`;
    const name = input.value.trim();
    if (!name) { fillPrompts(null); return; }
    const v = last.vehicles.find(x => x.name.toLowerCase() === name.toLowerCase());
    if (!v) { verdict('', `No car called "${name}" is registered`); nums.hidden = true; fillPrompts(null); return; }
    // /state says which is which (class, from the referee's own record), never the name.
    if (v.class === 'hosted') { verdict('', 'That is a hosted taxi; this check is for the taxi you deploy yourself.'); nums.hidden = true; fillPrompts(null); return; }
    const missed = v.asks ? Math.round(100 * v.timeouts / v.asks) : 0;
    $('[data-n=score]', rail).textContent = v.score; $('[data-n=trips]', rail).textContent = v.deliveries;
    $('[data-n=ms]', rail).textContent = v.latency_ms; $('[data-n=miss]', rail).textContent = missed + '%';
    nums.hidden = false;
    // before its first answer a car has no numbers to give; only its name is known
    fillPrompts(v.asks ? { name: v.name, score: v.score, fares: v.deliveries, ms: v.latency_ms, percent: missed } : { name: v.name });
    if (!v.asks) verdict('', 'Registered. The dispatch has not asked it yet');
    else if (v.timeouts === v.asks) verdict('miss', 'Silent: no answer has arrived in time');
    else if (missed >= 10) verdict('warn', `Missing turns: ${missed}% of answers are late`);
    else verdict('ok', 'Answering in time');
  };
  // The prompts' placeholders, [CPU] and the like, are <mark class="ph" data-ph="key">. What the guide knows, it
  // fills in: the region from its config, and the car's name, score, fares, answer time and missed turns once
  // "Is my car answering?" has found the car. An unknown value leaves its bracketed placeholder, so an unfilled
  // one is still in the text that is copied.
  const known = { region: cfg.region };
  $$('mark.ph[data-ph]').forEach(m => { m.dataset.was = m.textContent; });
  const fillPrompts = car => {
    const vals = Object.assign({}, known, car);
    $$('mark.ph[data-ph]').forEach(m => {
      const v = vals[m.dataset.ph];
      const has = v != null && v !== '';
      m.textContent = has ? String(v) : m.dataset.was;
      m.classList.toggle('filled', has);
    });
  };
  fillPrompts(null);
  const poll = async () => {
    try { const r = await fetch(fills.referee + '/state', { cache: 'no-store' }); last = r.ok ? await r.json() : null; }
    catch (e) { last = null; }
    show();
  };
  $('form', rail).addEventListener('submit', e => { e.preventDefault(); localStorage.setItem('rush.car', input.value.trim()); verdict('', 'Checking'); poll(); });
  poll(); setInterval(poll, 3000);

  // footer: whose words these are, and a way to clear the ticks
  const foot = make('footer', 'foot wide');
  foot.appendChild(make('p', null, `${cfg.game}. Streets and travel times from Google Maps Platform. Product names are Google's; the rest of this guide is ours.`));
  const fs = make('span');
  const reset = make('button', null, 'Clear my ticks'); reset.type = 'button';
  reset.addEventListener('click', () => {
    if (!confirm('Clear every ticked task on this device?')) return;
    PAGES.forEach(p => localStorage.removeItem(KEY + p.id));
    $$('.tasks input').forEach(i => { i.checked = false; });
    paint();
  });
  const style = make('a', null, 'Style guide'); style.href = '../style/';
  fs.append(reset, style); foot.appendChild(fs);
  main.appendChild(foot);
})();

// The two ways in: this guide is the laptop's. A phone that lands on
// the home page (a touch screen and no mouse) is told so and pointed at the join page, the phone's.
(function () {
  const note = document.getElementById('on-phone');
  if (note) note.hidden = !matchMedia('(hover: none) and (pointer: coarse)').matches;
})();
