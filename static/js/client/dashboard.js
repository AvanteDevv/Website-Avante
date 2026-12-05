/* =========================================================
   RESUMEN DE LA CUENTA (/dashboard) — con datos reales:
     GET /api/mis-citas    -> próxima cita y lista de próximas
     GET /api/mis-pedidos  -> número de pedidos y los recientes
     GET /api/estados      -> nombre y color de cada estado del pedido
     GET /api/favorites    -> cuántos favoritos tiene guardados
   ========================================================= */
(function () {
  'use strict';
  if (window.feather) feather.replace();

  var MES3 = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  var MESES = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  var ICON_CAL = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>';
  var ICON_BAG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M6 8h12l-1 12a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L6 8Z"/><path d="M9 8V6a3 3 0 0 1 6 0v2"/></svg>';
  var ICON_GO = '<svg class="mini-row-go" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18l6-6-6-6"/></svg>';
  var CITA_TXT = { pendiente: 'Pendiente', verificada: 'Confirmada', cancelada: 'Cancelada', asistio: 'Asistió', no_asistio: 'No asistió' };
  var CITA_CLS = { pendiente: 'pendiente', verificada: 'confirmada', cancelada: 'cancelado', asistio: 'entregado', no_asistio: 'cancelado' };

  function $(id) { return document.getElementById(id); }
  function esc(s) { return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); }
  function get(url) {
    return fetch(url, { credentials: 'same-origin', headers: { Accept: 'application/json' } }).then(function (r) {
      if (r.status === 401) { location.href = '/iniciar-sesion'; throw new Error('401'); }
      if (!r.ok) throw new Error(r.status);
      return r.json();
    });
  }
  function apptDate(c) {
    var d = (c.date || '').split('-').map(Number), t = (c.time || '00:00').split(':').map(Number);
    return new Date(d[0], (d[1] || 1) - 1, d[2] || 1, t[0] || 0, t[1] || 0);
  }
  function hora(d) {
    var h = d.getHours(), m = d.getMinutes();
    return ((h % 12) || 12) + ':' + (m < 10 ? '0' : '') + m + ' ' + (h < 12 ? 'AM' : 'PM');
  }
  function money(n) { return '$' + Number(n || 0).toLocaleString('es-MX', { minimumFractionDigits: 2, maximumFractionDigits: 2 }); }
  function fechaCorta(iso) { var d = new Date(iso); return d.getDate() + ' de ' + MESES[d.getMonth()] + ', ' + d.getFullYear(); }
  function set(id, txt) { var el = $(id); if (el) { el.textContent = txt; el.classList.add('is-in'); } }
  function empty(text, href, cta) {
    return '<div class="mini-empty"><p>' + esc(text) + '</p>' + (href ? '<a href="' + href + '" class="mini-empty-link">' + esc(cta) + '</a>' : '') + '</div>';
  }

  // "¡Hola, María!" con el primer nombre de la cuenta
  var hello = $('dbHello');
  var first = hello && (hello.getAttribute('data-name') || '').trim().split(/\s+/)[0];
  if (first) hello.textContent = '¡Hola, ' + first + '!';

  /* ---------- Citas ---------- */
  get('/api/mis-citas').then(function (data) {
    var list = Array.isArray(data) ? data : (data.citas || data.data || []);
    var now = Date.now();
    var prox = list.filter(function (c) { return c.status !== 'cancelada' && apptDate(c).getTime() > now; })
      .sort(function (a, b) { return apptDate(a) - apptDate(b); });
    // Círculo: la fecha grande ("9 dic") y la hora como etiqueta
    if (prox.length) {
      var d = apptDate(prox[0]);
      set('dbNextVal', d.getDate() + ' ' + MES3[d.getMonth()]);
      set('dbNextLbl', 'Próxima cita · ' + hora(d));
    } else {
      set('dbNextVal', '—');
      set('dbNextLbl', 'Sin citas próximas');
    }
    $('dbAppts').innerHTML = prox.length ? prox.slice(0, 3).map(function (c) {
      var d = apptDate(c);
      return '<a class="mini-row" href="/mis-citas">' +
        '<div class="mini-row-icon">' + ICON_CAL + '</div>' +
        '<div class="mini-row-text"><div class="mini-row-title">' + d.getDate() + ' de ' + MESES[d.getMonth()] + '</div>' +
        '<div class="mini-row-sub">' + hora(d) + ' · Luis Donaldo Colosio #69</div></div>' +
        '<span class="badge ' + (CITA_CLS[c.status] || 'pendiente') + '">' + esc(CITA_TXT[c.status] || c.status) + '</span>' + ICON_GO +
      '</a>';
    }).join('') : empty('No tienes citas próximas.', '/mis-citas#agendar', 'Agendar una cita');
  }).catch(function () {
    set('dbNextVal', '—');
    $('dbAppts').innerHTML = empty('No se pudieron cargar tus citas.');
  });

  /* ---------- Pedidos ---------- */
  Promise.all([get('/api/mis-pedidos'), get('/api/estados').catch(function () { return []; })]).then(function (r) {
    var orders = Array.isArray(r[0]) ? r[0] : (r[0].pedidos || r[0].orders || []);
    var sts = Array.isArray(r[1]) ? r[1] : (r[1].estados || r[1].statuses || []);
    var byKey = {};
    sts.forEach(function (s) { byKey[s.key || s.status_key] = s; });
    set('dbOrdersVal', String(orders.length));
    set('dbOrdersLbl', orders.length === 1 ? 'Pedido' : 'Pedidos');
    $('dbOrders').innerHTML = orders.length ? orders.slice(0, 3).map(function (o) {
      var st = byKey[o.status], color = (st && st.color) || '#767b8a', label = (st && st.label) || o.status;
      return '<a class="mini-row" href="/mis-pedidos">' +
        '<div class="mini-row-icon">' + ICON_BAG + '</div>' +
        '<div class="mini-row-text"><div class="mini-row-title">Pedido ' + esc(o.orderCode || ('#' + o.id)) + '</div>' +
        '<div class="mini-row-sub">' + esc(fechaCorta(o.createdAt)) + ' · ' + money(o.total) + '</div></div>' +
        '<span class="badge" style="background:' + color + '22;color:' + color + '">' + esc(label) + '</span>' + ICON_GO +
      '</a>';
    }).join('') : empty('Todavía no tienes pedidos.', '/eccomerce', 'Ir a la tienda');
  }).catch(function () {
    set('dbOrdersVal', '—');
    $('dbOrders').innerHTML = empty('No se pudieron cargar tus pedidos.');
  });

  /* ---------- Favoritos ---------- */
  get('/api/favorites').then(function (data) {
    var favs = Array.isArray(data) ? data : (data.favorites || []);
    set('dbFavVal', String(favs.length));
    set('dbFavLbl', favs.length === 1 ? 'Favorito' : 'Favoritos');
  }).catch(function () { set('dbFavVal', '—'); });
})();