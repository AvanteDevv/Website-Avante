/* =========================================================
   OPTOMETRISTA → Nueva orden de laboratorio a DOS PANTALLAS
   Al lado de la orden: la historia clínica del paciente (un iframe del
   Historial clínico en modo "embed", sin sidebar) o el ticket de la
   venta. Botones "Historial clínico" y "Ver ticket" arriba para abrir /
   cerrar cada uno (con pestañas para cambiar) y "Abrir en otra ventana"
   para pasarlo al otro monitor.
   Si la orden viene de una venta (ticket: ?pedido=), la historia se abre
   sola en pantallas anchas y aparece "Ver ticket".
   ========================================================= */
(function () {
  'use strict';
  var split = document.getElementById('hcSplit');
  var btn = document.getElementById('hcSplitBtn');
  if (!split || !btn) return;
  var tkBtn = document.getElementById('tkSplitBtn');
  var frame = document.getElementById('hcSplitFrame');
  var tkFrame = document.getElementById('tkSplitFrame');
  var pop = document.getElementById('hcSplitPop');
  var title = document.getElementById('hcSplitTitle');
  var tabs = document.getElementById('hcSplitTabs');
  var sidebar = document.getElementById('cuentaSidebar');
  var qs = new URLSearchParams(location.search);
  var KEY = 'avanteHcSplit';
  var shrunkByUs = false;
  var mode = 'hc';          // 'hc' | 'ticket'
  var ticketPath = '';      // /ticket/:folio/:sig de la venta del pedido

  function url(embed) {
    var q = new URLSearchParams();
    if (embed) q.set('embed', '1');
    var n = (qs.get('nombre') || '').trim();
    if (n && !/p[uú]blico en general/i.test(n)) q.set('buscar', (n + ' ' + (qs.get('apellido') || '')).trim());
    if (qs.get('telefono')) q.set('tel', qs.get('telefono'));
    return '/optometrist/historial-clinico?' + q.toString();
  }
  function wide() { return window.matchMedia('(min-width: 1100px)').matches; }

  function show(m) {
    mode = m;
    var tk = m === 'ticket';
    if (tk) {
      // El ticket combina con el tema del panel (si no, sigue el del sistema).
      var tema = document.body.classList.contains('dark') ? 'oscuro' : 'claro';
      var tkSrc = ticketPath + (ticketPath.indexOf('?') < 0 ? '?' : '&') + 'tema=' + tema;
      if (tkFrame.getAttribute('src') !== tkSrc) tkFrame.src = tkSrc;
      pop.href = ticketPath;
    } else {
      if (!frame.getAttribute('src') || frame.getAttribute('src') === 'about:blank') frame.src = url(true);
      pop.href = url(false);
    }
    frame.hidden = tk;
    tkFrame.hidden = !tk;
    btn.classList.toggle('is-on', !tk);
    if (tkBtn) tkBtn.classList.toggle('is-on', tk);
    Array.prototype.forEach.call(tabs.querySelectorAll('[data-mode]'), function (b) { b.classList.toggle('is-on', b.getAttribute('data-mode') === m); });
  }
  function open(m) {
    show(m || 'hc');
    split.hidden = false;
    document.body.classList.add('has-hc-split');
    // Más espacio: se encoge el menú mientras está abierta.
    if (sidebar && wide() && !sidebar.classList.contains('shrink')) { sidebar.classList.add('shrink'); shrunkByUs = true; }
    try { localStorage.setItem(KEY, '1'); } catch (e) {}
  }
  function close() {
    split.hidden = true;
    document.body.classList.remove('has-hc-split');
    btn.classList.remove('is-on');
    if (tkBtn) tkBtn.classList.remove('is-on');
    if (sidebar && shrunkByUs) { sidebar.classList.remove('shrink'); shrunkByUs = false; }
    try { localStorage.setItem(KEY, '0'); } catch (e) {}
  }
  // Cada botón abre lo suyo; si ya se está viendo, cierra el panel.
  function toggle(m) { if (!split.hidden && mode === m) close(); else open(m); }
  btn.addEventListener('click', function () { toggle('hc'); });
  if (tkBtn) tkBtn.addEventListener('click', function () { toggle('ticket'); });
  tabs.addEventListener('click', function (e) {
    var b = e.target.closest('[data-mode]');
    if (b) show(b.getAttribute('data-mode'));
  });
  document.getElementById('hcSplitClose').addEventListener('click', close);

  // Ticket de la venta (solo si la orden viene de un pedido de recepción).
  var pedido = qs.get('pedido');
  if (pedido && tkBtn) {
    fetch('/api/optometrist/ventas-pendientes/' + encodeURIComponent(pedido) + '/ticket', { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) {
        if (!d || !d.path) return;
        ticketPath = d.path;
        tkBtn.hidden = false;
        tabs.hidden = false;
        title.hidden = true;
        tabs.querySelector('[data-mode="ticket"]').textContent = 'Ticket ' + d.folio;
      }).catch(function () {});
  }

  // Desde el ticket (venta de recepción): se abre sola, salvo que la
  // última vez la hayan cerrado.
  var pref = null;
  try { pref = localStorage.getItem(KEY); } catch (e) {}
  if (pedido && wide() && pref !== '0') open('hc');
})();