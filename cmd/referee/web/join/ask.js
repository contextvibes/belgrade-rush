// Ask the host: a taxi holder sends a question from the taxi's part
// of the join page. It goes to the host's list only; the host reads it first and may put it on the
// big screen. The page sends the name and token this browser keeps (join.js, 'rush.taxi'), and the
// referee checks the token as it does for a honk. One question a minute, at most 200 characters.
(function () {
  const box = document.getElementById('ask');
  if (!box) return;
  const MAX = 200;
  const taxi = () => { try { return JSON.parse(localStorage.getItem('rush.taxi')); } catch (e) { return null; } };

  const form = document.createElement('form');
  form.className = 'ask';
  form.noValidate = true;
  const label = document.createElement('label');
  label.htmlFor = 'ask-text';
  label.textContent = 'Ask the host a question';
  const text = document.createElement('textarea');
  text.id = 'ask-text'; text.rows = 3; text.maxLength = MAX;
  text.placeholder = 'One question, up to 200 characters';
  const hint = document.createElement('p');
  hint.className = 'hint';
  hint.textContent = 'The host reads it first, and may show it on the big screen with your taxi\'s name.';
  const count = document.createElement('p');
  count.className = 'hint ask-count'; count.setAttribute('aria-live', 'polite');
  const msg = document.createElement('p');
  msg.className = 'msg'; msg.setAttribute('role', 'status');
  const send = document.createElement('button');
  send.className = 'btn'; send.type = 'submit'; send.textContent = 'Send my question';
  form.append(label, text, count, hint, msg, send);
  box.replaceChildren(form);

  const say = (s, state) => { msg.textContent = s; if (state) msg.dataset.state = state; else delete msg.dataset.state; };
  const counted = () => { count.textContent = `${[...text.value].length} of ${MAX}`; };
  text.addEventListener('input', counted);
  counted();
  // Shown whenever this browser holds a taxi; the taxi's part of the page is hidden otherwise.
  const show = () => { const t = taxi(); box.hidden = !(t && t.name && t.token); };
  show();
  window.addEventListener('storage', show);
  new MutationObserver(show).observe(document.getElementById('taxi') || document.body, { attributes: true, attributeFilter: ['hidden'] });

  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const t = taxi(), q = text.value.trim();
    if (!t || !t.token) return say('Get a taxi first: a question needs one.', 'bad');
    if (!q) return say('Type a question first.', 'bad');
    if ([...q].length > MAX) return say(`At most ${MAX} characters.`, 'bad');
    send.disabled = true; say('');
    try {
      const r = await fetch('/ask', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: t.name, token: t.token, text: q }) });
      if (r.ok) { text.value = ''; counted(); say('Sent. The host reads it first.', 'ok'); box.dispatchEvent(new CustomEvent('ask:sent')); }
      else if (r.status === 429) say(`One question a minute: try again in ${r.headers.get('Retry-After') || 60} s.`, 'bad');
      else if (r.status === 403) say('The game does not know this taxi any more. Dismiss it and get a new one.', 'bad');
      else say((await r.text()).trim() || 'The game refused it.', 'bad');
    } catch (err) { say('The game does not answer now. Try again in a moment.', 'bad'); }
    send.disabled = false;
  });
})();
