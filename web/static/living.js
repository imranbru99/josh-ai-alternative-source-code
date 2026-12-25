(() => {
  const home = document.body.dataset.home, base = '/app/living/' + home, $ = s => document.querySelector(s);
  let busy = false, later = 0;
  const swap = (html, only) => {
    const d = new DOMParser().parseFromString(html, 'text/html'), from = d.querySelector(only), to = $(only);
    if (!from || !to) return false;
    const f = document.activeElement, id = to.contains(f) && (f.id || f.getAttribute('aria-label'));
    to.replaceWith(from); ready();
    if (id) [...from.querySelectorAll('button,input')].find(x => (x.id || x.getAttribute('aria-label')) === id)?.focus({ preventScroll: true });
    return true;
  };
  document.addEventListener('submit', async e => {
    const f = e.target;
    if (e.defaultPrevented || !f.matches('[data-soft]')) return;
    e.preventDefault();
    if (busy) return; // a double press is one press
    const b = new URLSearchParams(new FormData(f, e.submitter));
    busy = true;
    try {
      const r = await fetch(f.action, { method: 'POST', body: b }), p = new URL(r.url).pathname;
      if (!r.ok || p.includes('/sure/') || p === '/login') { location.href = r.redirected ? r.url : base; return; }
      const small = f.closest('#now') && !f.closest('.scenes');
      const t = await r.text();
      if (small && !t.includes('class="flash')) swap(t, '#now'); else { swap(t, 'main'); if (!small) scrollTo({ top: 0 }); $('.offer [autofocus]')?.focus({ preventScroll: true }); }
    } catch { location.href = base; } finally { busy = false; }
  });
  document.addEventListener('change', e => { if (e.target.matches('[data-send]')) e.target.form.requestSubmit(); });
  // the server only says that something has changed; the page then asks what
  const fresh = async () => {
    clearTimeout(later);
    if (busy || $('#now')?.contains(document.activeElement) && document.activeElement.matches('input')) { later = setTimeout(fresh, 1500); return; }
    try { const r = await fetch(base); if (r.ok && !busy) swap(await r.text(), '#now'); } catch { /* the next change asks again */ }
  };
  if ($('#now')) {
    const es = new EventSource(base + '/live');
    es.addEventListener('changed', () => { clearTimeout(later); later = setTimeout(fresh, 120); });
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
  }
  const Ear = window.SpeechRecognition || window.webkitSpeechRecognition;
  const ready = () => {
    document.querySelectorAll('.send').forEach(b => b.hidden = true);
    const m = $('#mic'); if (!m || !Ear) return;
    m.hidden = false; if ($('#micnote')) $('#micnote').hidden = false;
    m.onclick = () => {
      const r = new Ear(); r.lang = 'en'; r.interimResults = false; m.classList.add('on');
      r.onresult = e => { const f = $('#say'); f.text.value = e.results[0][0].transcript; f.requestSubmit(); };
      r.onend = r.onerror = () => m.classList.remove('on');
      r.start();
    };
  };
  ready();
})();
