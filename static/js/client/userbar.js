/* =========================================================
   USERBAR — abrir/cerrar el menú de cuenta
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
})();


/* =========================================================
   CELULAR: las ventanas (p. ej. "Cancelar cita") salen desde
   abajo y se cierran arrastrando hacia abajo desde la agarradera
   o el encabezado — igual que en el panel del equipo.
   ========================================================= */
(function () {
  var CARD = '.modal-overlay.open .modal-card', HEAD = '.modal-head', CLOSE = '.modal-close';
  var drag = null;
  function isSheet(card) {
    var r = card.getBoundingClientRect();
    return r.left <= 2 && r.width >= window.innerWidth - 4 && Math.abs(r.bottom - window.innerHeight) <= 4;
  }
  document.addEventListener('touchstart', function (e) {
    if (e.touches.length !== 1) return;
    var t = e.target, card = t.closest && t.closest(CARD);
    if (!card || t.closest('input, select, textarea')) return;
    var y = e.touches[0].clientY, top = card.getBoundingClientRect().top;
    var head = t.closest(HEAD);
    if (!(head || y - top <= 28) || !isSheet(card)) return;
    drag = { card: card, y0: y, dy: 0, t0: Date.now() };
    card.style.transition = 'none';
  }, { passive: true });
  document.addEventListener('touchmove', function (e) {
    if (!drag) return;
    drag.dy = Math.max(0, e.touches[0].clientY - drag.y0);
    drag.card.style.transform = 'translateY(' + drag.dy + 'px)';
  }, { passive: true });
  function end() {
    if (!drag) return;
    var d = drag; drag = null;
    d.card.style.transition = '';
    d.card.style.transform = '';
    var fast = d.dy > 40 && d.dy / Math.max(1, Date.now() - d.t0) > 0.6;
    if (d.dy > 90 || fast) {
      var btn = d.card.querySelector(CLOSE);
      if (btn) btn.click();
    }
  }
  document.addEventListener('touchend', end);
  document.addEventListener('touchcancel', end);
})();

if (window.feather) feather.replace();