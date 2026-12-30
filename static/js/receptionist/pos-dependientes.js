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
            '<div class="staff-form-row">' +
              '<label class="staff-field"><span>Nombre(s)</span><input type="text" id="depNombre" maxlength="60" required placeholder="Ej. Mateo"></label>' +
              '<label class="staff-field"><span>Apellidos</span><input type="text" id="depApellidos" maxlength="60" placeholder="Ej. Juvera Samaniego"></label>' +
            '</div>' +
            '<div class="staff-field"><span>Parentesco <em id="depParDe"></em></span><div class="dep-chips" id="depPar" role="radiogroup">' +
              PARENTESCOS.map(function (p) { return '<button type="button" role="radio" data-par="' + p + '">' + p + '</button>'; }).join('') +
            '</div></div>' +
            '<div class="staff-form-row">' +
              '<label class="staff-field"><span>Fecha de nacimiento <em>(opcional)</em></span><input type="date" id="depNac"></label>' +
              '<label class="staff-field"><span>Celular <em>(opcional)</em></span><input type="tel" id="depCel" maxlength="10" inputmode="numeric" placeholder="10 dígitos"></label>' +
            '</div>' +
            '<p class="dep-note">Queda guardada en el perfil del cliente para sus siguientes compras. Si un día viene por su cuenta, ya existe como cliente con sus compras y exámenes.</p>' +
            '<p class="staff-error" id="depError"></p>' +
            '<div class="staff-form-actions"><button type="button" class="btn small" data-dep-close>Cancelar</button><button type="submit" class="btn solid small" id="depSave">Guardar y elegir</button></div>' +
          '</form>' +
        '</div>' +
      '</div>';
    document.body.appendChild(ov);
    ov.addEventListener('click', function (e) {
      if (e.target === ov || e.target.closest('[data-dep-close]')) close(true);
      var b = e.target.closest('[data-par]');
      if (b) setPar(b.getAttribute('data-par'));
    });
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && ov.classList.contains('open')) { e.stopPropagation(); close(true); } }, true);
    ov.querySelector('#depForm').addEventListener('submit', function (e) { e.preventDefault(); save(); });
    ov.querySelector('#depCel').addEventListener('input', function () { this.value = this.value.replace(/\D/g, '').slice(0, 10); });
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
  function save() {
    var nombre = (ov.querySelector('#depNombre').value + ' ' + ov.querySelector('#depApellidos').value).trim();
    var err = ov.querySelector('#depError');
    if (!ov.querySelector('#depNombre').value.trim()) { err.textContent = 'Escribe el nombre.'; ov.querySelector('#depNombre').focus(); return; }
    var btn = ov.querySelector('#depSave');
    btn.disabled = true; btn.textContent = 'Guardando…'; err.textContent = '';
    api('/api/receptionist/pos/clientes/' + curClient.id + '/dependientes', {
      method: 'POST',
      body: { nombre: nombre, parentesco: parSel, nacimiento: ov.querySelector('#depNac').value, celular: ov.querySelector('#depCel').value }
    }).then(function (d) {
      var r = resolveFn;
      close(false);
      if (r) r(d.dependiente);
    }).catch(function (e) { err.textContent = e.message; })
      .then(function () { btn.disabled = false; btn.textContent = 'Guardar y elegir'; });
  }
  function add(cliente) {
    build();
    curClient = cliente;
    ov.querySelector('#depForm').reset();
    ov.querySelector('#depError').textContent = '';
    // Apellidos del cliente como sugerencia (los dos últimos nombres).
    var w = String(cliente.nombre || '').trim().split(/\s+/);
    if (w.length >= 3) ov.querySelector('#depApellidos').value = w.slice(-2).join(' ');
    ov.querySelector('#depLead').textContent = 'Alguien a quien ' + primerNombre(cliente.nombre) + ' le compra lentes (hijos, esposa…). La venta y los pagos siguen siendo de ' + primerNombre(cliente.nombre) + '; la orden de laboratorio y el historial, de esta persona.';
    ov.querySelector('#depParDe').textContent = '(de ' + primerNombre(cliente.nombre) + ')';
    setPar('Hijo');
    ov.classList.add('open');
    document.body.style.overflow = 'hidden';
    setTimeout(function () { ov.querySelector('#depNombre').focus(); }, 80);
    return new Promise(function (res, rej) { resolveFn = res; rejectFn = rej; });
  }

  window.AvanteDeps = { load: load, add: add, sub: sub, initials: initials, primerNombre: primerNombre, esc: esc };
})();