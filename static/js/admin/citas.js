/* =========================================================
   COLUMNAS DE LA TABLA: Tipo de cita (etiqueta) y ¿Compró?
   Se llenan con JS porque las etiquetas y el seguimiento llegan
   por API. Agendó (web / recepción) y Estado vienen del servidor.
   ========================================================= */
window.CitaCols = window.CitaCols || (function(){
  function esc(s){ return String(s == null ? '' : s).replace(/[&<>"]/g, function(c){ return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; }); }
  // pill: HTML de la pastilla de la etiqueta ('' = sin etiqueta).
  function tipo(row, pill){
    var td = row.querySelector('td.cita-col-tipo');
    if (td) td.innerHTML = pill || '<span class="cita-col-vacio">Sin etiqueta</span>';
  }
  var MESES = { 3: '3 meses', 6: '6 meses', 12: '1 año' };
  // seg: { compro, meses } o null si recepción no lo ha registrado.
  function compro(row, seg){
    var td = row.querySelector('td.cita-col-compro');
    if (!td) return;
    var h;
    // No asistió o cancelada = no compró (no hace falta registrarlo).
    if (row.dataset.status === 'no_asistio') h = '<span class="cita-compro is-no" title="No asistió a su cita">No compró</span>';
    else if (row.dataset.status === 'cancelada') h = '<span class="cita-compro is-no" title="La cita se canceló">No compró</span>';
    else if (row.dataset.status !== 'asistio') h = '<span class="cita-col-vacio">—</span>';
    else if (row.dataset.tag === 'chequeo') h = '<span class="cita-compro is-chequeo" title="Los chequeos no cuentan como venta">Chequeo</span>';
    else if (!seg) h = '<span class="cita-compro is-sr" title="Recepción no ha registrado si compró">Sin registrar</span>';
    else if (seg.compro) h = '<span class="cita-compro is-si" title="' + esc('Revisión en ' + (MESES[seg.meses] || '1 año')) + '">Sí compró</span>';
    else h = '<span class="cita-compro is-no">No compró</span>';
    td.innerHTML = h;
  }
  return { tipo: tipo, compro: compro };
})();

/* Días cerrados (día inhábil, inventario…) de "Horario de citas":
   { "2026-11-20": "Inventario" }. Se cargan de /api/horarios al abrir la
   página y cada vez que se agrega o quita uno en el modal. */
window.AvanteClosedDays = window.AvanteClosedDays || {};
function citaClosedReason(isoStr){
  var m = window.AvanteClosedDays || {};
  return Object.prototype.hasOwnProperty.call(m, isoStr) ? (m[isoStr] || '') : null;
}
function citaEscHtml(s){ return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
function citaSetClosedDays(list){
  var map = {};
  (list || []).forEach(function(d){ if (d && d.date) map[d.date] = d.reason || ''; });
  window.AvanteClosedDays = map;
  document.dispatchEvent(new CustomEvent('avante:closeddays'));
}

/* =========================================================
   ADMIN — Citas
   Los datos ya vienen renderizados por el servidor (MySQL, vía
   Go templates) — este archivo conecta el menú de acciones de
   cada fila con la API del admin, calcula las estadísticas,
   filtra con la barra de búsqueda y pagina en el cliente (todas
   las filas ya están en el DOM, solo se muestran/ocultan).
   ========================================================= */
/* =========================================================
   CITAS — filtro por fecha + indicadores por tipo de cita
   Va igual en citas.js (Admin) y citas-recepcion.js (Recepción).

   - Periodo (Todas / Hoy / Esta semana / Este mes / Mes pasado /
     Rango): filtra por el DÍA de la cita. Cambia los indicadores
     de estado (totales, verificadas, …), los de tipo y la tabla.
   - Tipo de cita = la etiqueta de "cómo llegó" (vino sin cita,
     chequeo, teléfono, WhatsApp) más "Sitio web", que se pone sola
     a las citas que hizo el cliente en la página. Las que no tienen
     ninguna cuentan como "Sin etiqueta". Clic en un tipo filtra la tabla.

   Recepción ya carga las etiquetas (CitaTags, row.dataset.tag y el
   evento "citatags:change"). En Admin no existe CitaTags: aquí se
   piden a data-tags-url y se pone el ícono junto al estado.

   API para citas.js / citas-recepcion.js:
     CitasFiltro.inRange(row)   → la cita cae en el periodo
     CitasFiltro.matches(row)   → periodo + tipo seleccionado
     CitasFiltro.renderTipos(rows)  → pinta los indicadores de tipo
     CitasFiltro.onChange(fn)   → se llama al cambiar el filtro
   ========================================================= */
/* =========================================================
   QUIÉN HIZO LA CITA — appointments.origen (data-origen en la fila)
     "web"       → el cliente la hizo él solo desde la página.
     "recepcion" → la agendó recepción desde el panel.
   En "verificada" (por atender) el estado se ve como "Por la web" o
   "Por recepción"; en los demás estados la etiqueta de origen se
   muestra junto al estado. La lógica sigue usando el estado.
   ========================================================= */
window.CitaOrigen = window.CitaOrigen || (function(){
  var LABELS = { pendiente: 'Pendiente', verificada: 'Por la web', recepcion: 'Por recepción', cancelada: 'Cancelada', asistio: 'Asistió', no_asistio: 'No asistió' };
  var TITLES = {
    pendiente: 'Falta confirmar la cita',
    verificada: 'El cliente hizo la cita él solo desde la página web',
    recepcion: 'La agendó recepción desde el panel'
  };
  // Clave para mostrar: "recepcion" si es una verificada hecha por recepción.
  function key(status, origen){ return status === 'verificada' && origen === 'recepcion' ? 'recepcion' : status; }
  function ofRow(row){ return key(row.dataset.status, row.dataset.origen); }
  // Clases del badge: la verificada de recepción lleva las dos.
  function badgeClass(k){ return 'admin-badge ' + (k === 'recepcion' ? 'verificada recepcion' : k); }
  // El origen se queda visible aunque la cita cambie de estado (asistió,
  // no asistió, cancelada…). En "verificada" el propio estado ya lo dice.
  function originKey(row){ return row.dataset.origen === 'recepcion' ? 'recepcion' : 'verificada'; }
  function showOrigin(row){ return row.dataset.status !== 'verificada'; }
  function originHTML(row){
    if (!showOrigin(row)) return '';
    var k = originKey(row);
    return '<span class="' + badgeClass(k) + ' cita-origen-badge" title="' + TITLES[k] + '">' + LABELS[k] + '</span>';
  }
  function paintOrigin(statusEl, row){
    if (!statusEl || !statusEl.parentNode) return;
    var el = document.getElementById('calEventOrigen');
    if (!el) {
      el = document.createElement('span');
      el.id = 'calEventOrigen';
      statusEl.parentNode.insertBefore(el, statusEl);
    }
    var k = originKey(row);
    el.className = badgeClass(k) + ' cita-origen-badge';
    el.textContent = LABELS[k];
    el.title = TITLES[k];
    el.hidden = !showOrigin(row);
    // [hidden] no basta: .admin-badge trae su propio display.
    el.style.display = showOrigin(row) ? '' : 'none';
  }
  return { LABELS: LABELS, TITLES: TITLES, key: key, ofRow: ofRow, badgeClass: badgeClass,
    originKey: originKey, originHTML: originHTML, paintOrigin: paintOrigin,
    label: function(k){ return LABELS[k] || k; }, title: function(k){ return TITLES[k] || ''; } };
})();

window.CitasFiltro = (function(){
  var root = document.getElementById('citasFiltro');
  var tiposEl = document.getElementById('citasTipos');
  var STORE = 'avanteCitasFiltro';

  var TIPOS = {
    sitio_web: { label: 'Sitio web', title: 'Agendó en el sitio web (se pone sola)',
      icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4" width="16" height="11" rx="2"/><path d="M2 20h20M9.5 9.5l2 2 3.5-3.5"/></svg>' },
    web: { label: 'Sin etiqueta', title: 'Citas de recepción sin marcar cómo llegaron',
      icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/></svg>' },
    sin_cita: { label: 'Vino sin cita', title: 'Vino sin cita',
      icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>' },
    chequeo: { label: 'Chequeo', title: 'Chequeo',
      icon: '<svg viewBox="0 0 24 24" fill="currentColor" stroke="none"><path d="M12 21s-7.5-4.6-9.6-9.2C.9 8.3 3 4.5 6.7 4.5c2.2 0 3.6 1.2 5.3 3.1 1.7-1.9 3.1-3.1 5.3-3.1 3.7 0 5.8 3.8 4.3 7.3C19.5 16.4 12 21 12 21Z"/></svg>' },
    telefono: { label: 'Por teléfono', title: 'Agendó por teléfono',
      icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.5 19.5 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7c.1.9.4 1.8.7 2.7a2 2 0 0 1-.5 2.1L8 9.8a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 2.1-.4c.9.3 1.8.6 2.7.7a2 2 0 0 1 1.7 2z"/></svg>' },
    whatsapp: { label: 'Por WhatsApp', title: 'Agendó por WhatsApp',
      icon: '<svg viewBox="0 0 24 24" fill="currentColor" stroke="none"><path d="M12 2a10 10 0 0 0-8.6 15.1L2 22l5-1.3A10 10 0 1 0 12 2Zm0 18.2a8.2 8.2 0 0 1-4.2-1.2l-.3-.2-3 .8.8-2.9-.2-.3A8.2 8.2 0 1 1 12 20.2Zm4.5-6.1c-.2-.1-1.5-.7-1.7-.8-.2-.1-.4-.1-.6.1l-.8 1c-.1.2-.3.2-.5.1a6.7 6.7 0 0 1-3.3-2.9c-.2-.4.2-.4.7-1.3.1-.2 0-.3 0-.4l-.8-1.8c-.2-.5-.4-.4-.6-.4h-.5a1 1 0 0 0-.7.3 3 3 0 0 0-.9 2.2 5.2 5.2 0 0 0 1.1 2.7 11.8 11.8 0 0 0 4.5 4c1.7.7 2.3.8 3.2.6.5-.1 1.5-.6 1.7-1.2.2-.6.2-1.1.2-1.2-.1-.1-.2-.2-.5-.3Z"/></svg>' }
  };
  // Indicadores extra (segunda fila): quién la hizo y si compró. No son
  // "tipo de cita" (una cita puede ser de WhatsApp y además compró), pero
  // filtran igual al tocarlos. ¿Compró? se lee de la columna de la tabla
  // (CitaCols.compro), que ya toma en cuenta chequeos, cancelaciones, etc.
  TIPOS.recepcion = { label: 'Por recepción', title: 'Citas que hizo recepción (no el sitio web)', extra: true,
    test: function(row){ return row.dataset.origen === 'recepcion'; },
    icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 21h18M5 21V10l7-5 7 5v11"/><path d="M9 21v-6h6v6"/></svg>' };
  TIPOS.compro = { label: 'Compraron', title: 'Asistieron y compraron', extra: true,
    test: function(row){ return !!row.querySelector('.cita-compro.is-si'); },
    icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z"/><path d="M3 6h18"/><path d="m9 13 2 2 4-4"/></svg>' };
  TIPOS.nocompro = { label: 'No compraron', title: 'No compraron (incluye no asistió y canceladas)', extra: true,
    test: function(row){ return !!row.querySelector('.cita-compro.is-no'); },
    icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z"/><path d="M3 6h18"/><path d="m10 11 4 4M14 11l-4 4"/></svg>' };
  TIPOS.sinreg = { label: 'Sin registrar', title: 'Asistieron y todavía no se registra si compraron', extra: true,
    test: function(row){ return !!row.querySelector('.cita-compro.is-sr'); },
    icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z"/><path d="M3 6h18"/><path d="M10 11.2a2 2 0 1 1 2.7 1.9c-.5.2-.7.6-.7 1.1v.3"/><path d="M12 17.5h.01"/></svg>' };
  var ORDER = ['sitio_web', 'sin_cita', 'chequeo', 'telefono', 'whatsapp', 'web', 'recepcion', 'compro', 'nocompro', 'sinreg'];
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];

  var state = { period: 'todas', desde: '', hasta: '', tipo: '', status: '' };
  // Indicadores redondos: filtran por estado (vacío = todas).
  var STATUS_TXT = { verificada: 'por atender', cancelada: 'canceladas', asistio: 'asistieron', no_asistio: 'no asistieron' };
  try {
    var saved = JSON.parse(localStorage.getItem(STORE) || 'null');
    if (saved && typeof saved === 'object') {
      state.period = saved.period || 'todas';
      state.desde = saved.desde || '';
      state.hasta = saved.hasta || '';
    }
  } catch (e) {}

  var listeners = [];
  function emit(){ listeners.forEach(function(fn){ try { fn(); } catch (e) {} }); }
  function save(){
    try { localStorage.setItem(STORE, JSON.stringify({ period: state.period, desde: state.desde, hasta: state.hasta })); } catch (e) {}
  }

  /* ---------- fechas ---------- */
  function pad(n){ return (n < 10 ? '0' : '') + n; }
  function iso(d){ return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()); }
  function addDays(d, n){ var x = new Date(d.getFullYear(), d.getMonth(), d.getDate()); x.setDate(x.getDate() + n); return x; }
  function bounds(){
    var t = new Date(); t = new Date(t.getFullYear(), t.getMonth(), t.getDate());
    switch (state.period) {
      case 'hoy': return [iso(t), iso(t)];
      case 'semana': {
        var dow = (t.getDay() + 6) % 7; // lunes = 0
        var lun = addDays(t, -dow);
        return [iso(lun), iso(addDays(lun, 6))];
      }
      case 'mes': return [iso(new Date(t.getFullYear(), t.getMonth(), 1)), iso(new Date(t.getFullYear(), t.getMonth() + 1, 0))];
      case 'mespasado': return [iso(new Date(t.getFullYear(), t.getMonth() - 1, 1)), iso(new Date(t.getFullYear(), t.getMonth(), 0))];
      case 'rango': {
        var a = state.desde, b = state.hasta;
        if (a && b && a > b) { var x = a; a = b; b = x; }
        return [a || '', b || ''];
      }
      default: return ['', ''];
    }
  }
  function fmt(s){
    if (!s) return '';
    var p = s.split('-');
    return Number(p[2]) + ' ' + MESES[Number(p[1]) - 1] + ' ' + p[0];
  }

  function inRange(row){
    var b = bounds();
    var d = row.dataset.date || '';
    if (b[0] && d < b[0]) return false;
    if (b[1] && d > b[1]) return false;
    return true;
  }
  function tipoOf(row){ return TIPOS[row.dataset.tag] ? row.dataset.tag : 'web'; }
  function tipoOk(row){
    if (!state.tipo) return true;
    var t = TIPOS[state.tipo];
    return t && t.extra ? t.test(row) : tipoOf(row) === state.tipo;
  }
  function statusOk(row){ return !state.status || row.dataset.status === state.status; }
  // Tabla: periodo + tipo + estado.
  function matches(row){ return inRange(row) && tipoOk(row) && statusOk(row); }
  // Contadores redondos: periodo + tipo (el estado no se filtra, si no
  // los demás círculos se quedarían en 0).
  function matchesTipo(row){ return inRange(row) && tipoOk(row); }
  // Día y Calendario: tipo + estado (la fecha la lleva cada vista).
  function viewMatches(row){ return tipoOk(row) && statusOk(row); }

  /* ---------- indicadores de tipo ---------- */
  function buildTipos(){
    if (!tiposEl) return;
    tiposEl.innerHTML = ORDER.map(function(k){
      var t = TIPOS[k];
      return '<button type="button" class="cf-tipo tag-' + k + '" data-tipo="' + k + '" title="' + t.title + '" aria-pressed="false">' +
        '<i class="cf-tipo-ico">' + t.icon + '</i>' +
        '<span class="cf-tipo-txt"><strong class="cf-tipo-num">0</strong><small>' + t.label + '</small></span>' +
        '<span class="cf-tipo-pct">0%</span>' +
        '<span class="cf-tipo-bar"><i></i></span>' +
      '</button>';
    }).join('');
    tiposEl.addEventListener('click', function(e){
      var b = e.target.closest('.cf-tipo');
      if (!b) return;
      // Se filtra la vista en la que estás (Día, Calendario o Tabla).
      state.tipo = state.tipo === b.dataset.tipo ? '' : b.dataset.tipo;
      emit();
    });
  }
  function renderTipos(rows){
    if (!tiposEl) return;
    var counts = { sitio_web: 0, web: 0, sin_cita: 0, chequeo: 0, telefono: 0, whatsapp: 0, recepcion: 0, compro: 0, nocompro: 0, sinreg: 0 };
    rows.forEach(function(r){ counts[tipoOf(r)]++; });
    var total = rows.length;
    // Los extra se cuentan aparte (y otra vez en cuanto se pinta la
    // columna ¿Compró?, que puede llegar después).
    function countExtras(){
      ['recepcion', 'compro', 'nocompro', 'sinreg'].forEach(function(k){
        counts[k] = rows.filter(TIPOS[k].test).length;
      });
    }
    countExtras();
    paintTipos(counts, total);
    clearTimeout(renderTipos._t);
    renderTipos._t = setTimeout(function(){ countExtras(); paintTipos(counts, total); }, 0);
    tiposEl.classList.toggle('has-active', !!state.tipo);
    renderStatusCards();
    renderCaption(total);
  }
  function paintTipos(counts, total){
    ORDER.forEach(function(k){
      var b = tiposEl.querySelector('[data-tipo="' + k + '"]');
      if (!b) return;
      var pct = total ? Math.round(counts[k] * 100 / total) : 0;
      b.querySelector('.cf-tipo-num').textContent = counts[k];
      b.querySelector('.cf-tipo-pct').textContent = pct + '%';
      b.querySelector('.cf-tipo-bar i').style.width = pct + '%';
      b.classList.toggle('is-on', state.tipo === k);
      b.classList.toggle('is-zero', counts[k] === 0);
      b.setAttribute('aria-pressed', state.tipo === k ? 'true' : 'false');
    });
  }

  /* ---------- indicadores redondos (clic = filtrar por estado) ---------- */
  var statsEl = document.querySelector('.admin-stats');
  function renderStatusCards(){
    if (!statsEl) return;
    Array.prototype.forEach.call(statsEl.querySelectorAll('.stat-card-wrap[data-stat]'), function(w){
      var on = !!state.status && w.dataset.stat === state.status;
      w.classList.toggle('is-on', on);
      w.setAttribute('aria-pressed', on ? 'true' : 'false');
    });
    statsEl.classList.toggle('has-active', !!state.status);
  }
  if (statsEl) {
    Array.prototype.forEach.call(statsEl.querySelectorAll('.stat-card-wrap[data-stat]'), function(w){
      w.setAttribute('role', 'button');
      w.setAttribute('tabindex', '0');
    });
    var pickStat = function(w){
      var k = w.dataset.stat;
      state.status = !k || state.status === k ? '' : k;
      renderStatusCards();
      emit();
    };
    statsEl.addEventListener('click', function(e){
      var w = e.target.closest('.stat-card-wrap[data-stat]');
      if (w) pickStat(w);
    });
    statsEl.addEventListener('keydown', function(e){
      var w = e.target.closest('.stat-card-wrap[data-stat]');
      if (w && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); pickStat(w); }
    });
  }

  /* ---------- barra de periodo ---------- */
  var seg = root && root.querySelector('.cf-seg');
  var range = root && root.querySelector('.cf-range');
  var desdeIn = document.getElementById('cfDesde');
  var hastaIn = document.getElementById('cfHasta');
  var caption = document.getElementById('cfCaption');

  function renderBar(){
    if (!seg) return;
    Array.prototype.forEach.call(seg.querySelectorAll('button'), function(b){
      b.classList.toggle('is-on', b.dataset.period === state.period);
    });
    if (range) range.hidden = state.period !== 'rango';
    if (desdeIn) desdeIn.value = state.desde;
    if (hastaIn) hastaIn.value = state.hasta;
    Array.prototype.forEach.call(document.querySelectorAll('.cf-dp'), function(p){ if (p._label) p._label(); });
  }
  function renderCaption(total){
    if (!caption) return;
    var b = bounds();
    var txt;
    if (!b[0] && !b[1]) txt = 'Todas las fechas';
    else if (b[0] === b[1]) txt = fmt(b[0]);
    else if (b[0] && b[1]) txt = fmt(b[0]) + ' – ' + fmt(b[1]);
    else if (b[0]) txt = 'Desde el ' + fmt(b[0]);
    else txt = 'Hasta el ' + fmt(b[1]);
    txt += ' · ' + total + (total === 1 ? ' cita' : ' citas');
    var f = [];
    if (state.tipo) f.push(TIPOS[state.tipo].label.toLowerCase());
    if (state.status) f.push(STATUS_TXT[state.status] || state.status);
    if (f.length) txt += ' · filtrado: ' + f.join(' · ');
    caption.textContent = txt;
  }
  // Al filtrar, se pasa a la vista de tabla (Día y Calendario
  // tienen su propia navegación por fecha).
  function showTable(){
    var tablaBtn = document.querySelector('#citasViewSwitch .view-switch-btn[data-view="tabla"]');
    if (tablaBtn && !tablaBtn.classList.contains('active')) tablaBtn.click();
  }

  if (seg) {
    seg.addEventListener('click', function(e){
      var b = e.target.closest('button[data-period]');
      if (!b) return;
      state.period = b.dataset.period;
      if (state.period === 'rango' && !state.desde && !state.hasta) {
        var t = new Date();
        state.desde = iso(new Date(t.getFullYear(), t.getMonth(), 1));
        state.hasta = iso(t);
      }
      save(); renderBar();
      if (state.period !== 'todas') showTable();
      emit();
    });
  }
  function onDate(){
    state.desde = desdeIn ? desdeIn.value : '';
    state.hasta = hastaIn ? hastaIn.value : '';
    save(); emit();
  }
  desdeIn && desdeIn.addEventListener('change', onDate);
  hastaIn && hastaIn.addEventListener('change', onDate);

  /* ---------- calendarios de Desde / Hasta (mismo picker y animación
     que el de "Crear cita": .cb-datepicker + .is-open) ---------- */
  var MESES_LARGOS = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  var dps = Array.prototype.slice.call(document.querySelectorAll('.cf-dp'));
  function closeDps(except){ dps.forEach(function(p){ if (p !== except) p.classList.remove('is-open'); }); }
  dps.forEach(function(picker){
    var input = document.getElementById(picker.dataset.input);
    var trigger = picker.querySelector('.cb-datepicker-trigger');
    var valueEl = picker.querySelector('.cb-datepicker-value');
    var monthEl = picker.querySelector('.cf-dp-month');
    var grid = picker.querySelector('.cb-datepicker-grid');
    var vy, vm;
    function label(){
      var v = input.value;
      if (!v) { valueEl.textContent = 'dd/mm/aaaa'; return; }
      var p = v.split('-');
      valueEl.textContent = p[2] + '/' + p[1] + '/' + p[0];
    }
    function render(){
      monthEl.textContent = MESES_LARGOS[vm].charAt(0).toUpperCase() + MESES_LARGOS[vm].slice(1) + ' de ' + vy;
      var first = new Date(vy, vm, 1).getDay();
      var dim = new Date(vy, vm + 1, 0).getDate();
      var dimPrev = new Date(vy, vm, 0).getDate();
      var cells = Math.ceil((first + dim) / 7) * 7;
      var todayIso = iso(new Date());
      var a = state.desde, b = state.hasta;
      if (a && b && a > b) { var x = a; a = b; b = x; }
      var html = '';
      for (var i = 0; i < cells; i++) {
        var d, y = vy, m = vm, out = false;
        if (i < first) { d = dimPrev - (first - 1 - i); m -= 1; out = true; }
        else if (i >= first + dim) { d = i - (first + dim) + 1; m += 1; out = true; }
        else d = i - first + 1;
        var ci = iso(new Date(y, m, d));
        var cls = 'cb-datepicker-day';
        if (out) cls += ' is-outside';
        if (ci === todayIso) cls += ' is-today';
        if (ci === input.value) cls += ' is-selected';
        else if (a && b && ci > a && ci < b) cls += ' is-inrange';
        html += '<button type="button" class="' + cls + '" data-iso="' + ci + '">' + d + '</button>';
      }
      grid.innerHTML = html;
    }
    function setValue(v){
      input.value = v;
      label();
      input.dispatchEvent(new Event('change'));
    }
    picker.addEventListener('click', function(e){ e.stopPropagation(); });
    trigger.addEventListener('click', function(){
      if (picker.classList.contains('is-open')) { picker.classList.remove('is-open'); return; }
      closeDps(picker);
      var base = input.value ? input.value.split('-').map(Number) : null;
      var t = new Date();
      vy = base ? base[0] : t.getFullYear();
      vm = base ? base[1] - 1 : t.getMonth();
      render();
      picker.classList.add('is-open');
    });
    picker.querySelectorAll('[data-nav]').forEach(function(btn){
      btn.addEventListener('click', function(){
        vm += Number(btn.dataset.nav);
        if (vm < 0) { vm = 11; vy -= 1; }
        if (vm > 11) { vm = 0; vy += 1; }
        render();
      });
    });
    picker.querySelector('[data-act="hoy"]').addEventListener('click', function(){
      setValue(iso(new Date()));
      picker.classList.remove('is-open');
    });
    grid.addEventListener('click', function(e){
      var day = e.target.closest('.cb-datepicker-day');
      if (!day) return;
      setValue(day.dataset.iso);
      picker.classList.remove('is-open');
    });
    picker._label = label;
  });
  document.addEventListener('click', function(){ closeDps(null); });
  document.addEventListener('keydown', function(e){ if (e.key === 'Escape') closeDps(null); });

  buildTipos();
  renderBar();

  /* ---------- etiquetas en Admin (no hay CitaTags) ---------- */
  document.addEventListener('citatags:change', emit);
  var tagsUrl = root && root.dataset.tagsUrl;
  if (tagsUrl && !window.CitaTags) {
    fetch(tagsUrl, { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(function(r){ return r.ok ? r.json() : { tags: {} }; })
      .then(function(d){
        var tags = (d && d.tags) || {};
        var rows = document.querySelectorAll('#citasTableBody tr[data-id]');
        Array.prototype.forEach.call(rows, function(row){
          var tag = TIPOS[tags[row.dataset.id]] ? tags[row.dataset.id] : '';
          row.dataset.tag = tag;
          CitaCols.tipo(row, tag ? '<span class="cita-tag-pill tag-' + tag + '" title="' + TIPOS[tag].title + '">' + TIPOS[tag].icon + '<span>' + TIPOS[tag].label + '</span></span>' : '');
        });
        emit();
      })
      .catch(function(){});
  }

  return {
    inRange: inRange,
    matches: matches,
    matchesTipo: matchesTipo,
    viewMatches: viewMatches,
    // Texto del filtro de tipo/estado que está puesto ('' si no hay).
    activeLabel: function(){
      var f = [];
      if (state.tipo && TIPOS[state.tipo]) f.push(TIPOS[state.tipo].label);
      if (state.status) f.push(STATUS_TXT[state.status] || state.status);
      return f.join(' · ');
    },
    renderTipos: renderTipos,
    onChange: function(fn){ listeners.push(fn); },
    TIPOS: TIPOS
  };
})();

(function(){
  var tbody = document.getElementById('citasTableBody');
  if (!tbody) return;

  var allRows = Array.prototype.slice.call(tbody.querySelectorAll('tr[data-id]'));
  var PAGE_SIZE = parseInt(localStorage.getItem('avanteAdminPageSize'), 10) || 8;
  var currentPage = 1;
  var searchTerm = '';

  /* ---------- filtro por periodo / tipo (CitasFiltro, arriba) ---------- */
  var CF = window.CitasFiltro || { inRange: function(){ return true; }, matches: function(){ return true; }, renderTipos: function(){}, onChange: function(){} };

  /* ---------- estadísticas (sobre las citas del periodo elegido) ---------- */
  function renderStats(){
    var periodRows = allRows.filter(CF.inRange);
    CF.renderTipos(periodRows);
    var statRows = periodRows.filter(CF.matchesTipo || CF.matches);
    var verificadas = statRows.filter(function(r){ return r.dataset.status === 'verificada'; }).length;
    var canceladas = statRows.filter(function(r){ return r.dataset.status === 'cancelada'; }).length;

    var totalEl = document.getElementById('citasStatTotal');
    var confEl = document.getElementById('citasStatVerificadas');
    var cancEl = document.getElementById('citasStatCanceladas');
    var asistio = statRows.filter(function(r){ return r.dataset.status === 'asistio'; }).length;
    var noAsistio = statRows.filter(function(r){ return r.dataset.status === 'no_asistio'; }).length;
    var asisEl = document.getElementById('citasStatAsistio');
    var noAsisEl = document.getElementById('citasStatNoAsistio');
    if (asisEl) asisEl.textContent = asistio;
    if (noAsisEl) noAsisEl.textContent = noAsistio;
    if (totalEl) totalEl.textContent = statRows.length;
    if (confEl) confEl.textContent = verificadas;
    if (cancEl) cancEl.textContent = canceladas;
  }

  /* ---------- filtro + paginación ---------- */
  function getFiltered(){
    var term = searchTerm.toLowerCase().trim();
    return allRows.filter(function(row){
      if (!CF.matches(row)) return false;
      return term === '' || row.textContent.toLowerCase().indexOf(term) !== -1;
    });
  }
  CF.onChange(function(){ currentPage = 1; renderStats(); renderView(); });

  function renderView(){
    var filtered = getFiltered();
    var total = filtered.length;
    var totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
    if (currentPage > totalPages) currentPage = totalPages;
    var start = (currentPage - 1) * PAGE_SIZE;
    var pageRows = filtered.slice(start, start + PAGE_SIZE);

    allRows.forEach(function(row){ row.style.display = 'none'; });
    pageRows.forEach(function(row){ row.style.display = ''; });

    var footCount = document.getElementById('citasFootCount');
    if (footCount) {
      footCount.textContent = total === 0
        ? 'Mostrando 0 de 0 citas'
        : 'Mostrando ' + (start + 1) + '–' + Math.min(start + PAGE_SIZE, total) + ' de ' + total + ' citas';
    }
    var pagCurrent = document.getElementById('citasPagCurrent');
    if (pagCurrent) pagCurrent.textContent = 'Página ' + currentPage + ' de ' + totalPages;
    var pagPrev = document.getElementById('citasPagPrev');
    var pagNext = document.getElementById('citasPagNext');
    if (pagPrev) pagPrev.disabled = currentPage <= 1;
    if (pagNext) pagNext.disabled = currentPage >= totalPages;

    var emptyEl = document.getElementById('citasEmpty');
    if (emptyEl && allRows.length > 0) {
      emptyEl.style.display = total === 0 ? 'block' : 'none';
      if (total === 0) emptyEl.textContent = 'No hay citas en este periodo o con esa búsqueda.';
    }
  }

  var pagPrevBtn = document.getElementById('citasPagPrev');
  var pagNextBtn = document.getElementById('citasPagNext');
  pagPrevBtn && pagPrevBtn.addEventListener('click', function(){
    if (currentPage > 1) { currentPage -= 1; renderView(); }
  });
  pagNextBtn && pagNextBtn.addEventListener('click', function(){
    currentPage += 1; renderView();
  });

  var searchInput = document.getElementById('citasSearch');
  searchInput && searchInput.addEventListener('input', function(){
    searchTerm = searchInput.value;
    currentPage = 1;
    renderView();
  });

  /* ---------- menú de acciones (3 puntos) ---------- */
  function closeAllMenus(exceptId){
    Array.prototype.slice.call(tbody.querySelectorAll('.row-menu')).forEach(function(menu){
      if (menu.dataset.menuId !== exceptId) {
        menu.classList.remove('is-open', 'is-up');
        var btn = menu.querySelector('.row-menu-btn');
        if (btn) btn.setAttribute('aria-expanded', 'false');
      }
    });
  }

  function updateStatus(id, status){
    fetch('/admin/citas/' + id + '/estado', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status: status })
    }).then(function(res){
      if (res.ok) window.location.reload();
    });
  }

  /* ---------- Modal: eliminar cita ---------- */
  var deleteOverlay = document.getElementById('deleteCitaModalOverlay');
  var deleteClose = document.getElementById('deleteCitaModalClose');
  var deleteCancel = document.getElementById('deleteCitaCancel');
  var deleteConfirmBtn = document.getElementById('deleteCitaConfirm');
  var deleteWhenEl = document.getElementById('deleteCitaWhen');
  var pendingDeleteId = null;

  function closeDeleteModal(){
    if (!deleteOverlay) return;
    deleteOverlay.classList.remove('open');
    document.body.style.overflow = '';
    pendingDeleteId = null;
  }
  if (deleteOverlay) {
    deleteClose && deleteClose.addEventListener('click', closeDeleteModal);
    deleteCancel && deleteCancel.addEventListener('click', closeDeleteModal);
    deleteOverlay.addEventListener('click', function(e){ if (e.target === deleteOverlay) closeDeleteModal(); });
    deleteConfirmBtn && deleteConfirmBtn.addEventListener('click', function(){
      if (!pendingDeleteId) return;
      deleteConfirmBtn.disabled = true;
      fetch('/admin/citas/' + pendingDeleteId, { method: 'DELETE' })
        .then(function(res){ if (res.ok) window.location.reload(); })
        .finally(function(){ deleteConfirmBtn.disabled = false; });
    });
  }

  function deleteCita(id){
    if (!deleteOverlay) return;
    var row = tbody.querySelector('tr[data-id="' + id + '"]');
    var when = row ? (row.querySelector('.cita-dia').textContent.trim() + ' · ' + row.dataset.time) : '';
    if (row && row.dataset.nombre) when = row.dataset.nombre.trim() + ' — ' + when;
    if (deleteWhenEl) deleteWhenEl.textContent = when;
    pendingDeleteId = id;
    deleteOverlay.classList.add('open');
    document.body.style.overflow = 'hidden';
  }

  tbody.addEventListener('click', function(e){
    var toggleBtn = e.target.closest('[data-action="toggle-menu"]');
    if (toggleBtn) {
      var menu = toggleBtn.closest('.row-menu');
      var willOpen = !menu.classList.contains('is-open');
      closeAllMenus(willOpen ? menu.dataset.menuId : null);
      menu.classList.remove('is-up');
      menu.classList.toggle('is-open', willOpen);
      toggleBtn.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      // Si el menú se sale por abajo de la tabla, se abre hacia arriba.
      if (willOpen) {
        var dd = menu.querySelector('.row-menu-dropdown');
        var wrap = menu.closest('.admin-table-wrap');
        if (dd && wrap) {
          var limit = Math.min(wrap.getBoundingClientRect().bottom, window.innerHeight);
          if (dd.getBoundingClientRect().bottom > limit - 4 && menu.getBoundingClientRect().top - dd.offsetHeight > wrap.getBoundingClientRect().top) menu.classList.add('is-up');
        }
      }
      return;
    }

    var btn = e.target.closest('[data-action]');
    if (!btn) return;
    var id = btn.dataset.id;
    if (btn.dataset.action === 'cancel') updateStatus(id, 'cancelada');
    if (btn.dataset.action === 'delete') deleteCita(id);
    closeAllMenus();
  });

  document.addEventListener('click', function(e){
    if (!e.target.closest('.row-menu')) closeAllMenus();
  });

  renderStats();
  renderView();

  /* =======================================================
     VISTA DE CALENDARIO (mes, tipo Google Calendar)
     Reutiliza las mismas filas del DOM (allRows) como fuente
     de datos — no pide nada nuevo al servidor.
     ======================================================= */
  var MESES = ['enero','febrero','marzo','abril','mayo','junio','julio','agosto','septiembre','octubre','noviembre','diciembre'];

  function eventsFromRows(){
    return allRows.filter(CF.viewMatches || function(){ return true; }).map(function(row){
      return {
        id: row.dataset.id,
        status: row.dataset.status,
        disp: CitaOrigen.ofRow(row),
        orig: CitaOrigen.originKey(row),
        date: row.dataset.date,   // "YYYY-MM-DD"
        time: row.dataset.time || '',
        nombre: row.dataset.nombre ? row.dataset.nombre.trim() : ''
      };
    }).filter(function(ev){ return !!ev.date; });
  }

  // Dos bolitas por cita: el estado (asistió, no asistió, cancelada,
  // pendiente) y quién la hizo (por la web o por recepción). Las que
  // todavía no pasan solo llevan la de quién la hizo.
  function calDots(ev){
    var st = ev.status && ev.status !== 'verificada' ? '<i class="cal-dot ' + ev.status + '" title="' + (CitaOrigen.LABELS[ev.status] || '') + '"></i>' : '';
    return '<span class="cal-dots">' + st + '<i class="cal-dot ' + ev.orig + '" title="' + (ev.orig === 'recepcion' ? 'Por recepción' : 'Por la web') + '"></i></span>';
  }

  var calGrid = document.getElementById('calGrid');
  var calMonthLabel = document.getElementById('calMonthLabel');
  if (calGrid) {
    var today = new Date();
    var viewYear = today.getFullYear();
    var viewMonth = today.getMonth(); // 0-11

    function pad(n){ return String(n).padStart(2, '0'); }
    function isoDate(y, m, d){ return y + '-' + pad(m + 1) + '-' + pad(d); }
    function todayISO(){ var t = new Date(); return isoDate(t.getFullYear(), t.getMonth(), t.getDate()); }

    var expandedDate = null;
    function citaAgEsc(s){ return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;'); }
      // Celular: número por día + lista del día marcado (cal-agenda.js)
      if (window.CalAgenda) CalAgenda.init({
        grid: calGrid,
        onEvent: function(id){ openEventModal(id); },
        onOpenDay: function(iso){ openDayView(iso); },
        
        badge: function(ev){ return '<span class="' + CitaOrigen.badgeClass(ev.disp) + '">' + citaAgEsc(CitaOrigen.label(ev.disp)) + '</span>'; }
      });

    function renderCalendar(){
      var events = eventsFromRows();
      var byDate = {};
      events.forEach(function(ev){
        (byDate[ev.date] = byDate[ev.date] || []).push(ev);
      });
      Object.keys(byDate).forEach(function(d){
        byDate[d].sort(function(a, b){ return (a.time || '').localeCompare(b.time || ''); });
      });

      calMonthLabel.textContent = MESES[viewMonth] + ' ' + viewYear;

      var firstOfMonth = new Date(viewYear, viewMonth, 1);
      // Lunes = 0 ... Domingo = 6
      var startOffset = (firstOfMonth.getDay() + 6) % 7;
      var daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
      var daysInPrevMonth = new Date(viewYear, viewMonth, 0).getDate();
      var totalCells = Math.ceil((startOffset + daysInMonth) / 7) * 7;
      var todayStr = todayISO();

      var html = '';
      for (var i = 0; i < totalCells; i++) {
        var dayNum, cellYear = viewYear, cellMonth = viewMonth, outside = false;
        if (i < startOffset) {
          dayNum = daysInPrevMonth - (startOffset - 1 - i);
          cellMonth = viewMonth - 1; outside = true;
        } else if (i >= startOffset + daysInMonth) {
          dayNum = i - (startOffset + daysInMonth) + 1;
          cellMonth = viewMonth + 1; outside = true;
        } else {
          dayNum = i - startOffset + 1;
        }
        if (cellMonth < 0) { cellMonth = 11; cellYear -= 1; }
        if (cellMonth > 11) { cellMonth = 0; cellYear += 1; }
        var cellISO = isoDate(cellYear, cellMonth, dayNum);
        var dayEvents = byDate[cellISO] || [];
        var isToday = cellISO === todayStr;

        var closedReason = citaClosedReason(cellISO);
        html += '<div class="cal-day' + (outside ? ' is-outside' : '') + (isToday ? ' is-today' : '') + (closedReason !== null ? ' is-closed is-closed-date' : '') + '" data-date="' + cellISO + '"' + (closedReason !== null ? ' title="' + citaEscHtml('Cerrado' + (closedReason ? ': ' + closedReason : '') + ' — no se dan citas') + '"' : '') + '>';
        html += '<span class="cal-day-num">' + dayNum + '</span>';
        if (closedReason !== null) html += '<span class="cal-day-closed">Cerrado' + (closedReason ? ' · ' + citaEscHtml(closedReason) : '') + '</span>';
        html += '<div class="cal-day-events">';
        var shown = (cellISO === expandedDate) ? dayEvents : dayEvents.slice(0, 3);
        shown.forEach(function(ev){
          html += '<button type="button" class="cal-event-chip" data-event-id="' + ev.id + '">' +
                  calDots(ev) + '<span class="chip-label">' + (ev.time || '') + '</span></button>';
        });
        if (dayEvents.length > 3 && cellISO !== expandedDate) {
          html += '<button type="button" class="cal-day-more" data-more-date="' + cellISO + '">+' + (dayEvents.length - 3) + ' más</button>';
        }
        html += '</div></div>';
      }
      calGrid.innerHTML = html;
      if (window.CalAgenda) CalAgenda.refresh(byDate, viewYear, viewMonth);
    }

    document.getElementById('calPrev').addEventListener('click', function(){
      viewMonth -= 1;
      if (viewMonth < 0) { viewMonth = 11; viewYear -= 1; }
      renderCalendar();
    });
    document.getElementById('calNext').addEventListener('click', function(){
      viewMonth += 1;
      if (viewMonth > 11) { viewMonth = 0; viewYear += 1; }
      renderCalendar();
    });
    document.getElementById('calTodayBtn').addEventListener('click', function(){
      var t = new Date();
      viewYear = t.getFullYear(); viewMonth = t.getMonth();
      renderCalendar();
    });

    /* ---------- ¿compró? (lo registra Recepción al marcar "asistió") ---------- */
    var segById = {};
    var SEG_MESES = { 3: '3 meses', 6: '6 meses', 12: '1 año' };
    fetch('/api/receptionist/citas/seguimiento', { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(function(r){ return r.ok ? r.json() : { items: {} }; })
      .then(function(d){
        segById = (d && d.items) || {};
        paintCompros();
        // Recontar los indicadores Compraron / No compraron.
        document.dispatchEvent(new CustomEvent('citatags:change'));
      })
      .catch(function(){});
    // Columna ¿Compró? (se repinta cuando llegan las etiquetas: los chequeos no cuentan).
    function paintCompros(){
      Array.prototype.forEach.call(tbody.querySelectorAll('tr[data-id]'), function(row){ CitaCols.compro(row, segById[row.dataset.id]); });
    }
    document.addEventListener('citatags:change', paintCompros);
    function segText(id, row){
      var seg = segById[String(id)];
      var meses = seg && seg.compro && seg.meses ? (SEG_MESES[seg.meses] || '1 año') : '';
      if (row.dataset.tag === 'chequeo') return { cls: 'is-chequeo', text: 'Chequeo' + (meses ? ' · revisión en ' + meses : '') };
      if (!seg) return { cls: 'is-missing', text: 'Asistió · Recepción no ha registrado si compró.' };
      return seg.compro ? { cls: '', text: 'Sí compró · revisión en ' + meses } : { cls: 'is-no', text: 'No compró' };
    }

    /* ---------- modal de detalle al hacer click en un evento ---------- */
    var eventModal = document.getElementById('calEventModalOverlay');
    var eventModalClose = document.getElementById('calEventModalClose');
    function openEventModal(id){
      var row = tbody.querySelector('tr[data-id="' + id + '"]');
      if (!row) return;
      var dia = row.querySelector('.cita-dia') ? row.querySelector('.cita-dia').textContent : '';
      var hora = row.dataset.time || '';
      var status = row.dataset.status;
      var nombre = row.dataset.nombre ? row.dataset.nombre.trim() : '';

      document.getElementById('calEventId').textContent = '#' + id;
      document.getElementById('calEventWhen').textContent = (nombre ? nombre + ' — ' : '') + dia + ' — ' + hora;
      var statusEl = document.getElementById('calEventStatus');
      var stKey = CitaOrigen.ofRow(row);
      statusEl.textContent = CitaOrigen.label(stKey);
      statusEl.className = CitaOrigen.badgeClass(stKey);
      statusEl.title = CitaOrigen.title(stKey);
      CitaOrigen.paintOrigin(statusEl, row);

      var reasonEl = document.getElementById('calEventReason');
      var reason = row.dataset.cancelReason ? row.dataset.cancelReason.trim() : '';
      if (reasonEl) {
        reasonEl.textContent = '';
        if (status === 'cancelada' && reason) {
          var reasonLabel = document.createElement('strong');
          reasonLabel.textContent = 'Motivo de cancelación: ';
          reasonEl.appendChild(reasonLabel);
          reasonEl.appendChild(document.createTextNode(reason));
          reasonEl.hidden = false;
        } else {
          reasonEl.hidden = true;
        }
      }

      var segBox = document.getElementById('calEventSeg');
      if (segBox) {
        segBox.hidden = status !== 'asistio';
        if (status === 'asistio') {
          var st = segText(id, row);
          segBox.className = 'cal-event-seg' + (st.cls ? ' ' + st.cls : '');
          document.getElementById('calEventSegText').textContent = st.text;
        }
      }

      document.getElementById('calEventCancel').onclick = function(){ updateStatus(id, 'cancelada'); };
      document.getElementById('calEventDelete').onclick = function(){ closeEventModal(); deleteCita(id); };

      eventModal.classList.add('open');
      document.body.style.overflow = 'hidden';
    }
    function closeEventModal(){
      eventModal.classList.remove('open');
      document.body.style.overflow = '';
    }
    eventModalClose && eventModalClose.addEventListener('click', closeEventModal);
    eventModal && eventModal.addEventListener('click', function(e){ if (e.target === eventModal) closeEventModal(); });

    /* =======================================================
       VISTA DE DÍA
       Solo las citas del día elegido (hoy por defecto), en orden
       de hora. Flechas para moverse día por día, "Hoy" para
       regresar, y respeta el buscador. Clic en una cita abre el
       mismo modal de detalle que el calendario. También se llega
       aquí dando clic en un día del calendario del mes.
       ======================================================= */
    var DIAS = ['domingo','lunes','martes','miércoles','jueves','viernes','sábado'];
    var STATUS_LABELS = CitaOrigen.LABELS;
    var dvView = document.getElementById('citasDayView');
    var dvLabel = document.getElementById('dayViewLabel');
    var dvToday = document.getElementById('dayViewTodayTag');
    var dvCount = document.getElementById('dayViewCount');
    var dvSummary = document.getElementById('dayViewSummary');
    var dvList = document.getElementById('dayViewList');
    var dvDate = todayISO();

    function shiftISO(iso, delta){
      var p = iso.split('-').map(Number);
      var d = new Date(p[0], p[1] - 1, p[2] + delta);
      return isoDate(d.getFullYear(), d.getMonth(), d.getDate());
    }
    function nowHHMM(){ var t = new Date(); return pad(t.getHours()) + ':' + pad(t.getMinutes()); }

    // Deslizamiento al cambiar de día: el contenido nuevo entra del
    // lado hacia el que se avanzó (derecha = siguiente, izquierda = anterior).
    function animateDaySwap(dir){
      if (!dir) return;
      var cls = dir > 0 ? 'day-swap-next' : 'day-swap-prev';
      [dvLabel, dvSummary, dvList].forEach(function(el){
        if (!el) return;
        el.classList.remove('day-swap-next', 'day-swap-prev');
        void el.offsetWidth; // reinicia la animación si se pica rápido
        el.classList.add(cls);
      });
    }

    // Con un indicador puesto (p. ej. "Sin registrar") y sin citas ese
    // día: se muestran los días que sí tienen (los más cercanos primero)
    // para brincar directo a ellos.
    function dayFiltroOtros(){
      var lbl = CF.activeLabel ? CF.activeLabel() : '';
      if (!lbl) return;
      var por = {};
      allRows.forEach(function(r){
        var dte = r.dataset.date || '';
        if (!dte || dte === dvDate || !(CF.matches ? CF.matches(r) : CF.viewMatches(r))) return;
        por[dte] = (por[dte] || 0) + 1;
      });
      var base = new Date(dvDate + 'T00:00:00');
      var dias = Object.keys(por).sort(function(a, b){
        var da = Math.abs(new Date(a + 'T00:00:00') - base), db = Math.abs(new Date(b + 'T00:00:00') - base);
        return da !== db ? da - db : (a < b ? 1 : -1);
      });
      var empty = dvList.querySelector('.day-view-empty');
      if (empty) empty.textContent = 'No hay citas "' + lbl + '" este día.';
      if (!dias.length) return;
      var total = dias.reduce(function(s, k){ return s + por[k]; }, 0);
      var box = document.createElement('div');
      box.className = 'day-fl';
      var MAX = 14, todayStr = todayISO();
      box.innerHTML = '<p class="day-fl-head">' + total + (total === 1 ? ' cita' : ' citas') + ' "' + lbl.replace(/[<>&"]/g, '') + '" en ' + dias.length + (dias.length === 1 ? ' día más' : ' días más') + ':</p>' +
        '<div class="day-fl-list">' + dias.slice(0, MAX).map(function(k, i){
          var dp = k.split('-').map(Number), dd = new Date(dp[0], dp[1] - 1, dp[2]);
          return '<button type="button" class="day-fl-day' + (k === todayStr ? ' is-today' : '') + '" data-go-date="' + k + '" style="--i:' + i + '">' +
            '<span>' + DIAS[dd.getDay()] + ' ' + dd.getDate() + ' de ' + MESES[dd.getMonth()] + (dd.getFullYear() !== new Date().getFullYear() ? ' ' + dd.getFullYear() : '') + (k === todayStr ? ' · hoy' : '') + '</span>' +
            '<b>' + por[k] + '</b></button>';
        }).join('') + '</div>' +
        (dias.length > MAX ? '<p class="day-fl-more">y ' + (dias.length - MAX) + ' días más · usa la vista Tabla para verlas todas</p>' : '');
      dvList.appendChild(box);
    }

    // dir: 1 = día siguiente, -1 = día anterior (para la animación).
    function renderDay(dir){
      if (!dvView) return;
      animateDaySwap(dir);
      var term = searchTerm.toLowerCase().trim();
      var rows = allRows.filter(function(r){ return r.dataset.date === dvDate && (!CF.viewMatches || CF.viewMatches(r)); })
        .filter(function(r){ return !term || r.textContent.toLowerCase().indexOf(term) !== -1; })
        .sort(function(a, b){ return (a.dataset.time || '').localeCompare(b.dataset.time || ''); });

      var p = dvDate.split('-').map(Number);
      var d = new Date(p[0], p[1] - 1, p[2]);
      var todayStr = todayISO();
      var label = DIAS[d.getDay()] + ' ' + d.getDate() + ' de ' + MESES[d.getMonth()];
      if (d.getFullYear() !== new Date().getFullYear()) label += ' de ' + d.getFullYear();
      dvLabel.textContent = label;
      dvToday.hidden = dvDate !== todayStr;
      dvCount.textContent = rows.length === 1 ? '1 cita' : rows.length + ' citas';

      // Resumen por estado
      dvSummary.innerHTML = '';
      var dvClosed = citaClosedReason(dvDate);
      if (dvClosed !== null) {
        var cchip = document.createElement('span');
        cchip.className = 'day-view-chip is-closed-chip';
        cchip.textContent = 'Óptica cerrada' + (dvClosed ? ' · ' + dvClosed : '');
        cchip.title = 'Día cerrado desde "Horario de citas": no se agendan citas';
        dvSummary.appendChild(cchip);
      }
      var counts = {};
      // Primero quién hizo la cita (todas las del día), luego el estado.
      var origCounts = {};
      rows.forEach(function(r){ var o = CitaOrigen.originKey(r); origCounts[o] = (origCounts[o] || 0) + 1; });
      ['verificada', 'recepcion'].forEach(function(o){
        if (!origCounts[o]) return;
        var chip = document.createElement('span');
        chip.className = 'day-view-chip';
        chip.title = CitaOrigen.title(o);
        var dot = document.createElement('i');
        dot.className = 'cal-dot ' + o;
        chip.appendChild(dot);
        chip.appendChild(document.createTextNode(origCounts[o] + ' ' + STATUS_LABELS[o].toLowerCase()));
        dvSummary.appendChild(chip);
      });
      rows.forEach(function(r){ var k = r.dataset.status; counts[k] = (counts[k] || 0) + 1; });
      Object.keys(STATUS_LABELS).forEach(function(st){
        if (st === 'verificada' || st === 'recepcion' || st === 'pendiente') return;
        if (!counts[st]) return;
        var chip = document.createElement('span');
        chip.className = 'day-view-chip';
        chip.title = CitaOrigen.title(st);
        var dot = document.createElement('i');
        dot.className = 'cal-dot ' + st;
        chip.appendChild(dot);
        chip.appendChild(document.createTextNode(counts[st] + ' ' + STATUS_LABELS[st].toLowerCase()));
        dvSummary.appendChild(chip);
      });

      dvList.innerHTML = '';
      if (!rows.length) {
        var empty = document.createElement('div');
        empty.className = 'day-view-empty';
        empty.textContent = term ? 'Ninguna cita de este día coincide con tu búsqueda.' : 'No hay citas para este día.';
        dvList.appendChild(empty);
        if (!term) dayFiltroOtros();
        return;
      }

      // Hoy: las que ya pasaron se ven tenues y se marca la siguiente.
      var isToday = dvDate === todayStr;
      var isPastDay = dvDate < todayStr;
      var now = nowHHMM();
      var nextMarked = false;

      rows.forEach(function(row){
        var st = row.dataset.status;
        var time = row.dataset.time || '';
        var past = isPastDay || (isToday && time < now);
        var item = document.createElement('button');
        item.type = 'button';
        item.className = 'day-item status-' + st + (past ? ' is-past' : '');
        item.dataset.eventId = row.dataset.id;

        var timeEl = document.createElement('span');
        timeEl.className = 'day-item-time';
        timeEl.textContent = time;

        var bar = document.createElement('span');
        bar.className = 'day-item-bar';

        var info = document.createElement('span');
        info.className = 'day-item-info';
        var name = document.createElement('strong');
        name.textContent = (row.dataset.nombre || '').trim() || 'Sin nombre';
        var sub = document.createElement('small');
        var bits = [];
        if (row.dataset.celular) bits.push(row.dataset.celular);
        if (row.dataset.correo) bits.push(row.dataset.correo);
        sub.textContent = bits.join(' · ');
        info.appendChild(name);
        if (bits.length) info.appendChild(sub);

        var right = document.createElement('span');
        right.className = 'day-item-right';
        if (isToday && !past && !nextMarked && st !== 'cancelada') {
          nextMarked = true;
          var next = document.createElement('span');
          next.className = 'day-item-next';
          next.textContent = 'Siguiente';
          right.appendChild(next);
        }
        right.insertAdjacentHTML('beforeend', CitaOrigen.originHTML(row));
        var badge = document.createElement('span');
        badge.className = CitaOrigen.badgeClass(CitaOrigen.ofRow(row));
        badge.textContent = CitaOrigen.label(CitaOrigen.ofRow(row));
        badge.title = CitaOrigen.title(CitaOrigen.ofRow(row));
        right.appendChild(badge);

        item.appendChild(timeEl);
        item.appendChild(bar);
        item.appendChild(info);
        item.appendChild(right);
        dvList.appendChild(item);
      });
    }

    function openDayView(iso){
      dvDate = iso;
      setCitasView('dia');
    }

    if (dvView) {
      document.getElementById('dayViewPrev').addEventListener('click', function(){ dvDate = shiftISO(dvDate, -1); renderDay(-1); });
      document.getElementById('dayViewNext').addEventListener('click', function(){ dvDate = shiftISO(dvDate, 1); renderDay(1); });
      document.getElementById('dayViewTodayBtn').addEventListener('click', function(){
        var t = todayISO();
        var dir = t > dvDate ? 1 : (t < dvDate ? -1 : 0);
        dvDate = t;
        renderDay(dir);
      });
      dvList.addEventListener('click', function(e){
        var go = e.target.closest('[data-go-date]');
        if (go){
          var dir = go.dataset.goDate > dvDate ? 1 : (go.dataset.goDate < dvDate ? -1 : 0);
          dvDate = go.dataset.goDate;
          renderDay(dir);
          return;
        }
        var item = e.target.closest('[data-event-id]');
        if (item) openEventModal(item.dataset.eventId);
      });
      if (searchInput) searchInput.addEventListener('input', function(){ if (!dvView.hidden) renderDay(); });
      // Si la página se queda abierta, refresca "Siguiente" cada minuto.
      setInterval(function(){ if (!dvView.hidden && dvDate === todayISO()) renderDay(); }, 60000);
    }

    // Días cerrados: al cargarlos (o al cambiar en el modal) se repintan
    // el calendario y la vista de Día.
    document.addEventListener('avante:closeddays', function(){
      renderCalendar();
      if (dvView && !dvView.hidden) renderDay();
    });
    fetch('/api/horarios', { headers: { Accept: 'application/json' } })
      .then(function(res){ return res.ok ? res.json() : null; })
      .then(function(data){ if (data && Array.isArray(data.closed)) citaSetClosedDays(data.closed); })
      .catch(function(){ /* sin días cerrados */ });

    calGrid.addEventListener('click', function(e){
      var chip = e.target.closest('[data-event-id]');
      if (chip) { openEventModal(chip.dataset.eventId); return; }
      var more = e.target.closest('[data-more-date]');
      if (more) {
        expandedDate = more.dataset.moreDate;
        renderCalendar();
        return;
      }
      // Clic en cualquier otra parte del día: abrir ese día en la vista de Día.
      var cell = e.target.closest('.cal-day[data-date]');
      if (cell) openDayView(cell.dataset.date);
    });

    renderCalendar();
  }

  /* ---------- switch Día / Calendario / Tabla (Día es la predeterminada) ---------- */
  var viewSwitch = document.getElementById('citasViewSwitch');
  var tableView = document.getElementById('citasTableView');
  var calendarView = document.getElementById('citasCalendarView');
  var dayViewEl = document.getElementById('citasDayView');

  function setCitasView(view){
    if (!viewSwitch) return;
    viewSwitch.querySelectorAll('.view-switch-btn').forEach(function(b){
      b.classList.toggle('active', b.dataset.view === view);
    });
    viewSwitch.classList.toggle('on-calendario', view === 'calendario');
    viewSwitch.classList.toggle('on-tabla', view === 'tabla');
    if (tableView) tableView.hidden = view !== 'tabla';
    if (dayViewEl) dayViewEl.hidden = view !== 'dia';
    if (calendarView) calendarView.hidden = view !== 'calendario';
    if (view === 'calendario' && calGrid) renderCalendar();
    if (view === 'dia' && calGrid) renderDay();
  }
  // Tipo de cita o indicador redondo: se repinta la vista abierta.
  CF.onChange(function(){
    if (!calGrid) return;
    if (calendarView && !calendarView.hidden) renderCalendar();
    if (dayViewEl && !dayViewEl.hidden) renderDay();
  });

  if (viewSwitch) {
    viewSwitch.addEventListener('click', function(e){
      var btn = e.target.closest('.view-switch-btn');
      if (btn) setCitasView(btn.dataset.view);
    });
    // Pinta la vista con la que arranca la página (la marcada "active" en el HTML).
    var initialBtn = viewSwitch.querySelector('.view-switch-btn.active');
    if (initialBtn && initialBtn.dataset.view === 'dia') setCitasView('dia');
  }
})();

/* ---------- modal: horario de citas (portado de configuracion.js) ---------- */
(function(){
  var openBtn = document.getElementById('horarioBtn');
  var overlay = document.getElementById('horarioModalOverlay');
  var closeBtn = document.getElementById('horarioModalClose');
  var form = document.getElementById('horariosForm');
  if (!openBtn || !overlay || !form) return;

  function openModal(){
    overlay.classList.add('open');
    document.body.style.overflow = 'hidden';
    loadSavedHours();
  }

  // El horario guardado se lee de /api/horarios (lo mismo que usa
  // Agendar) cada vez que se abre el modal: así siempre muestra lo que
  // está guardado de verdad, aunque la página no lo traiga en el HTML.
  function loadSavedHours(){
    fetch('/api/horarios', { headers: { Accept: 'application/json' } })
      .then(function(res){ return res.ok ? res.json() : null; })
      .then(function(data){
        if (!data) return;
        if (data.open && pickerSetters.agendaOpen) pickerSetters.agendaOpen(String(data.open).slice(0, 5));
        if (data.close && pickerSetters.agendaClose) pickerSetters.agendaClose(String(data.close).slice(0, 5));
        if (Array.isArray(data.days)) setDays(data.days);
      })
      .catch(function(){ /* se queda con lo que tenga el formulario */ });
  }
  function closeModal(){
    overlay.classList.remove('open');
    document.body.style.overflow = '';
  }
  openBtn.addEventListener('click', openModal);
  closeBtn && closeBtn.addEventListener('click', closeModal);
  overlay.addEventListener('click', function(e){ if (e.target === overlay) closeModal(); });

  /* ---------- días que se abre (0 = domingo … 6 = sábado) ---------- */
  var daysWrap = document.getElementById('agendaDays');
  function setDays(days){
    if (!daysWrap) return;
    var on = days.map(Number);
    daysWrap.querySelectorAll('.agenda-day').forEach(function(b){
      b.setAttribute('aria-pressed', on.indexOf(Number(b.dataset.day)) !== -1 ? 'true' : 'false');
    });
  }
  function getDays(){
    if (!daysWrap) return null;
    return Array.prototype.slice.call(daysWrap.querySelectorAll('.agenda-day[aria-pressed="true"]'))
      .map(function(b){ return Number(b.dataset.day); });
  }
  if (daysWrap) {
    daysWrap.addEventListener('click', function(e){
      var b = e.target.closest('.agenda-day');
      if (!b) return;
      b.setAttribute('aria-pressed', b.getAttribute('aria-pressed') === 'true' ? 'false' : 'true');
    });
  }

  /* ---------- días cerrados (día inhábil, inventario, un evento…) ---------- */
  var cdList = document.getElementById('cdList');
  var cdDate = document.getElementById('cdDate');
  var cdReason = document.getElementById('cdReason');
  var cdAdd = document.getElementById('cdAdd');
  var cdMsg = document.getElementById('cdMsg');
  var CD_DIAS = ['domingo', 'lunes', 'martes', 'miércoles', 'jueves', 'viernes', 'sábado'];
  var CD_MESES = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  function cdLabel(isoStr){
    var p = isoStr.split('-').map(Number);
    var d = new Date(p[0], p[1] - 1, p[2]);
    var txt = CD_DIAS[d.getDay()] + ' ' + d.getDate() + ' de ' + CD_MESES[d.getMonth()];
    if (d.getFullYear() !== new Date().getFullYear()) txt += ' de ' + d.getFullYear();
    return txt.charAt(0).toUpperCase() + txt.slice(1);
  }
  function cdShowMsg(text, kind){
    if (!cdMsg) return;
    cdMsg.textContent = text;
    cdMsg.className = 'closed-days-msg ' + (kind || '');
    cdMsg.hidden = !text;
  }
  function cdRender(items){
    if (!cdList) return;
    if (!items.length) {
      cdList.innerHTML = '<li class="closed-days-empty">No hay días cerrados próximos.</li>';
      return;
    }
    cdList.innerHTML = items.map(function(it){
      return '<li class="closed-day-item">' +
        '<span class="closed-day-ico" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18M10 14l4 4M14 14l-4 4"/></svg></span>' +
        '<span class="closed-day-text"><b>' + citaEscHtml(cdLabel(it.date)) + '</b>' +
        '<small>' + (it.reason ? citaEscHtml(it.reason) : 'Sin motivo') + '</small></span>' +
        '<button type="button" class="closed-day-del" data-del="' + it.date + '" title="Volver a abrir este día" aria-label="Volver a abrir ' + citaEscHtml(cdLabel(it.date)) + '">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18M6 6l12 12"/></svg></button>' +
        '</li>';
    }).join('');
  }
  function cdLoad(){
    return fetch('/admin/configuracion/dias-cerrados', { headers: { Accept: 'application/json' } })
      .then(function(res){ return res.ok ? res.json() : null; })
      .then(function(data){
        if (!data) return;
        var items = data.items || [];
        cdRender(items);
        citaSetClosedDays(items);
      })
      .catch(function(){ /* se queda como estaba */ });
  }
  if (cdAdd) {
    cdAdd.addEventListener('click', function(){
      var date = cdDate ? cdDate.value : '';
      if (!date) { cdShowMsg('Elige el día que va a estar cerrado.', 'error'); return; }
      var t = new Date();
      var todayStr = t.getFullYear() + '-' + String(t.getMonth() + 1).padStart(2, '0') + '-' + String(t.getDate()).padStart(2, '0');
      if (date < todayStr) { cdShowMsg('Esa fecha ya pasó.', 'error'); return; }
      cdAdd.disabled = true;
      fetch('/admin/configuracion/dias-cerrados', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ date: date, reason: cdReason ? cdReason.value.trim() : '' })
      })
        .then(function(res){
          return res.json().catch(function(){ return {}; }).then(function(d){
            if (!res.ok) throw new Error(d.error || 'No se pudo cerrar el día.');
            var n = Number(d.citas || 0);
            if (n > 0) cdShowMsg('Listo. Ojo: ese día ya hay ' + (n === 1 ? '1 cita agendada' : n + ' citas agendadas') + '; avísales o reagéndalas.', 'warn');
            else cdShowMsg('Listo: ' + cdLabel(date) + ' queda cerrado.', 'ok');
            if (cdReason) cdReason.value = '';
            if (cdDate) { cdDate.value = ''; var pk = document.getElementById('cdDatePicker'); if (pk && pk._label) pk._label(); }
            return cdLoad();
          });
        })
        .catch(function(err){ cdShowMsg(err.message || 'No se pudo cerrar el día.', 'error'); })
        .finally(function(){ cdAdd.disabled = false; });
    });
  }
  if (cdReason && cdAdd) {
    cdReason.addEventListener('keydown', function(e){ if (e.key === 'Enter') { e.preventDefault(); cdAdd.click(); } });
  }
  if (cdList) {
    cdList.addEventListener('click', function(e){
      var b = e.target.closest('[data-del]');
      if (!b) return;
      var date = b.dataset.del;
      if (!confirm('¿Volver a abrir el ' + cdLabel(date).toLowerCase() + '? Los clientes podrán agendar ese día.')) return;
      b.disabled = true;
      fetch('/admin/configuracion/dias-cerrados/' + encodeURIComponent(date), { method: 'DELETE' })
        .then(function(res){
          if (!res.ok) throw new Error('No se pudo abrir el día.');
          cdShowMsg(cdLabel(date) + ' vuelve a estar abierto.', 'ok');
          return cdLoad();
        })
        .catch(function(err){ b.disabled = false; cdShowMsg(err.message, 'error'); });
    });
  }
  /* ---------- Código por SMS: prender / apagar ----------
     GET/POST /admin/configuracion/sms. Se guarda al momento (aparte de
     "Guardar horario"). Apagado: agendar, Mis citas y crear cuenta ya
     no piden código, y la app Android del celular sigue conectada pero
     no recibe nada que mandar. */
  var smsToggle = document.getElementById('smsToggle');
  var smsState = document.getElementById('smsToggleState');
  var smsHint = document.getElementById('smsToggleHint');
  var smsMsg = document.getElementById('smsToggleMsg');
  function smsPaint(on){
    if (!smsToggle) return;
    smsToggle.checked = !!on;
    smsToggle.setAttribute('aria-checked', on ? 'true' : 'false');
    smsState.textContent = on ? 'Encendido' : 'Apagado';
    smsHint.textContent = on
      ? 'Al agendar o crear cuenta se pide el código de 4 dígitos que manda el celular por SMS.'
      : 'No se pide código: los clientes agendan y crean cuenta sin verificar el celular.';
  }
  function smsShowMsg(text, kind){
    if (!smsMsg) return;
    smsMsg.hidden = !text;
    smsMsg.textContent = text || '';
    smsMsg.className = 'closed-days-msg' + (kind ? ' ' + kind : '');
  }
  function smsLoad(){
    if (!smsToggle) return;
    fetch('/admin/configuracion/sms', { headers: { Accept: 'application/json' } })
      .then(function(res){ return res.ok ? res.json() : null; })
      .then(function(d){ if (d) smsPaint(d.enabled); })
      .catch(function(){});
  }
  if (smsToggle) {
    smsToggle.addEventListener('change', function(){
      var on = smsToggle.checked;
      if (!on && !confirm('¿Apagar el código por SMS? Los clientes podrán agendar y crear cuenta sin verificar su celular.')) { smsPaint(true); return; }
      smsToggle.disabled = true;
      smsShowMsg('', '');
      fetch('/admin/configuracion/sms', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: on })
      })
        .then(function(res){
          return res.json().catch(function(){ return {}; }).then(function(d){
            if (!res.ok) throw new Error(d.error || 'No se pudo guardar.');
            smsPaint(d.enabled);
            smsShowMsg(d.message || 'Guardado.', 'ok');
          });
        })
        .catch(function(err){ smsPaint(!on); smsShowMsg(err.message || 'No se pudo guardar.', 'error'); })
        .finally(function(){ smsToggle.disabled = false; });
    });
  }

  openBtn.addEventListener('click', function(){ cdShowMsg('', ''); cdLoad(); smsShowMsg('', ''); smsLoad(); });

  var statusEl = document.getElementById('horariosStatus');
  var submitBtn = document.getElementById('horariosSubmit');

  function formatTime12(t){
    var parts = t.split(':').map(Number);
    var h = parts[0], m = parts[1];
    var period = h >= 12 ? 'p.m.' : 'a.m.';
    var hh = h % 12; if (hh === 0) hh = 12;
    return hh + ':' + String(m).padStart(2, '0') + ' ' + period;
  }

  function buildOptions(){
    var opts = [];
    for (var mins = 0; mins < 24 * 60; mins += 30){
      var h = String(Math.floor(mins / 60)).padStart(2, '0');
      var mm = String(mins % 60).padStart(2, '0');
      opts.push(h + ':' + mm);
    }
    return opts;
  }
  var TIME_OPTIONS = buildOptions();

  var pickerSetters = {}; // id del input oculto -> setValue(t)

  function initPicker(pickerId, hiddenInputId){
    var picker = document.getElementById(pickerId);
    var hiddenInput = document.getElementById(hiddenInputId);
    if (!picker || !hiddenInput) return;

    var trigger = picker.querySelector('.time-picker-trigger');
    var valueEl = picker.querySelector('.time-picker-value');
    var menu = picker.querySelector('.time-picker-menu');

    menu.innerHTML = TIME_OPTIONS.map(function(t){
      return '<button type="button" class="time-picker-option' + (t === hiddenInput.value ? ' active' : '') + '" data-time="' + t + '">' + formatTime12(t) + '</button>';
    }).join('');

    function setValue(t){
      hiddenInput.value = t;
      valueEl.textContent = formatTime12(t);
      menu.querySelectorAll('.time-picker-option').forEach(function(opt){
        opt.classList.toggle('active', opt.dataset.time === t);
      });
      hiddenInput.dispatchEvent(new Event('change'));
    }
    if (hiddenInput.value) setValue(hiddenInput.value);
    pickerSetters[hiddenInputId] = setValue;

    function open(){
      closeAllPickers();
      picker.classList.add('is-open');
      var active = menu.querySelector('.time-picker-option.active');
      if (active) active.scrollIntoView({ block: 'center' });
    }
    function close(){ picker.classList.remove('is-open'); }

    trigger.addEventListener('click', function(e){
      e.stopPropagation();
      picker.classList.contains('is-open') ? close() : open();
    });

    menu.addEventListener('click', function(e){
      var btn = e.target.closest('.time-picker-option');
      if (!btn) return;
      setValue(btn.dataset.time);
      close();
    });
  }

  function closeAllPickers(){
    document.querySelectorAll('.time-picker.is-open').forEach(function(p){ p.classList.remove('is-open'); });
  }
  document.addEventListener('click', closeAllPickers);

  initPicker('agendaOpenPicker', 'agendaOpen');
  initPicker('agendaClosePicker', 'agendaClose');

  function showStatus(text, kind){
    statusEl.textContent = text;
    statusEl.className = 'settings-status show ' + kind;
    setTimeout(function(){ statusEl.classList.remove('show'); }, 3000);
  }

  form.addEventListener('submit', function(e){
    e.preventDefault();
    var openVal = document.getElementById('agendaOpen').value;
    var closeVal = document.getElementById('agendaClose').value;

    if (closeVal <= openVal){
      showStatus('La hora de cierre debe ser después de la de apertura.', 'error');
      return;
    }
    var days = getDays();
    if (days && !days.length){
      showStatus('Elige al menos un día en que se den citas.', 'error');
      return;
    }

    submitBtn.disabled = true;
    var payload = { open: openVal, close: closeVal };
    if (days) payload.days = days;
    fetch('/admin/configuracion/horarios', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    })
      .then(function(res){
        return res.json().catch(function(){ return {}; }).then(function(d){
          if (!res.ok) throw new Error(d.error || 'No se pudo guardar. Intenta de nuevo.');
          showStatus('Horario guardado.', 'ok');
        });
      })
      .catch(function(err){
        showStatus(err.message || 'No se pudo guardar. Intenta de nuevo.', 'error');
      })
      .finally(function(){
        submitBtn.disabled = false;
      });
  });
})();

/* ---------- pantalla completa: solo tabla/calendario ---------- */
(function(){
  var btn = document.getElementById('citasFocusBtn');
  if (!btn) return;

  var EXPAND_ICON = btn.innerHTML;
  var COLLAPSE_ICON = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3v3a2 2 0 0 1-2 2H4M21 8h-3a2 2 0 0 1-2-2V3M3 16h3a2 2 0 0 1 2 2v3M16 21v-3a2 2 0 0 1 2-2h3"/></svg>';

  function setFocusMode(on){
    document.body.classList.toggle('citas-focus-mode', on);
    btn.classList.toggle('active', on);
    btn.innerHTML = on ? COLLAPSE_ICON : EXPAND_ICON;
    btn.setAttribute('aria-label', on ? 'Salir de pantalla completa' : 'Pantalla completa');
    btn.setAttribute('title', on ? 'Salir de pantalla completa' : 'Pantalla completa');
    if (window.feather) feather.replace();
  }

  btn.addEventListener('click', function(){
    setFocusMode(!document.body.classList.contains('citas-focus-mode'));
  });

  document.addEventListener('keydown', function(e){
    if (e.key === 'Escape' && document.body.classList.contains('citas-focus-mode')) setFocusMode(false);
  });
})();

if (window.feather) feather.replace();