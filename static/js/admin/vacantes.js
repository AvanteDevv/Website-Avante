/* =========================================================
   ADMIN · VACANTES (Bolsa de trabajo)
     GET    /api/admin/vacantes
     POST   /api/admin/vacantes
     PUT    /api/admin/vacantes/:id
     PATCH  /api/admin/vacantes/:id/publicada  {publicada}
     DELETE /api/admin/vacantes/:id
   La pestaña Postulaciones vive en postulaciones.js.
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
  function norm(s) { return String(s || '').toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, ''); }
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  function fecha(s) { var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s || ''); return m ? (+m[3]) + ' ' + MESES[+m[2] - 1] + ' ' + m[1] : '—'; }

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
    var t = $('vacToast'); t.textContent = msg; t.classList.add('is-on');
    clearTimeout(toastT); toastT = setTimeout(function () { t.classList.remove('is-on'); }, 2600);
  }

  /* ---------------- tabla ---------------- */
  var items = [], filtro = '', q = '';
  var body = $('vacBody');

  function render() {
    var words = norm(q).split(/\s+/).filter(Boolean);
    var list = items.filter(function (v) {
      if (filtro === 'pub' && !v.publicada) return false;
      if (filtro === 'pausa' && v.publicada) return false;
      var hay = norm(v.titulo + ' ' + v.sucursal_label + ' ' + (v.tipos_labels || []).join(' '));
      return words.every(function (w) { return hay.indexOf(w) !== -1; });
    });
    var pub = items.filter(function (v) { return v.publicada; }).length;
    $('vacStatTotal').textContent = items.length;
    $('vacStatPub').textContent = pub;
    $('vacStatPausa').textContent = items.length - pub;
    $('vacSub').textContent = items.length === 1 ? '1 vacante creada' : items.length + ' vacantes creadas';
    if (!list.length) {
      body.innerHTML = '<tr><td colspan="7" class="vac-empty">' + (items.length
        ? 'No hay vacantes que coincidan.'
        : 'Todavía no hay vacantes. Usa «Crear vacante» para publicar la primera.') + '</td></tr>';
      return;
    }
    body.innerHTML = list.map(function (v, i) {
      return '<tr data-id="' + v.id + '" style="--i:' + i + '">' +
        '<td class="v-title"><div class="vac-cell-title"><b>' + esc(v.titulo) + '</b><small><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 10c0 7-9 13-9 13s-9-6-9-13a9 9 0 0 1 18 0z"/><circle cx="12" cy="10" r="3"/></svg>' + esc(v.sucursal_label) + '</small></div></td>' +
        '<td class="v-tags"><div class="vac-tags">' + (v.tipos_labels || []).map(function (t, i) { return '<span class="vac-tag t-' + esc((v.tipos || [])[i] || '') + '">' + esc(t) + '</span>'; }).join('') + '</div></td>' +
        '<td class="vac-pay v-pay">' + esc(v.salario_texto) + '</td>' +
        '<td class="v-hor">' + esc(v.horario_label) + (v.horario_texto ? '<small class="vac-sub">' + esc(v.horario_texto) + '</small>' : '') + '</td>' +
        '<td class="v-pub"><button type="button" class="vac-toggle' + (v.publicada ? ' is-on' : '') + '" data-pub aria-pressed="' + v.publicada + '" title="' + (v.publicada ? 'Pausar' : 'Publicar') + '"><i></i><span>' + (v.publicada ? 'Sí' : 'Pausada') + '</span></button></td>' +
        '<td class="v-fecha">' + fecha(v.created_at) + '</td>' +
        '<td class="v-act"><div class="row-menu">' +
          '<button type="button" class="row-menu-btn" aria-label="Más acciones" aria-haspopup="true" aria-expanded="false"><svg viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="19" cy="12" r="2"/></svg></button>' +
          '<div class="row-menu-dropdown">' +
            '<button type="button" class="row-menu-item" data-act="editar"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg> Editar</button>' +
            '<a class="row-menu-item" href="' + esc(v.url || '/bolsa-de-trabajo') + '" target="_blank" rel="noopener"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7-11-7-11-7Z"/><circle cx="12" cy="12" r="3"/></svg> Ver en la página</a>' +
            '<button type="button" class="row-menu-item" data-act="postulaciones"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6M16 13H8M16 17H8"/></svg> Ver postulaciones</button>' +
            '<button type="button" class="row-menu-item delete" data-act="eliminar"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2m3 0-1 14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2L4 6"/></svg> Eliminar</button>' +
          '</div></div></td>' +
      '</tr>';
    }).join('');
  }

  function load() {
    return api('/api/admin/vacantes').then(function (d) { items = d.items || []; render(); })
      .catch(function (e) { body.innerHTML = '<tr><td colspan="7" class="vac-empty">' + esc(e.message) + '</td></tr>'; $('vacSub').textContent = ''; });
  }

  $('vacSearch').addEventListener('input', function () { q = this.value.trim(); render(); });
  $('vacFilters').addEventListener('click', function (e) {
    var b = e.target.closest('.filter-pill');
    if (!b) return;
    this.querySelectorAll('.filter-pill').forEach(function (x) { x.classList.toggle('active', x === b); });
    pop(b);
    filtro = b.getAttribute('data-f') || '';
    render();
  });

  // Menú de 3 puntos, publicar / pausar y acciones (delegado)
  function closeMenus(except) {
    body.querySelectorAll('.row-menu.is-open').forEach(function (m) { if (m !== except) { m.classList.remove('is-open'); m.querySelector('.row-menu-btn').setAttribute('aria-expanded', 'false'); } });
  }
  document.addEventListener('click', function (e) { if (!e.target.closest('#vacBody .row-menu')) closeMenus(); });
  body.addEventListener('click', function (e) {
    var row = e.target.closest('tr[data-id]');
    if (!row) return;
    var v = items.filter(function (x) { return String(x.id) === row.getAttribute('data-id'); })[0];
    if (!v) return;
    var mb = e.target.closest('.row-menu-btn');
    if (mb) {
      var m = mb.parentNode, open = !m.classList.contains('is-open');
      closeMenus(m); m.classList.toggle('is-open', open); mb.setAttribute('aria-expanded', open ? 'true' : 'false');
      return;
    }
    var tg = e.target.closest('[data-pub]');
    if (tg) {
      var nuevo = !v.publicada;
      tg.disabled = true;
      api('/api/admin/vacantes/' + v.id + '/publicada', 'PATCH', { publicada: nuevo }).then(function () {
        v.publicada = nuevo; render();
        pop(body.querySelector('tr[data-id="' + v.id + '"] [data-pub]'));
        toast(nuevo ? 'Vacante publicada.' : 'Vacante pausada: ya no se ve en la página.');
      }).catch(function (err) { tg.disabled = false; toast(err.message); });
      return;
    }
    var act = e.target.closest('[data-act]');
    if (!act) return;
    closeMenus();
    if (act.getAttribute('data-act') === 'editar') openForm(v);
    if (act.getAttribute('data-act') === 'eliminar') openDel(v);
    // postulaciones.js abre la pestaña filtrada por esta vacante
    if (act.getAttribute('data-act') === 'postulaciones') document.dispatchEvent(new CustomEvent('vac:postulaciones', { detail: { id: v.id } }));
  });

  /* ---------------- modales ---------------- */
  function openModal(m) { m.classList.add('open'); document.body.style.overflow = 'hidden'; }
  function closeModal(m) { m.classList.remove('open'); document.body.style.overflow = ''; }
  [$('vacModal'), $('vacDelModal')].forEach(function (m) {
    m.addEventListener('click', function (e) { if (e.target === m || e.target.closest('[data-close]')) closeModal(m); });
  });
  $('vacModalClose').addEventListener('click', function () { closeModal($('vacModal')); });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    [$('vacModal'), $('vacDelModal')].forEach(function (m) { if (m.classList.contains('open')) closeModal(m); });
  });

  // Segmentos con pastilla deslizante (periodo del salario y horario)
  function seg(el, onChange) {
    var g = el.querySelector('.vac-seg-glow');
    function move(instant) {
      var on = el.querySelector('button.is-on');
      if (!on || !on.offsetWidth) return;
      if (instant) g.style.transition = 'none';
      g.style.width = on.offsetWidth + 'px'; g.style.height = on.offsetHeight + 'px';
      g.style.transform = 'translate(' + on.offsetLeft + 'px,' + on.offsetTop + 'px)';
      g.style.opacity = '1';
      if (instant) { void g.offsetWidth; g.style.transition = ''; }
    }
    el.addEventListener('click', function (e) {
      var b = e.target.closest('button[data-v]');
      if (!b) return;
      set(b.getAttribute('data-v'));
      pop(b);
      if (onChange) onChange(b.getAttribute('data-v'));
    });
    function set(v, instant) {
      el.querySelectorAll('button[data-v]').forEach(function (b) { b.classList.toggle('is-on', b.getAttribute('data-v') === v); });
      move(instant);
    }
    window.addEventListener('resize', function () { move(true); });
    return { set: set, get: function () { var b = el.querySelector('button.is-on'); return b ? b.getAttribute('data-v') : ''; }, move: move };
  }
  var monto = seg($('vacMonto'), function () { syncMonto(); });

  // Dropdowns del formulario (periodo del salario y tipo de horario)
  function dd(wrap, onChange) {
    var btn = wrap.querySelector('.admin-role-select-btn'), val = '';
    function set(v) {
      var opt = wrap.querySelector('.admin-role-option[data-value="' + v + '"]') || wrap.querySelector('.admin-role-option');
      wrap.querySelectorAll('.admin-role-option').forEach(function (o) { o.classList.toggle('active', o === opt); });
      val = opt.getAttribute('data-value');
      btn.querySelector('span').textContent = opt.textContent.trim();
    }
    function close() { wrap.classList.remove('is-open'); btn.setAttribute('aria-expanded', 'false'); }
    btn.addEventListener('click', function (e) {
      e.stopPropagation();
      var open = !wrap.classList.contains('is-open');
      document.querySelectorAll('.vac-form .admin-role-select.is-open').forEach(function (w) { if (w !== wrap) w.classList.remove('is-open'); });
      wrap.classList.toggle('is-open', open); btn.setAttribute('aria-expanded', open ? 'true' : 'false');
    });
    wrap.addEventListener('click', function (e) {
      var o = e.target.closest('.admin-role-option');
      if (!o) return;
      e.stopPropagation(); set(o.getAttribute('data-value')); close(); pop(btn);
      if (onChange) onChange(val);
    });
    document.addEventListener('click', function (e) { if (!wrap.contains(e.target)) close(); });
    set(wrap.querySelector('.admin-role-option.active').getAttribute('data-value'));
    return { set: set, get: function () { return val; } };
  }
  var periodo = dd($('vacPeriodoSelect'), function () { syncMonto(); });
  var horario = dd($('vacHorarioSelect'), function (v) { if (window.VacHorario) VacHorario.setMode(v); });

  // Tipos (varios a la vez)
  $('vacTipos').addEventListener('click', function (e) {
    var b = e.target.closest('.vac-tipo');
    if (!b) return;
    var on = !b.classList.contains('is-on');
    b.classList.toggle('is-on', on); b.setAttribute('aria-pressed', on ? 'true' : 'false');
    pop(b);
  });
  function setTipos(list) {
    $('vacTipos').querySelectorAll('.vac-tipo').forEach(function (b) {
      var on = list.indexOf(b.getAttribute('data-tipo')) !== -1;
      b.classList.toggle('is-on', on); b.setAttribute('aria-pressed', on ? 'true' : 'false');
    });
  }

  // Sucursal (mismo dropdown que Trabajadores)
  var sucWrap = $('vacSucSelect'), sucBtn = sucWrap.querySelector('.admin-role-select-btn');
  function setSuc(v) {
    var opt = sucWrap.querySelector('.admin-role-option[data-value="' + v + '"]') || sucWrap.querySelector('.admin-role-option');
    sucWrap.querySelectorAll('.admin-role-option').forEach(function (o) { o.classList.toggle('active', o === opt); });
    $('vacSucursal').value = opt.getAttribute('data-value');
    sucBtn.querySelector('span').textContent = opt.textContent.trim();
  }
  sucBtn.addEventListener('click', function (e) {
    e.stopPropagation();
    var open = !sucWrap.classList.contains('is-open');
    sucWrap.classList.toggle('is-open', open); sucBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
  });
  sucWrap.addEventListener('click', function (e) {
    var o = e.target.closest('.admin-role-option');
    if (!o) return;
    e.stopPropagation(); setSuc(o.getAttribute('data-value'));
    sucWrap.classList.remove('is-open'); sucBtn.setAttribute('aria-expanded', 'false');
  });
  document.addEventListener('click', function (e) { if (!sucWrap.contains(e.target)) { sucWrap.classList.remove('is-open'); sucBtn.setAttribute('aria-expanded', 'false'); } });

  // Montos: solo números, con comas al salir del campo
  function parseMoney(s) { var n = parseFloat(String(s || '').replace(/[^\d.]/g, '')); return isFinite(n) ? n : 0; }
  function fmtMoney(n) { return n ? n.toLocaleString('es-MX', { maximumFractionDigits: 2 }) : ''; }
  ['vacMin', 'vacMax'].forEach(function (id) {
    var el = $(id);
    el.addEventListener('input', function () { var v = el.value.replace(/[^\d.,]/g, ''); if (v !== el.value) el.value = v; });
    el.addEventListener('blur', function () { el.value = fmtMoney(parseMoney(el.value)); });
    el.addEventListener('input', function () { syncMonto(); });
  });
  function syncOculto() { $('vacSalaryBox').classList.toggle('is-off', $('vacOculto').checked); syncMonto(); }
  $('vacOculto').addEventListener('change', function () { syncOculto(); pop($('vacOculto').nextElementSibling); });

  // Rango ("Desde / Hasta") o monto fijo ("Cantidad") + vista previa
  var SUF = { hora: 'por hora', semanal: 'a la semana', mensual: 'al mes', anual: 'al año' };
  function money(n) { return '$' + n.toLocaleString('es-MX', { maximumFractionDigits: 2 }); }
  function syncMonto() {
    var fijo = monto.get() === 'fijo';
    $('vacMoneyRow').classList.toggle('is-fijo', fijo);
    $('vacMinLabel').textContent = fijo ? 'Cantidad' : 'Desde';
    var a = parseMoney($('vacMin').value), b = fijo ? 0 : parseMoney($('vacMax').value), suf = SUF[periodo.get()] || '';
    var txt = $('vacOculto').checked ? 'Sueldo a convenir'
      : (b > a && a > 0) ? money(a) + ' – ' + money(b) + ' ' + suf
      : a > 0 ? money(a) + ' ' + suf
      : b > 0 ? 'Hasta ' + money(b) + ' ' + suf : '';
    var pv = $('vacSalaryPreview');
    pv.innerHTML = txt ? 'Se verá así: <b>' + esc(txt) + '</b>' : '';
  }

  /* ---------- Descripción con formato ---------- */
  var rich = $('vacDesc');
  // Vacantes viejas (texto plano con "- " para viñetas) → HTML
  function textToHtml(t) {
    var out = '', list = false;
    String(t || '').replace(/\r/g, '').split('\n').forEach(function (ln) {
      var l = ln.trim(), m = /^[-•*]\s*(.*)$/.exec(l);
      if (m) { if (!list) { out += '<ul>'; list = true; } out += '<li>' + esc(m[1]) + '</li>'; return; }
      if (list) { out += '</ul>'; list = false; }
      if (l) out += '<p>' + esc(l) + '</p>';
    });
    return out + (list ? '</ul>' : '');
  }
  // Limpieza rápida (el servidor vuelve a limpiar)
  var OK_TAGS = { P: 'p', DIV: 'p', BR: 'br', B: 'b', STRONG: 'b', I: 'i', EM: 'i', U: 'u', UL: 'ul', OL: 'ol', LI: 'li' };
  function cleanRich(root) {
    var out = '';
    root.childNodes.forEach(function (n) {
      if (n.nodeType === 3) { out += esc(n.nodeValue); return; }
      if (n.nodeType !== 1) return;
      var t = OK_TAGS[n.tagName];
      if (n.tagName === 'SPAN' && /font-weight:\s*(bold|[6-9]00)/i.test(n.getAttribute('style') || '')) t = 'b';
      if (t === 'br') { out += '<br>'; return; }
      out += t ? '<' + t + '>' + cleanRich(n) + '</' + t + '>' : cleanRich(n);
    });
    return out;
  }
  function richEmpty() { return !rich.textContent.replace(/\u00a0/g, ' ').trim() && !rich.querySelector('li'); }
  // Que cada renglón sea un párrafo (<p>) y no texto suelto
  try { document.execCommand('defaultParagraphSeparator', false, 'p'); } catch (x) {}
  rich.addEventListener('focus', function () {
    if (!rich.firstElementChild && !rich.textContent.trim()) {
      rich.innerHTML = '<p><br></p>';
      var r = document.createRange(); r.setStart(rich.firstChild, 0); r.collapse(true);
      var sel = document.getSelection(); sel.removeAllRanges(); sel.addRange(r);
    }
  });
  function syncRich() {
    rich.classList.toggle('is-empty', richEmpty());
    $('vacRich').querySelectorAll('[data-rcmd]').forEach(function (b) {
      var c = b.getAttribute('data-rcmd'), on = false;
      if (c !== 'removeFormat') { try { on = document.queryCommandState(c); } catch (x) {} }
      b.classList.toggle('is-on', on && rich.contains(document.getSelection().anchorNode));
    });
  }
  $('vacRich').querySelector('.vac-rich-bar').addEventListener('mousedown', function (e) { if (e.target.closest('[data-rcmd]')) e.preventDefault(); });
  $('vacRich').querySelector('.vac-rich-bar').addEventListener('click', function (e) {
    var b = e.target.closest('[data-rcmd]');
    if (!b) return;
    if (!rich.contains(document.getSelection().anchorNode)) rich.focus();
    try { document.execCommand('styleWithCSS', false, false); } catch (x) {}
    document.execCommand(b.getAttribute('data-rcmd'), false, null);
    pop(b); syncRich();
  });
  rich.addEventListener('paste', function (e) {
    e.preventDefault();
    var t = (e.clipboardData || window.clipboardData).getData('text/plain');
    document.execCommand('insertText', false, t);
  });
  ['input', 'keyup', 'mouseup', 'focus'].forEach(function (ev) { rich.addEventListener(ev, syncRich); });
  document.addEventListener('selectionchange', function () { if (document.activeElement === rich) syncRich(); });
  // Atajos: "- " al inicio del renglón empieza una lista
  rich.addEventListener('keydown', function (e) {
    if (e.key !== ' ') return;
    var sel = document.getSelection();
    if (!sel.rangeCount || !sel.isCollapsed || sel.anchorOffset !== 1) return;
    var node = sel.anchorNode, block = node.nodeType === 3 ? node.parentNode : node;
    if (!block || !rich.contains(block) || (block.closest && block.closest('li'))) return;
    if (!/^[-*•]$/.test((block === rich ? node.nodeValue : block.textContent) || '')) return;
    e.preventDefault();
    document.execCommand('delete', false, null);
    document.execCommand('insertUnorderedList', false, null);
    syncRich();
  });

  function openForm(v) {
    v = v || null;
    $('vacModalTitle').textContent = v ? 'Editar vacante' : 'Crear vacante';
    $('vacSave').textContent = v ? 'Guardar cambios' : 'Crear vacante';
    $('vacError').textContent = '';
    $('vacId').value = v ? v.id : '';
    $('vacTitulo').value = v ? v.titulo : '';
    setSuc(v ? v.sucursal : 'hermosillo');
    setTipos(v ? v.tipos : ['tiempo_completo']);
    // Monto fijo = solo "Desde" (sin "Hasta"); así se guarda y así se reconoce al editar.
    var fijo = !!(v && v.salario_min > 0 && !(v.salario_max > 0));
    $('vacMin').value = v ? fmtMoney(v.salario_min || v.salario_max) : '';
    $('vacMax').value = v && !fijo ? fmtMoney(v.salario_max) : '';
    $('vacOculto').checked = v ? !!v.salario_oculto : false;
    periodo.set(v ? v.salario_periodo : 'mensual');
    horario.set(v ? v.horario_tipo : 'fijo');
    if (window.VacHorario) VacHorario.load(v);
    rich.innerHTML = v ? (v.descripcion_html || textToHtml(v.descripcion)) : '';
    $('vacPublicada').checked = v ? !!v.publicada : true;
    openModal($('vacModal'));
    requestAnimationFrame(function () {
      monto.set(fijo ? 'fijo' : 'rango', true);
      syncOculto(); syncRich();
      if (!v) $('vacTitulo').focus();
    });
  }
  $('vacNewBtn').addEventListener('click', function () { openForm(null); });

  $('vacForm').addEventListener('submit', function (e) {
    e.preventDefault();
    var tipos = Array.prototype.map.call($('vacTipos').querySelectorAll('.vac-tipo.is-on'), function (b) { return b.getAttribute('data-tipo'); });
    var data = {
      titulo: $('vacTitulo').value.trim(),
      sucursal: $('vacSucursal').value,
      tipos: tipos,
      salario_periodo: periodo.get(),
      salario_min: parseMoney($('vacMin').value),
      salario_max: monto.get() === 'fijo' ? 0 : parseMoney($('vacMax').value),
      salario_oculto: $('vacOculto').checked,
      horario_tipo: horario.get(),
      // Con días y turnos el servidor arma el texto; sin elegir nada se
      // conserva el texto que ya tenía la vacante.
      horario: window.VacHorario ? VacHorario.get() : null,
      horario_texto: window.VacHorario && !VacHorario.get() ? VacHorario.oldText() : '',
      descripcion: richEmpty() ? '' : rich.innerText.trim(),
      descripcion_html: richEmpty() ? '' : cleanRich(rich),
      publicada: $('vacPublicada').checked
    };
    var err = !data.titulo ? 'Escribe el título de la vacante.'
      : !tipos.length ? 'Elige al menos un tipo de empleo.'
      : (!data.salario_oculto && !data.salario_min && !data.salario_max) ? (monto.get() === 'fijo' ? 'Escribe la cantidad o marca «Sueldo a convenir».' : 'Escribe el salario o marca «Sueldo a convenir».')
      : !data.descripcion ? 'Escribe la descripción de la vacante.' : '';
    if (err) { $('vacError').textContent = err; pop($('vacError')); return; }
    var id = $('vacId').value, btn = $('vacSave');
    btn.disabled = true;
    api(id ? '/api/admin/vacantes/' + id : '/api/admin/vacantes', id ? 'PUT' : 'POST', data)
      .then(function () { closeModal($('vacModal')); toast(id ? 'Vacante actualizada.' : (data.publicada ? 'Vacante publicada.' : 'Vacante guardada como pausada.')); return load(); })
      .catch(function (er) { $('vacError').textContent = er.message; })
      .finally(function () { btn.disabled = false; });
  });

  var delV = null;
  function openDel(v) { delV = v; $('vacDelName').textContent = v.titulo; openModal($('vacDelModal')); }
  $('vacDelOk').addEventListener('click', function () {
    if (!delV) return;
    var btn = this; btn.disabled = true;
    api('/api/admin/vacantes/' + delV.id, 'DELETE').then(function () {
      closeModal($('vacDelModal')); toast('Vacante eliminada.'); return load();
    }).catch(function (er) { toast(er.message); }).finally(function () { btn.disabled = false; });
  });

  load();
})();