/* =========================================================
   RECEPCIÓN SIDEBAR — colapsar/expandir, burbuja gooey al
   hacer hover, y el toggle de tema claro/oscuro.
   Copia exacta de sidebar.js (admin) — solo hay un link
   ("Citas"), así que no requiere ningún cambio.
   ========================================================= */

/* ---------- Colapsar/expandir + burbuja gooey ---------- */
(function () {
  var sidebar = document.getElementById('cuentaSidebar');
  if (!sidebar) return;

  var toggleBtn = sidebar.querySelector('.cuenta-sidebar-toggle');
  var navGroup = sidebar.querySelector('.cuenta-nav-group');
  var blob = navGroup ? navGroup.querySelector('.cuenta-nav-blob') : null;
  var links = navGroup ? Array.prototype.slice.call(navGroup.querySelectorAll('.cuenta-nav-link')) : [];

  function isDesktop() {
    return window.matchMedia('(min-width: 901px)').matches;
  }

  function activeLink() {
    return navGroup ? navGroup.querySelector('.cuenta-nav-link.active') : null;
  }

  function positionBlob(link) {
    if (!blob || !navGroup) return;
    if (!link || !isDesktop()) {
      blob.classList.remove('is-visible');
      return;
    }
    var groupRect = navGroup.getBoundingClientRect();
    var linkRect = link.getBoundingClientRect();
    // + scrollTop: la lista puede tener scroll propio (ventana baja).
    blob.style.top = (linkRect.top - groupRect.top + navGroup.scrollTop) + 'px';
    blob.style.height = linkRect.height + 'px';
    blob.classList.add('is-visible');
  }

  // El texto solo debe verse blanco en el link que en este momento
  // tiene la burbuja detrás (el activo, o el que se está hoverando).
  // Si solo dependiera de ".active", al mover el cursor a otro link
  // el texto activo se queda blanco sin fondo detrás y se vuelve
  // invisible.
  function setHighlighted(link) {
    links.forEach(function (l) { l.classList.remove('is-current'); });
    if (link && isDesktop()) link.classList.add('is-current');
  }

  function highlight(link) {
    positionBlob(link);
    setHighlighted(link);
  }

  links.forEach(function (link) {
    link.addEventListener('mouseenter', function () { highlight(link); });
  });
  if (navGroup) {
    navGroup.addEventListener('mouseleave', function () { highlight(activeLink()); });
  }

  var resizeTimer;
  window.addEventListener('resize', function () {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(function () { highlight(activeLink()); }, 120);
  });

  if (toggleBtn) {
    toggleBtn.addEventListener('click', function () {
      sidebar.classList.toggle('shrink');
      setTimeout(function () { highlight(activeLink()); syncFade(); }, 320);
    });
  }

  /* ---------- Ventana baja: scroll propio del menú ----------
     La lista de secciones se mueve sola (sin barra). Con el cursor en
     cualquier parte del sidebar (logo, tema, Cerrar sesión) la rueda
     mueve el menú y no la página. Si todo cabe, no se toca nada. */
  function canScroll() { return navGroup && isDesktop() && navGroup.scrollHeight > navGroup.clientHeight + 1; }
  function syncFade() {
    if (!navGroup) return;
    var on = canScroll();
    navGroup.classList.toggle('can-up', on && navGroup.scrollTop > 2);
    navGroup.classList.toggle('can-down', on && navGroup.scrollTop + navGroup.clientHeight < navGroup.scrollHeight - 2);
  }
  if (navGroup) {
    navGroup.addEventListener('scroll', syncFade, { passive: true });
    sidebar.addEventListener('wheel', function (e) {
      if (!canScroll() || e.ctrlKey) return;
      e.preventDefault();
      var dy = e.deltaMode === 1 ? e.deltaY * 18 : e.deltaMode === 2 ? e.deltaY * navGroup.clientHeight : e.deltaY;
      navGroup.scrollTop += dy;
    }, { passive: false });
    // Que el link activo quede a la vista al abrir la página.
    var act = activeLink();
    if (act && canScroll()) {
      var gr = navGroup.getBoundingClientRect(), ar = act.getBoundingClientRect();
      if (ar.bottom > gr.bottom) navGroup.scrollTop += ar.bottom - gr.bottom + 12;
    }
    window.addEventListener('resize', syncFade);
    window.addEventListener('load', syncFade);
    syncFade();
  }

  // Menú encogido: la lista tiene scroll propio y cortaría los
  // tooltips; se ponen fijos a un lado del link que tiene el mouse.
  sidebar.addEventListener('mouseover', function (e) {
    if (!sidebar.classList.contains('shrink')) return;
    var link = e.target.closest('.cuenta-nav-link');
    var tip = link && link.querySelector('.cuenta-nav-tooltip');
    if (!tip) return;
    var r = link.getBoundingClientRect();
    tip.style.setProperty('--tt-x', (r.right + 12) + 'px');
    tip.style.setProperty('--tt-y', (r.top + r.height / 2) + 'px');
  });

  highlight(activeLink());
  // Los íconos (feather) y las fuentes cambian el alto de los links al
  // cargar: se vuelve a acomodar la burbuja para que quede centrada.
  window.addEventListener('load', function () { highlight(activeLink()); });
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () { highlight(activeLink()); });
  setTimeout(function () { highlight(activeLink()); }, 450);
})();

/* ---------- Toggle de tema claro/oscuro ---------- */
(function () {
  var KEY = 'avanteTheme'; // 'dark' | 'light'
  var input = document.getElementById('cuentaThemeToggle');
  var label = document.getElementById('cuentaThemeLabel');

  // Aplicar de inmediato lo que ya se haya guardado antes — así el
  // modo oscuro persiste al navegar entre páginas del panel.
  var saved = null;
  try { saved = localStorage.getItem(KEY); } catch (e) { /* localStorage no disponible, se ignora */ }
  if (saved === 'dark') {
    document.body.classList.add('dark');
    if (input) input.checked = true;
    if (label) label.classList.add('switched');
  }

  if (!input || !label) return;
  input.addEventListener('change', function () {
    document.body.classList.toggle('dark', input.checked);
    label.classList.toggle('switched', input.checked);
    try { localStorage.setItem(KEY, input.checked ? 'dark' : 'light'); } catch (e) { /* se ignora */ }
  });
})();

/* ---------- Celular: abrir / cerrar el menú lateral ---------- */
(function () {
  var toggle = document.getElementById('mnavToggle');
  var sidebar = document.getElementById('cuentaSidebar');
  var backdrop = document.getElementById('mnavBackdrop');
  var closeBtn = document.getElementById('mnavClose');
  if (!toggle || !sidebar) return;

  var mq = window.matchMedia('(max-width: 900px)');

  function open() {
    document.body.classList.add('mnav-open');
    toggle.setAttribute('aria-expanded', 'true');
    // Cierra el menú de usuario / campanita si estaban abiertos.
    var ub = document.getElementById('userbar');
    if (ub) ub.classList.remove('is-open');
    var bell = document.getElementById('staffBell');
    if (bell) bell.classList.remove('is-open');
    setTimeout(function () { if (closeBtn) closeBtn.focus(); }, 60);
  }
  function close() {
    if (!document.body.classList.contains('mnav-open')) return;
    document.body.classList.remove('mnav-open');
    toggle.setAttribute('aria-expanded', 'false');
  }

  toggle.addEventListener('click', function (e) {
    e.stopPropagation();
    document.body.classList.contains('mnav-open') ? close() : open();
  });
  if (closeBtn) closeBtn.addEventListener('click', close);
  if (backdrop) backdrop.addEventListener('click', close);
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') close(); });
  // Al elegir una página se cierra (la navegación sigue normal).
  sidebar.querySelectorAll('a.cuenta-nav-link').forEach(function (a) {
    a.addEventListener('click', function () { if (mq.matches) close(); });
  });
  // Si se agranda la pantalla con el menú abierto, se limpia el estado.
  (mq.addEventListener ? mq.addEventListener.bind(mq, 'change') : mq.addListener.bind(mq))(function () {
    if (!mq.matches) close();
  });

  // Deslizar hacia la izquierda sobre el menú lo cierra.
  var startX = null;
  sidebar.addEventListener('touchstart', function (e) { startX = e.touches[0].clientX; }, { passive: true });
  sidebar.addEventListener('touchend', function (e) {
    if (startX === null) return;
    var dx = e.changedTouches[0].clientX - startX;
    startX = null;
    if (dx < -60) close();
  });
})();
/* =========================================================
   Para TODAS las páginas de recepción:
   1) Campos de número: el scroll (rueda o dos dedos en el touchpad) ya
      no sube ni baja el número; la página se desplaza normal.
   2) Pestañas (.vt-seg, .vt-tabs, .cc-tabs…): la pastilla azul se
      desliza a la pestaña elegida. Las que ya traen su propia animación
      (.vt-seg-glow / .cf-seg-glow) se dejan como están.
   ========================================================= */
(function () {
  // 1) Rueda sobre un número enfocado: se quita el foco para que el
  //    navegador no cambie el valor; el scroll sigue a la página.
  document.addEventListener('wheel', function (e) {
    var t = e.target;
    if (t && t.tagName === 'INPUT' && t.type === 'number' && document.activeElement === t) t.blur();
  }, { passive: true });

  // 2) Pastilla deslizante en las pestañas
  var SEL = '.vt-seg, .vt-tabs, .cc-tabs, .cc-seg';
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function enhance(seg) {
    if (!seg || seg._glow || seg.classList.contains('has-glow') || seg.querySelector(':scope > .vt-seg-glow, :scope > .cf-seg-glow')) return;
    var btns = seg.querySelectorAll(':scope > button');
    if (btns.length < 2) return;
    var g = document.createElement('span');
    g.className = 'seg-glow';
    g.setAttribute('aria-hidden', 'true');
    seg.insertBefore(g, seg.firstChild);
    seg.classList.add('seg-auto-glow');
    var first = true;
    function move() {
      var on = seg.querySelector(':scope > button.is-on, :scope > button.active');
      if (!on || !on.offsetWidth) { g.style.opacity = '0'; return; }
      var instant = first || reduce;
      if (instant) g.style.transition = 'none';
      g.style.opacity = '1';
      g.style.width = on.offsetWidth + 'px';
      g.style.height = on.offsetHeight + 'px';
      g.style.transform = 'translate(' + on.offsetLeft + 'px,' + on.offsetTop + 'px)';
      if (instant) { void g.offsetWidth; g.style.transition = ''; }
      first = false;
    }
    seg._glow = move;
    new MutationObserver(move).observe(seg, { subtree: true, attributes: true, attributeFilter: ['class'] });
    if (window.ResizeObserver) new ResizeObserver(function () { var f = first; first = true; move(); first = f && first; }).observe(seg);
    seg.addEventListener('click', function (e) {
      var b = e.target.closest('button');
      if (!b || b.parentNode !== seg) return;
      b.classList.remove('seg-pop'); void b.offsetWidth; b.classList.add('seg-pop');
    });
    move();
  }
  function scan(root) {
    if (!root || !root.querySelectorAll) return;
    if (root.matches && root.matches(SEL)) enhance(root);
    Array.prototype.forEach.call(root.querySelectorAll(SEL), enhance);
  }
  function start() {
    scan(document.body);
    // Pestañas que se pintan después (p. ej. al abrir el detalle de una venta)
    new MutationObserver(function (list) {
      list.forEach(function (m) { Array.prototype.forEach.call(m.addedNodes, function (n) { if (n.nodeType === 1) scan(n); }); });
    }).observe(document.body, { childList: true, subtree: true });
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () {
      Array.prototype.forEach.call(document.querySelectorAll('.seg-auto-glow'), function (s) { if (s._glow) s._glow(); });
    });
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start); else start();
  window.addEventListener('resize', function () {
    Array.prototype.forEach.call(document.querySelectorAll('.seg-auto-glow'), function (s) { if (s._glow) s._glow(); });
  });
})();

/* =========================================================
   CELULAR: filtros y pestañas deslizables a lo ancho
   (el CSS los deja en una sola fila en ≤720px). Aquí:
   - se desvanecen las orillas cuando hay opciones ocultas, y
   - la opción elegida se acomoda a la vista al tocarla o al
     cambiar desde otro lado (p. ej. al cargar con un filtro).
   ========================================================= */
(function () {
  var SEL = '.cf-seg, .vt-seg, .vt-chips, .cc-tabs, .vt-tabs, .inv-chips, .inv-period .inv-seg, .inv-toolbar';
  var mq = window.matchMedia('(max-width:720px)');
  function fades(el) {
    var max = el.scrollWidth - el.clientWidth;
    var on = mq.matches && max > 2;
    el.classList.toggle('hscroll-fade-l', on && el.scrollLeft > 2);
    el.classList.toggle('hscroll-fade-r', on && el.scrollLeft < max - 2);
  }
  function reveal(el, b, smooth) {
    if (!mq.matches || !b || el.scrollWidth <= el.clientWidth) return;
    var left = b.offsetLeft - (el.clientWidth - b.offsetWidth) / 2;
    left = Math.max(0, Math.min(left, el.scrollWidth - el.clientWidth));
    if (el.scrollTo) el.scrollTo({ left: left, behavior: smooth ? 'smooth' : 'auto' });
    else el.scrollLeft = left;
  }
  function active(el) { return el.querySelector(':scope > button.is-on, :scope > button.active'); }
  function wire(el) {
    if (el._hs) return;
    el._hs = true;
    el.addEventListener('scroll', function () { fades(el); }, { passive: true });
    el.addEventListener('click', function (e) {
      var b = e.target.closest('button');
      if (b && b.parentNode === el) setTimeout(function () { reveal(el, b, true); }, 0);
    });
    new MutationObserver(function () {
      var b = active(el);
      if (b && b !== el._hsOn) { el._hsOn = b; reveal(el, b, true); }
      fades(el);
    }).observe(el, { subtree: true, attributes: true, attributeFilter: ['class', 'hidden'], childList: true });
    if (window.ResizeObserver) new ResizeObserver(function () { fades(el); }).observe(el);
    el._hsOn = active(el);
    reveal(el, el._hsOn, false);
    fades(el);
  }
  function scan(root) {
    if (!root || !root.querySelectorAll) return;
    if (root.matches && root.matches(SEL)) wire(root);
    Array.prototype.forEach.call(root.querySelectorAll(SEL), wire);
  }
  function start() {
    scan(document.body);
    new MutationObserver(function (list) {
      list.forEach(function (m) { Array.prototype.forEach.call(m.addedNodes, scan); });
    }).observe(document.body, { childList: true, subtree: true });
    var onMq = function () { Array.prototype.forEach.call(document.querySelectorAll(SEL), function (el) { fades(el); reveal(el, active(el), false); }); };
    if (mq.addEventListener) mq.addEventListener('change', onMq); else mq.addListener(onMq);
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start);
  else start();
})();

/* =========================================================
   CELULAR: deslizar hacia abajo para cerrar los paneles
   En el celular los modales (Créditos y abonos, Editar cliente,
   Cobrar, etc.) y la ficha de Clarito+ salen desde abajo. Ahora se
   cierran igual que el panel de la venta: arrastrando su encabezado
   hacia abajo. Al soltar después de ~90px se usa su propio botón de
   cerrar, así cada vista sigue haciendo su limpieza normal.
   Solo aplica cuando el panel está pegado abajo y a todo lo ancho.
   ========================================================= */
(function () {
  var SHEETS = [
    { card: '.admin-modal-overlay.open .admin-modal-card', head: '.admin-modal-head', close: '.admin-modal-close' },
    { card: '.cp-drawer.is-open', head: '.cp-drawer-head', close: '#cpDrawerClose' },
    { card: '.inv-detail.is-sheet-open', head: '.inv-d-kicker', close: '.inv-sheet-close' }
  ];
  var drag = null;
  function isBottomSheet(card) {
    var r = card.getBoundingClientRect();
    return r.left <= 2 && r.width >= window.innerWidth - 4 && Math.abs(r.bottom - window.innerHeight) <= 4;
  }
  document.addEventListener('touchstart', function (e) {
    if (e.touches.length !== 1) return;
    var t = e.target;
    for (var i = 0; i < SHEETS.length; i++) {
      var cfg = SHEETS[i];
      var card = t.closest && t.closest(cfg.card);
      if (!card) continue;
      var y = e.touches[0].clientY, top = card.getBoundingClientRect().top;
      var head = card.querySelector(cfg.head);
      var inHead = head && head.contains(t);
      // El encabezado, o la franja de la agarradera (los primeros 28px)
      if (!(inHead || y - top <= 28)) return;
      if (t.closest('button, a, input, select, textarea') && !inHead) return;
      if (t.closest('input, select, textarea')) return;
      if (!isBottomSheet(card)) return;
      if (card.scrollTop > 0) return; // con contenido desplazado, el dedo hace scroll
      drag = { card: card, cfg: cfg, y0: y, dy: 0 };
      card.style.transition = 'none';
      return;
    }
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
    if (d.dy > 90) {
      var btn = d.card.querySelector(d.cfg.close);
      if (btn) btn.click();
      else {
        var ov = d.card.closest('.admin-modal-overlay');
        if (ov) ov.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      }
    }
  }
  document.addEventListener('touchend', end);
  document.addEventListener('touchcancel', end);
})();