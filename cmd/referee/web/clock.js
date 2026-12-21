// The countdown to lunch, on every screen the room sees: each
// element marked data-lunch reads "NN min to lunch". The referee keeps the lunch time
// (clock.go) and says how many seconds are left by its own clock; this counts down from that
// read, so a device whose clock or time zone is wrong still shows the right minutes.
//
// The text: "NN min to lunch" up to 99 minutes, counted up (59 s left reads "1 min to lunch");
// above that, hours and minutes, "45 h 15 min to lunch"; at and after lunch, "Lunch!". Lunch ends
// nothing: the game goes on.
//
// Where the seconds come from: the big screen and /watch read GET /clock every few seconds, as they
// read the session clock before. The join page and the hosted dashboard load this with data-once:
// one read of /clock at load, then join.js and dash.js hand on the X-Lunch-In header of the /card
// and /dash reads they already make (window.rushLunch), so a phone gains no poll.
//
// The host's buttons (earlier, later, back to the default) show only in a browser given the host
// key, in the address's fragment: /watch#host=<key>, or /?code=<code>#host=<key> on the big screen.
// A browser never sends the fragment, so the key reaches no log. It is kept for this tab and taken
// out of the address, so a projected address bar does not show it, and it goes to the referee in a
// header.
(function () {
  const READ = 3000; // ms between reads of /clock
  const once = document.currentScript && document.currentScript.hasAttribute('data-once');
  const host = document.getElementById('clock-host');
  const KEY = 'rush-host-key';
  const m = location.hash.match(/(?:^#|&)host=([^&]+)/);
  if (m) {
    sessionStorage.setItem(KEY, decodeURIComponent(m[1]));
    history.replaceState(null, '', location.pathname + location.search);
  }
  const hostKey = sessionStorage.getItem(KEY) || '';

  // The figure ("45", or "45 h" above 99 minutes) and the rest (" min to lunch", " 13 min to lunch"),
  // each in a span of its own, so a page may set the rest smaller (the big screen and /watch do).
  const parts = s => {
    if (s <= 0) return null;
    const min = Math.ceil(s / 60);
    if (min <= 99) return [`${min}`, ' min to lunch'];
    return [`${Math.floor(min / 60)} h`, ` ${String(min % 60).padStart(2, '0')} min to lunch`];
  };
  let left = null, at = 0;
  function draw() {
    if (left === null) return;
    const s = left - (performance.now() - at) / 1000;
    const p = parts(s);
    for (const el of document.querySelectorAll('[data-lunch]')) {
      if (el.textContent !== (p ? p.join('') : 'Lunch!')) {
        if (!p) el.textContent = 'Lunch!';
        else {
          const n = document.createElement('span'), to = document.createElement('span');
          n.className = 'lunch-n'; n.textContent = p[0];
          to.className = 'lunch-to'; to.textContent = p[1];
          el.replaceChildren(n, to);
        }
      }
      el.dataset.state = s <= 0 ? 'lunch' : 'before';
      el.hidden = false;
    }
  }
  // take is the seconds to lunch from a read just made; anything else is ignored.
  function take(s) {
    if (typeof s !== 'number' || !Number.isFinite(s)) return;
    left = s; at = performance.now(); draw();
  }
  window.rushLunch = take;

  const when = document.querySelector('#clock-host .clock-at');
  const showAt = lunch => {
    if (!when || !lunch) return;
    const d = new Date(lunch);
    if (isNaN(d)) return;
    // In this device's own time: the host's phone is in the room. The minutes above never use it.
    when.textContent = `Lunch: ${d.toLocaleString('en-GB', { weekday: 'short', hour: '2-digit', minute: '2-digit' })}`;
  };
  async function read() {
    let ok = false;
    try {
      const r = await fetch('/clock', { cache: 'no-store' });
      if (r.ok) { const v = await r.json(); take(v.left); showAt(v.lunch); ok = true; }
    } catch (e) { /* referee restarting: keep counting from the last read */ }
    if (!once || !ok) setTimeout(read, READ);
  }
  setInterval(draw, 1000);
  read();

  if (!host || !hostKey) return;
  host.hidden = false;
  const said = host.querySelector('.clock-said');
  // /watch tucks the moves behind a deliberate tap (the host's phone, in a hand while presenting).
  const open = host.querySelector('button[aria-controls]');
  if (open) {
    const moves = document.getElementById(open.getAttribute('aria-controls'));
    open.addEventListener('click', () => {
      const on = open.getAttribute('aria-expanded') !== 'true';
      open.setAttribute('aria-expanded', String(on));
      open.textContent = on ? 'Close' : 'Change lunch';
      moves.hidden = !on;
    });
  }
  for (const b of host.querySelectorAll('button[data-move]')) {
    b.addEventListener('click', async () => {
      said.textContent = '';
      try {
        const r = await fetch(`/clock/${b.dataset.move}`, { method: 'POST', headers: { 'X-Host-Key': hostKey } });
        if (r.ok) { const v = await r.json(); take(v.left); showAt(v.lunch); }
        else said.textContent = (await r.text()).trim();
      } catch (e) { said.textContent = 'The dispatch did not answer.'; }
    });
  }
})();
