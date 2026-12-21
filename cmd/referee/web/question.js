// The host's questions on the big screen: a queue over the map. The
// first one added shows large, "<taxi> asks: <question>"; the next ones small beneath it, under a
// count ("2 more"), at most NEXT_SHOWN of them. Only once the host has added one, and gone when the
// host marks the last done. This reads GET /question every 3 s: the first on the queue and the rest
// in next, or {}. Only the big screen loads this file, so a phone reads nothing more. Every
// question is set as text, never as markup.
(function () {
  const READ = 3000;     // ms between reads of /question
  const NEXT_SHOWN = 3;  // next questions listed beneath the first; the count says them all
  const out = document.getElementById('question');
  if (!out) return;
  let showing = '';
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
  function take(v) {
    if (!v || !v.id) {
      out.hidden = true; out.replaceChildren(); showing = '';
      return;
    }
    const next = Array.isArray(v.next) ? v.next : [];
    const key = [v.id, ...next.map(n => n.id)].join();
    if (key === showing) return;
    const first = el('p', 'q-first');
    first.append(el('b', null, v.taxi), document.createTextNode(' asks: '), el('span', null, v.text));
    out.replaceChildren(first);
    if (next.length) {
      const list = el('ol', 'q-next');
      for (const n of next.slice(0, NEXT_SHOWN)) {
        const li = el('li');
        li.append(el('b', null, n.taxi), document.createTextNode(': '), el('span', null, n.text));
        list.append(li);
      }
      out.append(el('p', 'q-more', `${next.length} more`), list);
    }
    out.hidden = false; showing = key;
  }
  async function read() {
    try {
      const r = await fetch('question', { cache: 'no-store' });
      if (r.ok) take(await r.json());
    } catch (e) { /* referee restarting: keep what shows */ }
    setTimeout(read, READ);
  }
  read();
})();
