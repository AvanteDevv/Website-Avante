/* =========================================================
   ADMIN · FACTURACIÓN — solicitudes que llegan de /facturacion
     GET    /api/admin/facturacion
     PATCH  /api/admin/facturacion/:id/estado {estado}
     DELETE /api/admin/facturacion/:id
     GET    /admin/facturacion/:id/ticket   (?descargar=1)
   En el detalle, cada dato fiscal se copia con un toque (para
   pegarlo en el sistema de facturación).
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
  function norm(s) { return String(s || '').toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, ''); }
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  function fecha(s, corta) {
    var m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(s || '');
    if (!m) return '—';
    var h = +m[4], ap = h < 12 ? 'am' : 'pm';
    return (+m[3]) + ' ' + MESES[+m[2] - 1] + (corta ? '' : ' ' + m[1]) + ' · ' + ((h % 12) || 12) + ':' + m[5] + ' ' + ap;
  }
  function iniciales(n) { return String(n || '?').split(/\s+/).filter(Boolean).slice(0, 2).map(function (w) { return w.charAt(0).toUpperCase(); }).join(''); }
  function kb(n) { return n >= 1048576 ? (n / 1048576).toFixed(1).replace('.0', '') + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'; }
  var ESTADOS = { pendiente: 'Pendiente', facturada: 'Facturada' };
  function esImg(t) { return /^image\/(jpeg|png|webp)$/.test(t || ''); }

  function api(url, method, body) {
    return fetch(url, {
      method: method || 'GET', credentials: 'same-origin', cache: 'no-store',
      headers: body ? { 'Content-Type': 'application/json', Accept: 'application/json' } : { Accept: 'application/json' },
      body: body ? JSON.stringify(body) : undefined
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) throw new Error(j.error || 'No se pudo completar.');
        return j;
      });
    });
  }
  var toastT;
  function toast(msg) {
    var t = $('vacToast'); if (!t) return;
    t.textContent = msg; t.classList.add('is-on');
    clearTimeout(toastT); toastT = setTimeout(function () { t.classList.remove('is-on'); }, 2600);
  }

  var items = [], filtro = '', q = '';
  var body = $('facBody');

  function stats() {
    var pend = items.filter(function (f) { return f.estado === 'pendiente'; }).length;
    $('facStatTotal').textContent = items.length;
    $('facStatPend').textContent = pend;
    $('facStatFac').textContent = items.length - pend;
    $('facSub').textContent = (items.length === 1 ? '1 recibida' : items.length + ' recibidas') + (pend ? ' · ' + pend + (pend === 1 ? ' pendiente' : ' pendientes') : '');
  }

  var ICO_IMG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/></svg>';
  var ICO_PDF = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/></svg>';

  function render() {
    stats();
    var words = norm(q).split(/\s+/).filter(Boolean);
    var list = items.filter(function (f) {
      if (filtro && f.estado !== filtro) return false;
      var hay = norm(f.nombre + ' ' + f.rfc + ' ' + f.correo + ' #' + f.id + ' ' + f.id + ' ' + f.regimen + ' ' + f.regimen_nombre + ' ' + (f.forma_label || '') + ' ' + (f.ticket_folio || ''));
      return words.every(function (w) { return hay.indexOf(w) !== -1; });
    });
    if (!list.length) {
      body.innerHTML = '<tr><td colspan="7" class="vac-empty">' + (items.length
        ? 'No hay solicitudes que coincidan.'
        : 'Todavía no llegan solicitudes. Aparecen aquí cuando un cliente pide su factura desde la página de Facturación.') + '</td></tr>';
      return;
    }
    body.innerHTML = list.map(function (f, i) {
      var pend = f.estado === 'pendiente';
      return '<tr data-id="' + f.id + '" class="' + (pend ? 'is-new' : '') + '" style="--i:' + i + '">' +
        '<td class="p-cand"><div class="post-cand"><span class="post-avatar">' + esc(iniciales(f.nombre)) + '</span><div><b>' + esc(f.nombre) + '</b><small>' + esc(f.correo) + '</small></div></div></td>' +
        '<td class="f-rfc"><span class="fac-rfc-tag">' + esc(f.rfc) + '</span><small class="fac-folio">Folio #' + f.id + '</small></td>' +
        '<td class="f-reg"><div class="vac-cell-title fac-reg-cell"><b>' + esc(f.regimen) + '</b><small>' + esc(f.regimen_nombre) + '</small></div></td>' +
        '<td class="f-tk">' + (f.tiene_ticket
          ? '<a class="post-cv-btn" href="/admin/facturacion/' + f.id + '/ticket" target="_blank" rel="noopener" data-tk>' + (esImg(f.ticket_tipo) ? ICO_IMG : ICO_PDF) + 'Ver ticket</a>'
          : f.ticket_folio
            ? '<span class="fac-num-tag" title="No subió foto: escribió el número de ticket"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9h16M4 15h16M10 3 8 21M16 3l-2 18"/></svg>' + esc(f.ticket_folio) + '</span>'
            : '<span class="post-cv-none" title="El ticket llegó solo al correo">En el correo</span>') + '</td>' +
        '<td class="p-est"><span class="post-badge fac-badge is-' + esc(f.estado) + '">' + esc(ESTADOS[f.estado] || f.estado) + '</span></td>' +
        '<td class="p-fecha"><span class="post-fecha">' + fecha(f.created_at) + '</span></td>' +
        '<td class="p-act"><div class="row-menu">' +
          '<button type="button" class="row-menu-btn" aria-label="Más acciones" aria-haspopup="true" aria-expanded="false"><svg viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="19" cy="12" r="2"/></svg></button>' +
          '<div class="row-menu-dropdown">' +
            '<button type="button" class="row-menu-item" data-act="ver"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7-11-7-11-7Z"/><circle cx="12" cy="12" r="3"/></svg> Ver detalle</button>' +
            (pend
              ? '<button type="button" class="row-menu-item" data-act="facturada"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg> Marcar como facturada</button>'
              : '<button type="button" class="row-menu-item" data-act="pendiente"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/></svg> Regresar a pendiente</button>') +
            (f.tiene_ticket ? '<a class="row-menu-item" href="/admin/facturacion/' + f.id + '/ticket?descargar=1"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3"/></svg> Descargar ticket</a>' : '') +
            '<button type="button" class="row-menu-item delete" data-act="eliminar"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2m3 0-1 14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2L4 6"/></svg> Eliminar</button>' +
          '</div></div></td>' +
      '</tr>';
    }).join('');
  }

  var cargado = false;
  function load() {
    return api('/api/admin/facturacion').then(function (d) {
      var antes = {};
      items.forEach(function (x) { antes[x.id] = true; });
      var nuevos = (d.items || []).filter(function (x) { return cargado && !antes[x.id]; });
      // Conserva el objeto del detalle abierto (si sigue existiendo).
      if (cur) {
        var same = (d.items || []).filter(function (x) { return x.id === cur.id; })[0];
        if (same) { for (var k in same) cur[k] = same[k]; d.items = d.items.map(function (x) { return x.id === cur.id ? cur : x; }); if ($('facModal').classList.contains('open')) { segSet(cur.estado); foot(cur); } }
      }
      items = d.items || [];
      render();
      cargado = true;
      if (nuevos.length) {
        toast(nuevos.length === 1 ? 'Nueva solicitud de ' + nuevos[0].nombre : nuevos.length + ' solicitudes nuevas');
        nuevos.forEach(function (n) {
          var tr = body.querySelector('tr[data-id="' + n.id + '"]');
          if (tr) tr.classList.add('is-fresh');
        });
      }
    }).catch(function (e) { if (!cargado) { body.innerHTML = '<tr><td colspan="7" class="vac-empty">' + esc(e.message) + '</td></tr>'; $('facSub').textContent = ''; } });
  }

  /* ---------------- tiempo real ---------------- */
  // Llega una solicitud nueva (o alguien cambia una) → se actualiza sola.
  var es = null, lastSync = Date.now();
  function sync() { lastSync = Date.now(); load(); }
  function connect() {
    if (!window.EventSource || es) return;
    es = new EventSource('/api/admin/facturacion/eventos');
    es.addEventListener('facturacion', sync);
    es.addEventListener('hola', function () { if (Date.now() - lastSync > 3000) sync(); });
    es.onerror = function () { if (es && es.readyState === 2) { es = null; setTimeout(connect, 5000); } };
  }
  window.addEventListener('online', function () { if (!es) connect(); sync(); });
  document.addEventListener('visibilitychange', function () { if (!document.hidden && Date.now() - lastSync > 20000) sync(); });
  setInterval(function () {
    if (!document.hidden && navigator.onLine && Date.now() - lastSync > 60000 && (!es || es.readyState !== 1)) sync();
  }, 15000);
  connect();

  /* ---------------- correos que reciben las solicitudes ---------------- */
  var mail = { correos: [], respaldo: [], max: 5, smtp: true };
  var mList = $('facMailList'), mForm = $('facMailForm'), mInput = $('facMailInput'), mNote = $('facMailNote'), mTest = $('facMailTest');
  var MAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  function mailRender(nuevo) {
    mList.innerHTML = mail.correos.map(function (c) {
      return '<li class="fac-mail-chip' + (c === nuevo ? ' is-new' : '') + '" data-c="' + esc(c) + '"><span class="fac-mail-ico" aria-hidden="true">' + esc(c.charAt(0).toUpperCase()) + '</span><span class="fac-mail-addr">' + esc(c) + '</span>' +
        '<button type="button" class="fac-mail-del" aria-label="Quitar ' + esc(c) + '"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg></button></li>';
    }).join('') || '<li class="fac-mail-empty">Todavía no agregas correos.</li>';
    var lleno = mail.correos.length >= mail.max;
    mInput.disabled = lleno; $('facMailAdd').disabled = lleno;
    mInput.placeholder = lleno ? 'Máximo ' + mail.max + ' correos' : 'facturacion@ejemplo.com';
    var destinos = mail.correos.length ? mail.correos : mail.respaldo;
    mTest.disabled = !mail.smtp || !destinos.length;
    // Botón "Correos" del encabezado: cuántos hay (y aviso si no salen).
    var cnt = $('facMailCount');
    if (cnt) {
      cnt.textContent = mail.correos.length || '';
      cnt.hidden = !mail.correos.length;
      $('facMailOpen').classList.toggle('is-warn', !!mail.err || !mail.smtp);
    }
    if (mail.err) {
      mNote.className = 'fac-mail-note is-warn is-error';
      mNote.textContent = 'Los correos no están saliendo. ' + mail.err + ' Las solicitudes sí llegan a este panel.';
    } else if (!mail.smtp) {
      mNote.className = 'fac-mail-note is-warn';
      mNote.textContent = 'El envío de correos no está configurado en el servidor (SMTP): las solicitudes sí llegan a este panel, pero no por correo.';
    } else if (!mail.correos.length) {
      mNote.className = 'fac-mail-note' + (mail.respaldo.length ? '' : ' is-warn');
      mNote.textContent = mail.respaldo.length
        ? 'Mientras no agregues ninguno, llegan a ' + mail.respaldo.join(', ') + '.'
        : 'Agrega al menos un correo para recibirlas también por correo.';
    } else {
      mNote.className = 'fac-mail-note';
      mNote.textContent = 'Hasta ' + mail.max + ' correos. Con “Enviar prueba” confirmas que sí les llegan.';
    }
  }
  function mailSave(list, nuevo) {
    return api('/api/admin/facturacion/correos', 'PUT', { correos: list }).then(function (d) {
      mail.correos = d.correos || []; mail.respaldo = d.respaldo || mail.respaldo;
      mailRender(nuevo);
    });
  }
  api('/api/admin/facturacion/correos').then(function (d) {
    mail.correos = d.correos || []; mail.respaldo = d.respaldo || []; mail.max = d.max || 5; mail.smtp = !!d.smtp; mail.err = d.ultimo_error || '';
    mailRender();
  }).catch(function () { mNote.textContent = 'No se pudieron cargar los correos.'; });
  mForm.addEventListener('submit', function (e) {
    e.preventDefault();
    var v = mInput.value.trim().toLowerCase();
    var box = mInput.closest('.search-box');
    if (!MAIL_RE.test(v)) { box.classList.add('is-bad'); pop(box); toast('Escribe un correo válido.'); mInput.focus(); return; }
    if (mail.correos.indexOf(v) !== -1) { toast('Ese correo ya está en la lista.'); mInput.select(); return; }
    var btn = $('facMailAdd'); btn.disabled = true;
    mailSave(mail.correos.concat(v), v).then(function () { mInput.value = ''; toast('Listo: ' + v + ' recibirá las solicitudes.'); })
      .catch(function (er) { toast(er.message); }).finally(function () { btn.disabled = mail.correos.length >= mail.max; });
  });
  mInput.addEventListener('input', function () { mInput.closest('.search-box').classList.remove('is-bad'); });
  mList.addEventListener('click', function (e) {
    var b = e.target.closest('.fac-mail-del');
    if (!b) return;
    var li = b.closest('li'), c = li.getAttribute('data-c');
    li.classList.add('is-out');
    setTimeout(function () {
      mailSave(mail.correos.filter(function (x) { return x !== c; })).then(function () { toast('Se quitó ' + c + '.'); })
        .catch(function (er) { li.classList.remove('is-out'); toast(er.message); });
    }, reduce ? 0 : 220);
  });
  mTest.addEventListener('click', function () {
    var t = mTest.innerHTML;
    mTest.disabled = true; mTest.classList.add('is-busy');
    api('/api/admin/facturacion/correos/prueba', 'POST', {}).then(function (d) {
      mail.err = '';
      toast('Correo de prueba enviado a ' + (d.enviado_a || []).join(', ') + '. Revisa la bandeja (y spam).');
    }).catch(function (er) { mail.err = er.message; toast('No se pudo enviar la prueba.'); })
      .finally(function () { mTest.classList.remove('is-busy'); mTest.innerHTML = t; mailRender(); });
  });

  $('facSearch').addEventListener('input', function () { q = this.value.trim(); render(); });
  $('facFilters').addEventListener('click', function (e) {
    var b = e.target.closest('.filter-pill');
    if (!b) return;
    this.querySelectorAll('.filter-pill').forEach(function (x) { x.classList.toggle('active', x === b); });
    pop(b);
    filtro = b.getAttribute('data-f') || '';
    render();
  });

  /* ---------------- menú y filas ---------------- */
  function closeMenus(except) {
    body.querySelectorAll('.row-menu.is-open').forEach(function (m) { if (m !== except) { m.classList.remove('is-open'); m.querySelector('.row-menu-btn').setAttribute('aria-expanded', 'false'); } });
  }
  document.addEventListener('click', function (e) { if (!e.target.closest('#facBody .row-menu')) closeMenus(); });
  body.addEventListener('click', function (e) {
    var row = e.target.closest('tr[data-id]');
    if (!row) return;
    var f = items.filter(function (x) { return String(x.id) === row.getAttribute('data-id'); })[0];
    if (!f) return;
    var mb = e.target.closest('.row-menu-btn');
    if (mb) {
      var m = mb.parentNode, open = !m.classList.contains('is-open');
      closeMenus(m); m.classList.toggle('is-open', open); mb.setAttribute('aria-expanded', open ? 'true' : 'false');
      return;
    }
    if (e.target.closest('[data-tk]') || e.target.closest('a.row-menu-item')) { closeMenus(); return; }
    var act = e.target.closest('[data-act]');
    closeMenus();
    if (act) {
      var a = act.getAttribute('data-act');
      if (a === 'eliminar') { openDel(f); return; }
      // "Ver detalle" del menú (antes no abría nada: caía en el return de abajo)
      if (a === 'ver') { openDetail(f); return; }
      if (a === 'facturada' || a === 'pendiente') { setEstado(f, a); return; }
    }
    if (e.target.closest('.row-menu')) return;
    openDetail(f);
  });

  /* ---------------- estado ---------------- */
  function setEstado(f, estado) {
    if (f.estado === estado) return Promise.resolve();
    var prev = f.estado;
    f.estado = estado; render();
    if (cur === f) segSet(estado);
    return api('/api/admin/facturacion/' + f.id + '/estado', 'PATCH', { estado: estado })
      .then(function (d) {
        if (d.item) { f.facturada_at = d.item.facturada_at; if (cur === f) foot(f); }
        toast(estado === 'facturada' ? 'Marcada como facturada.' : 'Regresó a pendiente.');
      })
      .catch(function (er) { f.estado = prev; render(); if (cur === f) segSet(prev); toast(er.message); });
  }

  /* ---------------- detalle ---------------- */
  function openModal(m) { m.classList.add('open'); document.body.style.overflow = 'hidden'; }
  function closeModal(m) { m.classList.remove('open'); if (!document.querySelector('.admin-modal-overlay.open')) document.body.style.overflow = ''; }
  // Correos que reciben las solicitudes: en un modal (botón "Correos" arriba).
  $('facMailOpen').addEventListener('click', function () {
    openModal($('facMailModal'));
    setTimeout(function () { if (!mInput.disabled) mInput.focus(); }, 80);
  });
  [$('facModal'), $('facDelModal'), $('facMailModal')].forEach(function (m) {
    m.addEventListener('click', function (e) { if (e.target === m || e.target.closest('[data-close]')) closeModal(m); });
  });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    if ($('facDelModal').classList.contains('open')) { closeModal($('facDelModal')); return; }
    if ($('facMailModal').classList.contains('open')) { closeModal($('facMailModal')); return; }
    if ($('facModal').classList.contains('open')) closeModal($('facModal'));
  });

  var segEl = $('facMEstado'), segGlow = segEl.querySelector('.vac-seg-glow');
  function segMove(instant) {
    var on = segEl.querySelector('button.is-on');
    if (!on || !on.offsetWidth) { segGlow.style.opacity = '0'; return; }
    if (instant) segGlow.style.transition = 'none';
    segGlow.style.width = on.offsetWidth + 'px'; segGlow.style.height = on.offsetHeight + 'px';
    segGlow.style.transform = 'translate(' + on.offsetLeft + 'px,' + on.offsetTop + 'px)';
    segGlow.style.opacity = '1';
    if (instant) { void segGlow.offsetWidth; segGlow.style.transition = ''; }
  }
  function segSet(v, instant) {
    segEl.setAttribute('data-estado', v);
    segEl.querySelectorAll('button[data-v]').forEach(function (b) { b.classList.toggle('is-on', b.getAttribute('data-v') === v); });
    segMove(instant);
  }
  segEl.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-v]');
    if (!b || !cur) return;
    pop(b);
    setEstado(cur, b.getAttribute('data-v'));
  });
  window.addEventListener('resize', function () { if ($('facModal').classList.contains('open')) segMove(true); });

  function foot(f) {
    $('facMFoot').textContent = 'Recibida el ' + fecha(f.created_at) +
      (f.estado === 'facturada' && f.facturada_at ? ' · facturada el ' + fecha(f.facturada_at) : '') +
      (f.correo_enviado ? ' · el ticket también llegó al correo' : '');
  }

  var cur = null;
  var COPY = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>';
  function dato(label, val, copy, extra) {
    return '<div class="fac-dato' + (extra ? ' ' + extra : '') + '"><dt>' + label + '</dt><dd><button type="button" class="fac-copy" data-copy="' + esc(copy == null ? val : copy) + '"><span>' + esc(val) + '</span>' + COPY + '</button></dd></div>';
  }
  function openDetail(f) {
    cur = f;
    $('facMFolio').textContent = '#' + f.id;
    $('facMAvatar').textContent = iniciales(f.nombre);
    $('facMName').textContent = f.nombre;
    $('facMMail').textContent = f.correo;
    $('facMData').innerHTML =
      dato('Nombre o razón social', f.nombre, null, 'is-wide') +
      dato('RFC', f.rfc) +
      dato('Código postal', f.cp) +
      dato('Régimen fiscal', f.regimen + ' · ' + f.regimen_nombre, f.regimen, 'is-wide') +
      dato('Uso del CFDI', f.uso_label, f.uso_cfdi, 'is-wide') +
      dato('Forma de pago', f.forma_label, f.forma_pago ? f.forma_pago + ' · ' + f.forma_label : f.forma_label) +
      (f.ticket_folio ? dato('Número de ticket', f.ticket_folio) : '') +
      dato('Correo', f.correo, null, 'is-wide');
    var tk = $('facMTicket'), url = '/admin/facturacion/' + f.id + '/ticket';
    if (!f.tiene_ticket) {
      tk.innerHTML = f.ticket_folio
        ? '<p class="post-cv-missing fac-num-note">No subió foto del ticket. Escribió el número: <b>' + esc(f.ticket_folio) + '</b></p>'
        : '<p class="post-cv-missing">El ticket no se guardó en el panel; revísalo en el correo de la solicitud.</p>';
    } else {
      tk.innerHTML = (esImg(f.ticket_tipo)
          ? '<a class="fac-ticket-img" href="' + url + '" target="_blank" rel="noopener"><img src="' + url + '" alt="Ticket de ' + esc(f.nombre) + '" loading="lazy"><span>Abrir en grande</span></a>'
          : '') +
        '<div class="post-cv"><span class="post-cv-file">' + (esImg(f.ticket_tipo) ? ICO_IMG : ICO_PDF) + '<span><b>' + esc(f.ticket_nombre) + '</b><small>' + kb(f.ticket_size) + '</small></span></span>' +
        '<span class="post-cv-actions"><a class="btn small" href="' + url + '" target="_blank" rel="noopener">Ver</a><a class="btn small" href="' + url + '?descargar=1">Descargar</a></span></div>';
    }
    $('facMSend').href = 'mailto:' + f.correo + '?subject=' + encodeURIComponent('Tu factura — Avante Optics (folio #' + f.id + ')') +
      '&body=' + encodeURIComponent('Hola, ' + f.nombre + ':\n\nTe compartimos tu factura (PDF y XML) adjunta.\n\nGracias por tu compra.\nAvante Optics');
    foot(f);
    loadVenta(f);
    openModal($('facModal'));
    requestAnimationFrame(function () { segSet(f.estado, true); });
  }

  /* ---------------- venta del ticket ----------------
     Con el número que escribió el cliente (o el que liga el auxiliar) se
     trae la venta del punto de venta: cliente, productos, importes con IVA,
     cómo pagó, avisos y su ticket digital. El cliente no ve nada de esto. */
  function money(n) { return '$' + Number(n || 0).toLocaleString('es-MX', { minimumFractionDigits: 2, maximumFractionDigits: 2 }); }
  function ligarForm(f, v) {
    var tiene = v && v.folio;
    return '<form class="fac-venta-ligar" data-ligar>' +
      '<label for="facVentaFolio">' + (tiene ? 'Ligar otra venta' : 'Ligar a una venta') + '</label>' +
      '<div class="fac-venta-ligar-row"><div class="search-box"><div class="search-box-glow"></div><div class="search-box-inner">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9h16M4 15h16M10 3 8 21M16 3l-2 18"/></svg>' +
        '<input id="facVentaFolio" inputmode="numeric" autocomplete="off" maxlength="12" placeholder="No. de ticket (folio de la venta)"></div></div>' +
      '<button type="submit" class="btn small">Ligar</button>' +
      (v && v.manual ? '<button type="button" class="btn small" data-desligar>Quitar</button>' : '') + '</div>' +
      (v && v.manual && f.ticket_folio ? '<small>La ligaste a mano; el cliente escribió <b>' + esc(f.ticket_folio) + '</b>.</small>' : '') +
    '</form>';
  }
  function ventaHTML(f, v) {
    var av = (v.avisos || []).map(function (a) {
      var bad = /no existe|cancelada|ya se pidió/i.test(a);
      return '<li class="' + (bad ? 'is-bad' : 'is-warn') + '">' + esc(a) + '</li>';
    }).join('');
    if (!v.folio) {
      return '<p class="post-cv-missing">' + (f.tiene_ticket ? 'Subió la foto del ticket. Escribe aquí el número de la venta para ver sus datos.' : 'No se escribió número de ticket.') + '</p>' + ligarForm(f, v);
    }
    if (!v.existe) return (av ? '<ul class="fac-venta-avisos">' + av + '</ul>' : '') + ligarForm(f, v);
    var prods = (v.productos || []).map(function (p) {
      return '<tr><td><b>' + esc(p.descripcion) + '</b><small>' + esc(p.clave) + (p.descuento ? ' · −' + p.descuento + '%' : '') + '</small></td>' +
        '<td class="num">' + p.cantidad + '</td><td class="num">' + money(p.precio) + '</td><td class="num">' + money(p.importe) + '</td></tr>';
    }).join('');
    var pagos = (v.pagos || []).map(function (p) { return '<span class="fac-venta-pago">' + esc(p.forma) + ' <b>' + money(p.monto) + '</b></span>'; }).join('');
    return (av ? '<ul class="fac-venta-avisos">' + av + '</ul>' : '') +
      '<div class="fac-venta-head"><div><b>Venta #' + v.folio + (v.cancelada ? ' <em class="fac-venta-canc">Cancelada</em>' : '') + '</b>' +
        '<small>' + fecha(v.fecha) + (v.cajero ? ' · cobró ' + esc(v.cajero) : '') + (v.manual ? ' · ligada a mano' : '') + '</small></div>' +
        '<a class="btn small" href="' + esc(v.ticket_url) + '" target="_blank" rel="noopener">Ver ticket digital</a></div>' +
      '<dl class="fac-data">' +
        (v.cliente ? dato('Cliente de la venta', v.cliente, null, 'is-wide') : '') +
        (v.celular ? dato('Celular', v.celular) : '') +
        (v.correo ? dato('Correo', v.correo) : '') +
        (v.empresa ? dato('Empresa (convenio)', v.empresa, null, 'is-wide') : '') +
      '</dl>' +
      '<div class="fac-venta-prods"><table><thead><tr><th>Producto</th><th class="num">Cant.</th><th class="num">Precio</th><th class="num">Importe</th></tr></thead><tbody>' +
        (prods || '<tr><td colspan="4">Sin productos.</td></tr>') + '</tbody></table></div>' +
      '<dl class="fac-data">' +
        dato('Subtotal', money(v.subtotal), v.subtotal.toFixed(2)) +
        dato('Descuento', money(v.descuento), v.descuento.toFixed(2)) +
        dato('Base (sin IVA)', money(v.base), v.base.toFixed(2)) +
        dato('IVA 16%', money(v.iva), v.iva.toFixed(2)) +
        dato('Total', money(v.total), v.total.toFixed(2), 'is-wide') +
      '</dl>' +
      (pagos ? '<div class="fac-venta-pagos"><span>Cómo pagó</span>' + pagos + '</div>' : '') +
      ligarForm(f, v);
  }
  var ventaReq = 0;
  function loadVenta(f) {
    var box = $('facMVenta'), my = ++ventaReq;
    box.innerHTML = '<p class="post-cv-missing">Buscando la venta…</p>';
    api('/api/admin/facturacion/' + f.id + '/venta').then(function (d) {
      if (my !== ventaReq || cur !== f) return;
      box.innerHTML = ventaHTML(f, d.venta || {});
    }).catch(function (er) {
      if (my !== ventaReq) return;
      box.innerHTML = '<p class="post-cv-missing">' + esc(er.message) + '</p>' + ligarForm(f, null);
    });
  }
  function ligar(folio) {
    if (!cur) return;
    var f = cur;
    api('/api/admin/facturacion/' + f.id + '/venta', 'PUT', { folio: folio }).then(function (d) {
      if (d.item) f.venta_folio = d.item.venta_folio;
      toast(folio ? 'Solicitud ligada a la venta #' + folio + '.' : 'Se quitó la venta ligada.');
      loadVenta(f);
    }).catch(function (er) { toast(er.message); var i = $('facVentaFolio'); if (i) i.focus(); });
  }
  $('facMVenta').addEventListener('submit', function (e) {
    if (!e.target.closest('[data-ligar]')) return;
    e.preventDefault();
    var n = parseInt(($('facVentaFolio').value || '').replace(/\D/g, ''), 10);
    if (!n) { toast('Escribe el número de la venta.'); $('facVentaFolio').focus(); return; }
    ligar(n);
  });
  $('facMVenta').addEventListener('click', function (e) {
    if (e.target.closest('[data-desligar]')) { ligar(0); return; }
    copiar(e);
  });
  $('facMData').addEventListener('click', copiar);
  function copiar(e) {
    var b = e.target.closest('.fac-copy');
    if (!b) return;
    var txt = b.getAttribute('data-copy');
    function ok() { b.classList.remove('is-copied'); void b.offsetWidth; b.classList.add('is-copied'); toast('Copiado: ' + txt); }
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(txt).then(ok, function () { toast('No se pudo copiar.'); });
    else {
      var ta = document.createElement('textarea'); ta.value = txt; document.body.appendChild(ta); ta.select();
      try { document.execCommand('copy'); ok(); } catch (x) { toast('No se pudo copiar.'); }
      ta.remove();
    }
  }
  $('facMDel').addEventListener('click', function () { if (cur) openDel(cur); });

  /* ---------------- eliminar ---------------- */
  var delF = null;
  function openDel(f) { delF = f; $('facDelName').textContent = f.nombre; openModal($('facDelModal')); }
  $('facDelOk').addEventListener('click', function () {
    if (!delF) return;
    var btn = this; btn.disabled = true;
    api('/api/admin/facturacion/' + delF.id, 'DELETE').then(function () {
      closeModal($('facDelModal'));
      if (cur === delF) closeModal($('facModal'));
      items = items.filter(function (x) { return x !== delF; });
      render();
      toast('Solicitud eliminada.');
    }).catch(function (er) { toast(er.message); }).finally(function () { btn.disabled = false; });
  });

  load();
})();