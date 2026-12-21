// What /join and /watch share for a hosted taxi: the strategy picker
//, which posts the taxi's token and the strategy to /settings and nothing else; the signal
// that keeps the taxi on the streets; and the Honk button. Both pages load this file before their own.
window.RushHosted = (function () {
  // The four strategies of internal/brain, each in one plain sentence.
  const STRATEGIES = [
    ['greedy', 'Greedy', 'Takes the passenger who pays best for the drive. Keeps away from stops where other taxis wait.'],
    ['nearest', 'Nearest', 'Takes a passenger who waits here, or drives to the closest one.'],
    ['random', 'Random', 'Takes any passenger here, or drives to any stop.'],
    ['sleepy', 'Sleepy', 'Drives like Greedy, but sometimes answers too slowly and loses that turn.'],
  ];
  const SAVED = 'Saved. Your taxi drives this way from its next turn.';

  // picker(box, taxi) fills box with the four choices and gives back set(strategy), which marks
  // the one the referee says the taxi drives by. A choice is sent at once; while it is on its way
  // the referee's word does not move the mark.
  function picker(box, taxi) {
    const set = document.createElement('fieldset');
    set.className = 'drive';
    const legend = document.createElement('legend');
    legend.textContent = 'How your taxi drives';
    set.append(legend);
    const radios = STRATEGIES.map(([value, name, says]) => {
      const label = document.createElement('label');
      const input = document.createElement('input');
      input.type = 'radio'; input.name = 'strategy'; input.value = value;
      const b = document.createElement('b'), small = document.createElement('small');
      b.textContent = name; small.textContent = says;
      // The room's line for this choice (/watch's strategy lab).
      const room = document.createElement('small');
      room.className = 'room'; room.dataset.strategy = value; room.hidden = true;
      label.append(input, b, small, room);
      set.append(label);
      return input;
    });
    const rooms = [...set.querySelectorAll('small.room')];
    const msg = document.createElement('p');
    msg.className = 'msg'; msg.setAttribute('role', 'status');
    set.append(msg);
    box.replaceChildren(set);

    let shown = '', server = '', busy = false;
    const mark = s => { shown = s; for (const r of radios) r.checked = r.value === s; };
    const say = (text, state) => { msg.textContent = text; if (state) msg.dataset.state = state; else delete msg.dataset.state; };
    set.addEventListener('change', async e => {
      const want = e.target.value, was = shown;
      busy = true; set.disabled = true; say('Saving…', '');
      try {
        const r = await fetch('/settings', { method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ token: taxi.token, strategy: want }) });
        if (r.status === 200) { mark(want); say(SAVED, 'ok'); }
        else {
          mark(was);
          say(r.status === 403 ? 'The game does not know this taxi any more. Dismiss it and get a new one.'
            : `The game said ${r.status}. Try again in a moment.`, 'bad');
        }
      } catch (err) {
        mark(was);
        say('Could not reach the game. Check your connection and try again.', 'bad');
      } finally { busy = false; set.disabled = false; }
    });
    // The referee's word marks a choice only when it changes, so a read from before a save
    // does not undo it.
    // room(counts) writes, beside each choice, how many hosted taxis drive it now; a choice with
    // none in counts has no line. /watch calls it from its own read of /state; /join never does.
    const room = counts => { for (const r of rooms) { const n = counts[r.dataset.strategy]; r.hidden = !n; r.textContent = n ? `${n} taxis drive this way now.` : ''; } };
    return { set: s => { if (!busy && s && s !== server) { server = s; mark(s); } }, room };
  }

  // The signal (change 3): while a page with your taxi is open and in front, it tells the referee
  // so with the taxi's name and token: at once on load, at once when the page comes back to the
  // front, and every minute between. A page in a background tab or on a locked phone sends nothing
  // (its timers are held back anyway); after 5 minutes with no signal the taxi parks, and the next
  // one brings it back. get() gives the taxi this page holds, or null. send() is given back.
  const EVERY = 60 * 1000;
  function keepHere(get) {
    const send = () => {
      const t = get();
      if (document.hidden || !t || !t.name || !t.token) return;
      fetch('/here', { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: true,
        body: JSON.stringify({ name: t.name, token: t.token }) }).catch(() => { /* the next one tries again */ });
    };
    document.addEventListener('visibilitychange', () => { if (!document.hidden) send(); });
    setInterval(send, EVERY);
    send();
    return send;
  }

  // The honk: a button that honks your hosted taxi on the big screen.
  // The horn sounds here at once, on the press (horn.js); the referee takes one honk per taxi per
  // 10 s, proven by the token, and the button waits out the 10 s. honker(box, taxi) fills box and
  // gives back setHorn(horn): the taxi's own horn, as /state names it, which the press plays.
  const HONK_EVERY = 10;
  function honker(box, taxi) {
    const btn = document.createElement('button');
    btn.type = 'button'; btn.className = 'btn honk-btn'; btn.id = 'honk-btn';
    btn.textContent = '📯 Honk';
    const msg = document.createElement('p');
    msg.className = 'msg'; msg.setAttribute('role', 'status');
    const which = document.createElement('p');
    which.className = 'hint horn';
    box.replaceChildren(btn, which, msg);
    let horn = '';
    // horn.js may still be on its way on a slow network (/watch loads it after the card): the line is
    // written again on each read until the name is known.
    const setHorn = h => { if (!h) return; horn = h; const t = `Your horn: ${window.RushHorn ? window.RushHorn.name(h) : h}.`; if (which.textContent !== t) which.textContent = t; };
    const say = (text, state) => { msg.textContent = text; if (state) msg.dataset.state = state; else delete msg.dataset.state; };
    // The button waits s seconds, counting down on its face.
    const hold = s => {
      btn.disabled = true;
      const end = Date.now() + s * 1000;
      const tick = () => {
        const left = Math.ceil((end - Date.now()) / 1000);
        if (left <= 0) { btn.disabled = false; btn.textContent = '📯 Honk'; return; }
        btn.textContent = `📯 Honk again in ${left} s`;
        setTimeout(tick, 250);
      };
      tick();
    };
    btn.addEventListener('click', async () => {
      if (window.RushHorn) window.RushHorn.play(horn);
      btn.disabled = true;
      try {
        const r = await fetch('/honk', { method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ name: taxi.name, token: taxi.token }) });
        if (r.status === 200) { say('Honked. The big screen shows it.', 'ok'); return hold(HONK_EVERY); }
        if (r.status === 429) {
          const s = parseInt(r.headers.get('Retry-After'), 10) || HONK_EVERY;
          say(`One honk per ${HONK_EVERY} seconds. Try again in ${s} s.`, 'bad');
          return hold(s);
        }
        say(r.status === 403 ? 'The game does not know this taxi any more. Dismiss it and get a new one.'
          : `The game said ${r.status}. Try again in a moment.`, 'bad');
      } catch (err) {
        say('Could not reach the game. Check your connection and try again.', 'bad');
      }
      btn.disabled = false;
    });
    return { setHorn };
  }

  const PARKED = 'Your taxi is parked: no page had it open for 5 minutes. It drives again in a moment.';

  // Dismiss a hosted taxi (POST /dismiss, proven by the proof this browser keeps): 'ok' when the
  // dispatch removed it, 'gone' when it no longer knew it (a new game), 'error' when it did not answer.
  // On 'ok' or 'gone' the kept taxi is forgotten here too.
  async function dismiss(taxi) {
    let out;
    try {
      const r = await fetch('/dismiss', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: taxi.name, token: taxi.token }) });
      out = r.status === 204 ? 'ok' : r.status === 403 ? 'gone' : 'error';
    } catch (err) { out = 'error'; }
    if (out !== 'error') { try { localStorage.removeItem('rush.taxi'); } catch (e) { /* nothing kept */ } }
    return out;
  }

  return { picker, keepHere, honker, dismiss, PARKED, STRATEGIES };
})();
