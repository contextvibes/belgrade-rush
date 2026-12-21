// What the referee sends, small, beside the session clock on the big
// screen only. The referee counts the bytes it writes (net.go); this reads GET /net every few
// seconds and shows the rate now and the total since the host started the clock. The phone view
// does not load this file, so a phone reads nothing more.
(function () {
  const READ = 3000; // ms between reads of /net
  const out = document.getElementById('net');
  if (!out) return;
  const rate = bps => `${(bps / 1e6).toFixed(1)} Mbit/s`;
  const size = b => b >= 1e9 ? `${(b / 1e9).toFixed(2)} GB` : b >= 1e7 ? `${Math.round(b / 1e6)} MB` : `${(b / 1e6).toFixed(1)} MB`;
  async function read() {
    try {
      const r = await fetch('/net', { cache: 'no-store' });
      if (r.ok) {
        const v = await r.json();
        const now = document.createElement('span'), total = document.createElement('span');
        now.textContent = `Sending ${rate(v.bps)}`;
        total.textContent = `${size(v.bytes)} ${v.since === 'clock' ? 'this session' : 'so far'}`;
        out.replaceChildren(now, total);
        out.hidden = false;
      }
    } catch (e) { /* referee restarting: keep the last figure */ }
    setTimeout(read, READ);
  }
  read();
})();
