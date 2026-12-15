/* =========================================================
   ADMIN · NÓMINA (admin y auxiliar administrativo)
     GET    /api/admin/nomina                       trabajadores + sueldos
     PUT    /api/admin/nomina/sueldo/:role/:id      {bruto, neto}
     GET    /api/admin/nomina/docs                  Conocimiento
     POST   /api/admin/nomina/docs                  (multipart: archivo, titulo, descripcion)
     PATCH  /api/admin/nomina/docs/:id              {titulo, descripcion}
     DELETE /api/admin/nomina/docs/:id
     GET    /admin/nomina/docs/:id   (?descargar=1)
   Por ahora el bruto y el neto se capturan a mano; el cálculo de la
   nómina se agrega después.
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
  function norm(s) { return String(s || '').toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, ''); }
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  function fecha(s) {
    var m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(s || '');
    if (!m) return '';
    return (+m[3]) + ' ' + MESES[+m[2] - 1] + ' ' + m[1];
  }
  function iniciales(n) { return String(n || '?').split(/\s+/).filter(Boolean).slice(0, 2).map(function (w) { return w.charAt(0).toUpperCase(); }).join(''); }
  function kb(n) { return n >= 1048576 ? (n / 1048576).toFixed(1).replace('.0', '') + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'; }
  function money(n) { return n == null ? '—' : '$' + Number(n).toLocaleString('es-MX', { minimumFractionDigits: 2, maximumFractionDigits: 2 }); }
  function moneyShort(n) { return '$' + Number(n || 0).toLocaleString('es-MX', { maximumFractionDigits: 0 }); }
  function fmtInput(n) { return n == null ? '' : Number(n).toLocaleString('es-MX', { minimumFractionDigits: 2, maximumFractionDigits: 2 }); }
  function parseMoney(s) {
    s = String(s || '').replace(/[$,\s]/g, '');
    if (s === '') return null;
    var n = Number(s);
    return isFinite(n) ? Math.round(n * 100) / 100 : NaN;
  }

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

  /* ================= Trabajadores ================= */
  var items = [], sucursales = [], suc = '', q = '';
  var body = $('nomBody');
  function key(x) { return x.role + ':' + x.id; }

  function stats() {
    var b = 0, n = 0, faltan = 0;
    items.forEach(function (x) {
      if (x.bruto != null) b += x.bruto; else faltan++;
      if (x.neto != null) n += x.neto;
    });
    $('nomStatN').textContent = items.length;
    $('nomStatBruto').textContent = moneyShort(b);
    $('nomStatNeto').textContent = moneyShort(n);
    $('nomSub').textContent = items.length + (items.length === 1 ? ' trabajador' : ' trabajadores') +
      (faltan ? ' · ' + faltan + ' sin sueldo capturado' : ' · todos con sueldo');
  }
  function filtros() {
    var cuenta = {};
    items.forEach(function (x) { cuenta[x.sucursal] = (cuenta[x.sucursal] || 0) + 1; });
    $('nomFilters').innerHTML = '<button type="button" class="filter-pill' + (suc ? '' : ' active') + '" data-s="">Todas</button>' +
      sucursales.filter(function (s) { return cuenta[s.Key || s.key]; }).map(function (s) {
        var k = s.Key || s.key;
        return '<button type="button" class="filter-pill' + (suc === k ? ' active' : '') + '" data-s="' + esc(k) + '">' + esc(s.Label || s.label) + '</button>';
      }).join('');
  }
  var PIN = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 10c0 7-9 13-9 13s-9-6-9-13a9 9 0 0 1 18 0z"/><circle cx="12" cy="10" r="3"/></svg>';
  // La sucursal como tag, igual que en Trabajadores.
  function sucTag(x) { return '<span class="suc-badge is-' + esc(x.sucursal) + '">' + PIN + esc(x.sucursal_label) + '</span>'; }
  function maxFecha() { var d = new Date(); d.setFullYear(d.getFullYear() + 1); return d.toISOString().slice(0, 10); }
  function dif(x) { return x.bruto != null && x.neto != null ? x.bruto - x.neto : null; }
  function rowHTML(x) {
    var d = dif(x);
    return '<tr data-k="' + esc(key(x)) + '">' +
      '<td><div class="nom-who"><span class="post-avatar" aria-hidden="true">' + esc(iniciales(x.name)) + '</span><div><b>' + esc(x.name) + '</b><small>' + esc(x.email) + '</small></div></div></td>' +
      '<td><span class="nom-role">' + esc(x.role_label) + '</span></td>' +
      '<td class="nom-suc">' + sucTag(x) + '</td>' +
      '<td><input type="date" class="nom-date" data-ingreso value="' + esc(x.ingreso || '') + '" max="' + maxFecha() + '" aria-label="Fecha de ingreso de ' + esc(x.name) + '"></td>' +
      '<td class="nom-num"><label class="nom-money"><span>$</span><input inputmode="decimal" autocomplete="off" data-f="bruto" value="' + fmtInput(x.bruto) + '" placeholder="0.00" aria-label="Sueldo bruto de ' + esc(x.name) + '"></label></td>' +
      '<td class="nom-num"><label class="nom-money"><span>$</span><input inputmode="decimal" autocomplete="off" data-f="neto" value="' + fmtInput(x.neto) + '" placeholder="0.00" aria-label="Sueldo neto de ' + esc(x.name) + '"></label></td>' +
      '<td class="nom-num nom-dif">' + (d == null ? '<span class="nom-dim">—</span>' : money(d)) +
        (x.updated_by ? '<small title="Última captura">' + esc(x.updated_by) + (x.updated_at ? ' · ' + fecha(x.updated_at) : '') + '</small>' : '') + '</td>' +
    '</tr>';
  }
  function render() {
    var t = norm(q);
    var list = items.filter(function (x) {
      if (suc && x.sucursal !== suc) return false;
      return !t || norm(x.name + ' ' + x.email + ' ' + x.role_label).indexOf(t) !== -1;
    });
    if (!items.length) { body.innerHTML = '<tr><td colspan="7" class="vac-empty">Todavía no hay trabajadores. Se dan de alta en Admin → Trabajadores.</td></tr>'; return; }
    if (!list.length) { body.innerHTML = '<tr><td colspan="7" class="vac-empty">Nadie coincide con la búsqueda.</td></tr>'; return; }
    var prev = '', html = '';
    list.forEach(function (x) {
      if (!suc && x.sucursal !== prev) html += '<tr class="nom-divider"><td colspan="7">' + esc(x.sucursal_label) + '</td></tr>';
      prev = x.sucursal;
      html += rowHTML(x);
    });
    body.innerHTML = html;
    pickers(body);
  }
  // Fecha de ingreso con el calendario de Avante (se escribe dd/mm/aaaa o
  // se elige; tocando "mes año" se cambia el año).
  function pickers(root) {
    if (!window.AvDate) return;
    root.querySelectorAll('input[data-ingreso]').forEach(function (i) { if (!i._avDone) { i._avDone = true; window.AvDate.enhance(i, { typed: true }); } });
  }
  function load() {
    return api('/api/admin/nomina').then(function (d) {
      items = d.items || []; sucursales = d.sucursales || [];
      filtros(); stats(); render();
    }).catch(function (e) {
      body.innerHTML = '<tr><td colspan="7" class="vac-empty">' + esc(e.message) + '</td></tr>';
      $('nomSub').textContent = '';
    });
  }
  $('nomSearch').addEventListener('input', function () { q = this.value; render(); });
  $('nomFilters').addEventListener('click', function (e) {
    var b = e.target.closest('[data-s]'); if (!b) return;
    suc = b.getAttribute('data-s'); filtros(); render();
  });

  // Guardar al salir del campo o con Enter.
  function guardar(inp) {
    var tr = inp.closest('tr[data-k]'); if (!tr) return;
    var x = items.filter(function (i) { return key(i) === tr.getAttribute('data-k'); })[0]; if (!x) return;
    var f = inp.getAttribute('data-f'), v = parseMoney(inp.value);
    if (isNaN(v) || (v != null && v < 0)) { inp.classList.add('is-bad'); toast('Escribe una cantidad válida (ej. 12,500.00).'); return; }
    inp.classList.remove('is-bad');
    if (v === x[f]) { inp.value = fmtInput(v); return; }
    var payload = { bruto: x.bruto, neto: x.neto }; payload[f] = v;
    if (payload.bruto != null && payload.neto != null && payload.neto > payload.bruto) {
      inp.classList.add('is-bad'); toast('El sueldo neto no puede ser mayor que el bruto.'); return;
    }
    inp.classList.add('is-saving');
    api('/api/admin/nomina/sueldo/' + encodeURIComponent(x.role) + '/' + x.id, 'PUT', payload).then(function (d) {
      x.bruto = d.bruto; x.neto = d.neto; x.updated_by = d.updated_by; x.updated_at = new Date().toISOString().slice(0, 19);
      inp.classList.remove('is-saving');
      var nuevo = document.createElement('tbody'); nuevo.innerHTML = rowHTML(x);
      var row = nuevo.firstChild, foco = document.activeElement && document.activeElement.getAttribute('data-f');
      var focoEn = tr.contains(document.activeElement);
      tr.replaceWith(row);
      pickers(row);
      if (focoEn && foco) { var n = row.querySelector('[data-f="' + foco + '"]'); if (n) n.focus(); }
      var ok = row.querySelector('[data-f="' + f + '"]'); if (ok) { ok.closest('.nom-money').classList.add('is-ok'); setTimeout(function () { ok.closest('.nom-money').classList.remove('is-ok'); }, 1200); }
      stats(); agDirty = true;
    }).catch(function (e) { inp.classList.remove('is-saving'); inp.classList.add('is-bad'); toast(e.message); });
  }
  body.addEventListener('focusout', function (e) { if (e.target.matches('input[data-f]')) guardar(e.target); });
  // Fecha de ingreso: se guarda al elegirla.
  body.addEventListener('change', function (e) {
    var inp = e.target;
    if (!inp.matches('input[data-ingreso]')) return;
    var tr = inp.closest('tr[data-k]'); if (!tr) return;
    var x = items.filter(function (i) { return key(i) === tr.getAttribute('data-k'); })[0]; if (!x) return;
    var v = inp.value || '';
    if (v === (x.ingreso || '')) return;
    var fx = inp.closest('.av-date') || inp;
    fx.classList.add('is-saving');
    api('/api/admin/nomina/ingreso/' + encodeURIComponent(x.role) + '/' + x.id, 'PUT', { ingreso: v }).then(function (d) {
      x.ingreso = d.ingreso; x.updated_by = d.updated_by;
      fx.classList.remove('is-saving'); fx.classList.add('is-ok');
      setTimeout(function () { fx.classList.remove('is-ok'); }, 1200);
      agDirty = true;
    }).catch(function (er) { fx.classList.remove('is-saving'); inp.value = x.ingreso || ''; toast(er.message); });
  });
  body.addEventListener('keydown', function (e) {
    if (!e.target.matches('input[data-f]')) return;
    if (e.key === 'Enter') { e.preventDefault(); e.target.blur(); }
    if (e.key === 'Escape') {
      var tr = e.target.closest('tr[data-k]'), x = items.filter(function (i) { return key(i) === tr.getAttribute('data-k'); })[0];
      if (x) { e.target.value = fmtInput(x[e.target.getAttribute('data-f')]); e.target.classList.remove('is-bad'); }
      e.target.blur();
    }
  });
  body.addEventListener('input', function (e) {
    if (!e.target.matches('input[data-f]')) return;
    var v = e.target.value.replace(/[^\d.,]/g, '');
    if (v !== e.target.value) e.target.value = v;
    e.target.classList.remove('is-bad');
  });
  body.addEventListener('focusin', function (e) {
    if (!e.target.matches('input[data-f]')) return;
    var v = parseMoney(e.target.value);
    if (v != null && !isNaN(v)) e.target.value = String(v);
    e.target.select();
  });

  /* ================= Conocimiento ================= */
  var docs = [], MAX = 30 * 1024 * 1024, OK = /\.(pdf|docx?|xlsx?|jpe?g|png|webp|txt)$/i;
  var form = $('nomUpForm'), fileIn = $('nomFile'), drop = $('nomDrop');
  var ICONS = {
    pdf: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="M9 15h6M9 18h4"/></svg>',
    img: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-5-5L5 21"/></svg>',
    xls: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18M3 15h18M9 3v18"/></svg>'
  };
  function tipo(d) {
    var t = d.file_tipo || '';
    if (/pdf/.test(t)) return { k: 'pdf', l: 'PDF', i: ICONS.pdf };
    if (/^image\//.test(t)) return { k: 'img', l: 'Imagen', i: ICONS.img };
    if (/sheet|excel/.test(t)) return { k: 'xls', l: 'Excel', i: ICONS.xls };
    if (/word/.test(t)) return { k: 'doc', l: 'Word', i: ICONS.pdf };
    return { k: 'txt', l: 'Texto', i: ICONS.pdf };
  }
  function renderDocs() {
    var ul = $('nomDocs');
    if (!docs.length) { ul.innerHTML = '<li class="nom-docs-empty">Todavía no hay documentos. Sube el primero: por ejemplo, la Ley Federal del Trabajo.</li>'; return; }
    ul.innerHTML = docs.map(function (d) {
      var t = tipo(d), ver = /^(pdf|img|txt)$/.test(t.k);
      return '<li class="nom-doc" data-id="' + d.id + '">' +
        '<span class="nom-doc-ico is-' + t.k + '">' + t.i + '</span>' +
        '<div class="nom-doc-main"><b>' + esc(d.titulo) + '</b>' +
          (d.descripcion ? '<p>' + esc(d.descripcion) + '</p>' : '') +
          '<small>' + t.l + ' · ' + kb(d.file_size) + ' · ' + esc(d.file_nombre) + (d.subido_por ? ' · subió ' + esc(d.subido_por) : '') + ' · ' + fecha(d.created_at) + '</small></div>' +
        '<div class="nom-doc-act">' +
          (ver ? '<a class="btn small" href="/admin/nomina/docs/' + d.id + '" target="_blank" rel="noopener">Ver</a>' : '') +
          '<a class="btn small" href="/admin/nomina/docs/' + d.id + '?descargar=1">Descargar</a>' +
          '<button type="button" class="nom-icon-btn" data-edit title="Editar título y descripción" aria-label="Editar"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg></button>' +
          '<button type="button" class="nom-icon-btn is-del" data-del title="Eliminar" aria-label="Eliminar"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2m3 0-1 14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2L4 6"/></svg></button>' +
        '</div></li>';
    }).join('');
  }
  function loadDocs() {
    return api('/api/admin/nomina/docs').then(function (d) {
      docs = d.items || []; renderDocs();
      if (d.storage === false) { drop.classList.add('is-off'); $('nomDropIn').querySelector('small').textContent = 'El almacenamiento de archivos no está disponible por ahora.'; }
    }).catch(function (e) { $('nomDocs').innerHTML = '<li class="nom-docs-empty">' + esc(e.message) + '</li>'; });
  }

  var elegido = null;
  function elegir(f) {
    if (!f) return;
    if (!OK.test(f.name)) { toast('Sube un PDF, Word, Excel, imagen (JPG, PNG, WEBP) o .txt.'); return; }
    if (f.size > MAX) { toast('El documento pesa más de 30 MB.'); return; }
    elegido = f;
    $('nomUpFile').innerHTML = '<b>' + esc(f.name) + '</b><small>' + kb(f.size) + '</small>';
    if (!$('nomUpTitulo').value) $('nomUpTitulo').value = f.name.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' ');
    $('nomUpFields').hidden = false; drop.hidden = true; pop($('nomUpFields'));
    $('nomUpTitulo').focus(); $('nomUpTitulo').select();
  }
  function resetUp() {
    elegido = null; fileIn.value = ''; $('nomUpTitulo').value = ''; $('nomUpDesc').value = '';
    $('nomUpFields').hidden = true; drop.hidden = false;
  }
  fileIn.addEventListener('change', function () { elegir(fileIn.files[0]); });
  ['dragenter', 'dragover'].forEach(function (ev) { drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.add('is-dragover'); }); });
  ['dragleave', 'drop'].forEach(function (ev) { drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.remove('is-dragover'); }); });
  drop.addEventListener('drop', function (e) { elegir(e.dataTransfer && e.dataTransfer.files[0]); });
  $('nomUpCancel').addEventListener('click', resetUp);
  form.addEventListener('submit', function (e) {
    e.preventDefault();
    if (!elegido) return;
    var btn = $('nomUpBtn'), label = btn.querySelector('span');
    var fd = new FormData();
    fd.append('archivo', elegido); fd.append('titulo', $('nomUpTitulo').value); fd.append('descripcion', $('nomUpDesc').value);
    btn.disabled = true; label.textContent = 'Subiendo…';
    var xhr = new XMLHttpRequest();
    xhr.open('POST', '/api/admin/nomina/docs');
    xhr.setRequestHeader('Accept', 'application/json');
    xhr.upload.onprogress = function (ev) { if (ev.lengthComputable) label.textContent = 'Subiendo… ' + Math.round(ev.loaded / ev.total * 100) + '%'; };
    function fin() { btn.disabled = false; label.textContent = 'Subir documento'; }
    xhr.onload = function () {
      var j = {}; try { j = JSON.parse(xhr.responseText || '{}'); } catch (x) {}
      fin();
      if (xhr.status >= 200 && xhr.status < 300 && j.item) {
        docs.unshift(j.item); renderDocs(); resetUp(); toast('Documento subido.');
        pop(document.querySelector('.nom-doc[data-id="' + j.item.id + '"]'));
        return;
      }
      toast(j.error || 'No se pudo subir el documento.');
    };
    xhr.onerror = function () { fin(); toast('Sin conexión. Intenta de nuevo.'); };
    xhr.send(fd);
  });

  // Modales
  function openModal(m) { m.classList.add('open'); document.body.style.overflow = 'hidden'; }
  function closeModal(m) { m.classList.remove('open'); if (!document.querySelector('.admin-modal-overlay.open')) document.body.style.overflow = ''; }
  [$('nomEditModal'), $('nomDelModal')].forEach(function (m) {
    m.addEventListener('click', function (e) { if (e.target === m || e.target.closest('[data-close]')) closeModal(m); });
  });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    document.querySelectorAll('.admin-modal-overlay.open').forEach(closeModal);
  });
  var curDoc = null;
  $('nomDocs').addEventListener('click', function (e) {
    var li = e.target.closest('.nom-doc'); if (!li) return;
    var d = docs.filter(function (x) { return String(x.id) === li.getAttribute('data-id'); })[0]; if (!d) return;
    if (e.target.closest('[data-edit]')) {
      curDoc = d; $('nomEditTitulo').value = d.titulo; $('nomEditDesc').value = d.descripcion || '';
      openModal($('nomEditModal')); setTimeout(function () { $('nomEditTitulo').focus(); }, 60);
    } else if (e.target.closest('[data-del]')) {
      curDoc = d; $('nomDelName').textContent = d.titulo; openModal($('nomDelModal'));
    }
  });
  $('nomEditOk').addEventListener('click', function () {
    if (!curDoc) return;
    var d = curDoc;
    api('/api/admin/nomina/docs/' + d.id, 'PATCH', { titulo: $('nomEditTitulo').value, descripcion: $('nomEditDesc').value }).then(function (r) {
      if (r.item) { d.titulo = r.item.titulo; d.descripcion = r.item.descripcion; }
      renderDocs(); closeModal($('nomEditModal')); toast('Documento actualizado.');
    }).catch(function (e) { toast(e.message); });
  });
  $('nomDelOk').addEventListener('click', function () {
    if (!curDoc) return;
    var d = curDoc;
    api('/api/admin/nomina/docs/' + d.id, 'DELETE').then(function () {
      docs = docs.filter(function (x) { return x !== d; }); renderDocs(); closeModal($('nomDelModal')); toast('Documento eliminado.');
    }).catch(function (e) { toast(e.message); });
  });

  /* ================= Pestañas ================= */
  var TABS = ['sueldos', 'aguinaldo', 'conocimiento'], tabsEl = $('nomTabs');
  function moveTabs(instant) {
    var on = tabsEl.querySelector('button.is-on'), g = tabsEl.querySelector('.nom-tabs-glow');
    if (!on || !g) return;
    if (instant) g.style.transition = 'none';
    g.style.width = on.offsetWidth + 'px'; g.style.transform = 'translateX(' + on.offsetLeft + 'px)';
    if (instant) { void g.offsetWidth; g.style.transition = ''; }
  }
  function showTab(t) {
    if (TABS.indexOf(t) < 0) t = 'sueldos';
    tabsEl.querySelectorAll('button[data-tab]').forEach(function (b) {
      var on = b.getAttribute('data-tab') === t;
      b.classList.toggle('is-on', on); b.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    document.querySelectorAll('.nom-pane').forEach(function (p) {
      var on = p.getAttribute('data-pane') === t;
      p.hidden = !on;
      if (on) pop(p);
    });
    moveTabs();
    if (t === 'aguinaldo' && (agDirty || !ag)) loadAg();
    try { history.replaceState(null, '', '#' + t); } catch (e) {}
  }
  tabsEl.addEventListener('click', function (e) { var b = e.target.closest('button[data-tab]'); if (b) showTab(b.getAttribute('data-tab')); });
  window.addEventListener('resize', function () { moveTabs(true); });

  /* ================= Aguinaldo =================
     diario = mensual ÷ 30; aguinaldo = diario × 0.0410958904109589 × días
     (la fórmula del Excel de Avante). Excel / PDF / imprimir. */
  var ag = null, agDirty = false, agAnio = new Date().getFullYear(), agSuc = '', agQ = '';
  var agBody = $('agBody');
  function fechaCorta(s) { var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s || ''); return m ? m[3] + '/' + m[2] + '/' + m[1] : ''; }
  function agLista() {
    var t = norm(agQ);
    return (ag ? ag.items : []).filter(function (x) {
      if (agSuc && x.sucursal !== agSuc) return false;
      return !t || norm(x.name + ' ' + x.role_label).indexOf(t) !== -1;
    });
  }
  function agFiltros() {
    var hoy = new Date().getFullYear();
    $('agYears').innerHTML = [hoy, hoy - 1, hoy - 2].map(function (y) {
      return '<button type="button" class="filter-pill' + (y === agAnio ? ' active' : '') + '" data-y="' + y + '">' + y + '</button>';
    }).join('');
    var cuenta = {};
    (ag ? ag.items : []).forEach(function (x) { cuenta[x.sucursal] = 1; });
    $('agSuc').innerHTML = '<button type="button" class="filter-pill' + (agSuc ? '' : ' active') + '" data-s="">Todas</button>' +
      sucursales.filter(function (s) { return cuenta[s.key]; }).map(function (s) {
        return '<button type="button" class="filter-pill' + (agSuc === s.key ? ' active' : '') + '" data-s="' + esc(s.key) + '">' + esc(s.label) + '</button>';
      }).join('');
  }
  function agRow(x) {
    var avisos = [];
    if (x.no_aplica) avisos.push('<em class="nom-flag">Entró después de ' + ag.anio + '</em>');
    else if (x.sin_ingreso) avisos.push('<em class="nom-flag is-warn" title="Captura la fecha de ingreso en Sueldos">Sin fecha de ingreso: año completo</em>');
    if (x.mensual == null) avisos.push('<em class="nom-flag is-warn">Falta el sueldo neto</em>');
    return '<tr data-k="' + esc(key(x)) + '">' +
      '<td><div class="nom-who"><span class="post-avatar" aria-hidden="true">' + esc(iniciales(x.name)) + '</span><div><b>' + esc(x.name) + '</b><small>' + esc(x.role_label) + '</small>' + avisos.join('') + '</div></div></td>' +
      '<td class="nom-suc">' + sucTag(x) + '</td>' +
      '<td class="nom-suc">' + (x.ingreso ? fechaCorta(x.ingreso) : '<span class="nom-dim">—</span>') + '</td>' +
      '<td class="nom-num"><label class="nom-money nom-dias' + (x.dias_manual ? ' is-manual' : '') + '"><input inputmode="numeric" autocomplete="off" data-dias value="' + (x.dias_manual ? x.dias : '') + '" placeholder="' + x.dias_auto + '" aria-label="Días trabajados de ' + esc(x.name) + '"' + (x.no_aplica ? ' disabled' : '') + '></label>' +
        (x.dias_manual ? '<small class="nom-dias-note">a mano · calculado ' + x.dias_auto + '</small>' : '') + '</td>' +
      '<td class="nom-num">' + money(x.mensual) + '</td>' +
      '<td class="nom-num">' + money(x.diario) + '</td>' +
      '<td class="nom-num nom-ag"><span class="nom-ag-cell">' + money(x.aguinaldo) +
        (x.aguinaldo != null ? '<button type="button" class="nom-q is-sm" data-ag-help title="¿Cómo se conformó?" aria-label="Cómo se conformó el aguinaldo de ' + esc(x.name) + '">?</button>' : '') + '</span></td>' +
      '<td class="nom-act">' + (x.aguinaldo != null ? agMenu(x) : '') + '</td>' +
    '</tr>';
  }
  var IC_PDF = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8Z"/><path d="M14 3v5h5M12 12v6M9 15l3 3 3-3"/></svg>';
  var IC_PRN = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9V3h12v6"/><rect x="3" y="9" width="18" height="8" rx="2"/><path d="M6 14h12v7H6Z"/></svg>';
  function agMenu(x) {
    return '<div class="row-menu">' +
      '<button type="button" class="row-menu-btn" data-ag-menu aria-label="Recibo de aguinaldo de ' + esc(x.name) + '" aria-haspopup="true" aria-expanded="false"><svg viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="19" cy="12" r="1.8"/></svg></button>' +
      '<div class="row-menu-dropdown">' +
        '<button type="button" class="row-menu-item" data-recibo="pdf">' + IC_PDF + ' Recibo PDF</button>' +
        '<button type="button" class="row-menu-item" data-recibo="print">' + IC_PRN + ' Imprimir recibo</button>' +
      '</div></div>';
  }
  function cerrarMenus(salvo) {
    agBody.querySelectorAll('.row-menu.is-open').forEach(function (m) {
      if (m === salvo) return;
      m.classList.remove('is-open'); m.querySelector('.row-menu-btn').setAttribute('aria-expanded', 'false');
    });
  }
  function agRender() {
    if (!ag) return;
    $('agAnioTxt').textContent = ag.anio;
    var list = agLista(), total = 0, n = 0, mensual = 0;
    list.forEach(function (x) { if (x.aguinaldo != null) { total += x.aguinaldo; n++; mensual += x.mensual; } });
    $('agSub').textContent = n + (n === 1 ? ' trabajador' : ' trabajadores') + ' con aguinaldo · total ' + money(total);
    if (!ag.items.length) { agBody.innerHTML = '<tr><td colspan="8" class="vac-empty">Todavía no hay trabajadores.</td></tr>'; $('agFoot').innerHTML = ''; return; }
    agBody.innerHTML = list.length ? list.map(agRow).join('') : '<tr><td colspan="8" class="vac-empty">Nadie coincide con la búsqueda.</td></tr>';
    $('agFoot').innerHTML = list.length ? '<tr class="nom-total"><td colspan="4">Total' + (agSuc ? ' · ' + esc((list[0] || {}).sucursal_label || '') : '') + '</td><td class="nom-num">' + money(mensual) + '</td><td></td><td class="nom-num nom-ag">' + money(total) + '</td><td></td></tr>' : '';
  }
  function loadAg() {
    agDirty = false;
    agBody.innerHTML = '<tr><td colspan="8" class="vac-empty">Calculando…</td></tr>';
    return api('/api/admin/nomina/aguinaldo?anio=' + agAnio).then(function (d) {
      ag = d; agFiltros(); agRender();
    }).catch(function (e) { agBody.innerHTML = '<tr><td colspan="8" class="vac-empty">' + esc(e.message) + '</td></tr>'; });
  }
  $('agYears').addEventListener('click', function (e) { var b = e.target.closest('[data-y]'); if (!b) return; agAnio = +b.getAttribute('data-y'); agFiltros(); loadAg(); });
  $('agSuc').addEventListener('click', function (e) { var b = e.target.closest('[data-s]'); if (!b) return; agSuc = b.getAttribute('data-s'); agFiltros(); agRender(); });
  $('agSearch').addEventListener('input', function () { agQ = this.value; agRender(); });
  // Días trabajados a mano (vacío = volver al cálculo con la fecha de ingreso).
  function guardarDias(inp) {
    var tr = inp.closest('tr[data-k]'); if (!tr || !ag) return;
    var x = ag.items.filter(function (i) { return key(i) === tr.getAttribute('data-k'); })[0]; if (!x) return;
    var raw = inp.value.replace(/\D/g, ''), v = raw === '' ? null : +raw;
    if (v != null && v > 366) { inp.classList.add('is-bad'); toast('Los días trabajados van de 0 a 365.'); return; }
    if ((v == null && !x.dias_manual) || (v != null && x.dias_manual && v === x.dias)) return;
    inp.classList.add('is-saving');
    api('/api/admin/nomina/aguinaldo/' + ag.anio + '/' + encodeURIComponent(x.role) + '/' + x.id, 'PUT', { dias: v }).then(function () {
      return api('/api/admin/nomina/aguinaldo?anio=' + ag.anio);
    }).then(function (d) {
      ag = d; agRender();
      var row = agBody.querySelector('tr[data-k="' + key(x) + '"] .nom-dias');
      if (row) { row.classList.add('is-ok'); setTimeout(function () { row.classList.remove('is-ok'); }, 1200); }
    }).catch(function (e) { inp.classList.remove('is-saving'); inp.classList.add('is-bad'); toast(e.message); });
  }
  agBody.addEventListener('focusout', function (e) { if (e.target.matches('input[data-dias]')) guardarDias(e.target); });
  agBody.addEventListener('keydown', function (e) {
    if (!e.target.matches('input[data-dias]')) return;
    if (e.key === 'Enter') { e.preventDefault(); e.target.blur(); }
  });
  agBody.addEventListener('input', function (e) {
    if (!e.target.matches('input[data-dias]')) return;
    var v = e.target.value.replace(/\D/g, '').slice(0, 3);
    if (v !== e.target.value) e.target.value = v;
    e.target.classList.remove('is-bad');
  });

  // ---- "?": cómo se conforma el aguinaldo ----
  var helpBox = $('agHelp'), helpBtn = null;
  function n2(v) { return Number(v).toLocaleString('es-MX', { minimumFractionDigits: 2, maximumFractionDigits: 2 }); }
  function helpGeneral() {
    return '<strong class="nom-help-title">Así se conforma el aguinaldo</strong>' +
      '<div class="nom-help-formula"><span>Neto mensual</span><i>÷</i><b>30</b><i>=</i><span>Diario</span></div>' +
      '<div class="nom-help-formula"><span>Diario</span><i>×</i><b>0.0410958904109589</b><i>×</i><span>Días trabajados</span><i>=</i><span class="is-res">Aguinaldo</span></div>' +
      '<ol class="nom-help-list">' +
        '<li><b>Neto mensual</b>: el sueldo neto de Sueldos (el bruto no entra al cálculo).</li>' +
        '<li><b>Diario</b>: el neto mensual entre 30.</li>' +
        '<li><b>0.0410958904109589</b> = 15 ÷ 365: 15 días de aguinaldo por un año completo.</li>' +
        '<li><b>Días trabajados</b>: del 1 de enero (o su fecha de ingreso, si entró ese año) al 31 de diciembre; año completo = 365. Se pueden escribir a mano por faltas o incapacidades.</li>' +
      '</ol><p class="nom-help-foot">Es la fórmula del Excel de Avante.</p>';
  }
  function helpDe(x) {
    var diasTxt = x.dias_manual ? 'escritos a mano (el cálculo daba ' + x.dias_auto + ')'
      : x.sin_ingreso ? 'sin fecha de ingreso: se toma el año completo'
      : (x.dias_auto >= 365 ? 'año completo (ingresó el ' + fechaCorta(x.ingreso) + ')' : 'del ' + fechaCorta(x.ingreso) + ' al 31/12/' + ag.anio);
    return '<strong class="nom-help-title">Aguinaldo ' + ag.anio + ' de ' + esc(x.name) + '</strong>' +
      '<div class="nom-help-steps">' +
        '<div><span>Neto mensual</span><b>$' + n2(x.mensual) + '</b></div>' +
        '<div><span>÷ 30 = diario</span><b>$' + n2(x.mensual / 30) + '</b></div>' +
        '<div><span>× 0.0410958904109589 <small>(15 ÷ 365)</small></span><b>$' + n2(x.mensual / 30 * ag.factor) + '</b></div>' +
        '<div><span>× ' + x.dias + ' días trabajados <small>' + esc(diasTxt) + '</small></span><b></b></div>' +
        '<div class="is-res"><span>Aguinaldo</span><b>$' + n2(x.aguinaldo) + '</b></div>' +
      '</div>';
  }
  function openHelp(btn, html) {
    if (helpBtn === btn && !helpBox.hidden) { closeHelp(); return; }
    closeHelp();
    helpBox.innerHTML = html; helpBox.hidden = false; helpBtn = btn;
    btn.classList.add('is-on'); btn.setAttribute('aria-expanded', 'true');
    var r = btn.getBoundingClientRect(), w = helpBox.offsetWidth, h = helpBox.offsetHeight;
    // El "?" del título abre hacia la derecha; el de cada fila, hacia la izquierda.
    var left = btn.id === 'agHelpBtn' ? r.left - 8 : r.right - w;
    left = Math.min(Math.max(12, left), window.innerWidth - w - 12);
    var top = r.bottom + 8;
    if (top + h > window.innerHeight - 12 && r.top - h - 8 > 12) top = r.top - h - 8;
    helpBox.style.left = left + 'px'; helpBox.style.top = (top + window.pageYOffset) + 'px';
  }
  function closeHelp() {
    if (helpBox.hidden) return;
    helpBox.hidden = true;
    if (helpBtn) { helpBtn.classList.remove('is-on'); helpBtn.setAttribute('aria-expanded', 'false'); }
    helpBtn = null;
  }
  $('agHelpBtn').addEventListener('click', function (e) { e.stopPropagation(); openHelp(this, helpGeneral()); });
  agBody.addEventListener('click', function (e) {
    var mb = e.target.closest('[data-ag-menu]');
    if (mb) {
      e.stopPropagation(); closeHelp();
      var m = mb.closest('.row-menu'), abrir = !m.classList.contains('is-open');
      cerrarMenus(m); m.classList.toggle('is-open', abrir); mb.setAttribute('aria-expanded', abrir ? 'true' : 'false');
      return;
    }
    var rb = e.target.closest('[data-recibo]');
    if (rb && ag) {
      e.stopPropagation(); cerrarMenus();
      var rt = rb.closest('tr[data-k]'), rx = ag.items.filter(function (i) { return key(i) === rt.getAttribute('data-k'); })[0];
      if (rx) { if (rb.getAttribute('data-recibo') === 'pdf') reciboPdf(rx); else reciboPrint(rx); }
      return;
    }
    var b = e.target.closest('[data-ag-help]'); if (!b || !ag) return;
    e.stopPropagation();
    var tr = b.closest('tr[data-k]'), x = ag.items.filter(function (i) { return key(i) === tr.getAttribute('data-k'); })[0];
    if (x) openHelp(b, helpDe(x));
  });
  helpBox.addEventListener('click', function (e) { e.stopPropagation(); });
  document.addEventListener('click', function () { closeHelp(); cerrarMenus(); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') { closeHelp(); cerrarMenus(); } });
  window.addEventListener('resize', closeHelp);

  // ---- exportar ----
  var LIBS = {
    xlsx: 'https://cdnjs.cloudflare.com/ajax/libs/xlsx/0.18.5/xlsx.full.min.js',
    jspdf: 'https://cdnjs.cloudflare.com/ajax/libs/jspdf/2.5.1/jspdf.umd.min.js',
    autotable: 'https://cdnjs.cloudflare.com/ajax/libs/jspdf-autotable/3.8.2/jspdf.plugin.autotable.min.js'
  };
  var loaded = {};
  function loadScript(src) {
    if (loaded[src]) return loaded[src];
    loaded[src] = new Promise(function (res, rej) {
      var s = document.createElement('script');
      s.src = src; s.async = true; s.onload = res;
      s.onerror = function () { loaded[src] = null; rej(new Error('No se pudo cargar una librería (¿sin internet?).')); };
      document.head.appendChild(s);
    });
    return loaded[src];
  }
  function agExportRows() { return agLista().filter(function (x) { return !x.no_aplica; }); }
  function agTitulo() {
    var s = agSuc ? sucursales.filter(function (x) { return x.key === agSuc; })[0] : null;
    return 'Aguinaldo ' + ag.anio + (s ? ' · ' + s.label : '');
  }
  function agArchivo() { return ('aguinaldo-' + ag.anio + (agSuc ? '-' + agSuc : '')); }
  function r2(n) { return Math.round((n || 0) * 100) / 100; }
  $('agExcel').addEventListener('click', function () {
    if (!ag) return;
    var rows = agExportRows();
    if (!rows.length) { toast('No hay trabajadores para exportar.'); return; }
    loadScript(LIBS.xlsx).then(function () {
      var X = window.XLSX;
      // Igual que su Excel (MENSUAL = sueldo neto): DIARIO = MENSUAL/30 y AGUINALDO = DIARIO*0.0410958904109589*TRABAJA (con fórmulas).
      var aoa = [[agTitulo()], [], ['NOMBRE', 'PUESTO', 'SUCURSAL', 'INGRESO', 'TRABAJA', 'MENSUAL', 'DIARIO', 'AGUINALDO']];
      rows.forEach(function (x) { aoa.push([x.name, x.role_label, x.sucursal_label, fechaCorta(x.ingreso), x.dias, x.mensual == null ? '' : x.mensual, '', '']); });
      var ws = X.utils.aoa_to_sheet(aoa), first = 4, last = 3 + rows.length;
      rows.forEach(function (x, i) {
        var r = first + i;
        if (x.mensual == null) return;
        ws['G' + r] = { t: 'n', v: r2(x.mensual / 30), f: 'F' + r + '/30', z: '#,##0.00' };
        ws['H' + r] = { t: 'n', v: x.aguinaldo, f: '+G' + r + '*' + ag.factor + '*E' + r, z: '#,##0.00' };
        ws['F' + r].z = '"$"#,##0.00';
      });
      var tot = last + 1;
      ws['A' + tot] = { t: 's', v: 'TOTAL' };
      ws['F' + tot] = { t: 'n', v: r2(rows.reduce(function (a, x) { return a + (x.mensual || 0); }, 0)), f: 'SUM(F' + first + ':F' + last + ')', z: '"$"#,##0.00' };
      ws['H' + tot] = { t: 'n', v: r2(rows.reduce(function (a, x) { return a + (x.aguinaldo || 0); }, 0)), f: 'SUM(H' + first + ':H' + last + ')', z: '"$"#,##0.00' };
      ws['!ref'] = 'A1:H' + tot;
      ws['!cols'] = [{ wch: 36 }, { wch: 22 }, { wch: 13 }, { wch: 12 }, { wch: 9 }, { wch: 13 }, { wch: 11 }, { wch: 13 }];
      ws['!merges'] = [{ s: { r: 0, c: 0 }, e: { r: 0, c: 7 } }];
      var wb = X.utils.book_new();
      X.utils.book_append_sheet(wb, ws, 'Aguinaldo ' + ag.anio);
      X.writeFile(wb, agArchivo() + '.xlsx');
      toast('Excel descargado.');
    }).catch(function (e) { toast(e.message); });
  });
  function agTablaBody(rows) {
    return rows.map(function (x) { return [x.name, x.sucursal_label, fechaCorta(x.ingreso) || '—', String(x.dias), money(x.mensual), money(x.diario), money(x.aguinaldo)]; });
  }
  function agTotal(rows) { return money(r2(rows.reduce(function (a, x) { return a + (x.aguinaldo || 0); }, 0))); }
  $('agPdf').addEventListener('click', function () {
    if (!ag) return;
    var rows = agExportRows();
    if (!rows.length) { toast('No hay trabajadores para exportar.'); return; }
    loadScript(LIBS.jspdf).then(function () { return loadScript(LIBS.autotable); }).then(function () {
      var doc = new window.jspdf.jsPDF({ orientation: 'landscape', unit: 'pt', format: 'letter' });
      doc.setFont('helvetica', 'bold'); doc.setFontSize(16); doc.text('Avante Optics · ' + agTitulo(), 40, 44);
      doc.setFont('helvetica', 'normal'); doc.setFontSize(9); doc.setTextColor(110);
      doc.text('Diario = neto mensual ÷ 30 · Aguinaldo = diario × ' + ag.factor + ' × días trabajados · Generado el ' + new Date().toLocaleDateString('es-MX'), 40, 60);
      doc.autoTable({
        startY: 74,
        head: [['Trabajador', 'Sucursal', 'Ingreso', 'Días', 'Neto mensual', 'Diario', 'Aguinaldo', 'Firma']],
        body: agTablaBody(rows).map(function (r) { return r.concat(['']); }),
        foot: [['Total', '', '', '', '', '', agTotal(rows), '']],
        styles: { fontSize: 9, cellPadding: 5, minCellHeight: 26, valign: 'middle' },
        headStyles: { fillColor: [4, 28, 255] },
        footStyles: { fillColor: [238, 240, 255], textColor: 20, fontStyle: 'bold' },
        columnStyles: { 3: { halign: 'right' }, 4: { halign: 'right' }, 5: { halign: 'right' }, 6: { halign: 'right', fontStyle: 'bold' }, 7: { cellWidth: 150 } },
        didParseCell: function (h) { if (h.section !== 'body' && h.column.index >= 3 && h.column.index < 7) h.cell.styles.halign = 'right'; },
        didDrawCell: function (h) {
          if (h.section !== 'body' || h.column.index !== 7) return;
          doc.setDrawColor(120); doc.setLineWidth(.6);
          doc.line(h.cell.x + 8, h.cell.y + h.cell.height - 6, h.cell.x + h.cell.width - 8, h.cell.y + h.cell.height - 6);
        }
      });
      doc.save(agArchivo() + '.pdf');
      toast('PDF descargado.');
    }).catch(function (e) { toast(e.message); });
  });
  $('agPrint').addEventListener('click', function () {
    if (!ag) return;
    var rows = agExportRows();
    if (!rows.length) { toast('No hay trabajadores para imprimir.'); return; }
    var html = '<!DOCTYPE html><html lang="es"><head><meta charset="utf-8"><title>' + esc(agTitulo()) + '</title><style>' +
      'body{font-family:Arial,Helvetica,sans-serif;color:#111;margin:24px}h1{font-size:18px;margin:0 0 4px}p{font-size:11px;color:#555;margin:0 0 14px}' +
      'table{width:100%;border-collapse:collapse;font-size:11.5px}th,td{padding:6px 8px;border-bottom:1px solid #ddd;text-align:left}th{background:#eef0ff;font-size:10.5px;text-transform:uppercase;letter-spacing:.04em}' +
      '.n{text-align:right;white-space:nowrap}.f{width:170px}tbody td{height:30px}tbody td.f{border-bottom:1px solid #111}tfoot td{font-weight:bold;border-top:2px solid #111}@page{size:letter landscape;margin:12mm}</style></head><body>' +
      '<h1>Avante Optics · ' + esc(agTitulo()) + '</h1><p>Diario = neto mensual ÷ 30 · Aguinaldo = diario × ' + ag.factor + ' × días trabajados</p>' +
      '<table><thead><tr><th>Trabajador</th><th>Sucursal</th><th>Ingreso</th><th class="n">Días</th><th class="n">Neto mensual</th><th class="n">Diario</th><th class="n">Aguinaldo</th><th class="f">Firma</th></tr></thead><tbody>' +
      agTablaBody(rows).map(function (r) { return '<tr>' + r.map(function (c, i) { return '<td' + (i >= 3 ? ' class="n"' : '') + '>' + esc(c) + '</td>'; }).join('') + '<td class="f"></td></tr>'; }).join('') +
      '</tbody><tfoot><tr><td colspan="6">Total</td><td class="n">' + agTotal(rows) + '</td><td></td></tr></tfoot></table></body></html>';
    imprimirHtml(html);
  });
  function imprimirHtml(html) {
    var fr = document.createElement('iframe');
    fr.style.cssText = 'position:fixed;right:0;bottom:0;width:0;height:0;border:0;';
    document.body.appendChild(fr);
    var d = fr.contentWindow.document; d.open(); d.write(html); d.close();
    setTimeout(function () { fr.contentWindow.focus(); fr.contentWindow.print(); setTimeout(function () { fr.remove(); }, 1500); }, 250);
  }

  // ---- recibo individual (con firma del trabajador) ----
  var LU = ['', 'UNO', 'DOS', 'TRES', 'CUATRO', 'CINCO', 'SEIS', 'SIETE', 'OCHO', 'NUEVE', 'DIEZ', 'ONCE', 'DOCE', 'TRECE', 'CATORCE', 'QUINCE', 'DIECISÉIS', 'DIECISIETE', 'DIECIOCHO', 'DIECINUEVE',
    'VEINTE', 'VEINTIUNO', 'VEINTIDÓS', 'VEINTITRÉS', 'VEINTICUATRO', 'VEINTICINCO', 'VEINTISÉIS', 'VEINTISIETE', 'VEINTIOCHO', 'VEINTINUEVE'];
  var LD = ['', '', '', 'TREINTA', 'CUARENTA', 'CINCUENTA', 'SESENTA', 'SETENTA', 'OCHENTA', 'NOVENTA'];
  var LC = ['', 'CIENTO', 'DOSCIENTOS', 'TRESCIENTOS', 'CUATROCIENTOS', 'QUINIENTOS', 'SEISCIENTOS', 'SETECIENTOS', 'OCHOCIENTOS', 'NOVECIENTOS'];
  function cien(n) {
    if (n === 100) return 'CIEN';
    var c = LC[Math.floor(n / 100)], r = n % 100;
    var t = r < 30 ? LU[r] : LD[Math.floor(r / 10)] + (r % 10 ? ' Y ' + LU[r % 10] : '');
    return c + (c && t ? ' ' : '') + t;
  }
  function apoc(s) { return s.replace(/VEINTIUNO$/, 'VEINTIÚN').replace(/UNO$/, 'UN'); }
  function milLetras(n) { // 0..999,999
    var m = Math.floor(n / 1000), r = n % 1000, s = '';
    if (m) s = (m === 1 ? 'MIL' : apoc(cien(m)) + ' MIL');
    if (r) s += (s ? ' ' : '') + cien(r);
    return s;
  }
  function pesosLetras(v) {
    var t = Math.round((v || 0) * 100), n = Math.floor(t / 100), cts = t % 100, s;
    if (!n) s = 'CERO';
    else {
      var mm = Math.floor(n / 1e6), r = n % 1e6;
      s = mm ? (mm === 1 ? 'UN MILLÓN' : apoc(milLetras(mm)) + ' MILLONES') : '';
      if (r) s += (s ? ' ' : '') + milLetras(r); else s += ' DE';
    }
    return apoc(s) + (n === 1 ? ' PESO ' : ' PESOS ') + (cts < 10 ? '0' : '') + cts + '/100 M.N.';
  }
  function fechaLarga(d) { return d.toLocaleDateString('es-MX', { day: 'numeric', month: 'long', year: 'numeric' }); }
  function reciboDatos(x) {
    return {
      titulo: 'Recibo de aguinaldo ' + ag.anio,
      fecha: fechaLarga(new Date()),
      datos: [['Trabajador', x.name], ['Puesto', x.role_label || '—'], ['Sucursal', x.sucursal_label || '—'],
        ['Fecha de ingreso', x.ingreso ? fechaCorta(x.ingreso) : 'Sin fecha (año completo)']],
      calculo: [['Sueldo neto mensual', money(x.mensual)], ['Salario diario (neto ÷ 30)', money(x.diario)],
        ['Días trabajados en ' + ag.anio, String(x.dias)], ['Factor', String(ag.factor)]],
      total: money(x.aguinaldo),
      texto: 'Recibí de Avante Optics la cantidad de ' + money(x.aguinaldo) + ' (' + pesosLetras(x.aguinaldo) + ') por concepto de aguinaldo correspondiente al año ' + ag.anio +
        ', calculado sobre ' + x.dias + ' días trabajados. Con este pago no se me adeuda cantidad alguna por este concepto.',
      nombre: x.name,
      archivo: 'recibo-aguinaldo-' + ag.anio + '-' + (norm(x.name).replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'trabajador')
    };
  }
  function reciboPdf(x) {
    var R = reciboDatos(x);
    loadScript(LIBS.jspdf).then(function () {
      var doc = new window.jspdf.jsPDF({ unit: 'pt', format: 'letter' }), W = doc.internal.pageSize.getWidth(), L = 56, Rr = W - 56, y = 64;
      doc.setFont('helvetica', 'bold'); doc.setFontSize(18); doc.setTextColor(4, 28, 255); doc.text('Avante Optics', L, y);
      doc.setTextColor(20); doc.setFontSize(13); doc.text(R.titulo, Rr, y, { align: 'right' });
      doc.setFont('helvetica', 'normal'); doc.setFontSize(9.5); doc.setTextColor(110); doc.text(R.fecha, Rr, y + 16, { align: 'right' });
      y += 30; doc.setDrawColor(4, 28, 255); doc.setLineWidth(1.4); doc.line(L, y, Rr, y);
      function bloque(t, filas) {
        y += 28; doc.setFont('helvetica', 'bold'); doc.setFontSize(10); doc.setTextColor(4, 28, 255); doc.text(t.toUpperCase(), L, y);
        y += 6;
        filas.forEach(function (f) {
          y += 19; doc.setFont('helvetica', 'normal'); doc.setFontSize(10.5); doc.setTextColor(100); doc.text(f[0], L, y);
          doc.setTextColor(20); doc.setFont('helvetica', 'bold'); doc.text(f[1], Rr, y, { align: 'right' });
          doc.setDrawColor(225); doc.setLineWidth(.5); doc.line(L, y + 7, Rr, y + 7);
        });
      }
      bloque('Datos del trabajador', R.datos);
      bloque('Cálculo', R.calculo);
      y += 30; doc.setFillColor(238, 240, 255); doc.roundedRect(L, y, Rr - L, 44, 8, 8, 'F');
      doc.setFont('helvetica', 'bold'); doc.setFontSize(11); doc.setTextColor(4, 28, 255); doc.text('AGUINALDO A PAGAR', L + 16, y + 27);
      doc.setFontSize(17); doc.setTextColor(20); doc.text(R.total, Rr - 16, y + 28, { align: 'right' });
      y += 72; doc.setFont('helvetica', 'normal'); doc.setFontSize(10.5); doc.setTextColor(40);
      var lineas = doc.splitTextToSize(R.texto, Rr - L); doc.text(lineas, L, y, { lineHeightFactor: 1.5 });
      y += lineas.length * 16 + 96;
      var cx = W / 2; doc.setDrawColor(20); doc.setLineWidth(.8); doc.line(cx - 130, y, cx + 130, y);
      doc.setFont('helvetica', 'bold'); doc.setFontSize(10.5); doc.setTextColor(20); doc.text(R.nombre, cx, y + 16, { align: 'center' });
      doc.setFont('helvetica', 'normal'); doc.setFontSize(9); doc.setTextColor(110); doc.text('Firma del trabajador', cx, y + 30, { align: 'center' });
      doc.save(R.archivo + '.pdf');
      toast('Recibo descargado.');
    }).catch(function (e) { toast(e.message); });
  }
  function reciboPrint(x) {
    var R = reciboDatos(x);
    function filas(a) { return a.map(function (f) { return '<tr><td>' + esc(f[0]) + '</td><td class="n">' + esc(f[1]) + '</td></tr>'; }).join(''); }
    imprimirHtml('<!DOCTYPE html><html lang="es"><head><meta charset="utf-8"><title>' + esc(R.titulo + ' · ' + R.nombre) + '</title><style>' +
      'body{font-family:Arial,Helvetica,sans-serif;color:#141414;margin:0;font-size:13px}.hd{display:flex;justify-content:space-between;align-items:flex-end;border-bottom:2px solid #041cff;padding-bottom:10px}' +
      '.brand{font-size:22px;font-weight:bold;color:#041cff}.tt{text-align:right}.tt b{font-size:16px;display:block}.tt span{color:#666;font-size:12px}' +
      'h2{font-size:11.5px;color:#041cff;letter-spacing:.05em;text-transform:uppercase;margin:26px 0 4px}table{width:100%;border-collapse:collapse}td{padding:7px 0;border-bottom:1px solid #e3e3e3;color:#555}' +
      'td.n{text-align:right;color:#141414;font-weight:bold}.tot{display:flex;justify-content:space-between;align-items:center;background:#eef0ff;border-radius:10px;padding:14px 18px;margin-top:26px;-webkit-print-color-adjust:exact;print-color-adjust:exact}' +
      '.tot span{color:#041cff;font-weight:bold}.tot b{font-size:22px}p{line-height:1.6;margin:26px 0 0}.firma{width:340px;margin:110px auto 0;text-align:center;border-top:1px solid #141414;padding-top:8px}' +
      '.firma b{display:block}.firma span{color:#666;font-size:12px}@page{size:letter portrait;margin:18mm}</style></head><body>' +
      '<div class="hd"><div class="brand">Avante Optics</div><div class="tt"><b>' + esc(R.titulo) + '</b><span>' + esc(R.fecha) + '</span></div></div>' +
      '<h2>Datos del trabajador</h2><table>' + filas(R.datos) + '</table>' +
      '<h2>Cálculo</h2><table>' + filas(R.calculo) + '</table>' +
      '<div class="tot"><span>AGUINALDO A PAGAR</span><b>' + esc(R.total) + '</b></div>' +
      '<p>' + esc(R.texto) + '</p>' +
      '<div class="firma"><b>' + esc(R.nombre) + '</b><span>Firma del trabajador</span></div></body></html>');
  }


  load(); loadDocs();
  showTab((location.hash || '').replace('#', '') || 'sueldos');
  requestAnimationFrame(function () { moveTabs(true); });
})();