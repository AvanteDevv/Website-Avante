/* =========================================================
   CALENDARIO DE CITAS EN CELULAR (≤620px) — admin y recepción
   - Cada día muestra cuántas citas tiene (un número) y un fondo
     más intenso entre más lleno está.
   - Al tocar un día se marca y debajo aparece su lista de citas
     (hora, nombre y origen), sin salir del calendario.
   - "Ver día completo" abre la vista Día; en Recepción también
     "Crear cita" para ese día.
   Lo usan admin/citas.js y receptionist/citas-recepcion.js:
     CalAgenda.init({ grid, onEvent(id), onOpenDay(iso), onCreate(iso)?, canCreate(iso)?, badge(ev) })
     CalAgenda.refresh(byDate, year, month)   // después de pintar el mes
     CalAgenda.off()                          // modo recordatorios, etc.
   En computadora no cambia nada (todo depende del CSS de ≤620px).
   ========================================================= */
window.CalAgenda = window.CalAgenda || (function () {
  'use strict';
  var mq = window.matchMedia('(max-width: 620px)');
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  var opt = null, box = null, byDate = {}, sel = null, vy = 0, vm = 0;
  var MESES = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  var DIAS = ['domingo', 'lunes', 'martes', 'miércoles', 'jueves', 'viernes', 'sábado'];

  function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
  function pad(n) { return (n < 10 ? '0' : '') + n; }
  function todayISO() { var t = new Date(); return t.getFullYear() + '-' + pad(t.getMonth() + 1) + '-' + pad(t.getDate()); }
  function inMonth(iso) { return iso && iso.slice(0, 7) === vy + '-' + pad(vm + 1); }
  function hora(t) {
    var m = /^(\d{1,2}):(\d{2})/.exec(t || '');
    if (!m) return t || '';
    var h = +m[1];
    return ((h % 12) || 12) + ':' + m[2] + ' ' + (h < 12 ? 'am' : 'pm');
  }
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }

  function init(o) {
    opt = o;
    box = document.createElement('div');
    box.className = 'cal-agenda';
    box.setAttribute('aria-live', 'polite');
    o.grid.parentNode.insertBefore(box, o.grid.nextSibling);
    // En celular el toque en un día solo lo marca (antes que el clic de la página).
    o.grid.addEventListener('click', function (e) {
      if (!mq.matches || !o.grid.classList.contains('cal-agenda-on')) return;
      var cell = e.target.closest('.cal-day[data-date]');
      if (!cell || cell.classList.contains('is-outside')) return;
      e.stopPropagation(); e.preventDefault();
      select(cell.getAttribute('data-date'), true);
    }, true);
    box.addEventListener('click', function (e) {
      var b = e.target.closest('[data-ag]');
      if (!b) return;
      var a = b.getAttribute('data-ag'), v = b.getAttribute('data-v');
      if (a === 'ev' && opt.onEvent) opt.onEvent(v);
      else if (a === 'day' && opt.onOpenDay) opt.onOpenDay(v);
      else if (a === 'new' && opt.onCreate) opt.onCreate(v);
    });
  }

  function refresh(map, year, month) {
    if (!opt) return;
    byDate = map || {}; vy = year; vm = month;
    opt.grid.classList.add('cal-agenda-on');
    box.hidden = false;
    // Número y "calor" de cada día del mes
    opt.grid.querySelectorAll('.cal-day[data-date]').forEach(function (c) {
      var n = (byDate[c.getAttribute('data-date')] || []).length;
      var old = c.querySelector('.cal-day-n'); if (old) old.remove();
      c.removeAttribute('data-heat');
      if (!n || c.classList.contains('is-outside')) return;
      c.setAttribute('data-heat', n >= 8 ? '3' : n >= 4 ? '2' : '1');
      var s = document.createElement('span');
      s.className = 'cal-day-n'; s.textContent = n;
      s.setAttribute('aria-label', n === 1 ? '1 cita' : n + ' citas');
      c.appendChild(s);
    });
    // Día marcado: el mismo si sigue en el mes; si no, hoy; si no, el 1.
    var t = todayISO();
    select(inMonth(sel) ? sel : inMonth(t) ? t : vy + '-' + pad(vm + 1) + '-01', false);
  }

  function select(iso, user) {
    sel = iso;
    opt.grid.querySelectorAll('.cal-day.is-sel').forEach(function (c) { c.classList.remove('is-sel'); });
    var cell = opt.grid.querySelector('.cal-day[data-date="' + iso + '"]');
    if (cell) { cell.classList.add('is-sel'); if (user) pop(cell); }
    var p = iso.split('-').map(Number), d = new Date(p[0], p[1] - 1, p[2]);
    var list = byDate[iso] || [];
    var titulo = (iso === todayISO() ? 'Hoy, ' : '') + DIAS[d.getDay()] + ' ' + p[2] + ' de ' + MESES[p[1] - 1];
    var past = iso < todayISO();
    var html = '<div class="cal-ag-head"><div><b>' + esc(titulo.charAt(0).toUpperCase() + titulo.slice(1)) + '</b><small>' +
      (list.length ? (list.length === 1 ? '1 cita' : list.length + ' citas') : 'Sin citas') + '</small></div>' +
      (opt.onCreate && !past && (!opt.canCreate || opt.canCreate(iso)) ? '<button type="button" class="cal-ag-new" data-ag="new" data-v="' + iso + '" aria-label="Crear cita este día"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg></button>' : '') +
      '</div>';
    if (list.length) {
      html += '<ul class="cal-ag-list">' + list.map(function (ev, i) {
        var h = hora(ev.time).split(' ');
        return '<li style="--i:' + i + '"><button type="button" class="cal-ag-item status-' + esc(ev.status || 'pendiente') + (ev.status === 'cancelada' ? ' is-cancel' : '') + '" data-ag="ev" data-v="' + esc(ev.id) + '">' +
          '<span class="cal-ag-time">' + esc(h[0]) + (h[1] ? '<small>' + esc(h[1]) + '</small>' : '') + '</span>' +
          '<span class="cal-ag-bar" aria-hidden="true"></span>' +
          '<span class="cal-ag-main"><span class="cal-ag-name">' + esc(ev.nombre || 'Sin nombre') + '</span>' +
          '<span class="cal-ag-meta">' + (opt.badge ? opt.badge(ev) : '') + '</span></span>' +
          '<svg class="cal-ag-go" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"/></svg></button></li>';
      }).join('') + '</ul>';
    } else {
      html += '<p class="cal-ag-empty">' + (past ? 'No hubo citas este día.' : 'No hay citas este día.') + '</p>';
    }
    html += '<button type="button" class="cal-ag-day" data-ag="day" data-v="' + iso + '">Ver día completo<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14M13 6l6 6-6 6"/></svg></button>';
    box.innerHTML = html;
    if (user) pop(box.querySelector('.cal-ag-head'));
  }

  function off() {
    if (!opt) return;
    opt.grid.classList.remove('cal-agenda-on');
    if (box) box.hidden = true;
  }

  return { init: init, refresh: refresh, off: off };
})();