// Moving rooms and devices on the drawing. Without this file the same numbers can be typed in the form below it.
document.querySelectorAll('svg[data-edit]').forEach(svg => {
  const G = 24, base = svg.dataset.edit; let hold = null, moved = false;
  const at = e => { const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(svg.getScreenCTM().inverse()); return [p.x, p.y]; };
  const save = async (path, d) => { const r = await fetch(base + path, { method: 'POST', body: new URLSearchParams(d) }); if (r.redirected || r.ok) location.reload(); };
  svg.addEventListener('pointerdown', e => {
    const dev = e.target.closest('[data-device]'), room = e.target.closest('[data-room]');
    if (!dev && !room) return;
    hold = { dev, room, grip: e.target.matches('[data-grip]'), from: at(e), dx: 0, dy: 0 }; moved = false; svg.setPointerCapture(e.pointerId);
  });
  svg.addEventListener('pointermove', e => {
    if (!hold) return;
    const p = at(e); hold.dx = p[0] - hold.from[0]; hold.dy = p[1] - hold.from[1];
    if (Math.hypot(hold.dx, hold.dy) > 5) moved = true;
    if (!moved) return;
    const x = Math.round(hold.dx / G) * G, y = Math.round(hold.dy / G) * G;
    if (hold.dev) hold.dev.style.translate = `${hold.dx}px ${hold.dy}px`;
    else if (hold.grip) { const h = hold.room.querySelector('.hit'); h.setAttribute('width', Math.max(2, +hold.room.dataset.w + x / G) * G); h.setAttribute('height', Math.max(2, +hold.room.dataset.h + y / G) * G); }
    else hold.room.style.translate = `${x}px ${y}px`;
  });
  svg.addEventListener('pointerup', () => {
    const h = hold; hold = null; if (!h) return;
    if (!moved) { const a = h.dev?.closest('a'); if (a) location.href = a.getAttribute('href'); return; }
    const x = Math.round(h.dx / G), y = Math.round(h.dy / G);
    if (h.dev) save('/devices/' + h.dev.dataset.device, { do: 'place', px: Math.max(0, Math.round(+h.dev.dataset.px + h.dx / G * 10)), py: Math.max(0, Math.round(+h.dev.dataset.py + h.dy / G * 10)) });
    else if (h.grip) save('/rooms/' + h.room.dataset.room, { w: Math.max(2, +h.room.dataset.w + x), h: Math.max(2, +h.room.dataset.h + y) });
    else save('/rooms/' + h.room.dataset.room, { x: Math.max(0, +h.room.dataset.x + x), y: Math.max(0, +h.room.dataset.y + y) });
  });
  svg.addEventListener('click', e => { if (moved) e.preventDefault(); }, true);
  svg.addEventListener('dragstart', e => e.preventDefault());
});
