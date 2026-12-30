/* =========================================================
   RECEPCIÓN / ADMIN → Clientes
   Lista de todos los clientes registrados del Punto de venta (buscador,
   filtros y resumen) y su ficha: datos, compras (con su ticket),
   créditos, citas, pedidos y exámenes de la vista. Se pueden registrar
   y editar; el crédito (días y límite) solo lo cambia el admin.
     GET  /api/receptionist/pos/clientes/directorio
     GET  /api/receptionist/pos/clientes/:id/perfil
     GET  /api/receptionist/pos/clientes/:id/creditos
     GET  /api/receptionist/pos/clientes/:id/actividad
     GET  /api/receptionist/pos/clientes/siguiente
     POST /api/receptionist/pos/clientes      PUT …/clientes/:id
     GET  /api/receptionist/pos/ventas/:folio  (ticket digital)
   ========================================================= */
(function () {
  'use strict';
  var page = document.getElementById('clPage');
  if (!page) return;
  var ADMIN = page.getAttribute('data-admin') === '1';
  function $(id) { return document.getElementById(id); }

  var mxn = new Intl.NumberFormat('es-MX', { style: 'currency', currency: 'MXN' });
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  var MESES_L = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  var CITA_ST = { pendiente: 'Pendiente', verificada: 'Por atender', cancelada: 'Cancelada', asistio: 'Asistió', no_asistio: 'No asistió' };

  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }
  function norm(s) { return String(s || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase(); }
  function round2(v) { return Math.round(v * 100) / 100; }
  function parts(iso) { var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(String(iso || '')); return m ? [+m[1], +m[2], +m[3]] : null; }
  function fechaCorta(iso) { var p = parts(iso); return p ? p[2] + ' ' + MESES[p[1] - 1] + ' ' + p[0] : '—'; }
  function fechaLarga(iso) { var p = parts(iso); return p ? p[2] + ' de ' + MESES_L[p[1] - 1] + ' de ' + p[0] : ''; }
  function hora12(hhmm) {
    var m = /^(\d{1,2}):(\d{2})/.exec(String(hhmm || ''));
    if (!m) return '';
    var h = +m[1], ap = h >= 12 ? 'p.m.' : 'a.m.';
    h = h % 12 || 12;
    return h + ':' + m[2] + ' ' + ap;
  }
  function initials(n) {
    var w = String(n || '').trim().split(/\s+/).filter(Boolean);
    return ((w[0] || '').charAt(0) + (w.length > 1 ? w[1].charAt(0) : '')).toUpperCase();
  }
  function edad(iso) {
    var p = parts(iso);
    if (!p) return '';
    var hoy = new Date(), a = hoy.getFullYear() - p[0];
    if (hoy.getMonth() + 1 < p[1] || (hoy.getMonth() + 1 === p[1] && hoy.getDate() < p[2])) a--;
    return a >= 0 && a < 130 ? a + ' años' : '';
  }
  function api(url, opt) {
    opt = opt || {};
    var init = { method: opt.method || 'GET', credentials: 'same-origin', headers: { Accept: 'application/json' } };
    if (opt.body) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(opt.body); }
    return fetch(url, init).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || 'No se pudo completar.');
        return d;
      });
    });
  }
  var toastEl = null;
  function toast(msg) {
    if (!toastEl) { toastEl = document.createElement('div'); toastEl.className = 'pos-toast'; document.body.appendChild(toastEl); }
    toastEl.textContent = msg;
    toastEl.classList.remove('is-on'); void toastEl.offsetWidth; toastEl.classList.add('is-on');
    clearTimeout(toastEl._t);
    toastEl._t = setTimeout(function () { toastEl.classList.remove('is-on'); }, 2600);
  }

  /* ---------- modales (varios abiertos a la vez: ficha → ticket / editar) ---------- */
  var openCount = 0;
  function openModal(m) { if (!m.classList.contains('open')) { m.classList.add('open'); openCount++; } document.body.style.overflow = 'hidden'; }
  function closeModal(m) {
    if (!m.classList.contains('open')) return;
    m.classList.remove('open');
    openCount = Math.max(0, openCount - 1);
    if (!openCount) document.body.style.overflow = '';
  }
  var MODALS = ['clTicketModal', 'clEditModal', 'clFichaModal'];
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    for (var i = 0; i < MODALS.length; i++) {
      var m = $(MODALS[i]);
      if (m.classList.contains('open')) { closeModal(m); return; }
    }
  });
  MODALS.forEach(function (id) {
    var m = $(id);
    m.addEventListener('mousedown', function (e) { if (e.target === m) closeModal(m); });
  });

  /* =======================================================
     LISTA
     ======================================================= */
  var all = [], hoy = '', filtro = '', q = '', shown = 120;
  var PAGE = 120;
  function mesDe(iso) { return String(iso || '').slice(0, 7); }
  function load() {
    $('clCaption').textContent = 'Cargando clientes…';
    return api('/api/receptionist/pos/clientes/directorio').then(function (d) {
      all = d.items || [];
      hoy = d.hoy || new Date().toISOString().slice(0, 10);
      all.forEach(function (c) {
        c._q = norm([c.numero, c.nombre, c.celular, c.correo, c.clave, c.empresa].join(' '));
      });
      renderStats();
      render();
    }).catch(function (err) {
      $('clCaption').textContent = '';
      $('clBody').innerHTML = '';
      $('clEmpty').hidden = false;
      $('clEmpty').textContent = err.message;
    });
  }
  function renderStats() {
    var mes = mesDe(hoy), nuevos = 0, clar = 0, con = 0, saldo = 0;
    all.forEach(function (c) {
      if (mesDe(c.creado) === mes) nuevos++;
      if (c.clave && c.clave !== 'FRECUENTE') clar++;
      if (c.saldo > 0) { con++; saldo += c.saldo; }
    });
    $('clStTotal').textContent = all.length.toLocaleString('es-MX');
    $('clStNuevos').textContent = nuevos.toLocaleString('es-MX');
    $('clStClarito').textContent = clar.toLocaleString('es-MX');
    $('clStConSaldo').textContent = con.toLocaleString('es-MX');
    $('clStSaldo').textContent = mxn.format(round2(saldo));
  }
  function pasa(c) {
    switch (filtro) {
      case 'saldo': if (!(c.saldo > 0)) return false; break;
      case 'vencido': if (!(c.vencido > 0)) return false; break;
      case 'nuevos': if (mesDe(c.creado) !== mesDe(hoy)) return false; break;
      case 'clarito': if (!c.clave || c.clave === 'FRECUENTE') return false; break;
      case 'sincompras': if (c.compras > 0) return false; break;
    }
    if (q) {
      var ws = q.split(/\s+/);
      for (var i = 0; i < ws.length; i++) if (ws[i] && c._q.indexOf(ws[i]) < 0) return false;
    }
    return true;
  }
  function claveTag(c) {
    if (!c.clave) return '';
    if (c.clave === 'FRECUENTE') return '<em class="pos-client-tag">Frecuente</em>';
    return '<em class="pos-client-tag cl-tag-clarito">Clarito+ ' + esc(c.clave) + '</em>';
  }
  function render() {
    var list = all.filter(pasa);
    var vis = list.slice(0, shown);
    $('clBody').innerHTML = vis.map(function (c, i) {
      var debe = c.saldo > 0
        ? '<span class="cl-debe' + (c.vencido > 0 ? ' is-overdue' : '') + '">' + mxn.format(c.saldo) + (c.vencido > 0 ? '<small>vencido</small>' : '') + '</span>'
        : '<span class="cl-dash">—</span>';
      return '<tr data-id="' + c.id + '" style="--i:' + Math.min(i, 14) + '">' +
        '<td class="cl-num">' + esc(c.numero) + '</td>' +
        '<td><div class="cl-who"><span class="pos-client-avatar is-set' + (c.clave ? ' is-vip' : '') + '">' + esc(initials(c.nombre)) + '</span>' +
          '<span><strong>' + esc(c.nombre) + '</strong><small>' + esc(c.celular || 'Sin teléfono') + (c.tipo === 'Empresa' && c.empresa ? ' · ' + esc(c.empresa) : '') +
            (c.titular_id && c.titular_nombre ? ' · ' + esc((c.parentesco || 'Persona') + ' de ' + c.titular_nombre) : '') +
            (c.personas ? ' · ' + c.personas + (c.personas === 1 ? ' persona' : ' personas') : '') + '</small></span>' + claveTag(c) + '</div></td>' +
        '<td class="num">' + (c.compras || '<span class="cl-dash">0</span>') + '</td>' +
        '<td class="num">' + (c.total > 0 ? mxn.format(c.total) : '<span class="cl-dash">—</span>') + '</td>' +
        '<td>' + (c.ultima ? fechaCorta(c.ultima) : '<span class="cl-dash">Nunca</span>') + '</td>' +
        '<td class="num">' + debe + '</td>' +
        '<td><span class="cl-reg">' + fechaCorta(c.creado) + '</span>' + (c.creado_por ? '<small class="cl-by">por ' + esc(c.creado_por) + '</small>' : '') + '</td>' +
      '</tr>';
    }).join('');
    $('clCaption').textContent = list.length === all.length
      ? all.length.toLocaleString('es-MX') + (all.length === 1 ? ' cliente' : ' clientes') + ' · el más reciente primero'
      : list.length.toLocaleString('es-MX') + ' de ' + all.length.toLocaleString('es-MX') + ' clientes';
    $('clEmpty').hidden = !!list.length;
    $('clEmpty').textContent = all.length ? 'Ningún cliente coincide con la búsqueda.' : 'Todavía no hay clientes registrados.';
    $('clMore').hidden = list.length <= shown;
    $('clMore').textContent = 'Ver más (' + (list.length - shown).toLocaleString('es-MX') + ' restantes)';
  }
  var qT = 0;
  $('clSearch').addEventListener('input', function () {
    clearTimeout(qT);
    var v = this.value;
    qT = setTimeout(function () { q = norm(v).trim(); shown = PAGE; render(); }, 120);
  });
  $('clFiltro').addEventListener('click', function (e) {
    var b = e.target.closest('[data-f]');
    if (!b) return;
    filtro = b.getAttribute('data-f');
    Array.prototype.forEach.call(this.querySelectorAll('[data-f]'), function (x) { x.classList.toggle('is-on', x === b); });
    shown = PAGE;
    render();
  });
  $('clMore').addEventListener('click', function () { shown += PAGE * 2; render(); });
  $('clBody').addEventListener('click', function (e) {
    var tr = e.target.closest('tr[data-id]');
    if (tr) openFicha(Number(tr.getAttribute('data-id')));
  });

  /* =======================================================
     FICHA
     ======================================================= */
  var ficha = $('clFichaModal'), cur = null, curPerfil = null, fichaSeq = 0;
  var tabsEl = $('clFTabs'), ind = tabsEl.querySelector('.pos-perfil-ind');
  tabsEl.classList.add('has-ind');
  function moveInd(instant) {
    var on = tabsEl.querySelector('[data-tab].is-on');
    if (!on || !on.offsetWidth) return;
    if (instant) ind.style.transition = 'none';
    ind.style.width = on.offsetWidth + 'px';
    ind.style.transform = 'translateX(' + on.offsetLeft + 'px)';
    if (instant) { void ind.offsetWidth; ind.style.transition = ''; }
    // En pantallas chicas las pestañas se deslizan: la elegida a la vista.
    if (on.scrollIntoView && tabsEl.scrollWidth > tabsEl.clientWidth) {
      try { on.scrollIntoView({ block: 'nearest', inline: 'center', behavior: instant ? 'auto' : 'smooth' }); } catch (x) {}
    }
  }
  window.addEventListener('resize', function () { moveInd(true); });
  function setTab(t, instant) {
    Array.prototype.forEach.call(tabsEl.querySelectorAll('[data-tab]'), function (b) { b.classList.toggle('is-on', b.getAttribute('data-tab') === t); });
    Array.prototype.forEach.call(ficha.querySelectorAll('[data-pane]'), function (p) { p.hidden = p.getAttribute('data-pane') !== t; });
    moveInd(instant);
  }
  tabsEl.addEventListener('click', function (e) {
    var b = e.target.closest('[data-tab]');
    if (b) setTab(b.getAttribute('data-tab'));
  });
  function pane(t) { return ficha.querySelector('[data-pane="' + t + '"]'); }
  function setN(t, n) { var s = tabsEl.querySelector('[data-n="' + t + '"]'); if (s) s.textContent = n ? '(' + n + ')' : ''; }
  var LOADING = '<p class="pos-perfil-loading">Cargando…</p>';

  function openFicha(id) {
    var c = all.filter(function (x) { return x.id === id; })[0];
    if (!c) return;
    var seq = ++fichaSeq;
    cur = c; curPerfil = null;
    $('clFAvatar').textContent = initials(c.nombre) || '?';
    $('clFAvatar').classList.toggle('is-vip', !!c.clave);
    $('clFName').textContent = c.nombre;
    $('clFSub').textContent = 'No. ' + c.numero + (c.creado ? ' · cliente desde el ' + fechaLarga(c.creado) : '') + (c.creado_por ? ' · lo registró ' + c.creado_por : '');
    $('clFTiles').innerHTML = '';
    ['compras', 'creditos', 'citas', 'pedidos', 'examenes', 'personas'].forEach(function (t) { setN(t, 0); pane(t).innerHTML = LOADING; });
    // Si es persona de otro cliente (hijo, esposa…): botón a su titular.
    var tb = $('clFTitular');
    tb.hidden = !(c.titular_id && c.titular_nombre);
    if (!tb.hidden) { tb.textContent = (c.parentesco || 'Persona') + ' de ' + c.titular_nombre + ' ›'; tb.setAttribute('data-id', c.titular_id); }
    loadPersonas(c, seq);
    pane('datos').innerHTML = LOADING;
    $('clFHc').hidden = true;
    openModal(ficha);
    setTab('datos', true);
    setTimeout(function () { moveInd(true); }, 60);

    api('/api/receptionist/pos/clientes/' + id + '/perfil').then(function (p) {
      if (seq !== fichaSeq) return;
      curPerfil = p;
      renderPerfil(p);
      moveInd(true);
    }).catch(function (err) {
      if (seq !== fichaSeq) return;
      pane('datos').innerHTML = '<p class="pos-perfil-empty">' + esc(err.message) + '</p>';
    });
    api('/api/receptionist/pos/clientes/' + id + '/creditos').then(function (d) {
      if (seq !== fichaSeq) return;
      renderCreditos(d.creditos || []);
      moveInd(true);
    }).catch(function (err) {
      if (seq !== fichaSeq) return;
      pane('creditos').innerHTML = '<p class="pos-perfil-empty">' + esc(err.message) + '</p>';
    });
    api('/api/receptionist/pos/clientes/' + id + '/actividad').then(function (d) {
      if (seq !== fichaSeq) return;
      renderCitas(d.citas || []);
      renderPedidos(d.pedidos || []);
      moveInd(true);
    }).catch(function (err) {
      if (seq !== fichaSeq) return;
      pane('citas').innerHTML = pane('pedidos').innerHTML = '<p class="pos-perfil-empty">' + esc(err.message) + '</p>';
    });
  }

  /* ---------- Personas (dependientes: a quién le compra lentes) ---------- */
  function loadPersonas(c, seq) {
    if (!window.AvanteDeps) { pane('personas').innerHTML = ''; return; }
    window.AvanteDeps.load(c.id).then(function (d) {
      if (seq !== fichaSeq) return;
      renderPersonas(c, d.dependientes || []);
      moveInd(true);
    }).catch(function (err) {
      if (seq !== fichaSeq) return;
      pane('personas').innerHTML = '<p class="pos-perfil-empty">' + esc(err.message) + '</p>';
    });
  }
  function renderPersonas(c, deps) {
    var D = window.AvanteDeps, yo = D.primerNombre(c.nombre);
    setN('personas', deps.length);
    var edadTxt = function (e) { return e >= 0 ? (e === 1 ? '1 año' : e + ' años') : ''; };
    var head = '<div class="cl-pp-head"><div class="cl-pp-title">' +
        '<strong>' + (deps.length ? (deps.length === 1 ? '1 persona' : deps.length + ' personas') : 'Sin personas') + '</strong>' +
        '<small>A quienes ' + esc(yo) + ' les compra lentes. En el Punto de venta se eligen en «¿Para quién son los lentes?».</small></div>' +
        '<button type="button" class="pos-for-add cl-pp-add" id="clDepAdd"><span class="pos-for-plus">+</span>Agregar persona</button></div>';
    var body = deps.length
      ? '<div class="cl-pp-list">' + deps.map(function (d, i) {
          var meta = [edadTxt(d.edad), 'No. ' + esc(d.numero), d.celular ? esc(d.celular) : ''].filter(Boolean).join(' · ');
          return '<div class="cl-pp-row" style="--i:' + i + '">' +
            '<span class="dep-av">' + esc(D.initials(d.nombre)) + '</span>' +
            '<div class="cl-pp-who"><strong>' + esc(d.nombre) + '</strong>' +
              '<div class="cl-pp-meta"><span class="cl-pp-par">' + esc(d.parentesco || 'Persona') + '</span><small>' + meta + '</small></div></div>' +
            '<div class="cl-pp-stat"><b>' + (d.compras || 0) + '</b><small>' + (d.compras === 1 ? 'compra' : 'compras') + '</small></div>' +
            '<button type="button" class="cl-pp-go" data-open-dep="' + d.id + '">Ver ficha <span aria-hidden="true">›</span></button>' +
          '</div>';
        }).join('') + '</div>'
      : '<div class="cl-pp-empty"><span class="dep-av">+</span><p>' + esc(yo) + ' todavía no tiene personas guardadas.<br><small>Agrega a sus hijos, esposa… o búscalos si ya están registrados.</small></p></div>';
    pane('personas').innerHTML = head + body;
    $('clDepAdd').addEventListener('click', function () {
      D.add(c).then(function () { loadPersonas(c, fichaSeq); load && load(); }).catch(function () {});
    });
    pane('personas').querySelectorAll('[data-open-dep]').forEach(function (b) {
      b.addEventListener('click', function () {
        var id = Number(b.getAttribute('data-open-dep'));
        if (all.some(function (x) { return x.id === id; })) openFicha(id);
      });
    });
  }
  $('clFTitular').addEventListener('click', function () {
    var id = Number(this.getAttribute('data-id'));
    if (id) openFicha(id);
  });

  function renderPerfil(p) {
    var c = p.cliente || {};
    var ventas = (p.ventas || []).filter(function (v) { return !v.cancelada; });
    var vencida = p.revision && p.revision < hoy;
    $('clFTiles').innerHTML =
      '<div class="pos-cr-card"><small>Compras</small><strong>' + ventas.length + '</strong></div>' +
      '<div class="pos-cr-card"><small>Total comprado</small><strong>' + mxn.format(p.total_compras || 0) + '</strong></div>' +
      '<div class="pos-cr-card"><small>Exámenes</small><strong>' + (p.examenes || []).length + '</strong></div>' +
      '<div class="pos-cr-card' + (vencida ? ' is-overdue' : '') + '"><small>Próxima revisión</small><strong>' + (p.revision ? (vencida ? 'Vencida · ' : '') + fechaCorta(p.revision) : '—') + '</strong></div>' +
      (c.saldo > 0 ? '<div class="pos-cr-card ' + (c.saldo_vencido > 0 ? 'is-overdue' : 'is-owes') + '"><small>Debe</small><strong>' + mxn.format(c.saldo) + '</strong></div>' : '');

    function row(label, v) { return '<div><dt>' + label + '</dt><dd' + (v ? '' : ' class="is-empty"') + '>' + (v ? esc(v) : 'Sin capturar') + '</dd></div>'; }
    var clave = !c.clave ? 'No es miembro' : c.clave === 'FRECUENTE' ? 'Cliente frecuente' : 'Clarito+ · ' + c.clave;
    pane('datos').innerHTML = '<dl class="pos-perfil-dl">' +
      row('Nombre', c.nombre) +
      row('Teléfono', c.celular) +
      row('Correo', c.correo) +
      row('Fecha de nacimiento', c.nacimiento ? fechaLarga(c.nacimiento) + (edad(c.nacimiento) ? ' (' + edad(c.nacimiento) + ')' : '') : '') +
      row('Dirección', c.direccion) +
      row('Particular o empresa', c.tipo === 'Empresa' ? 'Empresa' + (c.empresa ? ' · ' + c.empresa : '') : 'Particular') +
      row('Pasatiempo', c.pasatiempo) +
      row('Profesión', c.profesion) +
      row('Clave', clave) +
      row('Representante', c.representante) +
      row('Crédito', c.dias > 0 || c.limite > 0 ? (c.dias || 0) + ' días · límite ' + mxn.format(c.limite || 0) : 'Sin crédito') +
      '</dl>';

    var vs = p.ventas || [];
    setN('compras', ventas.length);
    pane('compras').innerHTML = vs.length
      ? '<p class="cl-hint">Toca una compra para ver su ticket.</p><div class="pos-perfil-table"><table><thead><tr><th>Ticket</th><th>Fecha</th><th>Productos</th><th class="num">Total</th></tr></thead><tbody>' +
        vs.map(function (v) {
          return '<tr class="cl-row-link' + (v.cancelada ? ' is-cancelled' : '') + '" data-folio="' + v.folio + '"><td><b>' + v.folio + '</b></td><td>' + fechaCorta(v.fecha) + '</td>' +
            '<td>' + esc(v.productos || '—') + (v.cancelada ? ' <span class="pos-cr-chip is-cancelled">Cancelada</span>' : v.credito > 0 ? ' <span class="pos-cr-chip">Crédito ' + mxn.format(v.credito) + '</span>' : '') + '</td>' +
            '<td class="num"><b>' + mxn.format(v.total) + '</b></td></tr>';
        }).join('') + '</tbody></table></div>'
      : '<p class="pos-perfil-empty">Todavía no tiene compras.</p>';

    var ex = p.examenes || [];
    setN('examenes', ex.length);
    var link = p.paciente_key ? '/receptionist/historial-clinico?paciente=' + encodeURIComponent(p.paciente_key) : '';
    $('clFHc').hidden = !link;
    if (link) $('clFHc').href = link;
    if (!ex.length) {
      pane('examenes').innerHTML = '<p class="pos-perfil-empty">No tiene exámenes de la vista con este nombre o teléfono.</p>';
    } else {
      var byYear = {}, years = [];
      ex.forEach(function (e) {
        var y = String(e.fecha).slice(0, 4);
        if (!byYear[y]) { byYear[y] = []; years.push(y); }
        byYear[y].push(e);
      });
      pane('examenes').innerHTML =
        '<p class="pos-perfil-rev">Revisión cada ' + (p.revision_meses === 12 || !p.revision_meses ? 'año' : p.revision_meses + ' meses') +
          (p.revision ? ' · le toca el <b>' + fechaLarga(p.revision) + '</b>' : '') + '</p>' +
        years.map(function (y) {
          return '<div class="pos-perfil-year"><h4>' + y + ' <small>' + byYear[y].length + (byYear[y].length === 1 ? ' examen' : ' exámenes') + '</small></h4>' +
            byYear[y].map(function (e) {
              return '<div class="pos-perfil-exam"><span>' + fechaLarga(String(e.fecha).slice(0, 10)) + '</span><small>' + (e.por ? 'por ' + esc(e.por) : '') + '</small></div>';
            }).join('') + '</div>';
        }).join('');
    }
  }

  function renderCreditos(list) {
    var abiertos = list.filter(function (c) { return c.saldo > 0; });
    setN('creditos', abiertos.length);
    if (!list.length) { pane('creditos').innerHTML = '<p class="pos-perfil-empty">No tiene créditos.</p>'; return; }
    pane('creditos').innerHTML = '<p class="cl-hint">Para abonar, elígelo en el Punto de venta → «Créditos y abonos».</p>' +
      '<div class="pos-perfil-table"><table><thead><tr><th>Ticket</th><th>Fecha</th><th>Vence</th><th class="num">Monto</th><th class="num">Abonado</th><th class="num">Debe</th></tr></thead><tbody>' +
      list.map(function (c) {
        var st = c.saldo <= 0 ? '<span class="pos-cr-chip is-paid">Pagado</span>' : c.vencido ? '<span class="pos-cr-chip is-overdue">Vencido</span>' : '';
        return '<tr class="cl-row-link" data-folio="' + c.folio + '"><td><b>' + c.folio + '</b></td><td>' + fechaCorta(c.fecha) + '</td><td>' + (c.vence ? fechaCorta(c.vence) : '—') + ' ' + st + '</td>' +
          '<td class="num">' + mxn.format(c.monto) + '</td><td class="num">' + mxn.format(c.abonado || 0) + '</td>' +
          '<td class="num"><b' + (c.saldo > 0 ? ' class="cl-debe-n' + (c.vencido ? ' is-overdue' : '') + '"' : '') + '>' + mxn.format(c.saldo) + '</b></td></tr>';
      }).join('') + '</tbody></table></div>';
  }

  function renderCitas(list) {
    var vigentes = list.filter(function (c) { return c.status !== 'cancelada'; });
    setN('citas', vigentes.length);
    if (!list.length) { pane('citas').innerHTML = '<p class="pos-perfil-empty">No tiene citas registradas con este cliente o su teléfono.</p>'; return; }
    pane('citas').innerHTML = '<div class="cl-list">' + list.map(function (c) {
      var fut = c.fecha >= hoy && c.status !== 'cancelada' && c.status !== 'asistio' && c.status !== 'no_asistio';
      return '<div class="cl-item' + (fut ? ' is-next' : '') + '">' +
        '<span class="cl-item-date"><b>' + fechaCorta(c.fecha) + '</b><small>' + esc(hora12(c.hora)) + '</small></span>' +
        '<span class="cl-st is-' + esc(c.status) + '">' + esc(CITA_ST[c.status] || c.status || '—') + '</span>' +
        (fut ? '<em class="cl-next">Próxima</em>' : '') +
      '</div>';
    }).join('') + '</div>';
  }

  function renderPedidos(list) {
    setN('pedidos', list.length);
    if (!list.length) { pane('pedidos').innerHTML = '<p class="pos-perfil-empty">No tiene pedidos (claves de rastreo).</p>'; return; }
    pane('pedidos').innerHTML = '<div class="cl-list">' + list.map(function (o) {
      var color = /^#[0-9a-f]{3,8}$/i.test(o.color || '') ? o.color : '';
      return '<div class="cl-item cl-row-link" data-folio="' + o.folio + '">' +
        '<span class="cl-item-date"><b>' + esc(o.code || 'Sin clave') + '</b><small>' + fechaCorta(o.fecha) + ' · ticket ' + o.folio + '</small></span>' +
        (o.express ? '<em class="cl-express">Express</em>' : '') +
        '<span class="cl-st"' + (color ? ' style="--c:' + color + '"' : '') + '>' + esc(o.label || o.status || '—') + '</span>' +
      '</div>';
    }).join('') + '</div>';
  }

  // Ticket digital de una compra / crédito / pedido.
  var ticketModal = $('clTicketModal');
  ficha.addEventListener('click', function (e) {
    var r = e.target.closest('.cl-row-link[data-folio]');
    if (!r) return;
    var folio = r.getAttribute('data-folio');
    $('clTicketTitle').textContent = 'Ticket ' + folio;
    $('clTicketFrame').src = 'about:blank';
    $('clTicketPop').hidden = true;
    openModal(ticketModal);
    api('/api/receptionist/pos/ventas/' + folio).then(function (d) {
      if (!d.ticket_url) throw new Error('Esta venta no tiene ticket digital.');
      // El ticket combina con el tema del panel (si no, sigue el del sistema).
      var tema = document.body.classList.contains('dark') ? 'oscuro' : 'claro';
      $('clTicketFrame').src = d.ticket_url + (d.ticket_url.indexOf('?') < 0 ? '?' : '&') + 'tema=' + tema;
      $('clTicketPop').href = d.ticket_url;
      $('clTicketPop').hidden = false;
    }).catch(function (err) { closeModal(ticketModal); toast(err.message); });
  });
  $('clTicketClose').addEventListener('click', function () { closeModal(ticketModal); });
  $('clFClose').addEventListener('click', function () { closeModal(ficha); });
  $('clFOk').addEventListener('click', function () { closeModal(ficha); });
  $('clFEdit').addEventListener('click', function () {
    if (curPerfil && curPerfil.cliente) openEdit(curPerfil.cliente);
    else toast('Espera a que cargue su perfil.');
  });

  /* =======================================================
     NUEVO / EDITAR
     ======================================================= */
  var editModal = $('clEditModal'), editing = null, saving = false;
  function setTipo(t) {
    Array.prototype.forEach.call($('ceTipo').querySelectorAll('[data-tipo]'), function (b) { b.classList.toggle('is-on', b.getAttribute('data-tipo') === t); });
    $('ceEmpresaWrap').hidden = t !== 'Empresa';
  }
  function tipoActual() { var b = $('ceTipo').querySelector('.is-on'); return b ? b.getAttribute('data-tipo') : 'Particular'; }
  $('ceTipo').addEventListener('click', function (e) {
    var b = e.target.closest('[data-tipo]');
    if (b) { setTipo(b.getAttribute('data-tipo')); if (b.getAttribute('data-tipo') === 'Empresa') $('ceEmpresa').focus(); }
  });
  $('ceCelular').addEventListener('input', function () { this.value = this.value.replace(/\D/g, '').slice(0, 10); });
  function setNac(v) {
    var el = $('ceNacimiento');
    el.value = v || '';
    el.dispatchEvent(new Event('change', { bubbles: true }));
  }
  function openEdit(c) {
    editing = c || null;
    $('clEditTitle').textContent = c ? 'Editar cliente' : 'Nuevo cliente';
    $('ceSave').textContent = c ? 'Guardar cambios' : 'Guardar cliente';
    $('ceError').textContent = '';
    $('ceNumero').value = c ? c.numero : '';
    $('ceClave').value = c ? (c.clave || '') : '';
    $('ceNombre').value = c ? c.nombre : '';
    $('ceCelular').value = c ? (c.celular || '') : '';
    $('ceCorreo').value = c ? (c.correo || '') : '';
    setNac(c ? c.nacimiento : '');
    $('ceRepresentante').value = c ? (c.representante || '') : '';
    $('ceDireccion').value = c ? (c.direccion || '') : '';
    setTipo(c && c.tipo === 'Empresa' ? 'Empresa' : 'Particular');
    $('ceEmpresa').value = c ? (c.empresa || '') : '';
    $('cePasatiempo').value = c ? (c.pasatiempo || '') : '';
    $('ceProfesion').value = c ? (c.profesion || '') : '';
    $('ceDias').value = c && c.dias ? c.dias : '';
    $('ceLimite').value = c && c.limite ? c.limite : '';
    // El crédito solo lo cambia el admin (recepción lo ve, sin editar).
    $('ceDias').disabled = $('ceLimite').disabled = !ADMIN;
    $('ceCreditoNote').textContent = ADMIN ? 'opcional' : 'solo lo cambia el admin';
    $('ceCreditoWrap').classList.toggle('is-locked', !ADMIN);
    openModal(editModal);
    if (!c) {
      api('/api/receptionist/pos/clientes/siguiente').then(function (d) { if (!editing && !$('ceNumero').value) $('ceNumero').value = d.numero || ''; }).catch(function () {});
    }
    setTimeout(function () { (c ? $('ceNombre') : $('ceNombre')).focus(); }, 80);
  }
  $('clNewBtn').addEventListener('click', function () { openEdit(null); });
  $('clEditClose').addEventListener('click', function () { closeModal(editModal); });
  $('ceCancel').addEventListener('click', function () { closeModal(editModal); });
  $('clEditForm').addEventListener('submit', function (e) {
    e.preventDefault();
    if (saving) return;
    var body = {
      numero: $('ceNumero').value.trim(),
      clave: $('ceClave').value.trim().toUpperCase(),
      nombre: $('ceNombre').value.trim(),
      celular: $('ceCelular').value.trim(),
      correo: $('ceCorreo').value.trim(),
      nacimiento: $('ceNacimiento').value || '',
      representante: $('ceRepresentante').value.trim(),
      direccion: $('ceDireccion').value.trim(),
      tipo: tipoActual(),
      empresa: $('ceEmpresa').value.trim(),
      pasatiempo: $('cePasatiempo').value.trim(),
      profesion: $('ceProfesion').value.trim(),
      dias: parseInt($('ceDias').value, 10) || 0,
      limite: round2(parseFloat($('ceLimite').value) || 0)
    };
    // Recepción no cambia el crédito: se manda el que ya tenía.
    if (!ADMIN) { body.dias = editing ? (editing.dias || 0) : 0; body.limite = editing ? (editing.limite || 0) : 0; }
    if (!body.numero) { $('ceError').textContent = 'Escribe el No. de cliente.'; $('ceNumero').focus(); return; }
    if (!body.nombre) { $('ceError').textContent = 'Escribe el nombre del cliente.'; $('ceNombre').focus(); return; }
    if (body.celular && body.celular.length !== 10) { $('ceError').textContent = 'El teléfono debe tener 10 dígitos.'; $('ceCelular').focus(); return; }
    saving = true;
    $('ceSave').disabled = true;
    $('ceError').textContent = '';
    var wasEdit = !!editing, editId = editing ? editing.id : 0;
    api('/api/receptionist/pos/clientes' + (wasEdit ? '/' + editId : ''), { method: wasEdit ? 'PUT' : 'POST', body: body }).then(function (d) {
      closeModal(editModal);
      toast(wasEdit ? 'Cambios guardados.' : 'Cliente registrado.');
      var id = d.item && d.item.id;
      return load().then(function () {
        if (id && (wasEdit ? ficha.classList.contains('open') : true)) openFicha(id);
      });
    }).catch(function (err) {
      $('ceError').textContent = err.message;
    }).finally(function () { saving = false; $('ceSave').disabled = false; });
  });

  load();
})();