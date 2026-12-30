/* =========================================================
   Personas del cliente (dependientes): a quién le compra lentes
   (hijos, esposa…). Lo usan el Punto de venta ("¿Para quién son los
   lentes?"), Ventas (corregir para quién fue) y Clientes (pestaña
   Personas).

   AvanteDeps.load(clientId)          → Promise<{ dependientes, parentescos }>
   AvanteDeps.add(cliente)            → Promise<dependiente> (abre el formulario)
   AvanteDeps.sub(dep)                → "Hijo · 12 años"
   AvanteDeps.initials(nombre)        → "MJ"
   ========================================================= */
(function () {
  'use strict';
  var PARENTESCOS = ['Hijo', 'Hija', 'Esposo', 'Esposa', 'Papá', 'Mamá', 'Hermano', 'Hermana', 'Nieto', 'Nieta', 'Sobrino', 'Sobrina', 'Otro'];

  function esc(s) { return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); }
  function api(url, opts) {
    opts = opts || {};
    var init = { method: opts.method || 'GET', credentials: 'same-origin', headers: { Accept: 'application/json' } };
    if (opts.body) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(opts.body); }
    return fetch(url, init).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || 'Algo salió mal. Intenta de nuevo.');
        return d;
      });
    });
  }
  function initials(n) {
    var p = String(n || '').trim().split(/\s+/).filter(Boolean);
    return ((p[0] || '')[0] || '').toUpperCase() + ((p[1] || '')[0] || '').toUpperCase();
  }
  function edadTxt(e) { return e >= 0 ? (e === 1 ? '1 año' : e + ' años') : ''; }
  function sub(d) {
    return [d.parentesco, edadTxt(d.edad)].filter(Boolean).join(' · ');
  }
  function primerNombre(n) {
    var w = String(n || '').trim().split(/\s+/)[0] || '';
    return w.charAt(0).toUpperCase() + w.slice(1).toLowerCase();
  }

  function load(clientId) {
    return api('/api/receptionist/pos/clientes/' + clientId + '/dependientes');
  }

  /* ---------- Formulario: agregar persona ---------- */
  var ov = null, resolveFn = null, rejectFn = null, curClient = null, parSel = 'Hijo';
  function build() {
    if (ov) return;
    ov = document.createElement('div');
    ov.className = 'admin-modal-overlay dep-ov';
    ov.innerHTML =
      '<div class="admin-modal-card dep-card" role="dialog" aria-modal="true" aria-labelledby="depTitle">' +
        '<div class="admin-modal-head"><h3 id="depTitle">Agregar persona</h3>' +
          '<button type="button" class="admin-modal-close" data-dep-close aria-label="Cerrar"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6L6 18M6 6l12 12"/></svg></button></div>' +
        '<div class="admin-modal-body">' +
          '<form class="staff-form" id="depForm" novalidate autocomplete="off">' +
            '<p class="dep-lead" id="depLead"></p>' +
            // Si ya está registrada (p. ej. su hija ya compró antes): se busca y se liga.
            '<div class="dep-find">' +
              '<div class="dep-find-box"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>' +
                '<input type="search" id="depBuscar" placeholder="¿Ya está registrada? Búscala: nombre, celular o No. de cliente" autocomplete="off"></div>' +
              '<div class="dep-find-list" id="depFindList" hidden></div>' +
              '<div class="dep-picked" id="depPicked" hidden></div>' +
            '</div>' +
            '<p class="dep-or" id="depOr"><span>o regístrala nueva</span></p>' +
            '<div class="staff-form-row" id="depNameRow">' +
              '<label class="staff-field"><span>Nombre(s)</span><input type="text" id="depNombre" maxlength="60" required placeholder="Ej. Mateo"></label>' +
              '<label class="staff-field"><span>Apellidos</span><input type="text" id="depApellidos" maxlength="60" placeholder="Ej. Juvera Samaniego"></label>' +
            '</div>' +
            '<div class="staff-field"><span>Parentesco <em id="depParDe"></em></span><div class="dep-chips" id="depPar" role="radiogroup">' +
              PARENTESCOS.map(function (p) { return '<button type="button" role="radio" data-par="' + p + '">' + p + '</button>'; }).join('') +
            '</div></div>' +
            '<div class="staff-form-row">' +
              '<div class="staff-field"><span>Fecha de nacimiento <em>(opcional)</em></span><input type="date" id="depNac" data-av-typed></div>' +
              '<div class="staff-field"><span>Celular <em>(opcional)</em></span><div class="staff-phone-row">' +
                '<div class="staff-lada-select" id="depLadaWrap"><button type="button" class="staff-lada-btn" id="depLadaBtn" aria-label="Lada del celular"><span id="depLada">+52</span>' +
                  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"></polyline></svg></button>' +
                  '<div class="admin-role-select-menu staff-lada-menu" id="depLadaMenu">' +
                    '<button type="button" class="admin-role-option active" data-lada="+52">+52 México</button>' +
                    '<button type="button" class="admin-role-option" data-lada="+1">+1 EE. UU. / Canadá</button>' +
                  '</div></div>' +
                '<input type="tel" id="depCel" maxlength="10" inputmode="numeric" placeholder="6621234567"></div></div>' +
            '</div>' +
            '<p class="dep-note">Queda guardada en el perfil del cliente para sus siguientes compras. Si un día viene por su cuenta, ya existe como cliente con sus compras y exámenes.</p>' +
            '<p class="staff-error" id="depError"></p>' +
            '<div class="staff-form-actions"><button type="button" class="btn small" data-dep-close>Cancelar</button><button type="submit" class="btn solid small" id="depSave">Guardar y elegir</button></div>' +
          '</form>' +
        '</div>' +
      '</div>';
    document.body.appendChild(ov);
    var lw = ov.querySelector('#depLadaWrap');
    ov.addEventListener('click', function (e) {
      if (e.target === ov || e.target.closest('[data-dep-close]')) close(true);
      var b = e.target.closest('[data-par]');
      if (b) {
        setPar(b.getAttribute('data-par'));
        // Pequeño "pop" al elegirlo.
        b.classList.remove('is-pop'); void b.offsetWidth; b.classList.add('is-pop');
      }
      // Lada (+52 / +1), como en Crear cita.
      if (e.target.closest('#depLadaBtn')) { lw.classList.toggle('is-open'); return; }
      var o = e.target.closest('[data-lada]');
      if (o) {
        ov.querySelector('#depLada').textContent = o.getAttribute('data-lada');
        ov.querySelectorAll('[data-lada]').forEach(function (x) { x.classList.toggle('active', x === o); });
        lw.classList.remove('is-open');
        ov.querySelector('#depCel').focus();
        return;
      }
      if (!e.target.closest('#depLadaWrap')) lw.classList.remove('is-open');
    });
    // Buscar a alguien que ya es cliente.
    var bq = ov.querySelector('#depBuscar'), bt = null, bseq = 0;
    bq.addEventListener('input', function () {
      clearTimeout(bt);
      var q = bq.value.trim();
      if (q.length < 2) { findList([]); return; }
      bt = setTimeout(function () {
        var my = ++bseq;
        api('/api/receptionist/pos/clientes?q=' + encodeURIComponent(q)).then(function (d) {
          if (my !== bseq) return;
          findList((d.items || []).filter(function (c) { return !curClient || c.id !== curClient.id; }).slice(0, 8), q);
        }).catch(function () {});
      }, 220);
    });
    bq.addEventListener('keydown', function (e) {
      if (e.key === 'Enter') { e.preventDefault(); var f = ov.querySelector('.dep-find-opt'); if (f) f.click(); }
    });
    ov.querySelector('#depFindList').addEventListener('click', function (e) {
      var b = e.target.closest('[data-find]');
      if (b) pick(found.filter(function (c) { return c.id === +b.getAttribute('data-find'); })[0]);
    });
    ov.querySelector('#depPicked').addEventListener('click', function (e) {
      if (e.target.closest('[data-unpick]')) pick(null);
    });
    // Fecha: el calendario animado del panel (también se escribe a mano).
    withAvDate(function () { window.AvDate.enhance(ov.querySelector('#depNac'), { typed: true }); });
    document.addEventListener('keydown', function (e) {
      if (e.key !== 'Escape' || !ov.classList.contains('open')) return;
      // Primero se cierra lo que esté abierto adentro (calendario, lada).
      var cal = ov.querySelector('.av-date.is-open');
      if (cal && cal._av) { e.stopPropagation(); cal._av.close(); return; }
      var lw = ov.querySelector('#depLadaWrap.is-open');
      if (lw) { e.stopPropagation(); lw.classList.remove('is-open'); return; }
      var fl = ov.querySelector('#depFindList');
      if (!fl.hidden) { e.stopPropagation(); fl.hidden = true; return; }
      e.stopPropagation(); close(true);
    }, true);
    ov.querySelector('#depForm').addEventListener('submit', function (e) { e.preventDefault(); save(); });
    ov.querySelector('#depCel').addEventListener('input', function () { this.value = this.value.replace(/\D/g, '').slice(0, 10); });
  }
  /* ---------- Buscar / ligar a un cliente que ya existe ---------- */
  var found = [], picked = null;
  function findList(list, q) {
    found = list;
    var el = ov.querySelector('#depFindList');
    if (!list.length) {
      el.hidden = !q;
      el.innerHTML = q ? '<p class="dep-find-none">Nadie con «' + esc(q) + '». Regístrala abajo.</p>' : '';
      return;
    }
    el.hidden = false;
    el.innerHTML = list.map(function (c, i) {
      var tag = c.titular_id
        ? (curClient && c.titular_id === curClient.id ? 'Ya es ' + (c.parentesco || 'persona') + ' de ' + primerNombre(curClient.nombre) : (c.parentesco || 'Persona') + ' de ' + (c.titular_nombre || 'otro cliente'))
        : '';
      return '<button type="button" class="dep-find-opt" data-find="' + c.id + '" style="--i:' + i + '">' +
        '<span class="dep-av">' + esc(initials(c.nombre)) + '</span>' +
        '<span><strong>' + esc(c.nombre) + '</strong><small>No. ' + esc(c.numero) + (c.celular ? ' · ' + esc(c.celular) : '') + (c.nacimiento ? ' · ' + esc(fechaCorta(c.nacimiento)) : '') + '</small></span>' +
        (tag ? '<em>' + esc(tag) + '</em>' : '') + '</button>';
    }).join('');
  }
  function fechaCorta(iso) { var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso || ''); return m ? m[3] + '/' + m[2] + '/' + m[1] : ''; }
  function setCel(raw) {
    var t = String(raw || '').replace(/[^\d+]/g, ''), lada = '+52', d = t.replace(/\D/g, '');
    if (t.charAt(0) === '+' && d.length > 10) { lada = '+' + d.slice(0, d.length - 10); d = d.slice(-10); }
    else if (d.length > 10) d = d.slice(-10);
    if (!ov.querySelector('[data-lada="' + lada + '"]')) lada = '+52';
    ov.querySelector('#depLada').textContent = lada;
    ov.querySelectorAll('[data-lada]').forEach(function (x) { x.classList.toggle('active', x.getAttribute('data-lada') === lada); });
    ov.querySelector('#depCel').value = d;
  }
  function pick(c) {
    picked = c || null;
    var box = ov.querySelector('#depPicked'), bq = ov.querySelector('#depBuscar');
    ov.querySelector('#depFindList').hidden = true;
    ov.querySelector('#depNameRow').hidden = !!picked;
    ov.querySelector('#depOr').hidden = !!picked;
    bq.parentNode.hidden = !!picked;
    box.hidden = !picked;
    ov.querySelector('#depError').textContent = '';
    ov.querySelector('#depSave').textContent = picked ? 'Ligar y elegir' : 'Guardar y elegir';
    if (!picked) { box.innerHTML = ''; bq.value = ''; setTimeout(function () { bq.focus(); }, 30); return; }
    box.innerHTML = '<span class="dep-av">' + esc(initials(c.nombre)) + '</span>' +
      '<div><small>Ya registrada · No. ' + esc(c.numero) + '</small><strong>' + esc(c.nombre) + '</strong>' +
      (c.titular_id && curClient && c.titular_id !== curClient.id ? '<em>Hoy es ' + esc((c.parentesco || 'persona').toLowerCase()) + ' de ' + esc(c.titular_nombre || 'otro cliente') + '; pasará a ser de ' + esc(primerNombre(curClient.nombre)) + '</em>' : '') +
      '</div><button type="button" class="dep-unpick" data-unpick aria-label="Quitar">×</button>';
    // Lo que ya tiene se pone solo (se puede cambiar; nada es obligatorio).
    if (c.parentesco) setPar(c.parentesco);
    ov.querySelector('#depNac').value = c.nacimiento || '';
    setCel(c.celular || '');
  }

  // av-date.js (calendario del panel): si la página no lo trae, se carga.
  function withAvDate(cb) {
    if (window.AvDate) { cb(); return; }
    var sc = document.querySelector('script[data-av-date-lazy]');
    if (!sc) {
      sc = document.createElement('script');
      sc.src = '/static/js/receptionist/av-date.js';
      sc.setAttribute('data-av-date-lazy', '1');
      document.head.appendChild(sc);
    }
    sc.addEventListener('load', function () { if (window.AvDate) cb(); });
  }
  function setPar(p) {
    parSel = p;
    ov.querySelectorAll('[data-par]').forEach(function (b) { var on = b.getAttribute('data-par') === p; b.classList.toggle('is-on', on); b.setAttribute('aria-checked', on ? 'true' : 'false'); });
  }
  function close(cancel) {
    ov.classList.remove('open');
    if (!document.querySelector('.admin-modal-overlay.open')) document.body.style.overflow = '';
    if (cancel && rejectFn) rejectFn(null);
    resolveFn = rejectFn = null;
  }
  // +52: solo los 10 dígitos (como los demás clientes); otra lada: con ella.
  function celular() {
    var d = ov.querySelector('#depCel').value.replace(/\D/g, '');
    if (!d) return '';
    var l = ov.querySelector('#depLada').textContent.trim();
    return l === '+52' ? d : l + d;
  }
  function save() {
    var nombre = (ov.querySelector('#depNombre').value + ' ' + ov.querySelector('#depApellidos').value).trim();
    var err = ov.querySelector('#depError');
    if (!picked && !ov.querySelector('#depNombre').value.trim()) { err.textContent = 'Escribe el nombre o búscala si ya está registrada.'; ov.querySelector('#depNombre').focus(); return; }
    var btn = ov.querySelector('#depSave');
    btn.disabled = true; btn.textContent = 'Guardando…'; err.textContent = '';
    api('/api/receptionist/pos/clientes/' + curClient.id + '/dependientes', {
      method: 'POST',
      body: { client_id: picked ? picked.id : 0, nombre: nombre, parentesco: parSel, nacimiento: ov.querySelector('#depNac').value, celular: celular() }
    }).then(function (d) {
      var r = resolveFn;
      close(false);
      if (r) r(d.dependiente);
    }).catch(function (e) { err.textContent = e.message; })
      .then(function () { btn.disabled = false; btn.textContent = picked ? 'Ligar y elegir' : 'Guardar y elegir'; });
  }
  function add(cliente) {
    build();
    curClient = cliente;
    ['#depNombre', '#depApellidos', '#depCel', '#depNac', '#depBuscar'].forEach(function (q) { ov.querySelector(q).value = ''; });
    picked = null; found = [];
    ov.querySelector('#depFindList').hidden = true;
    ov.querySelector('#depPicked').hidden = true;
    ov.querySelector('#depNameRow').hidden = false;
    ov.querySelector('#depOr').hidden = false;
    ov.querySelector('#depBuscar').parentNode.hidden = false;
    ov.querySelector('#depSave').textContent = 'Guardar y elegir';
    ov.querySelector('#depLada').textContent = '+52';
    ov.querySelectorAll('[data-lada]').forEach(function (x) { x.classList.toggle('active', x.getAttribute('data-lada') === '+52'); });
    ov.querySelector('#depLadaWrap').classList.remove('is-open');
    ov.querySelector('#depError').textContent = '';
    // Apellidos del cliente como sugerencia (los dos últimos nombres).
    var w = String(cliente.nombre || '').trim().split(/\s+/);
    if (w.length >= 3) ov.querySelector('#depApellidos').value = w.slice(-2).join(' ');
    ov.querySelector('#depLead').textContent = 'Alguien a quien ' + primerNombre(cliente.nombre) + ' le compra lentes (hijos, esposa…). La venta y los pagos siguen siendo de ' + primerNombre(cliente.nombre) + '; la orden de laboratorio y el historial, de esta persona.';
    ov.querySelector('#depParDe').textContent = '(de ' + primerNombre(cliente.nombre) + ')';
    setPar('Hijo');
    ov.classList.add('open');
    document.body.style.overflow = 'hidden';
    setTimeout(function () { ov.querySelector('#depBuscar').focus(); }, 80);
    return new Promise(function (res, rej) { resolveFn = res; rejectFn = rej; });
  }

  window.AvanteDeps = { load: load, add: add, sub: sub, initials: initials, primerNombre: primerNombre, esc: esc };
})();