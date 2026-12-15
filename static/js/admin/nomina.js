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
  function dif(x) { return x.bruto != null && x.neto != null ? x.bruto - x.neto : null; }
  function rowHTML(x) {
    var d = dif(x);
    return '<tr data-k="' + esc(key(x)) + '">' +
      '<td><div class="nom-who"><span class="post-avatar" aria-hidden="true">' + esc(iniciales(x.name)) + '</span><div><b>' + esc(x.name) + '</b><small>' + esc(x.email) + '</small></div></div></td>' +
      '<td><span class="nom-role">' + esc(x.role_label) + '</span></td>' +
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
    if (!items.length) { body.innerHTML = '<tr><td colspan="5" class="vac-empty">Todavía no hay trabajadores. Se dan de alta en Admin → Trabajadores.</td></tr>'; return; }
    if (!list.length) { body.innerHTML = '<tr><td colspan="5" class="vac-empty">Nadie coincide con la búsqueda.</td></tr>'; return; }
    var prev = '', html = '';
    list.forEach(function (x) {
      if (!suc && x.sucursal !== prev) html += '<tr class="nom-divider"><td colspan="5">' + esc(x.sucursal_label) + '</td></tr>';
      prev = x.sucursal;
      html += rowHTML(x);
    });
    body.innerHTML = html;
  }
  function load() {
    return api('/api/admin/nomina').then(function (d) {
      items = d.items || []; sucursales = d.sucursales || [];
      filtros(); stats(); render();
    }).catch(function (e) {
      body.innerHTML = '<tr><td colspan="5" class="vac-empty">' + esc(e.message) + '</td></tr>';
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
      if (focoEn && foco) { var n = row.querySelector('[data-f="' + foco + '"]'); if (n) n.focus(); }
      var ok = row.querySelector('[data-f="' + f + '"]'); if (ok) { ok.closest('.nom-money').classList.add('is-ok'); setTimeout(function () { ok.closest('.nom-money').classList.remove('is-ok'); }, 1200); }
      stats();
    }).catch(function (e) { inp.classList.remove('is-saving'); inp.classList.add('is-bad'); toast(e.message); });
  }
  body.addEventListener('focusout', function (e) { if (e.target.matches('input[data-f]')) guardar(e.target); });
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

  load(); loadDocs();
})();