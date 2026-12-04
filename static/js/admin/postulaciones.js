/* =========================================================
   ADMIN · POSTULACIONES (Bolsa de trabajo)
   Pestañas "Vacantes / Postulaciones" en /admin/vacantes.
     GET    /api/admin/postulaciones
     PATCH  /api/admin/postulaciones/:id/estado {estado}
     DELETE /api/admin/postulaciones/:id
     GET    /admin/postulaciones/:id/cv   (?descargar=1)
   Al abrir una postulación "Nueva" se marca como "Revisada".
   /admin/vacantes#postulaciones abre directo esta pestaña (es el
   enlace que llega en el correo).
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
    if (!m) return '—';
    var h = +m[4], ap = h < 12 ? 'am' : 'pm';
    return (+m[3]) + ' ' + MESES[+m[2] - 1] + ' ' + m[1] + ' · ' + ((h % 12) || 12) + ':' + m[5] + ' ' + ap;
  }
  function telTxt(t) {
    var d = String(t || '').replace(/\D/g, '');
    if (d.length === 12 && d.indexOf('52') === 0) d = d.slice(2);
    if (d.length === 11 && d.charAt(0) === '1') return '+1 ' + d.slice(1, 4) + ' ' + d.slice(4, 7) + ' ' + d.slice(7);
    return d.length === 10 ? d.slice(0, 3) + ' ' + d.slice(3, 6) + ' ' + d.slice(6) : (t || '—');
  }
  function iniciales(n) { return String(n || '?').split(/\s+/).filter(Boolean).slice(0, 2).map(function (w) { return w.charAt(0).toUpperCase(); }).join(''); }
  function kb(n) { return n >= 1048576 ? (n / 1048576).toFixed(1).replace('.0', '') + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'; }
  // Por dónde llegó: correo (con CV adjunto) o WhatsApp (con enlace al CV)
  function canalTag(p) {
    return p.canal === 'whatsapp'
      ? '<span class="post-canal is-wa"><svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2C6.5 2 2 6.4 2 12c0 1.9.5 3.6 1.4 5.1L2 22l5.1-1.3A10 10 0 0 0 12 22c5.5 0 10-4.4 10-10S17.5 2 12 2Z"/></svg>WhatsApp</span>'
      : '<span class="post-canal"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z"/><path d="m22 6-10 7L2 6"/></svg>Correo</span>';
  }
  var ESTADOS = { nueva: 'Nueva', revisada: 'Revisada', contactada: 'Contactada', descartada: 'Descartada' };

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

  /* ---------------- pestañas ---------------- */
  var tabs = $('vacTabs'), glow = tabs.querySelector('.vac-seg-glow');
  function moveGlow(instant) {
    var on = tabs.querySelector('button.is-on');
    if (!on || !on.offsetWidth) return;
    if (instant) glow.style.transition = 'none';
    glow.style.width = on.offsetWidth + 'px'; glow.style.height = on.offsetHeight + 'px';
    glow.style.transform = 'translate(' + on.offsetLeft + 'px,' + on.offsetTop + 'px)';
    glow.style.opacity = '1';
    if (instant) { void glow.offsetWidth; glow.style.transition = ''; }
  }
  function showTab(name, instant) {
    tabs.querySelectorAll('button[data-v]').forEach(function (b) {
      var on = b.getAttribute('data-v') === name;
      b.classList.toggle('is-on', on); b.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    document.querySelectorAll('.vac-page [data-pane]').forEach(function (p) { p.hidden = p.getAttribute('data-pane') !== name; });
    moveGlow(instant);
    var h = name === 'postulaciones' ? '#postulaciones' : '';
    if (location.hash !== h && history.replaceState) history.replaceState(null, '', location.pathname + location.search + h);
  }
  tabs.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-v]');
    if (!b) return;
    showTab(b.getAttribute('data-v'));
    pop(b);
  });
  window.addEventListener('resize', function () { moveGlow(true); });
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () { moveGlow(true); });

  /* ---------------- lista ---------------- */
  var items = [], filtro = '', vacFiltro = '', q = '';
  var body = $('postBody');

  function render() {
    var words = norm(q).split(/\s+/).filter(Boolean);
    var list = items.filter(function (p) {
      if (filtro && p.estado !== filtro) return false;
      if (vacFiltro && String(p.vacante_id) !== vacFiltro) return false;
      var hay = norm(p.nombre + ' ' + p.correo + ' ' + p.telefono + ' ' + p.vacante_titulo + ' ' + p.sucursal_label);
      return words.every(function (w) { return hay.indexOf(w) !== -1; });
    });
    var nuevas = items.filter(function (p) { return p.estado === 'nueva'; }).length;
    var badge = $('postBadge');
    badge.textContent = nuevas; badge.hidden = !nuevas;
    $('postSub').textContent = (items.length === 1 ? '1 recibida' : items.length + ' recibidas') + (nuevas ? ' · ' + nuevas + (nuevas === 1 ? ' nueva' : ' nuevas') : '');
    if (!list.length) {
      body.innerHTML = '<tr><td colspan="7" class="vac-empty">' + (items.length
        ? 'No hay postulaciones que coincidan.'
        : 'Todavía no llegan postulaciones. Aparecen aquí cuando alguien se postula por correo desde la Bolsa de trabajo.') + '</td></tr>';
      return;
    }
    body.innerHTML = list.map(function (p, i) {
      return '<tr data-id="' + p.id + '" class="' + (p.estado === 'nueva' ? 'is-new' : '') + '" style="--i:' + i + '">' +
        '<td class="p-cand"><div class="post-cand"><span class="post-avatar">' + esc(iniciales(p.nombre)) + '</span><div><b>' + esc(p.nombre) + '</b><small>' + esc(p.correo) + '</small></div></div></td>' +
        '<td class="p-vac"><div class="vac-cell-title"><b>' + esc(p.vacante_titulo) + '</b><small>' + esc(p.sucursal_label) + '</small></div></td>' +
        '<td class="p-tel">' + esc(telTxt(p.telefono)) + '</td>' +
        '<td class="p-cv">' + (p.tiene_cv
          ? '<a class="post-cv-btn" href="/admin/postulaciones/' + p.id + '/cv" target="_blank" rel="noopener" data-cv><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/></svg>Ver CV</a>'
          : '<span class="post-cv-none" title="El CV llegó solo al correo">En el correo</span>') + '</td>' +
        '<td class="p-est"><span class="post-badge is-' + esc(p.estado) + '">' + esc(ESTADOS[p.estado] || p.estado) + '</span></td>' +
        '<td class="p-fecha"><span class="post-fecha">' + fecha(p.created_at) + '</span>' + canalTag(p) + '</td>' +
        '<td class="p-act"><div class="row-menu">' +
          '<button type="button" class="row-menu-btn" aria-label="Más acciones" aria-haspopup="true" aria-expanded="false"><svg viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="19" cy="12" r="2"/></svg></button>' +
          '<div class="row-menu-dropdown">' +
            '<button type="button" class="row-menu-item" data-act="ver"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7-11-7-11-7Z"/><circle cx="12" cy="12" r="3"/></svg> Ver detalle</button>' +
            (p.tiene_cv ? '<a class="row-menu-item" href="/admin/postulaciones/' + p.id + '/cv?descargar=1" data-cv><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3"/></svg> Descargar CV</a>' : '') +
            '<button type="button" class="row-menu-item delete" data-act="eliminar"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2m3 0-1 14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2L4 6"/></svg> Eliminar</button>' +
          '</div></div></td>' +
      '</tr>';
    }).join('');
  }

  // Menú de vacantes del filtro (las que tienen postulaciones)
  var vacWrap = $('postVacSelect'), vacBtn = vacWrap.querySelector('.admin-role-select-btn'), vacMenu = $('postVacMenu');
  function buildVacMenu() {
    var seen = {}, opts = [];
    items.forEach(function (p) {
      var k = String(p.vacante_id);
      if (!seen[k]) { seen[k] = { id: k, t: p.vacante_titulo, s: p.sucursal_label, n: 0 }; opts.push(seen[k]); }
      seen[k].n++;
    });
    if (vacFiltro && !seen[vacFiltro]) vacFiltro = '';
    vacMenu.innerHTML = '<button type="button" class="admin-role-option' + (vacFiltro ? '' : ' active') + '" data-value="">Todas las vacantes</button>' +
      opts.map(function (o) {
        return '<button type="button" class="admin-role-option' + (vacFiltro === o.id ? ' active' : '') + '" data-value="' + esc(o.id) + '">' + esc(o.t) + ' · ' + esc(o.s) + ' <small>(' + o.n + ')</small></button>';
      }).join('');
    syncVacBtn();
  }
  function syncVacBtn() {
    var on = vacMenu.querySelector('.admin-role-option.active');
    vacBtn.querySelector('span').textContent = on ? on.textContent.replace(/\s*\(\d+\)$/, '') : 'Todas las vacantes';
    vacWrap.classList.toggle('has-value', !!vacFiltro);
  }
  function setVac(v) {
    vacFiltro = v || '';
    vacMenu.querySelectorAll('.admin-role-option').forEach(function (o) { o.classList.toggle('active', o.getAttribute('data-value') === vacFiltro); });
    syncVacBtn(); render();
  }
  vacBtn.addEventListener('click', function (e) {
    e.stopPropagation();
    var open = !vacWrap.classList.contains('is-open');
    vacWrap.classList.toggle('is-open', open); vacBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
  });
  vacMenu.addEventListener('click', function (e) {
    var o = e.target.closest('.admin-role-option');
    if (!o) return;
    e.stopPropagation(); setVac(o.getAttribute('data-value'));
    vacWrap.classList.remove('is-open'); vacBtn.setAttribute('aria-expanded', 'false');
  });
  document.addEventListener('click', function (e) { if (!vacWrap.contains(e.target)) { vacWrap.classList.remove('is-open'); vacBtn.setAttribute('aria-expanded', 'false'); } });

  function load() {
    return api('/api/admin/postulaciones').then(function (d) { items = d.items || []; buildVacMenu(); render(); })
      .catch(function (e) { body.innerHTML = '<tr><td colspan="7" class="vac-empty">' + esc(e.message) + '</td></tr>'; $('postSub').textContent = ''; });
  }

  $('postSearch').addEventListener('input', function () { q = this.value.trim(); render(); });
  $('postFilters').addEventListener('click', function (e) {
    var b = e.target.closest('.filter-pill');
    if (!b) return;
    this.querySelectorAll('.filter-pill').forEach(function (x) { x.classList.toggle('active', x === b); });
    pop(b);
    filtro = b.getAttribute('data-f') || '';
    render();
  });

  // Desde la tabla de vacantes: "Ver postulaciones"
  document.addEventListener('vac:postulaciones', function (e) {
    showTab('postulaciones');
    $('postFilters').querySelectorAll('.filter-pill').forEach(function (x) { x.classList.toggle('active', !x.getAttribute('data-f')); });
    filtro = '';
    var id = String(e.detail && e.detail.id || '');
    if (!vacMenu.querySelector('.admin-role-option[data-value="' + id + '"]')) { setVac(''); toast('Esta vacante todavía no tiene postulaciones.'); return; }
    setVac(id);
    window.scrollTo({ top: tabs.getBoundingClientRect().top + window.pageYOffset - 90, behavior: reduce ? 'auto' : 'smooth' });
  });

  /* ---------------- menú y filas ---------------- */
  function closeMenus(except) {
    body.querySelectorAll('.row-menu.is-open').forEach(function (m) { if (m !== except) { m.classList.remove('is-open'); m.querySelector('.row-menu-btn').setAttribute('aria-expanded', 'false'); } });
  }
  document.addEventListener('click', function (e) { if (!e.target.closest('#postBody .row-menu')) closeMenus(); });
  body.addEventListener('click', function (e) {
    var row = e.target.closest('tr[data-id]');
    if (!row) return;
    var p = items.filter(function (x) { return String(x.id) === row.getAttribute('data-id'); })[0];
    if (!p) return;
    var mb = e.target.closest('.row-menu-btn');
    if (mb) {
      var m = mb.parentNode, open = !m.classList.contains('is-open');
      closeMenus(m); m.classList.toggle('is-open', open); mb.setAttribute('aria-expanded', open ? 'true' : 'false');
      return;
    }
    if (e.target.closest('[data-cv]')) { closeMenus(); marcarRevisada(p); return; }
    var act = e.target.closest('[data-act]');
    closeMenus();
    if (act && act.getAttribute('data-act') === 'eliminar') { openDel(p); return; }
    if (e.target.closest('.row-menu')) return;
    openDetail(p); // la fila completa (o "Ver detalle") abre el detalle
  });

  /* ---------------- detalle ---------------- */
  function openModal(m) { m.classList.add('open'); document.body.style.overflow = 'hidden'; }
  function closeModal(m) { m.classList.remove('open'); if (!document.querySelector('.admin-modal-overlay.open')) document.body.style.overflow = ''; }
  [$('postModal'), $('postDelModal')].forEach(function (m) {
    m.addEventListener('click', function (e) { if (e.target === m || e.target.closest('[data-close]')) closeModal(m); });
  });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    var d = $('postDelModal');
    if (d.classList.contains('open')) { closeModal(d); return; }
    if ($('postModal').classList.contains('open')) closeModal($('postModal'));
  });

  var segEl = $('postMEstado'), segGlow = segEl.querySelector('.vac-seg-glow');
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

  function setEstado(p, estado, silent) {
    if (p.estado === estado) return Promise.resolve();
    var prev = p.estado;
    p.estado = estado; render();
    return api('/api/admin/postulaciones/' + p.id + '/estado', 'PATCH', { estado: estado })
      .then(function () { if (!silent) toast('Marcada como ' + ESTADOS[estado].toLowerCase() + '.'); })
      .catch(function (er) { p.estado = prev; render(); if (cur === p) segSet(prev); toast(er.message); });
  }
  function marcarRevisada(p) { if (p.estado === 'nueva') setEstado(p, 'revisada', true); }

  var cur = null;
  function openDetail(p) {
    cur = p;
    $('postMAvatar').textContent = iniciales(p.nombre);
    $('postMName').textContent = p.nombre;
    $('postMVac').textContent = p.vacante_titulo + ' · ' + p.sucursal_label;
    var mail = $('postMMail');
    mail.href = 'mailto:' + p.correo + '?subject=' + encodeURIComponent('Tu postulación para ' + p.vacante_titulo + ' — Avante Optics');
    mail.querySelector('span').textContent = p.correo;
    var tel = $('postMTel');
    tel.href = 'tel:' + p.telefono;
    tel.querySelector('span').textContent = telTxt(p.telefono);
    var wa = String(p.telefono || '').replace(/\D/g, '');
    if (wa.length === 10) wa = '52' + wa;
    $('postMWa').href = 'https://wa.me/' + wa + '?text=' + encodeURIComponent('Hola, ' + p.nombre.split(' ')[0] + '. Te escribimos de Avante Optics por tu postulación para ' + p.vacante_titulo + '.');
    $('postMMsgWrap').hidden = !String(p.mensaje || '').trim();
    $('postMMsg').textContent = p.mensaje || '';
    $('postMCV').innerHTML = p.tiene_cv
      ? '<span class="post-cv-file"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/></svg><span><b>' + esc(p.cv_nombre) + '</b><small>' + kb(p.cv_size) + '</small></span></span>' +
        '<span class="post-cv-actions"><a class="btn small" href="/admin/postulaciones/' + p.id + '/cv" target="_blank" rel="noopener">Ver</a><a class="btn small" href="/admin/postulaciones/' + p.id + '/cv?descargar=1">Descargar</a></span>'
      : '<p class="post-cv-missing">El CV no se guardó en el panel; revísalo en el correo de la postulación.</p>';
    $('postMFoot').textContent = 'Recibida el ' + fecha(p.created_at) +
      (p.canal === 'whatsapp' ? ' · se postuló por WhatsApp (el mensaje trae el enlace a su CV)' : p.correo_enviado ? ' · el CV también llegó al correo' : '');
    marcarRevisada(p);
    openModal($('postModal'));
    requestAnimationFrame(function () { segSet(p.estado, true); });
  }
  segEl.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-v]');
    if (!b || !cur) return;
    segSet(b.getAttribute('data-v'));
    pop(b);
    setEstado(cur, b.getAttribute('data-v'));
  });
  window.addEventListener('resize', function () { if ($('postModal').classList.contains('open')) segMove(true); });
  $('postMDel').addEventListener('click', function () { if (cur) openDel(cur); });

  /* ---------------- eliminar ---------------- */
  var delP = null;
  function openDel(p) { delP = p; $('postDelName').textContent = p.nombre; openModal($('postDelModal')); }
  $('postDelOk').addEventListener('click', function () {
    if (!delP) return;
    var btn = this; btn.disabled = true;
    api('/api/admin/postulaciones/' + delP.id, 'DELETE').then(function () {
      closeModal($('postDelModal'));
      if (cur === delP) closeModal($('postModal'));
      items = items.filter(function (x) { return x !== delP; });
      buildVacMenu(); render();
      toast('Postulación eliminada.');
    }).catch(function (er) { toast(er.message); }).finally(function () { btn.disabled = false; });
  });

  showTab(location.hash === '#postulaciones' ? 'postulaciones' : 'vacantes', true);
  requestAnimationFrame(function () { moveGlow(true); });
  load();
})();