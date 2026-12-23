/* =========================================================
   PRECIOS EXPRESS — lo que se cobra aparte cuando una mica se hace
   express (Punto de venta → ⚡ Lente express).
     GET /api/precios-express          { categorias, items }
     PUT /api/precios-express          { ids: [..], precio }  (0 = quitar)
   Solo salen las categorías con "Lente express" activado
   (Inventario › Categorías). Lo usan admin, Inventario y recepción.
   ========================================================= */
(function () {
  var I = window.Inv;
  var $ = I.$, esc = I.esc, mxn = I.mxn;
  var page = $('pePage');
  var panel = page.getAttribute('data-panel');

  var cats = [], items = [], byId = {}, sel = {};
  var TIPO = { oftalmico: 'Oftálmico', sol: 'De sol' };
  function tipoTxt(t) { return TIPO[t] || t; }
  var f = { q: '', cat: '', tipo: '', estado: '' };

  var catSel = I.select($('peCat'), { placeholder: 'Todas las categorías', onChange: function (v) { f.cat = v; render(); } });
  var tipoSel = I.select($('peTipo'), { placeholder: 'Todos los tipos', onChange: function (v) { f.tipo = v; render(); } });

  function load() {
    return I.api('/api/precios-express').then(function (d) {
      cats = d.categorias || [];
      items = d.items || [];
      byId = {};
      items.forEach(function (m) { byId[m.id] = m; });
      Object.keys(sel).forEach(function (id) { if (!byId[id]) delete sel[id]; });
      catSel.setOptions([{ value: '', label: 'Todas las categorías' }].concat(cats.map(function (c) {
        var n = items.filter(function (m) { return m.categoria_id === c.id; }).length;
        return { value: String(c.id), label: c.nombre, hint: n + (n === 1 ? ' mica' : ' micas') };
      })));
      var tipos = {};
      items.forEach(function (m) { if (m.mica_tipo) tipos[m.mica_tipo] = (tipos[m.mica_tipo] || 0) + 1; });
      tipoSel.setOptions([{ value: '', label: 'Todos los tipos' }].concat(Object.keys(tipos).sort().map(function (t) {
        return { value: t, label: tipoTxt(t), hint: tipos[t] + (tipos[t] === 1 ? ' mica' : ' micas') };
      })));
      render();
    }).catch(function (e) {
      $('peCaption').textContent = '';
      $('peBody').innerHTML = '';
      $('peEmpty').hidden = false;
      $('peEmpty').textContent = e.message;
    });
  }

  function filtered() {
    var words = I.norm(f.q).split(/\s+/).filter(Boolean);
    return items.filter(function (m) {
      if (f.cat && String(m.categoria_id) !== f.cat) return false;
      if (f.tipo && m.mica_tipo !== f.tipo) return false;
      if (f.estado === 'con' && !(m.precio_express > 0)) return false;
      if (f.estado === 'sin' && m.precio_express > 0) return false;
      if (!words.length) return true;
      var hay = I.norm(m.descripcion + ' ' + m.clave + ' ' + m.marca + ' ' + tipoTxt(m.mica_tipo));
      return words.every(function (w) { return hay.indexOf(w) !== -1; });
    });
  }

  function render() {
    var list = filtered();
    var conExp = items.filter(function (m) { return m.precio_express > 0; }).length;
    if (!cats.length) {
      $('peCaption').textContent = '';
      $('peBody').innerHTML = '';
      $('peEmpty').hidden = false;
      $('peEmpty').innerHTML = '<strong>Ninguna categoría tiene «Lente express» activado.</strong><br>' +
        (panel === 'recepcion'
          ? 'Pide a quien maneja el inventario que lo active en <strong>Inventario › Categorías</strong> (por ejemplo en MICAS).'
          : 'Actívalo en <a href="' + I.base + '/categorias">Inventario › Categorías</a> (por ejemplo en MICAS) y aquí aparecerán sus micas.');
      syncBulk();
      return;
    }
    $('peCaption').textContent = I.num(list.length) + (list.length === 1 ? ' mica' : ' micas') +
      (list.length !== items.length ? ' de ' + I.num(items.length) : '') + ' · ' + I.num(conExp) + ' con precio express';
    $('peEmpty').hidden = list.length > 0;
    if (!list.length) $('peEmpty').textContent = items.length ? 'Ninguna mica coincide con la búsqueda.' : 'Las categorías con express todavía no tienen artículos.';
    $('peBody').innerHTML = list.map(function (m, i) {
      var on = m.precio_express > 0;
      return '<tr data-id="' + m.id + '" class="' + (sel[m.id] ? 'is-checked' : '') + '" style="--i:' + Math.min(i, 20) + '">' +
        '<td class="inv-mv-sel"><input type="checkbox" data-sel' + (sel[m.id] ? ' checked' : '') + ' aria-label="Seleccionar ' + esc(m.descripcion) + '"></td>' +
        '<td><div class="pe-name"><strong>' + esc(m.descripcion) + '</strong><small>' + esc(m.clave || '—') + (m.marca ? ' · ' + esc(m.marca) : '') + '</small></div></td>' +
        '<td class="c-dep">' + esc(m.categoria) + '</td>' +
        '<td class="pe-c-tipo">' + (m.mica_tipo ? esc(tipoTxt(m.mica_tipo)) : '<span class="inv-muted">—</span>') + '</td>' +
        '<td class="num">' + mxn.format(m.precio) + '</td>' +
        '<td class="num pe-c-exp"><label class="pe-exp-in' + (on ? ' is-on' : '') + '"><span>$</span>' +
          '<input type="number" min="0" step="0.01" inputmode="decimal" placeholder="Sin express" data-exp value="' + (on ? m.precio_express.toFixed(2) : '') + '" aria-label="Precio express de ' + esc(m.descripcion) + '">' +
        '</label></td>' +
      '</tr>';
    }).join('');
    $('peSelAll').checked = list.length > 0 && list.every(function (m) { return sel[m.id]; });
    syncBulk();
  }

  function selIds() { return Object.keys(sel).map(Number).filter(function (id) { return byId[id]; }); }
  function syncBulk() {
    var n = selIds().length;
    $('peBulk').hidden = n === 0;
    $('peBulkN').textContent = I.num(n);
    $('peBulkLbl').textContent = n === 1 ? 'mica seleccionada' : 'micas seleccionadas';
  }

  function guardar(ids, precio) {
    return I.api('/api/precios-express', { method: 'PUT', body: { ids: ids, precio: precio } }).then(function (d) {
      ids.forEach(function (id) { if (byId[id]) byId[id].precio_express = precio; });
      return d;
    });
  }

  /* ---------- filtros ---------- */
  $('peSearch').addEventListener('input', I.debounce(function () { f.q = $('peSearch').value; render(); }, 120));
  $('peEstado').addEventListener('click', function (e) {
    var b = e.target.closest('[data-estado]');
    if (!b) return;
    f.estado = b.getAttribute('data-estado');
    Array.prototype.forEach.call($('peEstado').children, function (x) { x.classList.toggle('is-on', x === b); });
    render();
  });

  /* ---------- selección ---------- */
  $('peBody').addEventListener('change', function (e) {
    var tr = e.target.closest('tr');
    if (!tr) return;
    var id = Number(tr.getAttribute('data-id'));
    if (e.target.hasAttribute('data-sel')) {
      if (e.target.checked) sel[id] = true; else delete sel[id];
      tr.classList.toggle('is-checked', e.target.checked);
      var list = filtered();
      $('peSelAll').checked = list.length > 0 && list.every(function (m) { return sel[m.id]; });
      syncBulk();
      return;
    }
    if (e.target.hasAttribute('data-exp')) saveInline(e.target, id);
  });
  $('peSelAll').addEventListener('change', function () {
    var on = $('peSelAll').checked;
    filtered().forEach(function (m) { if (on) sel[m.id] = true; else delete sel[m.id]; });
    render();
  });
  $('peBulkClear').addEventListener('click', function () { sel = {}; render(); });

  /* ---------- precio de una sola mica (se guarda al salir del campo) ---------- */
  $('peBody').addEventListener('keydown', function (e) {
    if (e.key === 'Enter' && e.target.hasAttribute('data-exp')) { e.preventDefault(); e.target.blur(); }
  });
  function saveInline(inp, id) {
    var m = byId[id];
    if (!m) return;
    var raw = String(inp.value || '').trim();
    var v = raw === '' ? 0 : I.round2(parseFloat(raw.replace(',', '.')));
    if (isNaN(v) || v < 0) { I.toast('Escribe un precio válido (o déjalo vacío para quitar el express).', 'error'); inp.value = m.precio_express > 0 ? m.precio_express.toFixed(2) : ''; return; }
    if (v === I.round2(m.precio_express)) return;
    var lab = inp.parentNode;
    lab.classList.add('is-saving');
    guardar([id], v).then(function () {
      lab.classList.toggle('is-on', v > 0);
      inp.value = v > 0 ? v.toFixed(2) : '';
      lab.classList.remove('is-saved'); void lab.offsetWidth; lab.classList.add('is-saved');
      I.toast(v > 0 ? m.descripcion + ': express ' + mxn.format(v) + '.' : m.descripcion + ' ya no se puede hacer express.');
      var conExp = items.filter(function (x) { return x.precio_express > 0; }).length;
      $('peCaption').textContent = $('peCaption').textContent.replace(/· [\d,]+ con precio express/, '· ' + I.num(conExp) + ' con precio express');
    }).catch(function (err) {
      inp.value = m.precio_express > 0 ? m.precio_express.toFixed(2) : '';
      I.toast(err.message, 'error');
    }).finally(function () { lab.classList.remove('is-saving'); });
  }

  /* ---------- edición masiva ---------- */
  function bulk(precio, btn) {
    var ids = selIds();
    if (!ids.length) return;
    btn.disabled = true;
    guardar(ids, precio).then(function (d) {
      var n = d.actualizadas != null ? d.actualizadas : ids.length;
      I.toast(precio > 0
        ? 'Precio express ' + mxn.format(precio) + ' en ' + I.num(n) + (n === 1 ? ' mica.' : ' micas.')
        : 'Se quitó el express de ' + I.num(n) + (n === 1 ? ' mica.' : ' micas.'));
      sel = {};
      $('peBulkPrecio').value = '';
      render();
    }).catch(function (err) { I.toast(err.message, 'error'); })
      .finally(function () { btn.disabled = false; });
  }
  $('peBulkApply').addEventListener('click', function () {
    var v = I.round2(parseFloat(String($('peBulkPrecio').value || '').replace(',', '.')));
    if (!(v > 0)) { I.toast('Escribe el precio express que les vas a poner.', 'error'); $('peBulkPrecio').focus(); return; }
    bulk(v, this);
  });
  $('peBulkPrecio').addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); $('peBulkApply').click(); } });
  $('peBulkQuitar').addEventListener('click', function () { bulk(0, this); });

  if (window.feather) window.feather.replace();
  load();
})();