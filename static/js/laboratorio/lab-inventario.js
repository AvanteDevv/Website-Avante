/* =========================================================
   LABORATORIO → Inventario propio (aparte del de la tienda)
     GET    /api/laboratorio/stock               { opciones, grupos, items }
     POST   /api/laboratorio/stock               alta
     PUT    /api/laboratorio/stock/:id           editar
     PATCH  /api/laboratorio/stock/:id/cantidad  { cantidad }
     DELETE /api/laboratorio/stock/:id
     POST   /api/laboratorio/opciones            { grupo, nombre }
     DELETE /api/laboratorio/opciones/:id
   Stock: micas terminadas y bases con su cantidad y mínimo.
   Catálogo: materiales, tipos de lente, tratamientos, marcas, tintes y
   polarizados. Por ahora todo se alimenta a mano.
   ========================================================= */
(function () {
  var I = window.Inv;
  var $ = I.$, esc = I.esc;

  var GRUPOS = {
    material: { t: 'Materiales', d: 'De qué está hecha la mica.' },
    tipo_lente: { t: 'Tipos de lente', d: 'Visión sencilla, bifocal, progresivo…' },
    tratamiento: { t: 'Tratamientos de stock', d: 'Cómo viene la mica: blanca, con antirreflejante, fotocromática…' },
    marca: { t: 'Marcas', d: 'De antirreflejante, fotocromático, etc.' },
    tinte: { t: 'Tintes', d: 'Colores que se aplican al trabajo (no llevan stock).' },
    polarizado: { t: 'Polarizados', d: 'Colores de polarizado y espejeado (no llevan stock).' }
  };
  var TIPO = { terminado: 'Mica terminada', base: 'Base' };

  var opciones = [], grupos = [], items = [], byId = {};
  var f = { q: '', tipo: '', material: '', lente: '' };

  /* ---------- carga ---------- */
  function load() {
    return I.api('/api/laboratorio/stock').then(function (d) {
      opciones = d.opciones || [];
      grupos = d.grupos || Object.keys(GRUPOS);
      items = d.items || [];
      byId = {};
      items.forEach(function (s) { byId[s.id] = s; });
      buildFilters();
      render();
      renderCat();
    }).catch(function (e) {
      $('liCaption').textContent = '';
      $('liEmpty').hidden = false;
      $('liEmpty').textContent = e.message;
    });
  }
  function ops(g) { return opciones.filter(function (o) { return o.grupo === g; }); }

  /* ---------- graduación ---------- */
  function fmtGrad(v) {
    if (v == null) return '';
    var n = Number(v);
    return (n > 0 ? '+' : n < 0 ? '−' : '') + Math.abs(n).toFixed(2);
  }
  function gradTxt(s) {
    if (s.tipo === 'base') return s.curva_base != null ? 'Curva base ' + Number(s.curva_base).toFixed(2).replace(/\.00$/, '') : '';
    var p = [];
    if (s.esfera != null) p.push('Esf ' + fmtGrad(s.esfera));
    if (s.cilindro != null) p.push('Cil ' + fmtGrad(s.cilindro));
    return p.join(' · ');
  }
  function estado(s) {
    if (s.cantidad <= 0) return 'agotado';
    if (s.minimo > 0 && s.cantidad <= s.minimo) return 'bajo';
    return 'ok';
  }

  /* ---------- filtros ---------- */
  var fMat = I.select($('liFMaterial'), { placeholder: 'Todos los materiales', onChange: function (v) { f.material = v; render(); } });
  var fLen = I.select($('liFLente'), { placeholder: 'Todos los tipos', onChange: function (v) { f.lente = v; render(); } });
  function buildFilters() {
    var used = function (key) {
      var m = {};
      items.forEach(function (s) { if (s[key]) m[s[key]] = (m[s[key]] || 0) + 1; });
      ops(key === 'tipo_lente' ? 'tipo_lente' : 'material').forEach(function (o) { if (!(o.nombre in m)) m[o.nombre] = 0; });
      return Object.keys(m);
    };
    fMat.setOptions([{ value: '', label: 'Todos los materiales' }].concat(used('material').map(function (n) { return { value: n, label: n }; })));
    fLen.setOptions([{ value: '', label: 'Todos los tipos' }].concat(used('tipo_lente').map(function (n) { return { value: n, label: n }; })));
  }
  $('liSearch').addEventListener('input', I.debounce(function () { f.q = $('liSearch').value; render(); }, 120));
  $('liChips').addEventListener('click', function (e) {
    var b = e.target.closest('[data-f]');
    if (!b) return;
    f.tipo = b.getAttribute('data-f');
    Array.prototype.forEach.call($('liChips').children, function (x) { x.classList.toggle('is-on', x === b); });
    render();
  });

  function filtered() {
    var words = I.norm(f.q).split(/\s+/).filter(Boolean);
    return items.filter(function (s) {
      if (f.tipo === 'terminado' || f.tipo === 'base') { if (s.tipo !== f.tipo) return false; }
      else if (f.tipo === 'bajo') { if (estado(s) !== 'bajo') return false; }
      else if (f.tipo === 'agotado') { if (estado(s) !== 'agotado') return false; }
      if (f.material && s.material !== f.material) return false;
      if (f.lente && s.tipo_lente !== f.lente) return false;
      if (!words.length) return true;
      var hay = I.norm([TIPO[s.tipo], s.material, s.tipo_lente, s.tratamiento, s.marca, gradTxt(s), s.notas].join(' '));
      return words.every(function (w) { return hay.indexOf(w) !== -1; });
    });
  }

  /* ---------- KPIs ---------- */
  function renderKpis() {
    var sum = function (arr) { return arr.reduce(function (a, s) { return a + s.cantidad; }, 0); };
    var term = items.filter(function (s) { return s.tipo === 'terminado'; });
    var bases = items.filter(function (s) { return s.tipo === 'base'; });
    var bajo = items.filter(function (s) { return estado(s) === 'bajo'; }).length;
    var ago = items.filter(function (s) { return estado(s) === 'agotado'; }).length;
    var k = function (lbl, val, sub, cls, fkey) {
      return '<button type="button" class="li-kpi' + (cls ? ' ' + cls : '') + '" data-kf="' + fkey + '"><small>' + lbl + '</small><b>' + I.num(val) + '</b><em>' + sub + '</em></button>';
    };
    $('liKpis').innerHTML =
      k('Micas terminadas', sum(term), term.length + (term.length === 1 ? ' producto' : ' productos'), '', 'terminado') +
      k('Bases', sum(bases), bases.length + (bases.length === 1 ? ' producto' : ' productos'), '', 'base') +
      k('Bajo mínimo', bajo, bajo === 1 ? 'producto por pedir' : 'productos por pedir', bajo ? 'is-warn' : '', 'bajo') +
      k('Agotados', ago, ago === 1 ? 'producto en 0' : 'productos en 0', ago ? 'is-bad' : '', 'agotado');
  }
  $('liKpis').addEventListener('click', function (e) {
    var b = e.target.closest('[data-kf]');
    if (!b) return;
    var chip = $('liChips').querySelector('[data-f="' + b.getAttribute('data-kf') + '"]');
    if (chip) chip.click();
  });

  /* ---------- tabla ---------- */
  var EST = { ok: ['En existencia', 'is-ok'], bajo: ['Bajo mínimo', 'is-warn'], agotado: ['Agotado', 'is-bad'] };
  var ICO_EDIT = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>';
  var ICO_DEL = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14H6L5 6"/></svg>';
  function render() {
    renderKpis();
    var list = filtered();
    $('liCaption').textContent = I.num(list.length) + (list.length === 1 ? ' producto' : ' productos') + (list.length !== items.length ? ' de ' + I.num(items.length) : '');
    $('liEmpty').hidden = list.length > 0;
    if (!list.length) $('liEmpty').textContent = items.length ? 'Ningún producto coincide con los filtros.' : 'Todavía no hay nada en el stock. Toca «Agregar».';
    $('liBody').innerHTML = list.map(function (s, i) {
      var e = EST[estado(s)], g = gradTxt(s);
      return '<tr data-id="' + s.id + '" style="--i:' + Math.min(i, 20) + '">' +
        '<td><div class="li-prod">' +
          '<span class="li-tipo-pill is-' + s.tipo + '">' + TIPO[s.tipo] + '</span>' +
          '<strong>' + esc(s.material) + ' · ' + esc(s.tipo_lente) + '</strong>' +
          '<small>' + esc(s.tratamiento || 'Sin tratamiento') + (s.marca ? ' · ' + esc(s.marca) : '') + (s.notas ? ' · <i>' + esc(s.notas) + '</i>' : '') + '</small>' +
          (g ? '<small class="li-grad-m">' + esc(g) + '</small>' : '') +
        '</div></td>' +
        '<td class="li-c-grad">' + (g ? esc(g) : '<span class="inv-muted">General</span>') + '</td>' +
        '<td class="num li-c-cant"><div class="li-qty">' +
          '<button type="button" data-q="-1" aria-label="Uno menos"' + (s.cantidad <= 0 ? ' disabled' : '') + '>−</button>' +
          '<input type="number" min="0" max="99999" value="' + s.cantidad + '" data-qin aria-label="Cantidad">' +
          '<button type="button" data-q="1" aria-label="Uno más">+</button>' +
        '</div></td>' +
        '<td class="num li-c-min">' + (s.minimo > 0 ? I.num(s.minimo) : '<span class="inv-muted">—</span>') + '</td>' +
        '<td class="li-c-est"><span class="li-est ' + e[1] + '">' + e[0] + '</span></td>' +
        '<td class="act"><div class="li-acts">' +
          '<button type="button" class="li-icon" data-act="edit" title="Editar" aria-label="Editar">' + ICO_EDIT + '</button>' +
          '<button type="button" class="li-icon is-del" data-act="del" title="Quitar" aria-label="Quitar">' + ICO_DEL + '</button>' +
        '</div></td>' +
      '</tr>';
    }).join('');
  }

  /* ---------- cantidad rápida (− / + / escribir) ---------- */
  var qTimers = {};
  function setCantidad(id, v, tr) {
    var s = byId[id];
    if (!s) return;
    v = Math.max(0, Math.min(99999, Math.round(v) || 0));
    s.cantidad = v;
    var inp = tr.querySelector('[data-qin]');
    if (inp && document.activeElement !== inp) inp.value = v;
    tr.querySelector('[data-q="-1"]').disabled = v <= 0;
    var e = EST[estado(s)], pill = tr.querySelector('.li-est');
    pill.className = 'li-est ' + e[1]; pill.textContent = e[0];
    renderKpis();
    clearTimeout(qTimers[id]);
    qTimers[id] = setTimeout(function () {
      I.api('/api/laboratorio/stock/' + id + '/cantidad', { method: 'PATCH', body: { cantidad: v } })
        .then(function (d) { byId[id] = Object.assign(s, d); tr.classList.remove('is-saved'); void tr.offsetWidth; tr.classList.add('is-saved'); })
        .catch(function (err) { I.toast(err.message, 'error'); load(); });
    }, 450);
  }
  $('liBody').addEventListener('click', function (e) {
    var tr = e.target.closest('tr[data-id]');
    if (!tr) return;
    var id = Number(tr.getAttribute('data-id')), s = byId[id];
    var q = e.target.closest('[data-q]');
    if (q) { setCantidad(id, s.cantidad + Number(q.getAttribute('data-q')), tr); return; }
    var a = e.target.closest('[data-act]');
    if (!a) return;
    if (a.getAttribute('data-act') === 'edit') openForm(s);
    else openDel(s);
  });
  $('liBody').addEventListener('change', function (e) {
    if (!e.target.hasAttribute('data-qin')) return;
    var tr = e.target.closest('tr[data-id]');
    setCantidad(Number(tr.getAttribute('data-id')), parseInt(e.target.value, 10), tr);
  });
  $('liBody').addEventListener('keydown', function (e) {
    if (e.key === 'Enter' && e.target.hasAttribute('data-qin')) { e.preventDefault(); e.target.blur(); }
  });

  /* ---------- formulario ---------- */
  var modal = $('liModal'), editing = null, tipo = 'terminado';
  var sMat = I.select($('liMaterial'), { placeholder: 'Elige el material' });
  var sLen = I.select($('liLente'), { placeholder: 'Elige el tipo' });
  var sTrat = I.select($('liTrat'), { placeholder: 'Sin tratamiento' });
  var sMarca = I.select($('liMarca'), { placeholder: 'Sin marca' });
  function optList(g, actual, vacio) {
    var list = ops(g).map(function (o) { return { value: o.nombre, label: o.nombre }; });
    if (actual && !list.some(function (o) { return o.value === actual; })) list.unshift({ value: actual, label: actual, hint: 'ya no está en el catálogo' });
    if (vacio) list.unshift({ value: '', label: vacio });
    return list;
  }
  function setTipo(t) {
    tipo = t;
    Array.prototype.forEach.call($('liTipo').querySelectorAll('[data-tipo]'), function (b) { b.classList.toggle('is-on', b.getAttribute('data-tipo') === t); });
    $('liGradTerm').hidden = t !== 'terminado';
    $('liGradBase').hidden = t !== 'base';
    $('liTipoHint').textContent = t === 'terminado'
      ? 'La mica ya viene hecha: en el laboratorio solo se corta y se monta.'
      : 'Semiterminado: en el laboratorio se talla la graduación.';
  }
  $('liTipo').addEventListener('click', function (e) { var b = e.target.closest('[data-tipo]'); if (b) setTipo(b.getAttribute('data-tipo')); });
  function numOrEmpty(v) { return v == null ? '' : String(Number(v)); }
  function openForm(s) {
    editing = s || null;
    $('liModalTitle').textContent = s ? 'Editar producto del laboratorio' : 'Agregar al stock';
    setTipo(s ? s.tipo : (f.tipo === 'base' ? 'base' : 'terminado'));
    sMat.setOptions(optList('material', s && s.material)); sMat.set(s ? s.material : (f.material || ''), true);
    sLen.setOptions(optList('tipo_lente', s && s.tipo_lente)); sLen.set(s ? s.tipo_lente : (f.lente || ''), true);
    sTrat.setOptions(optList('tratamiento', s && s.tratamiento, 'Sin tratamiento')); sTrat.set(s ? s.tratamiento : '', true);
    sMarca.setOptions(optList('marca', s && s.marca, 'Sin marca')); sMarca.set(s ? s.marca : '', true);
    $('liEsf').value = s ? numOrEmpty(s.esfera) : '';
    $('liCil').value = s ? numOrEmpty(s.cilindro) : '';
    $('liCb').value = s ? numOrEmpty(s.curva_base) : '';
    $('liCant').value = s ? s.cantidad : 0;
    $('liMin').value = s ? s.minimo : 0;
    $('liNotas').value = s ? s.notas : '';
    $('liError').textContent = '';
    I.openModal(modal);
    I.segGlowAll(modal);
  }
  $('liAdd').addEventListener('click', function () { openForm(null); });
  function dec(id) {
    var raw = String($(id).value || '').trim().replace(',', '.');
    return raw === '' ? null : Number(raw);
  }
  $('liForm').addEventListener('submit', function (e) {
    e.preventDefault();
    var err = $('liError');
    var body = {
      tipo: tipo, material: sMat.get(), tipo_lente: sLen.get(), tratamiento: sTrat.get(), marca: sMarca.get(),
      esfera: tipo === 'terminado' ? dec('liEsf') : null,
      cilindro: tipo === 'terminado' ? dec('liCil') : null,
      curva_base: tipo === 'base' ? dec('liCb') : null,
      cantidad: parseInt($('liCant').value, 10) || 0,
      minimo: parseInt($('liMin').value, 10) || 0,
      notas: $('liNotas').value.trim()
    };
    if (!body.material) { err.textContent = 'Elige el material.'; return; }
    if (!body.tipo_lente) { err.textContent = 'Elige el tipo de lente.'; return; }
    var bad = function (v, min, max) { return v != null && (isNaN(v) || v < min || v > max || Math.abs(v * 4 - Math.round(v * 4)) > 1e-6); };
    if (bad(body.esfera, -30, 30)) { err.textContent = 'La esfera va de −30.00 a +30.00, en pasos de 0.25.'; $('liEsf').focus(); return; }
    if (bad(body.cilindro, -10, 10)) { err.textContent = 'El cilindro va de −10.00 a +10.00, en pasos de 0.25.'; $('liCil').focus(); return; }
    if (body.curva_base != null && (isNaN(body.curva_base) || body.curva_base < 0 || body.curva_base > 14)) { err.textContent = 'La curva base va de 0 a 14.'; $('liCb').focus(); return; }
    err.textContent = '';
    var btn = $('liSave');
    btn.disabled = true;
    I.api('/api/laboratorio/stock' + (editing ? '/' + editing.id : ''), { method: editing ? 'PUT' : 'POST', body: body })
      .then(function () {
        I.closeModal(modal);
        I.toast(editing ? 'Cambios guardados.' : 'Agregado al stock del laboratorio.');
        return load();
      })
      .catch(function (e2) { err.textContent = e2.message; })
      .finally(function () { btn.disabled = false; });
  });

  /* ---------- eliminar ---------- */
  var delModal = $('liDelModal'), delItem = null;
  function openDel(s) {
    delItem = s;
    $('liDelText').innerHTML = '¿Quitar <strong>' + esc(TIPO[s.tipo] + ' ' + s.material + ' · ' + s.tipo_lente) + '</strong>' +
      (s.tratamiento ? ' (' + esc(s.tratamiento) + ')' : '') + (gradTxt(s) ? ' ' + esc(gradTxt(s)) : '') + ' del stock del laboratorio?' +
      (s.cantidad > 0 ? ' Tiene <strong>' + I.num(s.cantidad) + '</strong> en existencia.' : '');
    $('liDelError').textContent = '';
    I.openModal(delModal);
  }
  $('liDelOk').addEventListener('click', function () {
    if (!delItem) return;
    var btn = this;
    btn.disabled = true;
    I.api('/api/laboratorio/stock/' + delItem.id, { method: 'DELETE' })
      .then(function () { I.closeModal(delModal); I.toast('Se quitó del stock.'); return load(); })
      .catch(function (e) { $('liDelError').textContent = e.message; })
      .finally(function () { btn.disabled = false; });
  });

  /* ---------- catálogo ---------- */
  function renderCat() {
    $('liCat').innerHTML = grupos.map(function (g) {
      var info = GRUPOS[g] || { t: g, d: '' };
      var list = ops(g);
      return '<article class="li-cat-card" data-grupo="' + g + '">' +
        '<header><h3>' + esc(info.t) + ' <span>' + list.length + '</span></h3><p>' + esc(info.d) + '</p></header>' +
        '<div class="li-chips">' + (list.length ? list.map(function (o) {
          return '<span class="li-chip">' + esc(o.nombre) + '<button type="button" data-del-op="' + o.id + '" aria-label="Quitar ' + esc(o.nombre) + '" title="Quitar">×</button></span>';
        }).join('') : '<span class="inv-muted li-chips-empty">Todavía no hay ninguna.</span>') + '</div>' +
        '<form class="li-cat-add" data-add-op="' + g + '"><input type="text" maxlength="80" placeholder="Agregar…" aria-label="Agregar a ' + esc(info.t) + '"><button type="submit" aria-label="Agregar">+</button></form>' +
      '</article>';
    }).join('');
  }
  $('liCat').addEventListener('submit', function (e) {
    var form = e.target.closest('[data-add-op]');
    if (!form) return;
    e.preventDefault();
    var inp = form.querySelector('input'), nombre = inp.value.trim();
    if (!nombre) { inp.focus(); return; }
    var btn = form.querySelector('button');
    btn.disabled = true;
    I.api('/api/laboratorio/opciones', { method: 'POST', body: { grupo: form.getAttribute('data-add-op'), nombre: nombre } })
      .then(function (o) {
        opciones.push(o);
        renderCat(); buildFilters();
        var again = $('liCat').querySelector('[data-add-op="' + o.grupo + '"] input');
        if (again) again.focus();
        I.toast('«' + o.nombre + '» agregado.');
      })
      .catch(function (err) { I.toast(err.message, 'error'); })
      .finally(function () { btn.disabled = false; });
  });
  $('liCat').addEventListener('click', function (e) {
    var b = e.target.closest('[data-del-op]');
    if (!b) return;
    var id = Number(b.getAttribute('data-del-op'));
    var o = opciones.filter(function (x) { return x.id === id; })[0];
    b.disabled = true;
    I.api('/api/laboratorio/opciones/' + id, { method: 'DELETE' })
      .then(function () {
        opciones = opciones.filter(function (x) { return x.id !== id; });
        renderCat(); buildFilters();
        if (o) I.toast('«' + o.nombre + '» se quitó del catálogo.');
      })
      .catch(function (err) { b.disabled = false; I.toast(err.message, 'error'); });
  });

  /* ---------- pestañas ---------- */
  $('liTabs').addEventListener('click', function (e) {
    var b = e.target.closest('[data-tab]');
    if (!b) return;
    var t = b.getAttribute('data-tab');
    Array.prototype.forEach.call($('liTabs').querySelectorAll('[data-tab]'), function (x) { x.classList.toggle('is-on', x === b); });
    Array.prototype.forEach.call(document.querySelectorAll('.li-pane'), function (p) { p.hidden = p.getAttribute('data-pane') !== t; });
  });

  if (window.feather) window.feather.replace();
  load();
})();