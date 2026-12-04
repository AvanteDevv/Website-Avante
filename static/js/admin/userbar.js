/* =========================================================
   ADMIN USERBAR — abrir/cerrar el menú de cuenta.
   Copia exacta de userbar.js (cliente).
   ========================================================= */
(function () {
  var bar = document.getElementById('userbar');
  if (!bar) return;

  var trigger = bar.querySelector('.userbar-trigger');
  if (!trigger) return;

  trigger.addEventListener('click', function (e) {
    e.stopPropagation();
    bar.classList.toggle('is-open');
  });

  document.addEventListener('click', function (e) {
    if (!bar.contains(e.target)) bar.classList.remove('is-open');
  });

  // Grupos con flechita (acordeón): uno abierto a la vez. Al cargar se
  // abre el de la página actual.
  var groups = Array.prototype.slice.call(bar.querySelectorAll('.userbar-menu-group'));
  function setOpen(g, on) {
    g.classList.toggle('is-open', on);
    var b = g.querySelector('.userbar-menu-group-btn');
    if (b) b.setAttribute('aria-expanded', on ? 'true' : 'false');
  }
  groups.forEach(function (g) {
    if (g.querySelector('.userbar-menu-link.active')) { g.classList.add('has-active'); setOpen(g, true); }
    var b = g.querySelector('.userbar-menu-group-btn');
    if (!b) return;
    b.addEventListener('click', function (e) {
      e.stopPropagation();
      var on = !g.classList.contains('is-open');
      groups.forEach(function (x) { if (x !== g) setOpen(x, false); });
      setOpen(g, on);
    });
  });
})();


/* =========================================================
   CELULAR: deslizar hacia abajo para cerrar los paneles
   En el celular los modales salen desde abajo (bottom sheet). Se
   cierran arrastrando hacia abajo desde la agarradera, el encabezado
   o los pasos (p. ej. "Agregar artículo"). Al soltar después de ~90px
   (o con un jalón rápido) se usa su propio botón de cerrar, así cada
   vista hace su limpieza normal. Solo aplica cuando el panel está
   pegado abajo y a todo lo ancho (en computadora no hace nada).
   ========================================================= */
(function () {
  var SHEETS = [
    { card: '.admin-modal-overlay.open .admin-modal-card', head: '.admin-modal-head, .inv-steps', close: '.admin-modal-close, [data-close-modal]' },
    { card: '.inv-detail.is-sheet-open', head: '.inv-d-kicker', close: '.inv-sheet-close' }
  ];
  var drag = null;
  function isBottomSheet(card) {
    var r = card.getBoundingClientRect();
    return r.left <= 2 && r.width >= window.innerWidth - 4 && Math.abs(r.bottom - window.innerHeight) <= 4;
  }
  // Si todo el panel está desplazado, el dedo hace scroll (el encabezado ya no se ve)
  function scrolled(card) { return card.scrollTop > 0; }
  document.addEventListener('touchstart', function (e) {
    if (e.touches.length !== 1) return;
    var t = e.target;
    for (var i = 0; i < SHEETS.length; i++) {
      var cfg = SHEETS[i];
      var card = t.closest && t.closest(cfg.card);
      if (!card) continue;
      var y = e.touches[0].clientY, top = card.getBoundingClientRect().top;
      var head = t.closest(cfg.head);
      var inHead = !!(head && card.contains(head));
      // El encabezado / los pasos, o la franja de la agarradera (los primeros 28px)
      if (!(inHead || y - top <= 28)) return;
      if (t.closest('input, select, textarea')) return;
      if (!isBottomSheet(card) || scrolled(card)) return;
      drag = { card: card, cfg: cfg, y0: y, dy: 0, t0: Date.now(), moved: false };
      card.style.transition = 'none';
      return;
    }
  }, { passive: true });
  document.addEventListener('touchmove', function (e) {
    if (!drag) return;
    drag.dy = Math.max(0, e.touches[0].clientY - drag.y0);
    if (drag.dy > 6) drag.moved = true;
    drag.card.style.transform = 'translateY(' + drag.dy + 'px)';
    var ov = drag.card.closest('.admin-modal-overlay');
    if (ov) ov.style.backgroundColor = 'rgba(0,0,0,' + Math.max(0, .45 - drag.dy / 900) + ')';
  }, { passive: true });
  function end() {
    if (!drag) return;
    var d = drag; drag = null;
    var ov = d.card.closest('.admin-modal-overlay');
    if (ov) ov.style.backgroundColor = '';
    d.card.style.transition = '';
    var fast = d.dy > 40 && d.dy / Math.max(1, Date.now() - d.t0) > 0.6;
    if (d.dy > 90 || fast) {
      // Que no "regrese" antes de cerrarse: sale hacia abajo desde donde va
      d.card.style.transform = '';
      var btn = d.card.querySelector(d.cfg.close);
      if (btn) btn.click();
      else if (ov) ov.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    } else {
      d.card.style.transform = '';
    }
    // Un arrastre no debe contar como toque en un paso o botón del encabezado
    if (d.moved) {
      var stop = function (ev) { ev.stopPropagation(); ev.preventDefault(); };
      document.addEventListener('click', stop, true);
      setTimeout(function () { document.removeEventListener('click', stop, true); }, 350);
    }
  }
  document.addEventListener('touchend', end);
  document.addEventListener('touchcancel', end);
})();

if (window.feather) feather.replace();