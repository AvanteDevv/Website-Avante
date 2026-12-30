/* =========================================================
   Admin · Dashboard
   Las estadísticas que normalmente se exportan de Recepción,
   Inventario y Punto de venta, en tres pestañas animadas.
     GET /api/admin/dashboard?desde=YYYY-MM-DD&hasta=YYYY-MM-DD
   Cada número se compara contra el periodo anterior del mismo
   largo (o el mes anterior completo si se ve un mes completo).
   ========================================================= */
(function () {
  'use strict';

  function $(id) { return document.getElementById(id); }
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  var MESES_L = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  // Las pestañas salen del HTML: el auxiliar administrativo solo tiene
  // "Administración" (nómina y aguinaldo).
  var TABS = Array.prototype.map.call(document.querySelectorAll('#dbTabs button[data-tab]'), function (b) { return b.getAttribute('data-tab'); });
  var IS_AUX = document.body.getAttribute('data-aux') === '1';
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  function pad(n) { return (n < 10 ? '0' : '') + n; }
  function iso(d) { return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()); }
  function parseISO(s) { var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s || ''); return m ? new Date(+m[1], +m[2] - 1, +m[3]) : null; }
  function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
  function cap(x) { return x ? x.charAt(0).toUpperCase() + x.slice(1) : x; }
  function corta(s) { var d = parseISO(s); return d ? d.getDate() + ' ' + MESES[d.getMonth()] + (d.getFullYear() !== new Date().getFullYear() ? ' ' + d.getFullYear() : '') : ''; }
  function rangoTxt(a, z) { return a === z ? corta(a) : corta(a) + ' – ' + corta(z); }

  var fmtMoney = new Intl.NumberFormat('es-MX', { style: 'currency', currency: 'MXN', minimumFractionDigits: 2, maximumFractionDigits: 2 });
  var fmtMoney0 = new Intl.NumberFormat('es-MX', { style: 'currency', currency: 'MXN', maximumFractionDigits: 0 });
  var fmtNum = new Intl.NumberFormat('es-MX', { maximumFractionDigits: 0 });
  function money(v) { return fmtMoney.format(+v || 0); }
  function moneyS(v) { return Math.abs(v) >= 100000 ? fmtMoney0.format(+v || 0) : money(v); }
  function num(v) { return fmtNum.format(+v || 0); }
  function pct(a, b) { return b ? Math.round(a * 100 / b) : null; }
  function plural(n, uno, varios) { return num(n) + ' ' + (n === 1 ? uno : varios); }

  /* ---------------- estado ---------------- */
  var state = { period: 'mes', tab: TABS[0], data: null, seq: 0, desde: '', hasta: '', adm: null, admAnio: new Date().getFullYear(), admSeq: 0, mkt: null, mktAt: 0, mktSeq: 0, xp: {} };
  try {
    var savedP = localStorage.getItem('dbPeriod');
    if (savedP && document.querySelector('#dbPeriod button[data-period="' + savedP + '"]') && savedP !== 'rango') state.period = savedP;
  } catch (e) {}
  var h = (location.hash || '').replace('#', '');
  if (TABS.indexOf(h) >= 0) state.tab = h;

  function rangeFor(p) {
    var t = new Date(); t.setHours(0, 0, 0, 0);
    var a = new Date(t), z = new Date(t);
    if (p === 'semana') { a.setDate(t.getDate() - ((t.getDay() + 6) % 7)); }
    else if (p === 'mes') { a = new Date(t.getFullYear(), t.getMonth(), 1); }
    else if (p === 'mes_ant') { a = new Date(t.getFullYear(), t.getMonth() - 1, 1); z = new Date(t.getFullYear(), t.getMonth(), 0); }
    else if (p === '30') { a.setDate(t.getDate() - 29); }
    else if (p === 'anio') { a = new Date(t.getFullYear(), 0, 1); }
    else if (p === 'rango') {
      var x = parseISO($('dbDesde').value) || t, y = parseISO($('dbHasta').value) || t;
      if (y < x) { var s = x; x = y; y = s; }
      return { desde: iso(x), hasta: iso(y) };
    }
    return { desde: iso(a), hasta: iso(z) };
  }

  /* ---------------- pastilla deslizante ---------------- */
  function glow(seg, glowSel) {
    var g = seg.querySelector(glowSel);
    var move = function (instant) {
      var on = seg.querySelector('button.is-on');
      if (!g || !on || !on.offsetWidth) return;
      if (instant || reduce) g.style.transition = 'none';
      g.style.opacity = '1';
      g.style.width = on.offsetWidth + 'px';
      g.style.height = on.offsetHeight + 'px';
      g.style.transform = 'translate(' + on.offsetLeft + 'px,' + on.offsetTop + 'px)';
      if (instant || reduce) { void g.offsetWidth; g.style.transition = ''; }
    };
    seg.classList.add('has-glow');
    window.addEventListener('resize', function () { move(true); });
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () { move(true); });
    return move;
  }
  function pop(b) { if (reduce) return; b.classList.remove('is-pop'); void b.offsetWidth; b.classList.add('is-pop'); }

  var periodSeg = $('dbPeriod'), tabsSeg = $('dbTabs');
  var movePeriod = glow(periodSeg, '.db-seg-glow');
  var moveTabs = glow(tabsSeg, '.db-tabs-glow');

  function syncPeriod() {
    periodSeg.querySelectorAll('button').forEach(function (b) { b.classList.toggle('is-on', b.getAttribute('data-period') === state.period); });
    var isR = state.period === 'rango';
    $('dbRange').hidden = !isR;
    movePeriod();
  }

  /* ---------------- tooltip ---------------- */
  var tip = $('dbTip');
  document.addEventListener('mousemove', function (e) {
    var t = e.target.closest && e.target.closest('[data-tip]');
    if (!t) { tip.classList.remove('is-on'); return; }
    tip.innerHTML = t.getAttribute('data-tip');
    tip.classList.add('is-on');
    var w = tip.offsetWidth, hh = tip.offsetHeight;
    var x = Math.min(window.innerWidth - w - 10, Math.max(10, e.clientX - w / 2));
    var y = e.clientY - hh - 14;
    if (y < 8) y = e.clientY + 18;
    tip.style.transform = 'translate(' + x + 'px,' + y + 'px)';
  });
  document.addEventListener('scroll', function () { tip.classList.remove('is-on'); }, true);

  /* =======================================================
     PIEZAS
     ======================================================= */
  function delta(now, prev, opts) {
    opts = opts || {};
    if (prev == null) return '';
    now = +now || 0; prev = +prev || 0;
    if (!now && !prev) return '<span class="db-delta is-flat" data-tip="Igual que el periodo anterior">=</span>';
    var tipTxt = 'Periodo anterior: <b>' + (opts.money ? money(prev) : num(prev)) + '</b>';
    if (!prev) return '<span class="db-delta is-up" data-tip="' + esc(tipTxt) + '">nuevo</span>';
    var p = Math.round((now - prev) * 100 / prev);
    var cls = p > 0 ? 'is-up' : p < 0 ? 'is-down' : 'is-flat';
    var arrow = p > 0 ? '▲' : p < 0 ? '▼' : '=';
    return '<span class="db-delta ' + cls + '" data-tip="' + esc(tipTxt) + '">' + arrow + ' ' + Math.abs(p) + '%</span>';
  }

  /* ---------- Exportar (CSV / Excel / PDF) ----------
     Mientras se dibuja una pestaña, cada helper (kpi, hbars, donut,
     columns, table) apunta aquí sus datos y card() los junta con su
     título. Así lo que se exporta es exactamente lo que se ve. */
  var XP = null;
  function xpTxt(h) { var d = document.createElement('div'); d.innerHTML = String(h == null ? '' : h); return (d.textContent || '').replace(/\s+/g, ' ').trim(); }
  function xpAdd(t) { if (XP) XP.pend.push(t); }
  function r2x(v) { return Math.round((+v || 0) * 100) / 100; }

  // valor: número (anima) — fmt: 'num' | 'money' | 'pct' | texto libre
  function kpi(o) {
    if (XP) XP.kpis.push([o.label, o.text != null ? String(o.text) : fmtVal(+o.value || 0, o.fmt), xpTxt(o.sub)]);
    var v = o.text != null ? esc(o.text)
      : '<span data-count="' + (+o.value || 0) + '" data-fmt="' + (o.fmt || 'num') + '">' + fmtVal(0, o.fmt) + '</span>';
    return '<div class="db-kpi' + (o.tone ? ' is-' + o.tone : '') + (o.big ? ' is-big' : '') + '">' +
      '<div class="db-kpi-top"><small>' + esc(o.label) + '</small>' + (o.delta || '') + '</div>' +
      '<strong>' + v + '</strong>' +
      (o.sub ? '<em>' + o.sub + '</em>' : '') +
    '</div>';
  }
  function fmtVal(v, f) {
    if (f === 'money') return moneyS(v);
    if (f === 'pct') return Math.round(v) + '%';
    return num(v);
  }

  // xpBtn: muestra en la tarjeta su propio botón de exportar.
  function card(title, note, body, cls, xpBtn) {
    var xi = -1;
    if (XP) { XP.cards.push({ title: title, note: xpTxt(note), tables: XP.pend }); XP.pend = []; xi = XP.cards.length - 1; }
    return '<div class="db-card' + (cls ? ' ' + cls : '') + '"' + (xi >= 0 ? ' data-xp="' + xi + '"' : '') + '>' +
      '<div class="db-card-head' + (xpBtn ? ' has-xp' : '') + '"><div><h3>' + esc(title) + '</h3>' + (note ? '<p>' + note + '</p>' : '') + '</div>' +
      (xpBtn ? xpMenu('Exportar esta tarjeta') : '') + '</div>' + body + '</div>';
  }
  function xpMenu(label) {
    return '<div class="db-xp">' +
      '<button type="button" class="db-xp-btn" data-xp-open aria-haspopup="true" aria-expanded="false" title="' + esc(label) + '">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12M7 10l5 5 5-5M5 21h14"/></svg><span>Exportar</span>' +
        '<svg class="db-xp-caret" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg></button>' +
      '<div class="db-xp-menu" role="menu">' +
        '<button type="button" role="menuitem" data-xp-fmt="xlsx"><b class="is-xlsx">XLS</b>Excel</button>' +
        '<button type="button" role="menuitem" data-xp-fmt="csv"><b class="is-csv">CSV</b>CSV</button>' +
        '<button type="button" role="menuitem" data-xp-fmt="pdf"><b class="is-pdf">PDF</b>PDF</button>' +
        '<button type="button" role="menuitem" data-xp-fmt="html"><b class="is-html">&lt;/&gt;</b>HTML</button>' +
      '</div></div>';
  }
  function empty(txt) { return '<div class="db-empty">' + esc(txt) + '</div>'; }

  // Barras horizontales. items: [{label, n, sub?, tip?}]
  function hbars(items, o) {
    o = o || {};
    items = (items || []).filter(function (x) { return o.keepZero || x.n > 0; });
    if (!items.length) return empty(o.empty || 'Sin datos en este periodo.');
    var max = Math.max.apply(null, items.map(function (x) { return x.n; })) || 1;
    var tot = o.total != null ? o.total : items.reduce(function (a, x) { return a + x.n; }, 0);
    xpAdd({ head: ['Concepto', o.money ? 'Importe ($)' : 'Cantidad'].concat(o.noPct ? [] : ['%']), rows: items.map(function (x) {
      return [x.label + (x.sub ? ' (' + x.sub + ')' : ''), r2x(x.n)].concat(o.noPct ? [] : [(tot ? Math.round(x.n * 100 / tot) : 0) + '%']);
    }) });
    return '<div class="db-hbars">' + items.map(function (x, i) {
      var w = Math.max(x.n > 0 ? 2 : 0, x.n * 100 / max);
      var p = tot ? Math.round(x.n * 100 / tot) : 0;
      return '<div class="db-hb" style="--i:' + i + (x.color ? ';--c:' + x.color : '') + '"' + (x.tip ? ' data-tip="' + esc(x.tip) + '"' : '') + '>' +
        '<span class="db-hb-l">' + esc(x.label) + (x.sub ? '<small>' + esc(x.sub) + '</small>' : '') + '</span>' +
        '<span class="db-hb-t"><i style="--w:' + w.toFixed(1) + '%"></i></span>' +
        '<span class="db-hb-v"><b>' + (o.money ? moneyS(x.n) : num(x.n)) + '</b>' + (o.noPct ? '' : '<small>' + p + '%</small>') + '</span>' +
      '</div>';
    }).join('') + '</div>';
  }

  // Dona. parts: [{label, n, color}]
  function donut(parts, center, o) {
    o = o || {};
    var tot = parts.reduce(function (a, x) { return a + (x.n > 0 ? x.n : 0); }, 0);
    if (!tot) return empty(o.empty || 'Sin datos en este periodo.');
    xpAdd({ head: ['Concepto', o.money ? 'Importe ($)' : 'Cantidad', '%'], rows: parts.map(function (x) {
      return [x.label, r2x(x.n), Math.round(Math.max(0, x.n) * 100 / tot) + '%'];
    }) });
    var R = 54, C = 2 * Math.PI * R, acc = 0, segs = '';
    parts.forEach(function (x, i) {
      if (!(x.n > 0)) return;
      var len = x.n / tot * C;
      var gap = parts.filter(function (p) { return p.n > 0; }).length > 1 ? Math.min(3, len * 0.3) : 0;
      segs += '<circle class="db-donut-seg" r="' + R + '" cx="70" cy="70" fill="none" stroke="' + x.color + '" stroke-width="16"' +
        ' stroke-dasharray="' + Math.max(0, len - gap).toFixed(2) + ' ' + C.toFixed(2) + '" stroke-dashoffset="' + (-acc).toFixed(2) + '"' +
        ' style="--len:' + Math.max(0, len - gap).toFixed(2) + ';--i:' + i + '" data-tip="' + esc(esc(x.label) + ': <b>' + (o.money ? money(x.n) : num(x.n)) + '</b> · ' + Math.round(x.n * 100 / tot) + '%') + '"/>';
      acc += len;
    });
    return '<div class="db-donut">' +
      '<svg viewBox="0 0 140 140" aria-hidden="true"><circle r="' + R + '" cx="70" cy="70" fill="none" class="db-donut-bg" stroke-width="16"/>' +
        '<g transform="rotate(-90 70 70)">' + segs + '</g></svg>' +
      '<div class="db-donut-c">' + center + '</div>' +
      '<ul class="db-legend">' + parts.map(function (x) {
        return '<li><i style="background:' + x.color + '"></i><span>' + esc(x.label) + '</span><b>' + (o.money ? moneyS(x.n) : num(x.n)) + '</b><small>' + (tot ? Math.round(Math.max(0, x.n) * 100 / tot) : 0) + '%</small></li>';
      }).join('') + '</ul>' +
    '</div>';
  }

  function niceStep(v) {
    if (v <= 1) return 1;
    var p = Math.pow(10, Math.floor(Math.log10(v))), n = v / p;
    return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * p;
  }

  // Columnas (apiladas o agrupadas). series: [{key, label, color}]
  function columns(rows, series, o) {
    o = o || {};
    var n = rows.length;
    if (!n) return empty('Sin datos en este periodo.');
    xpAdd({ head: ['Periodo'].concat(series.map(function (s) { return s.label + (o.money && !s.count ? ' ($)' : ''); })), rows: rows.map(function (r) {
      return [r.label].concat(series.map(function (s) { return r2x(r[s.key]); }));
    }) });
    var anyVal = rows.some(function (r) { return series.some(function (s) { return r[s.key] > 0; }); });
    var W = 760, H = 230, P = { l: 46, r: 10, t: 16, b: 30 };
    var tot = function (r) { return series.reduce(function (a, s) { return a + (r[s.key] || 0); }, 0); };
    var maxV = o.stacked ? Math.max.apply(null, rows.map(tot)) : Math.max.apply(null, rows.map(function (r) { return Math.max.apply(null, series.map(function (s) { return r[s.key] || 0; })); }));
    // Escala con pasos "redondos" (1, 2, 5 × 10^n) para que las marcas del eje
    // sean enteras: 0, 2, 4, 6, 8, 10… o $0, $2k, $4k…
    var step = niceStep(Math.max(maxV, 1) / 4), divs = Math.max(1, Math.ceil(maxV / step));
    var max = step * divs, k = (H - P.t - P.b) / max, y0 = H - P.b;
    var slot = (W - P.l - P.r) / n;
    var bw = Math.max(3, Math.min(34, slot * (o.stacked ? 0.62 : 0.78)));
    var out = '';
    for (var g = 0; g <= divs; g++) {
      var v = step * g, y = y0 - v * k;
      out += '<line x1="' + P.l + '" x2="' + (W - P.r) + '" y1="' + y.toFixed(1) + '" y2="' + y.toFixed(1) + '" class="db-grid"/>' +
        '<text x="' + (P.l - 8) + '" y="' + (y + 3.5).toFixed(1) + '" text-anchor="end" class="db-axis">' + (o.money ? (v >= 1000 ? '$' + (Math.round(v / 100) / 10).toLocaleString('es-MX') + 'k' : '$' + num(v)) : num(v)) + '</text>';
    }
    var every = o.allLabels ? 1 : Math.ceil(n / (W < 500 ? 7 : 14));
    rows.forEach(function (r, i) {
      var cx = P.l + slot * i + slot / 2;
      var tipTxt = '<b>' + esc(r.label) + '</b>' + series.map(function (s) {
        return '<span class="db-tip-row"><i style="background:' + s.color + '"></i>' + esc(s.label) + ': <b>' + (o.money && !s.count ? money(r[s.key] || 0) : num(r[s.key] || 0)) + '</b></span>';
      }).join('') + (o.extraTip ? o.extraTip(r) : '');
      out += '<g class="db-col" style="--i:' + i + '">';
      if (o.stacked) {
        var acc = 0;
        series.forEach(function (s) {
          var val = r[s.key] || 0;
          if (val <= 0) return;
          var hgt = val * k, y = y0 - (acc + val) * k;
          out += '<rect x="' + (cx - bw / 2).toFixed(1) + '" y="' + y.toFixed(1) + '" width="' + bw.toFixed(1) + '" height="' + Math.max(0, hgt - 1).toFixed(1) + '" rx="' + Math.min(4, bw / 3).toFixed(1) + '" fill="' + s.color + '"/>';
          acc += val;
        });
      } else {
        var gw = bw / series.length;
        series.forEach(function (s, j) {
          var val = r[s.key] || 0;
          if (val <= 0) return;
          var hgt = val * k;
          out += '<rect x="' + (cx - bw / 2 + gw * j + 0.5).toFixed(1) + '" y="' + (y0 - hgt).toFixed(1) + '" width="' + Math.max(1, gw - 1).toFixed(1) + '" height="' + hgt.toFixed(1) + '" rx="' + Math.min(4, gw / 3).toFixed(1) + '" fill="' + s.color + '"/>';
        });
      }
      out += '</g>';
      out += '<rect class="db-hit" x="' + (P.l + slot * i).toFixed(1) + '" y="' + P.t + '" width="' + slot.toFixed(1) + '" height="' + (y0 - P.t) + '" data-tip="' + esc(tipTxt) + '"/>';
      if (i % every === 0 || i === n - 1 && (n <= 14 || o.allLabels)) out += '<text x="' + cx.toFixed(1) + '" y="' + (H - 10) + '" text-anchor="middle" class="db-axis">' + esc(r.label) + '</text>';
    });
    var legend = series.length > 1 || o.legend ? '<div class="db-chart-legend">' + series.map(function (s) {
      return '<span><i style="background:' + s.color + '"></i>' + esc(s.label) + '</span>';
    }).join('') + '</div>' : '';
    return legend + '<div class="db-chart' + (anyVal ? '' : ' is-zero') + '"><svg viewBox="0 0 ' + W + ' ' + H + '" preserveAspectRatio="none" aria-hidden="true">' + out + '</svg>' +
      (anyVal ? '' : '<span class="db-chart-empty">Sin movimiento en este periodo</span>') + '</div>';
  }

  function table(head, rows, o) {
    o = o || {};
    if (!rows.length) return empty(o.empty || 'Sin datos en este periodo.');
    xpAdd({ head: head.map(function (h) { return h.t; }), rows: rows.map(function (r) { return r.map(xpTxt); }) });
    return '<div class="db-table-wrap"><table class="db-table"><thead><tr>' + head.map(function (h) {
      return '<th' + (h.num ? ' class="num"' : '') + '>' + esc(h.t) + '</th>';
    }).join('') + '</tr></thead><tbody>' + rows.map(function (r, i) {
      return '<tr style="--i:' + i + '">' + r.map(function (c, j) { return '<td' + (head[j].num ? ' class="num"' : '') + '>' + c + '</td>'; }).join('') + '</tr>';
    }).join('') + '</tbody></table></div>';
  }

  var UNIDAD = { hora: 'hora', dia: 'día', mes: 'mes' };
  var C = {
    blue: '#041cff', blue2: '#8992ff', green: '#1f9d55', red: '#e2554a', amber: '#f0a500', grey: '#a5abc4',
    violet: '#7c3aed', pink: '#e0245e', teal: '#0e9f9a', brown: '#895129'
  };

  /* =======================================================
     RECEPCIÓN
     ======================================================= */
  // ¿Compraron? por categoría: barra apilada sí / no / sin registrar por
  // cada etiqueta, por quién hizo la cita y por cómo nos conocieron.
  function convGrupo(titulo, items) {
    items = (items || []).filter(function (x) { return x.si + x.no + x.sin_reg > 0; });
    var body = items.length ? items.map(function (x, i) {
      var tot = x.si + x.no + x.sin_reg, regs = x.si + x.no, p = regs ? Math.round(x.si * 100 / regs) : null;
      var seg = function (n, c) { return n ? '<i style="--w:' + (n * 100 / tot).toFixed(1) + '%;--c:' + c + '"></i>' : ''; };
      var tip = esc(x.label) + ': <b>' + x.si + '</b> sí compraron · <b>' + x.no + '</b> no' + (x.sin_reg ? ' · ' + x.sin_reg + ' sin registrar' : '') + ' (de ' + plural(tot, 'que asistió', 'que asistieron') + ')';
      return '<div class="db-cv" style="--i:' + i + '" data-tip="' + esc(tip) + '">' +
        '<div class="db-cv-top"><span>' + esc(x.label) + '</span><b>' + (p == null ? '—' : p + '%') + '</b></div>' +
        '<div class="db-cv-bar">' + seg(x.si, C.green) + seg(x.no, C.red) + seg(x.sin_reg, C.grey) + '</div>' +
        '<small><b class="is-si">' + x.si + ' sí</b> · <b class="is-no">' + x.no + ' no</b>' + (x.sin_reg ? ' · <button type="button" class="db-sr-link" data-sr-g="' + esc(x.grupo) + '" data-sr-k="' + esc(x.k) + '" data-sr-l="' + esc(x.label) + '" title="Ver cuáles">' + x.sin_reg + ' sin registrar</button>' : '') + '</small>' +
      '</div>';
    }).join('') : '<p class="db-cv-empty">Sin asistencias en este periodo.</p>';
    return '<div class="db-cv-col"><h4>' + esc(titulo) + '</h4>' + body + '</div>';
  }
  function convCard(r) {
    var cv = r.conversion || [];
    var de = function (g) { return cv.filter(function (x) { return x.grupo === g; }); };
    if (!cv.some(function (x) { return x.si + x.no + x.sin_reg > 0; })) return card('¿Compraron? por categoría', 'De los que asistieron, cuántos compraron y cuántos no, según cómo llegaron.', empty('Nadie asistió en este periodo.'), 'is-wide');
    var GR = { tag: 'Etiqueta de la cita', origen: 'Quién hizo la cita', como: 'Cómo nos conocieron' };
    xpAdd({ head: ['Grupo', 'Categoría', 'Sí compraron', 'No compraron', 'Sin registrar', 'Asistieron', '% sí compró'], rows: cv.filter(function (x) { return x.si + x.no + x.sin_reg > 0; }).map(function (x) {
      return [GR[x.grupo] || x.grupo, x.label, x.si, x.no, x.sin_reg, x.si + x.no + x.sin_reg, (x.si + x.no) ? Math.round(x.si * 100 / (x.si + x.no)) + '%' : '—'];
    }) });
    return card('¿Compraron? por categoría', 'De los que asistieron (sin chequeos), cuántos compraron y cuántos no. El % es de los que sí compraron, sobre los que ya tienen registrado si compraron.',
      '<ul class="db-cv-legend"><li><i style="background:' + C.green + '"></i>Sí compraron</li><li><i style="background:' + C.red + '"></i>No compraron</li><li><i style="background:' + C.grey + '"></i>Sin registrar</li></ul>' +
      '<div class="db-cv-grid">' + convGrupo('Etiqueta de la cita', de('tag')) + convGrupo('Quién hizo la cita', de('origen')) + convGrupo('Cómo nos conocieron', de('como')) + '</div>' +
      sinRegBox(r), 'is-wide', true);
  }

  // Lista de las citas "sin registrar" (asistieron y no se anotó si compraron).
  // Tocar "N sin registrar" de una categoría filtra la lista a esa categoría.
  var GR_CAMPO = { tag: 'tag', origen: 'origen', como: 'como' };
  function sinRegLista(r) {
    var seen = {};
    return (r.sin_reg_lista || []).filter(function (x) { if (seen[x.id]) return false; seen[x.id] = 1; return true; });
  }
  function sinRegRows(list) {
    if (!list.length) return '<tr><td colspan="5" class="db-sr-none">No hay citas sin registrar.</td></tr>';
    return list.map(function (x, i) {
      return '<tr style="--i:' + Math.min(i, 20) + '">' +
        '<td><b>' + esc(corta(x.fecha)) + '</b><small>' + esc(hora12(x.hora)) + '</small></td>' +
        '<td><b>' + esc(x.nombre || 'Sin nombre') + '</b>' + (x.celular ? '<small>' + esc(x.celular) + '</small>' : '') + '</td>' +
        '<td>' + esc(x.tag_label) + '</td>' +
        '<td>' + (x.origen === 'recepcion' ? 'Por recepción' : 'Por la web') + '</td>' +
        '<td>' + esc(x.como_label) + '</td>' +
      '</tr>';
    }).join('');
  }
  function hora12(h) {
    var m = /^(\d{1,2}):(\d{2})/.exec(h || ''); if (!m) return h || '';
    var hh = +m[1], ap = hh >= 12 ? 'pm' : 'am'; hh = hh % 12 || 12;
    return hh + ':' + m[2] + ' ' + ap;
  }
  function sinRegBox(r) {
    var list = sinRegLista(r);
    if (!list.length) return '';
    xpAdd({ head: ['Fecha', 'Hora', 'Paciente', 'Celular', 'Etiqueta', 'Quién hizo la cita', 'Cómo nos conoció'], rows: list.map(function (x) {
      return [x.fecha, hora12(x.hora), x.nombre, x.celular, x.tag_label, x.origen === 'recepcion' ? 'Por recepción' : 'Por la web', x.como_label];
    }) });
    return '<div class="db-sr" id="dbSinReg">' +
      '<div class="db-sr-head"><div><h4>Sin registrar <span id="dbSrCount">' + plural(list.length, 'cita', 'citas') + '</span></h4>' +
        '<p>Asistieron pero no se anotó si compraron. Toca "sin registrar" en una categoría para ver solo esas.</p></div>' +
        '<div class="db-sr-actions"><span class="db-sr-chip" id="dbSrChip" hidden></span>' +
        '<a class="db-sr-go" href="/admin/citas">Ir a Citas →</a></div></div>' +
      '<div class="db-table-wrap db-sr-wrap"><table class="db-table db-sr-table"><thead><tr><th>Fecha</th><th>Paciente</th><th>Etiqueta</th><th>Quién hizo la cita</th><th>Cómo nos conoció</th></tr></thead>' +
      '<tbody id="dbSrBody">' + sinRegRows(list) + '</tbody></table></div></div>';
  }
  function sinRegFiltrar(g, k, label) {
    var r = state.data && state.data.recepcion; if (!r) return;
    var list = sinRegLista(r), campo = GR_CAMPO[g];
    if (campo) list = list.filter(function (x) { return (x[campo] || '') === k; });
    $('dbSrBody').innerHTML = sinRegRows(list);
    $('dbSrCount').textContent = plural(list.length, 'cita', 'citas');
    var chip = $('dbSrChip');
    chip.hidden = !campo;
    chip.innerHTML = campo ? esc(label) + ' <button type="button" class="db-sr-clear" aria-label="Quitar filtro" title="Ver todas">×</button>' : '';
    document.querySelectorAll('.db-sr-link').forEach(function (b) {
      b.classList.toggle('is-on', !!campo && b.getAttribute('data-sr-g') === g && b.getAttribute('data-sr-k') === k);
    });
  }
  document.addEventListener('click', function (e) {
    var b = e.target.closest && e.target.closest('.db-sr-link');
    if (b) {
      if (b.classList.contains('is-on')) { sinRegFiltrar(''); return; }
      sinRegFiltrar(b.getAttribute('data-sr-g'), b.getAttribute('data-sr-k'), b.getAttribute('data-sr-l'));
      var box = $('dbSinReg'); if (box) box.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
      return;
    }
    if (e.target.closest && e.target.closest('.db-sr-clear')) sinRegFiltrar('');
  });
  function paneRecepcion(d) {
    var r = d.recepcion, u = UNIDAD[d.modo];
    var marcadas = r.asistio + r.no_asistio;
    var regs = r.compro + r.no_compro;
    var html = '<div class="db-kpis">' +
      kpi({ label: 'Citas', value: r.citas, delta: delta(r.citas, r.citas_prev), sub: r.web + ' por la web · ' + r.recepcion + ' por recepción', big: true }) +
      kpi({ label: 'Asistieron', value: r.asistio, delta: delta(r.asistio, r.asistio_prev), tone: 'blue', big: true }) +
      kpi({ label: 'Tasa de asistencia', value: pct(r.asistio, marcadas) || 0, fmt: 'pct', text: marcadas ? null : '—', sub: marcadas ? 'de ' + plural(marcadas, 'cita marcada', 'citas marcadas') : 'aún no se marca ninguna' }) +
      kpi({ label: 'Compraron', value: r.compro, tone: 'green', sub: r.asistio ? 'de ' + plural(r.asistio, 'que asistió', 'que asistieron') : '' }) +
      kpi({ label: 'Conversión', value: pct(r.compro, regs) || 0, fmt: 'pct', text: regs ? null : '—', sub: r.sin_registrar ? r.sin_registrar + ' sin registrar' : (regs ? 'de lo registrado' : '') }) +
      kpi({ label: 'No asistieron', value: r.no_asistio, tone: 'grey' }) +
      kpi({ label: 'Canceladas', value: r.cancelada, tone: 'red' }) +
      kpi({ label: 'Por atender', value: r.por_atender, tone: 'amber' }) +
    '</div>';

    var serie = (r.serie || []).map(function (x) { return { label: x.label, asis: x.b, no: x.c, canc: x.d, pend: Math.max(0, x.a - x.b - x.c - x.d) }; });
    html += card('Citas por ' + u, 'Cómo quedó cada cita agendada en el periodo.',
      columns(serie, [{ key: 'asis', label: 'Asistieron', color: C.blue }, { key: 'no', label: 'No asistieron', color: C.grey },
        { key: 'canc', label: 'Canceladas', color: C.red }, { key: 'pend', label: 'Por atender', color: C.amber }], { stacked: true }), 'is-wide');

    var tagColor = { sitio_web: C.violet, sin_cita: C.amber, chequeo: C.pink, telefono: '#2563eb', whatsapp: C.green, '': C.grey };
    html += '<div class="db-grid-2">' +
      card('Cómo llegaron', 'La etiqueta de cada cita.', hbars((r.por_tag || []).map(function (x) { return { label: x.label, n: x.n, color: tagColor[x.k] }; }))) +
      card('¿Compraron?', 'De los que asistieron. Los chequeos no cuentan como venta.',
        donut([{ label: 'Sí compraron', n: r.compro, color: C.green }, { label: 'No compraron', n: r.no_compro, color: C.red },
          { label: 'Sin registrar', n: r.sin_registrar, color: C.grey }, { label: 'Chequeos', n: r.chequeos, color: C.pink }],
          '<b>' + num(r.asistio) + '</b><small>asistieron</small>', { empty: 'Nadie asistió en este periodo.' })) +
      card('¿Cómo nos conocieron?', 'Del cuestionario inicial' + (r.como_total ? ' (' + r.como_total + ' de ' + r.citas + ' lo contestaron)' : '') + '.',
        hbars((r.como || []).map(function (x) { return { label: x.label, n: x.n }; }), { empty: 'Nadie contestó el cuestionario en este periodo.' })) +
      card('¿Quién hizo la cita?', 'Por la web = el cliente solo. Por recepción = desde el panel.',
        donut([{ label: 'Por la web', n: r.web, color: C.blue }, { label: 'Por recepción', n: r.recepcion, color: C.brown }],
          '<b>' + num(r.citas) + '</b><small>citas</small>')) +
      card('Horas más pedidas', 'Citas no canceladas por hora.',
        hbars((r.horas || []).map(function (x) { return { label: x.label, n: x.n }; }), { noPct: false })) +
      card('Días que más compran', 'Compras registradas por día de la semana.',
        hbars((r.dias || []).map(function (x) {
          return { label: x.label, n: x.n, sub: plural(x.m, 'asistió', 'asistieron'), color: C.green, tip: x.label + ': <b>' + x.n + '</b> de ' + x.m + ' compraron' };
        }), { empty: 'Nadie asistió en este periodo.' })) +
    '</div>';

    html += convCard(r);

    var cp = r.clarito_nuevos || [];
    html += '<div class="db-grid-2">' +
      card('Clarito+', 'Registros nuevos del periodo (y el total de cada hoja).',
        '<div class="db-minis">' + cp.map(function (x) {
          return '<div class="db-mini"><small>' + esc(x.label) + '</small><b><span data-count="' + x.n + '" data-fmt="num">0</span></b><em>' + num(x.m) + ' en total</em></div>';
        }).join('') + '</div>') +
      card('Corte de caja', 'Movimientos de caja (sin cancelados) y cortes hechos.',
        '<div class="db-minis">' +
          '<div class="db-mini is-green"><small>Entradas</small><b><span data-count="' + r.caja_entradas + '" data-fmt="money">$0</span></b></div>' +
          '<div class="db-mini is-red"><small>Salidas</small><b><span data-count="' + r.caja_salidas + '" data-fmt="money">$0</span></b></div>' +
          '<div class="db-mini"><small>Cortes</small><b><span data-count="' + r.cortes + '" data-fmt="num">0</span></b><em>' +
            (r.cortes ? 'diferencia ' + (r.cortes_dif > 0 ? '+' : '') + money(r.cortes_dif) : 'sin cortes') + '</em></div>' +
        '</div>' +
        hbars((r.caja_conceptos || []).map(function (x) {
          return { label: x.label, n: x.n, sub: plural(x.m, 'movimiento', 'movimientos'), color: x.extra === 'entrada' ? C.green : C.red };
        }), { money: true, empty: 'Sin movimientos de caja en este periodo.' })) +
    '</div>';
    return html;
  }

  /* =======================================================
     OPTOMETRÍA
     ======================================================= */
  function paneOptometria(d) {
    var o = d.optometria, u = UNIDAD[d.modo];
    var vinieron = o.nuevos + o.recurrentes;
    var html = '<div class="db-kpis">' +
      kpi({ label: 'Exámenes de la vista', value: o.examenes, delta: delta(o.examenes, o.examenes_prev), big: true,
        sub: o.examenes ? plural(o.con_cita, 'con cita', 'con cita') + ' · ' + (o.examenes - o.con_cita) + ' sin cita' : '' }) +
      kpi({ label: 'Órdenes de laboratorio', value: o.ordenes_lab, delta: delta(o.ordenes_lab, o.ordenes_prev), tone: 'blue', big: true }) +
      kpi({ label: 'Garantías', value: o.garantias, tone: o.garantias ? 'amber' : '', sub: o.garantias ? '' : 'sin garantías' }) +
      kpi({ label: 'Pacientes nuevos', value: o.nuevos, tone: 'green', sub: 'su primer examen' }) +
      kpi({ label: 'Recurrentes', value: o.recurrentes, sub: 'ya tenían examen' }) +
      kpi({ label: 'Ventas por hacer orden', value: o.pendientes, tone: o.pendientes ? 'amber' : '', sub: 'hoy, esperan su orden' }) +
      kpi({ label: 'No llevaron orden', value: o.sin_orden, tone: 'grey', sub: 'ventas que pasaron sin hoja' }) +
      kpi({ label: 'Revisión vencida', value: o.vencidas, tone: o.vencidas ? 'red' : '', sub: 'hoy · ya les tocaba volver' }) +
      kpi({ label: 'Revisión por vencer', value: o.por_vencer, tone: o.por_vencer ? 'amber' : '', sub: 'en los próximos 30 días' }) +
      kpi({ label: 'Pacientes', value: o.pacientes, sub: 'con al menos un examen (total)' }) +
    '</div>';

    var serie = (o.serie || []).map(function (x) { return { label: x.label, ex: x.a, ord: x.b, gar: x.c }; });
    html += card('Exámenes y órdenes por ' + u, 'Exámenes de la vista, órdenes de laboratorio y garantías del periodo.',
      columns(serie, [{ key: 'ex', label: 'Exámenes', color: C.blue }, { key: 'ord', label: 'Órdenes de laboratorio', color: C.teal },
        { key: 'gar', label: 'Garantías', color: C.amber }]), 'is-wide');

    html += '<div class="db-grid-2">' +
      card('Por optometrista', 'Exámenes y órdenes de laboratorio que hizo cada quien.',
        table([{ t: 'Optometrista' }, { t: 'Exámenes', num: true }, { t: 'Órdenes', num: true }], (o.optometristas || []).map(function (x) {
          return ['<b>' + esc(x.label) + '</b>', num(x.n), num(x.m || 0)];
        }), { empty: 'Nadie hizo exámenes ni órdenes en este periodo.' })) +
      card('Pacientes del periodo', 'Los que se hicieron examen: primera vez o ya venían.',
        donut([{ label: 'Nuevos', n: o.nuevos, color: C.green }, { label: 'Recurrentes', n: o.recurrentes, color: C.blue }],
          '<b>' + num(vinieron) + '</b><small>pacientes</small>', { empty: 'Nadie se hizo examen en este periodo.' })) +
      card('¿Vinieron con cita?', 'Exámenes ligados a una cita de recepción contra los que no.',
        donut([{ label: 'Con cita', n: o.con_cita, color: C.violet }, { label: 'Sin cita', n: o.examenes - o.con_cita, color: C.grey }],
          '<b>' + num(o.examenes) + '</b><small>exámenes</small>', { empty: 'Sin exámenes en este periodo.' })) +
      card('Horas con más exámenes', 'Exámenes de la vista por hora del día.',
        hbars((o.horas || []).map(function (x) { return { label: x.label, n: x.n }; }), { empty: 'Sin exámenes en este periodo.' })) +
    '</div>';
    return html;
  }

  /* =======================================================
     ADMINISTRACIÓN: nómina y aguinaldo
       GET /api/admin/dashboard/administracion?anio=
     ======================================================= */
  function loadAdm() {
    var pane = document.querySelector('.db-pane[data-pane="administracion"]');
    var seq = ++state.admSeq;
    if (!pane.innerHTML.trim()) {
      var k = ''; for (var i = 0; i < 8; i++) k += '<div class="db-kpi db-skel"></div>';
      pane.innerHTML = '<div class="db-kpis">' + k + '</div><div class="db-card is-wide db-skel db-skel-chart"></div>';
    } else { $('dbStage').classList.add('is-loading'); }
    fetch('/api/admin/dashboard/administracion?anio=' + state.admAnio, { credentials: 'same-origin', headers: { Accept: 'application/json' }, cache: 'no-store' })
      .then(function (res) { return res.json().then(function (j) { if (!res.ok) throw new Error(j.error || 'No se pudo cargar.'); return j; }); })
      .then(function (d) {
        if (seq !== state.admSeq) return;
        state.adm = d;
        $('dbError').hidden = true;
        if (state.tab === 'administracion') renderPane('administracion');
        if (state.tab === 'analisis') renderPane('analisis');
      })
      .catch(function (err) {
        if (seq !== state.admSeq) return;
        $('dbError').textContent = err.message || 'No se pudo cargar.';
        $('dbError').hidden = false;
      })
      .finally(function () { if (seq === state.admSeq) $('dbStage').classList.remove('is-loading'); });
  }
  function paneAdministracion(a) {
    var hoy = new Date().getFullYear(), anios = [hoy, hoy - 1, hoy - 2];
    var html = '<div class="db-adm-head"><span>Aguinaldo de</span>' + anios.map(function (y) {
      return '<button type="button" class="db-adm-year' + (y === a.anio ? ' is-on' : '') + '" data-anio="' + y + '">' + y + '</button>';
    }).join('') + '<a class="db-adm-link" href="/admin/nomina">Ir a Nómina →</a></div>';
    html += '<div class="db-kpis">' +
      kpi({ label: 'Nómina bruta mensual', value: a.bruto, fmt: 'money', big: true, sub: plural(a.con_sueldo, 'trabajador con sueldo', 'trabajadores con sueldo') }) +
      kpi({ label: 'Nómina neta mensual', value: a.neto, fmt: 'money', tone: 'blue', big: true, sub: 'lo que reciben' }) +
      kpi({ label: 'Retenciones', value: a.retenciones, fmt: 'money', tone: 'grey', sub: 'bruto − neto de quien tiene los dos' }) +
      kpi({ label: 'Trabajadores', value: a.trabajadores, sub: a.sin_sueldo ? plural(a.sin_sueldo, 'sin sueldo capturado', 'sin sueldo capturado') : 'todos con sueldo' }) +
      kpi({ label: 'Aguinaldo ' + a.anio, value: a.aguinaldo, fmt: 'money', tone: 'green', big: true, sub: plural(a.aguinaldo_n, 'trabajador', 'trabajadores') }) +
      kpi({ label: 'Aguinaldo promedio', value: a.aguinaldo_prom, fmt: 'money' }) +
      kpi({ label: 'Aguinaldo proporcional', value: a.proporcional, tone: a.proporcional ? 'amber' : '', sub: 'trabajaron menos de 365 días' }) +
      kpi({ label: 'Sin fecha de ingreso', value: a.sin_ingreso, tone: a.sin_ingreso ? 'red' : '', sub: a.sin_ingreso ? 'se les cuenta el año completo' : 'todos tienen fecha' }) +
    '</div>';
    var suc = a.por_sucursal || [], pue = a.por_puesto || [];
    html += '<div class="db-grid-2">' +
      card('Nómina por sucursal', 'Sueldo bruto mensual de cada sucursal.',
        hbars(suc.map(function (x) { return { label: x.label, n: x.bruto, sub: plural(x.n, 'trabajador', 'trabajadores') + ' · neto ' + money(x.neto) }; }), { money: true, empty: 'Todavía no hay sueldos capturados.' })) +
      card('Nómina por puesto', 'Sueldo bruto mensual por puesto.',
        hbars(pue.map(function (x) { return { label: x.label, n: x.bruto, sub: plural(x.n, 'trabajador', 'trabajadores') + ' · neto ' + money(x.neto) }; }), { money: true, empty: 'Todavía no hay sueldos capturados.' })) +
      card('Aguinaldo ' + a.anio + ' por sucursal', 'Lo que toca pagar en cada sucursal.',
        hbars(suc.map(function (x) { return { label: x.label, n: x.aguinaldo }; }), { money: true, empty: 'Sin aguinaldo calculado (falta capturar sueldos).' })) +
      card('Aguinaldo ' + a.anio + ' por puesto', 'Lo que toca pagar por puesto.',
        hbars(pue.map(function (x) { return { label: x.label, n: x.aguinaldo }; }), { money: true, empty: 'Sin aguinaldo calculado (falta capturar sueldos).' })) +
    '</div>';
    html += card('Aguinaldo ' + a.anio + ' por trabajador', 'Diario (neto mensual ÷ 30) × 0.0410958904109589 × días trabajados.',
      table([{ t: 'Trabajador' }, { t: 'Sucursal' }, { t: 'Días', num: true }, { t: 'Aguinaldo', num: true }], (a.aguinaldo_lista || []).map(function (x) {
        return ['<b>' + esc(x.name) + '</b>', esc(x.sucursal), num(x.dias), money(x.aguinaldo)];
      }), { empty: 'Sin aguinaldo calculado: captura los sueldos en Nómina.' }), 'is-wide');
    return html;
  }
  document.addEventListener('click', function (e) {
    var b = e.target.closest('.db-adm-year');
    if (!b) return;
    var y = +b.getAttribute('data-anio');
    if (y === state.admAnio) return;
    state.admAnio = y; loadAdm();
  });

  /* =======================================================
     MARKETING: clientela por edad (gráfica poblacional)
       GET /api/admin/dashboard/marketing
     La fecha de nacimiento es la que captura recepción (clientes del
     punto de venta y citas). No depende del periodo.
     ======================================================= */
  function loadMkt() {
    var pane = document.querySelector('.db-pane[data-pane="marketing"]');
    var seq = ++state.mktSeq;
    if (!pane.innerHTML.trim()) {
      var k = ''; for (var i = 0; i < 8; i++) k += '<div class="db-kpi db-skel"></div>';
      pane.innerHTML = '<div class="db-kpis">' + k + '</div><div class="db-card is-wide db-skel db-skel-chart"></div>';
    } else { $('dbStage').classList.add('is-loading'); }
    fetch('/api/admin/dashboard/marketing', { credentials: 'same-origin', headers: { Accept: 'application/json' }, cache: 'no-store' })
      .then(function (res) { return res.json().then(function (j) { if (!res.ok) throw new Error(j.error || 'No se pudo cargar.'); return j; }); })
      .then(function (d) {
        if (seq !== state.mktSeq) return;
        state.mkt = d; state.mktAt = Date.now();
        $('dbError').hidden = true;
        if (state.tab === 'marketing') renderPane('marketing');
      })
      .catch(function (err) {
        if (seq !== state.mktSeq) return;
        $('dbError').textContent = err.message || 'No se pudo cargar.';
        $('dbError').hidden = false;
      })
      .finally(function () { if (seq === state.mktSeq) $('dbStage').classList.remove('is-loading'); });
  }
  function faltan(d) { return d === 0 ? '<b class="db-mkt-hoy">Hoy</b>' : d === 1 ? 'Mañana' : 'En ' + d + ' días'; }
  function waLink(cel) {
    var d = String(cel || '').replace(/\D+/g, '');
    if (d.length < 10) return esc(cel || '—');
    if (d.length === 10) d = '52' + d;
    return '<a class="db-mkt-wa" href="https://wa.me/' + d + '" target="_blank" rel="noopener">' + esc(cel) + '</a>';
  }
  // "Generación Z (1997–2012)" → nombre arriba y años abajo, para que no se corte.
  function partir(x) {
    var k = x.label.indexOf(' (');
    return k > 0 ? { label: x.label.slice(0, k), sub: x.label.slice(k + 2, -1), n: x.n } : { label: x.label, n: x.n };
  }
  function paneMarketing(m) {
    var cob = pct(m.con_fecha, m.personas);
    var html = '<div class="db-kpis">' +
      kpi({ label: 'Clientes con fecha de nacimiento', value: m.con_fecha, big: true, tone: 'blue', sub: cob != null ? cob + '% de ' + plural(m.personas, 'cliente', 'clientes') : 'todavía no hay clientes' }) +
      kpi({ label: 'Edad promedio', text: m.con_fecha ? (Math.round(m.promedio * 10) / 10).toLocaleString('es-MX') + ' años' : '—', big: true }) +
      kpi({ label: 'Edad mediana', text: m.con_fecha ? (Math.round(m.mediana * 10) / 10).toLocaleString('es-MX') + ' años' : '—', sub: 'la mitad tiene menos y la otra mitad más' }) +
      kpi({ label: 'Grupo más grande', text: m.grupo_top_n ? m.grupo_top + ' años' : '—', sub: m.grupo_top_n ? plural(m.grupo_top_n, 'cliente', 'clientes') : '' }) +
      kpi({ label: 'Menores de 18', value: m.menores, sub: m.con_fecha ? pct(m.menores, m.con_fecha) + '% · campañas para papás' : '' }) +
      kpi({ label: '40 años o más', value: m.mayores_40, tone: 'violet', sub: m.con_fecha ? pct(m.mayores_40, m.con_fecha) + '% · edad de la vista cansada' : '' }) +
      kpi({ label: 'Cumplen años este mes', value: m.cumple_mes, tone: m.cumple_mes ? 'green' : '', sub: 'para felicitarlos con una promoción' }) +
      kpi({ label: 'Sin fecha de nacimiento', value: m.sin_fecha, tone: m.sin_fecha ? 'amber' : '', sub: m.sin_fecha ? 'pídela en recepción al atenderlos' : 'todos la tienen' }) +
    '</div>';
    var tot = m.con_fecha;
    var rows = (m.edades || []).map(function (x) { return { label: x.label, n: x.n }; });
    // En el celular no caben 17 barras legibles: se juntan de 10 en 10 años.
    var de10 = window.matchMedia('(max-width: 620px)').matches;
    if (de10) {
      var r10 = [];
      rows.forEach(function (r, i) {
        if (i === rows.length - 1) { r10.push(r); return; } // 80+
        var g = Math.floor(i / 2);
        if (!r10[g]) r10[g] = { label: (g * 10) + '–' + (g * 10 + 9), n: 0 };
        r10[g].n += r.n;
      });
      rows = r10;
    }
    html += card('Gráfica poblacional', 'Clientes por grupo de edad (cada barra son ' + (de10 ? 10 : 5) + ' años). Sale de la fecha de nacimiento que captura recepción en el punto de venta y en las citas.',
      tot ? columns(rows, [{ key: 'n', label: 'Clientes', color: C.blue, count: true }], {
        allLabels: true,
        extraTip: function (r) { return '<span class="db-tip-row">' + (tot ? Math.round(r.n * 100 / tot) : 0) + '% de los clientes con fecha</span>'; }
      }) : empty('Todavía no hay clientes con fecha de nacimiento.'), 'is-wide');
    html += '<div class="db-grid-2">' +
      card('Por etapa de vida', 'Para decidir a quién dirigir cada campaña.',
        hbars((m.etapas || []).map(partir), { empty: 'Sin fechas de nacimiento.' })) +
      card('Por generación', 'Según el año en que nacieron.',
        hbars((m.generacion || []).map(partir), { empty: 'Sin fechas de nacimiento.' })) +
    '</div>';
    var cs = m.cumpleanos || [];
    html += card('Cumpleaños de los próximos 30 días', 'El celular abre WhatsApp para mandarles su felicitación.',
      table([{ t: 'Cliente' }, { t: 'Celular' }, { t: 'Cumpleaños' }, { t: 'Cumple', num: true }, { t: 'Cuándo' }], cs.map(function (x) {
        return ['<b>' + esc(x.nombre || '—') + '</b><small class="db-mkt-src">' + esc(x.fuente) + '</small>', waLink(x.celular), esc(corta(x.fecha)), num(x.cumple) + ' años', faltan(x.dias)];
      }), { empty: 'Nadie cumple años en los próximos 30 días.' }), 'is-wide');
    html += card('De dónde sale la fecha', 'Clientes con fecha de nacimiento según dónde se capturó (si está en los dos, cuenta como cliente del punto de venta).',
      hbars((m.fuentes || []).map(function (x) { return { label: x.label, n: x.n }; }), { empty: 'Sin fechas de nacimiento.' }));
    return html;
  }

  /* =======================================================
     INVENTARIO
     ======================================================= */
  // n = piezas, m = modelos (artículos distintos), extra = color hex
  function existRow(x) {
    return { label: x.label, n: x.n, sub: plural(x.m, 'modelo', 'modelos'), color: x.extra || undefined };
  }
  function exist(title, sub, list, colors) {
    return card(title, sub, hbars((list || []).map(function (x) {
      var r = existRow(x);
      if (!colors) delete r.color;
      return r;
    }), { empty: 'No hay piezas en existencia.' }));
  }
  function paneInventario(d) {
    var v = d.inventario, u = UNIDAD[d.modo];
    var util = v.valor_venta - v.valor_costo;
    var html = '<div class="db-kpis">' +
      kpi({ label: 'Artículos', value: v.articulos, sub: v.servicios ? '+ ' + plural(v.servicios, 'servicio', 'servicios') : '', big: true }) +
      kpi({ label: 'Piezas en existencia', value: v.unidades, tone: 'blue', big: true }) +
      kpi({ label: 'Valor al costo', value: v.valor_costo, fmt: 'money' }) +
      kpi({ label: 'Valor a precio de venta', value: v.valor_venta, fmt: 'money' }) +
      kpi({ label: 'Utilidad potencial', value: util, fmt: 'money', tone: 'green', sub: v.valor_venta ? Math.round(util * 100 / v.valor_venta) + '% del precio de venta' : '' }) +
      kpi({ label: 'Bajo el mínimo', value: v.bajo_minimo, tone: v.bajo_minimo ? 'amber' : '' }) +
      kpi({ label: 'Sin existencia', value: v.sin_existencia, tone: v.sin_existencia ? 'red' : '' }) +
      kpi({ label: 'Entraron (periodo)', value: v.entradas, tone: 'green', sub: 'piezas' }) +
      kpi({ label: 'Salieron (periodo)', value: v.salidas, sub: 'piezas (ventas y salidas)' }) +
      kpi({ label: 'Ajustes', value: v.ajustes, sub: 'folios de ajuste del periodo' }) +
    '</div>';
    var serie = (v.serie || []).map(function (x) { return { label: x.label, ent: x.a, sal: x.b }; });
    html += card('Entradas y salidas por ' + u, 'Piezas que entraron (compras, devoluciones, altas) y que salieron (ventas, mermas).',
      columns(serie, [{ key: 'ent', label: 'Entraron', color: C.green }, { key: 'sal', label: 'Salieron', color: C.blue }]), 'is-wide');
    var movColor = { venta: C.blue, entrada: C.green, salida: C.red, ajuste: C.amber, inicial: C.violet };
    html += '<div class="db-grid-2">' +
      card('Movimientos por tipo', 'Del kárdex en el periodo.',
        hbars((v.movs || []).map(function (x) { return { label: x.label, n: x.n, sub: plural(x.m, 'pieza', 'piezas'), color: movColor[x.k] }; }),
          { empty: 'Sin movimientos en este periodo.' })) +
      exist('Existencia por categoría', 'Piezas que hay hoy de cada categoría.', v.por_categoria) +
    '</div>';
    // Lo que hay HOY (antes "por departamento", que ya no existe):
    // cuántas piezas hay de cada material, tipo de armazón, lente, color y marca.
    html += '<div class="db-grid-2">' +
      exist('Existencia por tipo de material', 'Un armazón con dos materiales cuenta en los dos.', v.por_material) +
      exist('Existencia por tipo de armazón', 'Redondo, aviador, cuadrado…', v.por_tipo) +
      exist('Existencia por tipo de lente', 'Oftálmico o de sol.', v.por_lente) +
      exist('Existencia por color', 'Color principal del armazón.', v.por_color, true) +
    '</div>';
    html += card('Existencia por marca', 'Las 12 marcas con más piezas.',
      hbars((v.por_marca || []).map(existRow), { empty: 'No hay piezas en existencia.' }), 'is-wide');
    html += '<div class="db-grid-2">' +
      card('Lo que más salió', 'Piezas vendidas o dadas de salida en el periodo.',
        table([{ t: 'Artículo' }, { t: 'Salieron', num: true }, { t: 'Quedan', num: true }], (v.top_salidas || []).map(function (x) {
          return ['<b>' + esc(x.label) + '</b><small>' + esc(x.k) + '</small>', num(x.n), '<span class="' + (x.m <= 0 ? 'db-bad' : '') + '">' + num(x.m) + '</span>'];
        }), { empty: 'No salió nada en este periodo.' })) +
      card('Por resurtir', 'Artículos con menos piezas que su mínimo (hoy).',
        table([{ t: 'Artículo' }, { t: 'Hay', num: true }, { t: 'Mínimo', num: true }], (v.bajo_lista || []).map(function (x) {
          return ['<b>' + esc(x.label) + '</b><small>' + esc(x.k) + '</small>', '<span class="db-bad">' + num(x.n) + '</span>', num(x.m)];
        }), { empty: 'Todo está arriba de su mínimo.' })) +
    '</div>';
    return html;
  }

  /* =======================================================
     PUNTO DE VENTA
     ======================================================= */
  function panePos(d) {
    var p = d.pos, u = UNIDAD[d.modo];
    var prom = p.ventas ? p.total / p.ventas : 0;
    var promPrev = p.ventas_prev ? p.total_prev / p.ventas_prev : 0;
    var html = '<div class="db-kpis">' +
      kpi({ label: 'Total vendido', value: p.total, fmt: 'money', delta: delta(p.total, p.total_prev, { money: true }), tone: 'blue', big: true }) +
      kpi({ label: 'Ventas', value: p.ventas, delta: delta(p.ventas, p.ventas_prev), big: true, sub: plural(p.piezas, 'pieza', 'piezas') }) +
      kpi({ label: 'Ticket promedio', value: prom, fmt: 'money', delta: delta(Math.round(prom), Math.round(promPrev), { money: true }) }) +
      kpi({ label: 'Efectivo en caja', value: p.efectivo, fmt: 'money', tone: 'green', sub: 'ya sin el cambio' }) +
      kpi({ label: 'Quedó a crédito', value: p.credito, fmt: 'money', sub: p.saldo_periodo ? money(p.saldo_periodo) + ' aún sin pagar' : 'todo pagado' }) +
      kpi({ label: 'Abonos cobrados', value: p.abonos, fmt: 'money', sub: plural(p.abonos_n, 'abono', 'abonos') }) +
      kpi({ label: 'Por cobrar (hoy)', value: p.cartera, fmt: 'money', tone: p.cartera ? 'amber' : '', sub: plural(p.cartera_n, 'crédito abierto', 'créditos abiertos') }) +
      kpi({ label: 'Vencido', value: p.vencido, fmt: 'money', tone: p.vencido ? 'red' : '', sub: plural(p.vencido_n, 'crédito', 'créditos') }) +
      kpi({ label: 'Descuentos', value: p.descuentos, fmt: 'money' }) +
      kpi({ label: 'Canceladas', value: p.canceladas, tone: p.canceladas ? 'red' : '', sub: p.canceladas ? money(p.cancelado_monto) + ' (no suman)' : '' }) +
    '</div>';
    var serie = (p.serie || []).map(function (x) { return { label: x.label, total: x.a, ventas: x.b, ef: x.c, tt: x.d }; });
    html += card('Total vendido por ' + u, 'Ventas cobradas, sin las canceladas.',
      columns(serie, [{ key: 'total', label: 'Vendido', color: C.blue }], {
        money: true,
        extraTip: function (r) { return '<span class="db-tip-row">Ventas: <b>' + num(r.ventas) + '</b></span><span class="db-tip-row">Efectivo: <b>' + money(r.ef) + '</b></span><span class="db-tip-row">Tarjeta y transf.: <b>' + money(r.tt) + '</b></span>'; }
      }), 'is-wide');
    var fp = [{ label: 'Efectivo', n: p.efectivo, color: C.green }, { label: 'Tarjeta', n: p.tarjeta, color: C.blue },
      { label: 'Transferencia', n: p.transferencia, color: C.violet }, { label: 'Vales', n: p.vales, color: C.teal },
      { label: 'Cheque', n: p.cheque, color: C.brown }, { label: 'Crédito', n: p.credito, color: C.amber }]
      .filter(function (x) { return x.n > 0; });
    html += '<div class="db-grid-2">' +
      card('Formas de pago', 'Cómo se cobró lo vendido (crédito = lo que quedó a deber).',
        donut(fp, '<b>' + (p.total >= 1000 ? fmtMoney0.format(p.total) : money(p.total)) + '</b><small>vendido</small>', { money: true })) +
      card('Ventas por cajero', 'Total vendido por cada quien.',
        hbars((p.cajeros || []).map(function (x) { return { label: x.label, n: x.n, sub: plural(x.m, 'venta', 'ventas') + ' · prom. ' + money(x.m ? x.n / x.m : 0) }; }), { money: true })) +
      card('Lo más vendido', 'Por importe, sin canceladas.',
        table([{ t: 'Producto' }, { t: 'Piezas', num: true }, { t: 'Importe', num: true }], (p.top_productos || []).map(function (x) {
          return ['<b>' + esc(x.label) + '</b>' + (x.k ? '<small>' + esc(x.k) + '</small>' : ''), num(x.m), money(x.n)];
        }), { empty: 'Sin ventas en este periodo.' })) +
      card('Horas con más venta', 'Total vendido por hora del día.',
        hbars((p.horas || []).map(function (x) { return { label: x.label, n: x.n }; }), { money: true })) +
    '</div>';
    return html;
  }

  /* =======================================================
     ANÁLISIS FINANCIERO: punto de equilibrio
     Usa lo que ya está en el sistema y se completa solo conforme se
     capture lo demás:
       - Ventas y ticket promedio: Punto de venta (periodo elegido).
       - Costos fijos: nómina bruta mensual (Nómina) prorrateada al
         periodo + gastos registrados en Corte de caja › Entradas y salidas.
       - Costo variable: costo de lo vendido con el costo de cada artículo
         del inventario. Mientras falten costos, se usa un margen estimado
         que se puede mover.
     Punto de equilibrio ($) = Costos fijos ÷ margen de contribución (%)
     Margen de contribución (%) = (Ventas − Costos variables) ÷ Ventas
     ======================================================= */
  var MARGEN_KEY = 'avanteMargenEst';
  state.margenEst = (function () { var v = 0; try { v = +localStorage.getItem(MARGEN_KEY); } catch (x) {} return v >= 10 && v <= 90 ? v : 60; })();
  function diasPeriodo(d) {
    var a = new Date(d.desde + 'T00:00:00'), b = new Date(d.hasta + 'T00:00:00');
    return Math.max(1, Math.round((b - a) / 864e5) + 1);
  }
  function paneAnalisis(d) {
    var p = d.pos || {}, rcp = d.recepcion || {}, a = state.adm || {};
    var dias = diasPeriodo(d), factor = dias / 30.4;
    var ventas = +p.total || 0, nVentas = +p.ventas || 0;
    var ticket = nVentas ? ventas / nVentas : 0;
    // Costos fijos del periodo.
    var nominaMes = +a.bruto || 0, nomina = nominaMes * factor;
    var gastos = (rcp.caja_conceptos || []).filter(function (x) { return x.k === 'gasto'; }).reduce(function (s, x) { return s + (+x.n || 0); }, 0);
    var fijos = nomina + gastos;
    // Margen de contribución: real si hay costos capturados; si no, estimado.
    var conCosto = +p.venta_con_costo || 0, sinCosto = +p.venta_sin_costo || 0, costo = +p.costo_vendido || 0;
    var cobertura = conCosto + sinCosto > 0 ? conCosto / (conCosto + sinCosto) : 0;
    var margenReal = conCosto > 0 ? (conCosto - costo) / conCosto : null;
    var usaReal = margenReal !== null && cobertura >= 0.8;
    var margen = usaReal ? margenReal : state.margenEst / 100;
    var pe = margen > 0 ? fijos / margen : 0;
    var peVentas = ticket > 0 ? Math.ceil(pe / ticket) : 0;
    var avance = pe > 0 ? Math.min(999, ventas * 100 / pe) : 0;
    var seguridad = ventas > 0 ? (ventas - pe) / ventas * 100 : 0;
    var utilidad = ventas * margen - fijos;
    var peMes = margen > 0 ? (nominaMes + gastos / factor) / margen : 0;

    var html = '<div class="db-kpis">' +
      kpi({ label: 'Punto de equilibrio', value: pe, fmt: 'money', big: true, tone: 'blue', sub: 'lo que hay que vender en ' + plural(dias, 'día', 'días') + ' para no perder' }) +
      kpi({ label: 'Ventas necesarias', value: peVentas, big: true, sub: ticket ? 'con el ticket promedio de ' + money(ticket) : 'falta tener ventas para el ticket promedio' }) +
      kpi({ label: 'Vendido en el periodo', value: ventas, fmt: 'money', big: true, tone: ventas >= pe && pe > 0 ? 'green' : 'amber', sub: plural(nVentas, 'venta', 'ventas') }) +
      kpi({ label: 'Avance al equilibrio', value: avance, fmt: 'pct', tone: avance >= 100 ? 'green' : 'amber', sub: avance >= 100 ? 'ya se cubrieron los costos' : 'faltan ' + money(Math.max(0, pe - ventas)) }) +
      kpi({ label: 'Costos fijos del periodo', value: fijos, fmt: 'money', tone: 'grey', sub: 'nómina prorrateada + gastos de caja' }) +
      kpi({ label: 'Margen de contribución', value: margen * 100, fmt: 'pct', tone: usaReal ? 'green' : 'amber', sub: usaReal ? 'real, con el costo de lo vendido' : 'estimado (falta el costo de los artículos)' }) +
      kpi({ label: 'Margen de seguridad', value: Math.max(-999, seguridad), fmt: 'pct', tone: seguridad >= 0 ? 'green' : 'red', sub: seguridad >= 0 ? 'cuánto pueden bajar las ventas sin perder' : 'las ventas están debajo del equilibrio' }) +
      kpi({ label: utilidad >= 0 ? 'Utilidad estimada' : 'Pérdida estimada', value: Math.abs(utilidad), fmt: 'money', tone: utilidad >= 0 ? 'green' : 'red', sub: 'ventas × margen − costos fijos' }) +
    '</div>';

    // Barra: vendido contra punto de equilibrio.
    var pct = pe > 0 ? Math.min(100, ventas * 100 / pe) : 0;
    html += card('Ventas contra punto de equilibrio', 'Del ' + esc(d.desde) + ' al ' + esc(d.hasta) + ' · un mes completo necesitaría unos <b>' + esc(money(peMes)) + '</b>.',
      '<div class="db-pe"><div class="db-pe-bar"><i style="--w:' + pct.toFixed(1) + '%"></i><span class="db-pe-mark" style="left:100%"></span></div>' +
      '<div class="db-pe-legend"><span><b>' + esc(money(ventas)) + '</b> vendido</span><span><b>' + esc(money(pe)) + '</b> equilibrio</span></div></div>', 'is-wide');

    // Gráfica clásica del punto de equilibrio.
    html += card('Gráfica del punto de equilibrio', 'Ingresos contra costos según el número de ventas. Donde se cruzan las líneas no se gana ni se pierde.',
      peChart({ ticket: ticket, margen: margen, fijos: fijos, pe: pe, peVentas: pe > 0 && ticket > 0 ? pe / ticket : 0, nVentas: nVentas }), 'is-wide');

    // Margen estimado (mientras no estén los costos).
    var margenCtl = '<div class="db-pe-ctl"><label for="dbMargen">Margen estimado <b id="dbMargenVal">' + state.margenEst + '%</b></label>' +
      '<input type="range" id="dbMargen" min="10" max="90" step="1" value="' + state.margenEst + '"' + (usaReal ? ' disabled' : '') + '>' +
      '<small>' + (usaReal ? 'Ya se usa el margen real: el ' + Math.round(cobertura * 100) + '% de lo vendido tiene costo capturado.'
        : 'Lo que queda de cada venta después de pagar el armazón, las micas, etc. ' + (conCosto > 0 ? 'Con los costos capturados hasta hoy da ' + Math.round(margenReal * 100) + '%, pero solo cubren el ' + Math.round(cobertura * 100) + '% de lo vendido.' : 'Cuando se capture el costo de los artículos se calcula solo.')) + '</small></div>';

    var esta = function (ok, txt) { return '<span class="db-pe-st ' + (ok ? 'is-ok' : 'is-pend') + '">' + (ok ? 'Capturado' : (txt || 'Pendiente')) + '</span>'; };
    var filas = [
      ['<b>Ventas del periodo</b><small>Punto de venta</small>', money(ventas), esta(nVentas > 0, 'Sin ventas')],
      ['<b>Ticket promedio</b><small>ventas ÷ número de ventas</small>', money(ticket), esta(nVentas > 0, 'Sin ventas')],
      ['<b>Nómina bruta</b><small>' + (a.sin_sueldo ? plural(a.sin_sueldo, 'trabajador sin sueldo capturado', 'trabajadores sin sueldo capturado') : 'Nómina') + ' · ' + money(nominaMes) + ' al mes</small>', money(nomina), esta(nominaMes > 0 && !a.sin_sueldo, nominaMes > 0 ? 'Incompleta' : 'Pendiente')],
      ['<b>Gastos de caja</b><small>Corte de caja › Entradas y salidas (concepto Gasto)</small>', money(gastos), esta(gastos > 0, 'Sin gastos')],
      ['<b>Costo de lo vendido</b><small>costo de cada artículo del inventario' + (p.piezas_sin_costo ? ' · ' + plural(p.piezas_sin_costo, 'pieza vendida sin costo', 'piezas vendidas sin costo') : '') + '</small>', money(costo), esta(cobertura >= 0.999, cobertura > 0 ? Math.round(cobertura * 100) + '% capturado' : 'Pendiente')],
      ['<b>Renta del local</b>', '—', esta(false)],
      ['<b>Luz, agua, internet y teléfono</b>', '—', esta(false)],
      ['<b>Contador y honorarios</b>', '—', esta(false)],
      ['<b>Cargas patronales</b><small>IMSS, INFONAVIT, impuesto sobre nómina</small>', '—', esta(false)],
      ['<b>Software, hosting y terminal bancaria</b><small>cuotas fijas</small>', '—', esta(false)],
      ['<b>Publicidad fija, seguros y mantenimiento</b>', '—', esta(false)],
      ['<b>Comisión bancaria por venta con tarjeta</b><small>% de lo cobrado con tarjeta (' + money(p.tarjeta || 0) + ')</small>', '—', esta(false)],
      ['<b>Comisiones a vendedores</b>', '—', esta(false)]
    ];
    html += '<div class="db-grid-2">' +
      card('Cómo se calcula', 'Punto de equilibrio = costos fijos ÷ margen de contribución.',
        '<div class="db-pe-calc">' +
          '<div><span>Costos fijos</span><b>' + esc(money(fijos)) + '</b></div>' +
          '<div><span>÷ Margen de contribución</span><b>' + Math.round(margen * 100) + '%</b></div>' +
          '<div class="is-total"><span>= Punto de equilibrio</span><b>' + esc(money(pe)) + '</b></div>' +
          '<div><span>÷ Ticket promedio</span><b>' + esc(money(ticket)) + '</b></div>' +
          '<div class="is-total"><span>= Ventas necesarias</span><b>' + num(peVentas) + '</b></div>' +
        '</div>' + margenCtl) +
      card('Datos que usa', 'Lo pendiente se suma solo conforme se vaya capturando en el sistema.',
        table([{ t: 'Concepto' }, { t: 'En el periodo', num: true }, { t: 'Estado' }], filas)) +
    '</div>';
    return html;
  }
  // Gráfica: eje X = número de ventas; eje Y = pesos.
  //   Ingresos       = ventas × ticket promedio
  //   Costos totales = costos fijos + ventas × costo variable por venta
  //   Costos fijos   = línea horizontal
  // A la izquierda del cruce es pérdida (rojo) y a la derecha utilidad (verde).
  function peChart(o) {
    if (!(o.ticket > 0)) return empty('Hacen falta ventas en el periodo para dibujar la gráfica.');
    var cvU = o.ticket * (1 - o.margen);
    var ing = function (q) { return q * o.ticket; }, cos = function (q) { return o.fijos + q * cvU; };
    var maxQ = Math.max(10, o.peVentas * 2, o.nVentas * 1.25);
    var stepQ = niceStep(maxQ / 5); maxQ = stepQ * Math.ceil(maxQ / stepQ);
    var maxY = Math.max(ing(maxQ), cos(maxQ), 1);
    var stepY = niceStep(maxY / 4), divsY = Math.ceil(maxY / stepY); maxY = stepY * divsY;
    var W = 760, H = 260, P = { l: 52, r: 14, t: 16, b: 30 };
    var X = function (q) { return P.l + q / maxQ * (W - P.l - P.r); };
    var Y = function (v) { return H - P.b - v / maxY * (H - P.t - P.b); };
    var f = function (n) { return n.toFixed(1); };
    var ax = function (v) { return v >= 1000 ? '$' + (Math.round(v / 100) / 10).toLocaleString('es-MX') + 'k' : '$' + num(v); };
    var out = '', g, v, q;
    for (g = 0; g <= divsY; g++) {
      v = stepY * g;
      out += '<line x1="' + P.l + '" x2="' + (W - P.r) + '" y1="' + f(Y(v)) + '" y2="' + f(Y(v)) + '" class="db-grid"/>' +
        '<text x="' + (P.l - 8) + '" y="' + f(Y(v) + 3.5) + '" text-anchor="end" class="db-axis">' + ax(v) + '</text>';
    }
    for (q = 0; q <= maxQ + 1e-9; q += stepQ) out += '<text x="' + f(X(q)) + '" y="' + (H - 10) + '" text-anchor="middle" class="db-axis">' + num(q) + '</text>';
    // Zonas de pérdida y utilidad.
    var qe = Math.min(o.peVentas, maxQ);
    if (qe > 0) out += '<polygon class="db-pe-loss" points="' + [[0, ing(0)], [qe, ing(qe)], [0, cos(0)]].map(function (p) { return f(X(p[0])) + ',' + f(Y(p[1])); }).join(' ') + '"/>';
    out += '<polygon class="db-pe-gain" points="' + [[qe, ing(qe)], [maxQ, ing(maxQ)], [maxQ, cos(maxQ)]].map(function (p) { return f(X(p[0])) + ',' + f(Y(p[1])); }).join(' ') + '"/>';
    var ln = function (cls, q1, v1, q2, v2) { return '<line class="' + cls + '" x1="' + f(X(q1)) + '" y1="' + f(Y(v1)) + '" x2="' + f(X(q2)) + '" y2="' + f(Y(v2)) + '"/>'; };
    out += '<g class="db-pe-lines">' +
      ln('db-pe-fixed', 0, o.fijos, maxQ, o.fijos) +
      ln('db-pe-cost', 0, cos(0), maxQ, cos(maxQ)) +
      ln('db-pe-inc', 0, 0, maxQ, ing(maxQ)) +
      (qe > 0 ? ln('db-pe-vline', qe, 0, qe, ing(qe)) : '') +
      (o.nVentas > 0 ? ln('db-pe-now', Math.min(o.nVentas, maxQ), 0, Math.min(o.nVentas, maxQ), maxY) : '') +
    '</g>';
    // Zonas para el tooltip.
    var n = 24, sw = (W - P.l - P.r) / n, rows = [];
    for (g = 0; g <= n; g++) {
      q = Math.round(maxQ * g / n);
      var u = ing(q) - cos(q);
      rows.push([q, r2x(ing(q)), r2x(cos(q)), r2x(u)]);
      if (g < n) {
        var qm = Math.round(maxQ * (g + 0.5) / n), um = ing(qm) - cos(qm);
        out += '<rect class="db-hit" x="' + f(P.l + sw * g) + '" y="' + P.t + '" width="' + f(sw) + '" height="' + (H - P.t - P.b) + '" data-tip="' + esc(
          '<b>' + plural(qm, 'venta', 'ventas') + '</b>' +
          '<span class="db-tip-row"><i style="background:' + C.blue + '"></i>Ingresos: <b>' + money(ing(qm)) + '</b></span>' +
          '<span class="db-tip-row"><i style="background:' + C.red + '"></i>Costos totales: <b>' + money(cos(qm)) + '</b></span>' +
          '<span class="db-tip-row"><i style="background:' + (um >= 0 ? C.green : C.red) + '"></i>' + (um >= 0 ? 'Utilidad' : 'Pérdida') + ': <b>' + money(Math.abs(um)) + '</b></span>') + '"/>';
      }
    }
    xpAdd({ head: ['Ventas', 'Ingresos ($)', 'Costos totales ($)', 'Utilidad ($)'], rows: rows });
    // Etiquetas en HTML (no se deforman con el ancho de la gráfica).
    var pct = function (q) { return (X(q) / W * 100).toFixed(2) + '%'; };
    var tags = '';
    if (qe > 0 && o.peVentas <= maxQ) tags += '<span class="db-pe-tag is-pe" style="left:' + pct(qe) + ';top:' + (Y(ing(qe)) / H * 100).toFixed(2) + '%"><b>Equilibrio</b>' + num(Math.ceil(o.peVentas)) + ' ventas · ' + esc(moneyS(o.pe)) + '</span>';
    if (o.nVentas > 0) tags += '<span class="db-pe-tag is-now" style="left:' + pct(Math.min(o.nVentas, maxQ)) + '"><b>Hoy</b>' + num(o.nVentas) + ' ventas</span>';
    var legend = '<div class="db-chart-legend">' +
      '<span><i style="background:' + C.blue + '"></i>Ingresos</span>' +
      '<span><i style="background:' + C.red + '"></i>Costos totales</span>' +
      '<span><i style="background:' + C.grey + '"></i>Costos fijos</span>' +
      '<span><i style="background:' + C.amber + '"></i>Ventas del periodo</span>' +
    '</div>';
    return legend + '<div class="db-chart db-pe-chart"><svg viewBox="0 0 ' + W + ' ' + H + '" preserveAspectRatio="none" aria-hidden="true">' + out + '</svg>' + tags +
      (o.fijos > 0 ? '' : '<span class="db-chart-empty">Sin costos fijos capturados: el equilibrio queda en $0</span>') + '</div>';
  }

  // Margen estimado: mientras se mueve solo cambia la etiqueta; al soltar
  // se vuelve a calcular la pestaña.
  document.addEventListener('input', function (e) {
    if (e.target.id !== 'dbMargen') return;
    var lbl = document.getElementById('dbMargenVal'); if (lbl) lbl.textContent = e.target.value + '%';
  });
  document.addEventListener('change', function (e) {
    if (e.target.id !== 'dbMargen') return;
    state.margenEst = +e.target.value;
    try { localStorage.setItem(MARGEN_KEY, state.margenEst); } catch (x) {}
    if (state.tab === 'analisis') renderPane('analisis');
  });

  var RENDER = { recepcion: paneRecepcion, optometria: paneOptometria, inventario: paneInventario, pos: panePos, administracion: paneAdministracion, analisis: paneAnalisis };

  /* ---------------- animación de entrada ---------------- */
  function countUp(el) {
    var to = +el.getAttribute('data-count') || 0, f = el.getAttribute('data-fmt');
    if (reduce || !to) { el.textContent = fmtVal(to, f); return; }
    var t0 = null, dur = 750;
    (function step(now) {
      if (!t0) t0 = now;
      var k = Math.min(1, (now - t0) / dur), e = 1 - Math.pow(1 - k, 3);
      var v = to * e;
      el.textContent = fmtVal(f === 'num' ? Math.round(v) : v, f);
      if (k < 1) requestAnimationFrame(step);
    })(performance.now());
  }
  function animateIn(pane) {
    pane.classList.remove('is-in');
    pane.querySelectorAll('[data-count]').forEach(function (el) { el.textContent = fmtVal(0, el.getAttribute('data-fmt')); });
    void pane.offsetWidth;
    requestAnimationFrame(function () {
      pane.classList.add('is-in');
      pane.querySelectorAll('[data-count]').forEach(countUp);
    });
  }

  // Pestañas que todavía no tienen contenido (se irán llenando).
  var PRONTO = {
    estadisticas: 'Aquí van a ir las estadísticas.',
    contabilidad: 'Aquí va a ir la contabilidad.'
  };
  function sinPeriodo(tab) { return tab === 'administracion' || tab === 'marketing' || !!PRONTO[tab]; }
  function xpEnd(tab) { state.xp[tab] = XP; XP = null; syncXp(); ponerLogos(); }
  function renderPane(tab, animate) {
    var pane = document.querySelector('.db-pane[data-pane="' + tab + '"]');
    XP = { kpis: [], cards: [], pend: [] };
    if (PRONTO[tab]) {
      pane.innerHTML = '<div class="db-card is-wide"><div class="db-empty db-pronto"><b>Próximamente</b>' + esc(PRONTO[tab]) + '</div></div>';
      if (animate !== false) animateIn(pane);
      return;
    }
    if (tab === 'administracion') {
      // Va aparte: nómina (hoy) y aguinaldo del año; no depende del periodo.
      if (!state.adm || state.adm.anio !== state.admAnio) { loadAdm(); return; }
      pane.innerHTML = paneAdministracion(state.adm); xpEnd(tab);
      if (animate !== false) animateIn(pane);
      return;
    }
    if (tab === 'marketing') {
      // Va aparte: es la clientela de hoy, no depende del periodo. Se
      // vuelve a pedir si ya pasaron más de 5 minutos.
      if (!state.mkt || Date.now() - state.mktAt > 5 * 60 * 1000) { loadMkt(); if (!state.mkt) return; }
      pane.innerHTML = paneMarketing(state.mkt); xpEnd(tab);
      if (animate !== false) animateIn(pane);
      return;
    }
    if (!state.data) return;
    // Análisis financiero necesita la nómina (Administración).
    if (tab === 'analisis' && (!state.adm || state.adm.anio !== state.admAnio)) { loadAdm(); return; }
    pane.innerHTML = RENDER[tab](state.data); xpEnd(tab);
    pane.setAttribute('data-for', state.data.desde + state.data.hasta);
    if (animate !== false) animateIn(pane);
  }

  /* ---------------- pestañas ---------------- */
  function showTab(tab, dir) {
    state.tab = tab;
    tabsSeg.querySelectorAll('button').forEach(function (b) {
      var on = b.getAttribute('data-tab') === tab;
      b.classList.toggle('is-on', on); b.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    moveTabs();
    document.querySelectorAll('.db-pane').forEach(function (p) {
      var on = p.getAttribute('data-pane') === tab;
      p.hidden = !on;
      p.classList.toggle('is-on', on);
      p.classList.remove('is-enter-l', 'is-enter-r');
      if (on && dir && !reduce) { void p.offsetWidth; p.classList.add(dir > 0 ? 'is-enter-r' : 'is-enter-l'); }
    });
    // El periodo no aplica a Administración (nómina de hoy, aguinaldo por año).
    $('dbPeriodWrap').hidden = sinPeriodo(tab);
    syncXp();
    if (state.data || sinPeriodo(tab)) renderPane(tab);
    try { history.replaceState(null, '', '#' + tab); } catch (e) {}
  }
  tabsSeg.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-tab]');
    if (!b) return;
    var t = b.getAttribute('data-tab');
    pop(b);
    if (t === state.tab) return;
    showTab(t, TABS.indexOf(t) - TABS.indexOf(state.tab));
  });
  tabsSeg.addEventListener('keydown', function (e) {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
    var i = TABS.indexOf(state.tab) + (e.key === 'ArrowRight' ? 1 : -1);
    if (i < 0 || i >= TABS.length) return;
    e.preventDefault();
    showTab(TABS[i], e.key === 'ArrowRight' ? 1 : -1);
    tabsSeg.querySelector('button[data-tab="' + TABS[i] + '"]').focus();
  });

  /* ---------------- carga ---------------- */
  function skeleton() {
    var pane = document.querySelector('.db-pane[data-pane="' + state.tab + '"]');
    if (pane.innerHTML.trim()) { $('dbStage').classList.add('is-loading'); return; }
    var k = ''; for (var i = 0; i < 10; i++) k += '<div class="db-kpi db-skel"></div>';
    pane.innerHTML = '<div class="db-kpis">' + k + '</div><div class="db-card is-wide db-skel db-skel-chart"></div>';
  }

  var lastLoad = 0;
  // silent = actualización en vivo: sin esqueleto, se cambian los números ahí mismo.
  function load(silent) {
    if (IS_AUX) { loadAdm(); return; }
    var r = rangeFor(state.period);
    state.desde = r.desde; state.hasta = r.hasta;
    var seq = ++state.seq;
    lastLoad = Date.now();
    if (!silent || !state.data) { $('dbError').hidden = true; skeleton(); silent = false; }
    fetch('/api/admin/dashboard?desde=' + r.desde + '&hasta=' + r.hasta, { credentials: 'same-origin', headers: { Accept: 'application/json' }, cache: 'no-store' })
      .then(function (res) { return res.json().then(function (j) { if (!res.ok) throw new Error(j.error || 'No se pudo cargar.'); return j; }); })
      .then(function (d) {
        if (seq !== state.seq) return;
        state.data = d;
        $('dbError').hidden = true;
        var y = window.pageYOffset;
        $('dbCaption').innerHTML = '<b>' + esc(cap(rangoTxt(d.desde, d.hasta))) + '</b> · comparado con ' + esc(rangoTxt(d.prev_desde, d.prev_hasta));
        document.querySelectorAll('.db-pane').forEach(function (p) { if (p.getAttribute('data-pane') !== state.tab) p.innerHTML = ''; });
        if (!sinPeriodo(state.tab)) renderPane(state.tab);
        if (silent) window.scrollTo(0, y);
      })
      .catch(function (err) {
        if (seq !== state.seq) return;
        if (silent || !navigator.onLine) { syncOnline(); return; } // en vivo: se quedan los números que ya había
        $('dbError').textContent = err.message || 'No se pudo cargar el dashboard.';
        $('dbError').hidden = false;
        $('dbCaption').textContent = '';
      })
      .finally(function () {
        if (seq !== state.seq) return;
        $('dbStage').classList.remove('is-loading');
      });
  }

  periodSeg.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-period]');
    if (!b) return;
    pop(b);
    var p = b.getAttribute('data-period');
    if (p === state.period && p !== 'rango') return;
    state.period = p;
    try { localStorage.setItem('dbPeriod', p); } catch (err) {}
    if (p === 'rango') {
      if (!$('dbDesde').value) $('dbDesde').value = state.desde;
      if (!$('dbHasta').value) $('dbHasta').value = state.hasta;
    }
    syncPeriod();
    load();
  });
  ['dbDesde', 'dbHasta'].forEach(function (id) {
    $(id).addEventListener('change', function () { if (state.period === 'rango') load(); });
  });

  if (window.AvDate) {
    window.AvDate.enhance($('dbDesde'));
    window.AvDate.enhance($('dbHasta'), { align: 'end' });
    if (window.AvDate.pair) window.AvDate.pair($('dbDesde'), $('dbHasta'));
  }

  /* ---------- Tiempo real ----------
     El servidor avisa (GET /api/admin/dashboard/eventos) cuando cambia una
     cita, una venta, un abono, la caja o el inventario, y aquí se vuelven
     a pedir los datos sin parpadeo. Respaldo: si el aviso no llega (la
     conexión se cayó), se revisa cada minuto mientras la pestaña se ve.
     Sin internet se muestra el aviso y al volver se actualiza solo. */
  var es = null, liveTimer = null;
  function liveLoad() {
    if (!navigator.onLine || document.visibilityState !== 'visible') return;
    clearTimeout(liveTimer);
    liveTimer = setTimeout(function () { load(true); }, 250);
  }
  function connect() {
    if (!window.EventSource || es || IS_AUX) return;
    es = new EventSource('/api/admin/dashboard/eventos');
    es.addEventListener('dashboard', liveLoad);
    es.onerror = function () {
      // El navegador reintenta solo; si el servidor la cerró, se abre otra.
      if (es && es.readyState === 2) { es = null; setTimeout(connect, 5000); }
    };
  }
  function syncOnline() {
    var off = !navigator.onLine;
    var b = $('dbOffline');
    if (b.hidden !== !off) { b.hidden = !off; if (off) pop(b); }
  }
  window.addEventListener('offline', syncOnline);
  window.addEventListener('online', function () { syncOnline(); if (!es) connect(); load(true); });
  document.addEventListener('visibilitychange', function () {
    if (document.visibilityState === 'visible' && Date.now() - lastLoad > 20 * 1000) load(true);
  });
  setInterval(function () {
    if (document.visibilityState === 'visible' && navigator.onLine && Date.now() - lastLoad > 60 * 1000 && (!es || es.readyState !== 1)) load(true);
  }, 15 * 1000);
  syncOnline();
  connect();

  /* =======================================================
     EXPORTAR: toda la pestaña (botón de arriba) o una tarjeta
     (su propio botón). Excel = una hoja por sección; CSV = todo en
     un archivo, por secciones; PDF = tablas con título.
     ======================================================= */
  var LIBS = {
    xlsx: 'https://cdnjs.cloudflare.com/ajax/libs/xlsx/0.18.5/xlsx.full.min.js',
    jspdf: 'https://cdnjs.cloudflare.com/ajax/libs/jspdf/2.5.1/jspdf.umd.min.js',
    autotable: 'https://cdnjs.cloudflare.com/ajax/libs/jspdf-autotable/3.8.2/jspdf.plugin.autotable.min.js'
  };
  var libLoaded = {};
  function loadScript(src) {
    if (libLoaded[src]) return libLoaded[src];
    libLoaded[src] = new Promise(function (res, rej) {
      var s = document.createElement('script');
      s.src = src; s.async = true; s.onload = res;
      s.onerror = function () { libLoaded[src] = null; rej(new Error('No se pudo cargar una librería (¿sin internet?).')); };
      document.head.appendChild(s);
    });
    return libLoaded[src];
  }
  function tabLabel(tab) { var b = tabsSeg.querySelector('[data-tab="' + tab + '"] span'); return b ? b.textContent.trim() : tab; }
  function xpPeriodo(tab) {
    if (tab === 'administracion') return 'Año ' + state.admAnio;
    if (tab === 'marketing') return 'Clientela al ' + new Date().toLocaleDateString('es-MX', { day: 'numeric', month: 'long', year: 'numeric' });
    return state.data ? cap(rangoTxt(state.data.desde, state.data.hasta)) : '';
  }
  function slug(s) { return String(s).normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, ''); }
  // Junta lo registrado de la pestaña (o de una tarjeta) en secciones.
  function xpDoc(tab, ci) {
    var x = state.xp[tab];
    if (!x) return null;
    var secs = [];
    if (ci == null && x.kpis.length) secs.push({ title: 'Indicadores', note: '', head: ['Indicador', 'Valor', 'Detalle'], rows: x.kpis });
    (ci == null ? x.cards : [x.cards[ci]]).forEach(function (c) {
      if (!c) return;
      c.tables.forEach(function (t, i) {
        if (!t.rows.length) return;
        secs.push({ title: c.title + (c.tables.length > 1 ? ' (' + (i + 1) + ')' : ''), note: c.note, head: t.head, rows: t.rows });
      });
    });
    if (!secs.length) return null;
    var titulo = 'Dashboard · ' + tabLabel(tab) + (ci != null && x.cards[ci] ? ' · ' + x.cards[ci].title : '');
    var periodo = xpPeriodo(tab);
    return { titulo: titulo, periodo: periodo, secs: secs, archivo: slug('dashboard ' + tabLabel(tab) + (ci != null && x.cards[ci] ? ' ' + x.cards[ci].title : '') + ' ' + periodo) };
  }
  function bajar(blob, name) {
    var a = document.createElement('a');
    a.href = URL.createObjectURL(blob); a.download = name;
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(function () { URL.revokeObjectURL(a.href); }, 1500);
  }
  function xpCSV(D) {
    var q = function (v) { v = v == null ? '' : String(v); return /[",\n;]/.test(v) ? '"' + v.replace(/"/g, '""') + '"' : v; };
    var L = [[D.titulo], [D.periodo], []];
    D.secs.forEach(function (s) { L.push([s.title]); L.push(s.head); s.rows.forEach(function (r) { L.push(r); }); L.push([]); });
    // BOM para que Excel abra bien los acentos.
    bajar(new Blob(['\ufeff' + L.map(function (r) { return r.map(q).join(','); }).join('\r\n')], { type: 'text/csv;charset=utf-8' }), D.archivo + '.csv');
  }
  function xpXLSX(D) {
    return loadScript(LIBS.xlsx).then(function () {
      var X = window.XLSX, wb = X.utils.book_new(), used = {};
      D.secs.forEach(function (s) {
        var aoa = [[s.title], [D.periodo]].concat(s.note ? [[s.note]] : []).concat([[]], [s.head], s.rows);
        var ws = X.utils.aoa_to_sheet(aoa);
        ws['!cols'] = s.head.map(function (h, j) {
          var w = Math.max(String(h).length, ...s.rows.map(function (r) { return String(r[j] == null ? '' : r[j]).length; }));
          return { wch: Math.min(60, Math.max(10, w + 2)) };
        });
        // Excel no acepta [ ] : * ? / \ en el nombre de la hoja y máximo 31 letras.
        var name = s.title.replace(/[\[\]:*?\/\\]/g, '').replace(/\s+/g, ' ').trim().slice(0, 31) || 'Hoja', base = name, k = 2;
        while (used[name.toLowerCase()]) name = base.slice(0, 28) + ' ' + (k++);
        used[name.toLowerCase()] = 1;
        X.utils.book_append_sheet(wb, ws, name);
      });
      X.writeFile(wb, D.archivo + '.xlsx');
    });
  }
  function xpPDF(D) {
    return loadScript(LIBS.jspdf).then(function () { return loadScript(LIBS.autotable); }).then(function () {
      var doc = new window.jspdf.jsPDF({ unit: 'pt', format: 'letter' }), W = doc.internal.pageSize.getWidth(), H = doc.internal.pageSize.getHeight(), M = 40;
      doc.setFont('helvetica', 'bold'); doc.setFontSize(16); doc.setTextColor(4, 28, 255); doc.text('Avante Optics', M, 46);
      doc.setTextColor(20); doc.setFontSize(12.5); doc.text(D.titulo, M, 66);
      doc.setFont('helvetica', 'normal'); doc.setFontSize(9.5); doc.setTextColor(110); doc.text(D.periodo, M, 81);
      var y = 100;
      D.secs.forEach(function (s) {
        if (y > H - 110) { doc.addPage(); y = 50; }
        doc.setFont('helvetica', 'bold'); doc.setFontSize(11); doc.setTextColor(20); doc.text(s.title, M, y);
        y += 6;
        if (s.note) {
          doc.setFont('helvetica', 'normal'); doc.setFontSize(8.5); doc.setTextColor(120);
          var ln = doc.splitTextToSize(s.note, W - M * 2); doc.text(ln, M, y + 9); y += ln.length * 10 + 2;
        }
        // Columnas de puros números: a la derecha (encabezado incluido).
        var numCol = s.head.map(function (h, j) { return s.rows.every(function (r) { return typeof r[j] === 'number' || /^-?[\d.,]+%?$|^—$/.test(String(r[j])); }) && j > 0; });
        doc.autoTable({
          startY: y + 4, head: [s.head], body: s.rows, margin: { left: M, right: M },
          styles: { fontSize: 8.5, cellPadding: 4, overflow: 'linebreak' },
          headStyles: { fillColor: [4, 28, 255], textColor: 255 },
          alternateRowStyles: { fillColor: [245, 246, 255] },
          didParseCell: function (h) { if (numCol[h.column.index]) h.cell.styles.halign = 'right'; }
        });
        y = doc.lastAutoTable.finalY + 24;
      });
      var n = doc.internal.getNumberOfPages();
      for (var i = 1; i <= n; i++) { doc.setPage(i); doc.setFontSize(8); doc.setTextColor(150); doc.text('Página ' + i + ' de ' + n, W - M, H - 20, { align: 'right' }); }
      doc.save(D.archivo + '.pdf');
    });
  }
  /* ---------- HTML: la pestaña (o la tarjeta) tal como se ve, con sus
     gráficas, tooltips y animaciones. Es un solo archivo .html que abre
     sin internet (los estilos van adentro; solo las fuentes se piden). */
  function xpCSSText() {
    var css = [], links = [];
    Array.prototype.forEach.call(document.styleSheets, function (sh) {
      try {
        var rules = sh.cssRules, t = [];
        for (var i = 0; i < rules.length; i++) t.push(rules[i].cssText);
        css.push(t.join('\n'));
      } catch (e) { if (sh.href) links.push(sh.href); }
    });
    return { css: css.join('\n'), links: links };
  }
  // Lo que corre dentro del archivo exportado (no usa nada de afuera).
  function xpRuntime() {
    var fM = new Intl.NumberFormat('es-MX', { style: 'currency', currency: 'MXN', minimumFractionDigits: 2, maximumFractionDigits: 2 });
    var fM0 = new Intl.NumberFormat('es-MX', { style: 'currency', currency: 'MXN', maximumFractionDigits: 0 });
    var fN = new Intl.NumberFormat('es-MX', { maximumFractionDigits: 0 });
    function fmt(v, f) {
      if (f === 'money') return Math.abs(v) >= 100000 ? fM0.format(v) : fM.format(v);
      if (f === 'pct') return Math.round(v) + '%';
      return fN.format(v);
    }
    function count(el) {
      var to = +el.getAttribute('data-count') || 0, f = el.getAttribute('data-fmt'), t0 = null;
      if (!to) { el.textContent = fmt(0, f); return; }
      (function step(now) {
        if (!t0) t0 = now;
        var k = Math.min(1, (now - t0) / 750), v = to * (1 - Math.pow(1 - k, 3));
        el.textContent = fmt(f === 'num' ? Math.round(v) : v, f);
        if (k < 1) requestAnimationFrame(step);
      })(performance.now());
    }
    function play() {
      var pane = document.querySelector('.db-pane');
      pane.classList.remove('is-in');
      pane.querySelectorAll('[data-count]').forEach(function (el) { el.textContent = fmt(0, el.getAttribute('data-fmt')); });
      void pane.offsetWidth;
      requestAnimationFrame(function () {
        pane.classList.add('is-in');
        pane.querySelectorAll('[data-count]').forEach(count);
      });
    }
    var tip = document.getElementById('dbTip');
    document.addEventListener('mousemove', function (e) {
      var t = e.target.closest && e.target.closest('[data-tip]');
      if (!t) { tip.classList.remove('is-on'); return; }
      tip.innerHTML = t.getAttribute('data-tip');
      tip.classList.add('is-on');
      var w = tip.offsetWidth, h = tip.offsetHeight;
      var x = Math.min(window.innerWidth - w - 10, Math.max(10, e.clientX - w / 2)), y = e.clientY - h - 14;
      if (y < 8) y = e.clientY + 18;
      tip.style.transform = 'translate(' + x + 'px,' + y + 'px)';
    });
    document.addEventListener('scroll', function () { tip.classList.remove('is-on'); }, true);
    document.getElementById('xpReplay').addEventListener('click', play);
    var tg = document.getElementById('xpTheme');
    tg.addEventListener('click', function () { document.body.classList.toggle('dark'); });
    play();
  }
  function xpHTML(D, tab, ci) {
    var pane = document.querySelector('.db-pane[data-pane="' + tab + '"]');
    if (!pane) throw new Error('No se encontró la pestaña.');
    var src = ci != null ? pane.querySelector('.db-card[data-xp="' + ci + '"]') : pane;
    if (!src) throw new Error('No se encontró la tarjeta.');
    var box = document.createElement('section');
    box.className = 'db-pane is-on';
    box.setAttribute('data-pane', tab);
    if (ci != null) box.appendChild(src.cloneNode(true));
    else Array.prototype.forEach.call(pane.childNodes, function (n) { box.appendChild(n.cloneNode(true)); });
    // Fuera lo que solo sirve en el sistema.
    box.querySelectorAll('.db-xp, .db-adm-head, .db-adm-link').forEach(function (n) { n.remove(); });
    box.querySelectorAll('input, select, textarea').forEach(function (n) { n.setAttribute('disabled', ''); });
    box.querySelectorAll('button').forEach(function (n) { n.setAttribute('tabindex', '-1'); n.style.cursor = 'default'; });
    box.querySelectorAll('a[href]').forEach(function (a) { a.setAttribute('href', new URL(a.getAttribute('href'), location.href).href); a.setAttribute('target', '_blank'); });
    box.querySelectorAll('img[src]').forEach(function (im) { im.setAttribute('src', new URL(im.getAttribute('src'), location.href).href); });
    box.querySelectorAll('[data-count]').forEach(function (el) { el.textContent = fmtVal(0, el.getAttribute('data-fmt')); });
    var st = xpCSSText();
    var gen = new Date().toLocaleString('es-MX', { day: 'numeric', month: 'long', year: 'numeric', hour: 'numeric', minute: '2-digit' });
    var extra = 'html,body{margin:0;min-height:100%;}body{background:var(--bg, #f6f7ff);}' +
      'body.dark{background:#0c0c0e;}' +
      '.xp-wrap{max-width:1240px;margin:0 auto;padding:28px 24px 56px;}' +
      '.xp-head{display:flex;justify-content:space-between;align-items:flex-end;gap:16px;flex-wrap:wrap;margin-bottom:22px;}' +
      '.xp-head small{display:block;font-size:11px;font-weight:800;letter-spacing:.08em;text-transform:uppercase;color:var(--accent,#041cff);}' +
      'body.dark .xp-head small{color:#9aa3ff;}' +
      '.xp-head h1{margin:4px 0 2px;font-family:var(--serif,Fraunces,serif);font-size:28px;font-weight:600;color:var(--ink);}' +
      '.xp-head p{margin:0;font-size:13px;color:var(--db-muted);}' +
      '.xp-actions{display:flex;gap:8px;}' +
      '.xp-actions button{height:36px;padding:0 14px;border-radius:100px;border:1.5px solid var(--line);background:var(--db-card);color:var(--ink);font:inherit;font-size:12.5px;font-weight:700;cursor:pointer;transition:border-color .2s,transform .2s;}' +
      '.xp-actions button:hover{border-color:var(--accent,#041cff);transform:translateY(-1px);}' +
      '.xp-foot{margin-top:28px;font-size:11.5px;color:var(--db-muted);text-align:center;}' +
      '';
    var html = '<!DOCTYPE html>\n<html lang="es"><head><meta charset="utf-8">' +
      '<meta name="viewport" content="width=device-width, initial-scale=1">' +
      '<title>' + esc(D.titulo + ' · ' + D.periodo) + '</title>' +
      st.links.map(function (h) { return '<link rel="stylesheet" href="' + esc(h) + '">'; }).join('') +
      '<style>' + st.css.replace(/<\/style/gi, '<\\/style') + '\n' + extra + '</style></head>' +
      '<body class="' + esc(document.body.className) + '">' +
      '<main class="cuenta-main db-page"><div class="xp-wrap">' +
        '<header class="xp-head"><div><small>Avante Optics</small><h1>' + esc(D.titulo.replace(/^Dashboard · /, '')) + '</h1>' +
          '<p>' + esc(D.periodo) + ' · generado el ' + esc(gen) + '</p></div>' +
          '<div class="xp-actions"><button type="button" id="xpTheme">Claro / oscuro</button><button type="button" id="xpReplay">Repetir animaciones</button></div></header>' +
        '<div class="db-stage">' + box.outerHTML + '</div>' +
        '<p class="xp-foot">Exportado desde el Dashboard de Avante Optics</p>' +
      '</div></main>' +
      '<div class="db-tip" id="dbTip" role="tooltip"></div>' +
      '<script>(' + xpRuntime.toString() + ')();<\/script></body></html>';
    bajar(new Blob([html], { type: 'text/html;charset=utf-8' }), D.archivo + '.html');
  }
  function exportar(fmt, tab, ci) {
    var D = xpDoc(tab, ci);
    if (!D) { $('dbError').textContent = 'No hay datos para exportar en esta pestaña.'; $('dbError').hidden = false; return; }
    var p;
    try {
      p = fmt === 'csv' ? Promise.resolve(xpCSV(D)) : fmt === 'html' ? Promise.resolve(xpHTML(D, tab, ci)) : fmt === 'xlsx' ? xpXLSX(D) : xpPDF(D);
    } catch (err) { p = Promise.reject(err); }
    p.catch(function (e) { $('dbError').textContent = e.message || 'No se pudo exportar.'; $('dbError').hidden = false; });
  }
  // El botón de arriba exporta la pestaña abierta; se apaga si no hay datos.
  function syncXp() {
    var b = $('dbXpTab'); if (!b) return;
    var x = state.xp[state.tab];
    b.querySelector('.db-xp-btn').disabled = !!PRONTO[state.tab] || !x || !(x.kpis.length || x.cards.some(function (c) { return c.tables.some(function (t) { return t.rows.length; }); }));
  }
  function cerrarXp(salvo) {
    document.querySelectorAll('.db-xp.is-open').forEach(function (m) { if (m !== salvo) { m.classList.remove('is-open'); m.querySelector('[data-xp-open]').setAttribute('aria-expanded', 'false'); } });
  }
  document.addEventListener('click', function (e) {
    var ob = e.target.closest('[data-xp-open]');
    if (ob) {
      var m = ob.closest('.db-xp'), on = !m.classList.contains('is-open');
      cerrarXp(m); m.classList.toggle('is-open', on); ob.setAttribute('aria-expanded', on ? 'true' : 'false');
      return;
    }
    var fb = e.target.closest('[data-xp-fmt]');
    if (fb) {
      var cardEl = fb.closest('.db-card[data-xp]');
      cerrarXp();
      exportar(fb.getAttribute('data-xp-fmt'), state.tab, cardEl ? +cardEl.getAttribute('data-xp') : null);
      return;
    }
    cerrarXp();
  });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') cerrarXp(); });

  /* Logos de Excel, CSV y PDF del bucket (clarito/logos/, los mismos de
     Clarito+). Si no cargan, se queda el cuadrito de color con el texto. */
  var LOGOS = { 'is-xlsx': 'logo-excel.webp', 'is-csv': 'logo-csv.png', 'is-pdf': 'logo-pdf.webp', 'is-html': 'logo-html.webp' }, logoOk = {};
  function ponerLogos() {
    Object.keys(LOGOS).forEach(function (k) {
      if (logoOk[k] === false) return;
      var src = '/media/clarito-logos/' + LOGOS[k];
      var aplicar = function () {
        Array.prototype.forEach.call(document.querySelectorAll('.db-xp-menu b.' + k + ':not(.has-logo)'), function (b) {
          b.classList.add('has-logo'); b.innerHTML = '<img src="' + src + '" alt="">';
        });
      };
      if (logoOk[k]) { aplicar(); return; }
      if (logoOk[k] === 0) return; // cargando: aplicar() corre al terminar
      logoOk[k] = 0;
      var im = new Image();
      im.onload = function () { logoOk[k] = true; aplicar(); };
      im.onerror = function () { logoOk[k] = false; };
      im.src = src;
    });
  }
  ponerLogos();

  syncPeriod();
  showTab(state.tab);
  requestAnimationFrame(function () { movePeriod(true); moveTabs(true); });
  load();
})();