/* =========================================================
   ADMIN · VACANTES — Configurar postulaciones
   A qué correos llegan las postulaciones (con el CV adjunto) y a qué
   WhatsApp se postulan desde la Bolsa de trabajo.
     GET / PUT /api/admin/bolsa-config  {correos:[], whatsapp}
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  var modal = $('bolsaCfgModal');
  if (!modal) return;
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }
  function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
  var MAIL = /^[^\s@,;]+@[^\s@,;]+\.[^\s@,;]+$/;

  function api(method, body) {
    return fetch('/api/admin/bolsa-config', {
      method: method, credentials: 'same-origin', cache: 'no-store',
      headers: body ? { 'Content-Type': 'application/json', Accept: 'application/json' } : { Accept: 'application/json' },
      body: body ? JSON.stringify(body) : undefined
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) { if (!r.ok) throw new Error(j.error || 'No se pudo completar.'); return j; });
    });
  }
  function toast(msg) {
    var t = $('vacToast'); if (!t) return;
    t.textContent = msg; t.classList.add('is-on');
    clearTimeout(toast.t); toast.t = setTimeout(function () { t.classList.remove('is-on'); }, 2600);
  }

  /* ---------- correos como fichas ---------- */
  var mails = [], box = $('cfgMails'), input = $('cfgMailInput'), defMail = '', waSuc = {};
  function renderMails() {
    box.querySelectorAll('.cfg-mail').forEach(function (n) { n.remove(); });
    mails.forEach(function (m, i) {
      var chip = document.createElement('span');
      chip.className = 'cfg-mail';
      chip.innerHTML = '<span>' + esc(m) + '</span><button type="button" data-i="' + i + '" aria-label="Quitar ' + esc(m) + '"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg></button>';
      box.insertBefore(chip, input);
    });
    input.placeholder = mails.length ? 'Agregar otro correo' : 'Escribe un correo y presiona Enter';
    $('cfgMailHint').textContent = mails.length
      ? 'Les llega a ' + (mails.length === 1 ? 'este correo' : 'estos ' + mails.length + ' correos') + '. Puedes poner hasta 5.'
      : (defMail ? 'Si no pones ninguno, llegan a ' + defMail + ' (la cuenta que envía los correos del sistema).' : 'Agrega al menos un correo.');
  }
  function addMail(raw) {
    var parts = String(raw || '').split(/[\s,;]+/).filter(Boolean), bad = '';
    parts.forEach(function (p) {
      p = p.toLowerCase();
      if (!MAIL.test(p)) { bad = p; return; }
      if (mails.indexOf(p) === -1 && mails.length < 5) mails.push(p);
    });
    renderMails();
    var last = box.querySelector('.cfg-mail:last-of-type');
    if (parts.length && !bad) pop(last);
    return bad;
  }
  input.addEventListener('keydown', function (e) {
    if (e.key === 'Enter' || e.key === ',' || e.key === ';' || (e.key === ' ' && input.value.trim())) {
      e.preventDefault();
      if (!input.value.trim()) return;
      var bad = addMail(input.value);
      $('cfgError').textContent = bad ? 'Revisa el correo «' + bad + '».' : '';
      input.value = bad || '';
    } else if (e.key === 'Backspace' && !input.value && mails.length) {
      mails.pop(); renderMails();
    }
  });
  input.addEventListener('blur', function () { if (input.value.trim() && !addMail(input.value)) input.value = ''; });
  box.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-i]');
    if (b) { mails.splice(+b.getAttribute('data-i'), 1); renderMails(); input.focus(); return; }
    input.focus();
  });

  /* ---------- WhatsApp ---------- */
  var wa = $('cfgWa'), lada = $('cfgWaLada');
  // Lada con el dropdown animado del panel (av-select.js)
  if (window.AvSelect) AvSelect.enhance(lada);
  wa.addEventListener('input', function () { var v = wa.value.replace(/\D/g, '').slice(0, 10); if (v !== wa.value) wa.value = v; });
  function waHint() {
    var suc = Object.keys(waSuc).map(function (k) { return k.charAt(0).toUpperCase() + k.slice(1); });
    $('cfgWaHint').textContent = wa.value
      ? 'El botón «Enviar por WhatsApp» de todas las vacantes abre el chat con este número.'
      : 'Si lo dejas vacío, cada vacante usa el WhatsApp de su sucursal (' + suc.join(', ') + ').';
  }
  wa.addEventListener('input', waHint);

  /* ---------- abrir / guardar ---------- */
  function open() {
    $('cfgError').textContent = '';
    modal.classList.add('open'); document.body.style.overflow = 'hidden';
    api('GET').then(function (d) {
      var c = d.config || {};
      defMail = d.correo_default || ''; waSuc = d.whatsapp_sucursal || {};
      mails = (c.correos || []).slice(); input.value = ''; renderMails();
      var n = String(c.whatsapp || '');
      if (n.length === 11 && n.charAt(0) === '1') { lada.value = '1'; wa.value = n.slice(1); }
      else { lada.value = '52'; wa.value = n.replace(/^52/, ''); }
      waHint();
      setTimeout(function () { input.focus(); }, 50);
    }).catch(function (e) { $('cfgError').textContent = e.message; });
  }
  function close() { modal.classList.remove('open'); if (!document.querySelector('.admin-modal-overlay.open')) document.body.style.overflow = ''; }
  $('bolsaCfgBtn').addEventListener('click', open);
  modal.addEventListener('click', function (e) { if (e.target === modal || e.target.closest('[data-close]')) close(); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && modal.classList.contains('open')) close(); });

  $('bolsaCfgForm').addEventListener('submit', function (e) {
    e.preventDefault();
    if (input.value.trim()) {
      var bad = addMail(input.value);
      if (bad) { $('cfgError').textContent = 'Revisa el correo «' + bad + '».'; pop($('cfgError')); return; }
      input.value = '';
    }
    if (wa.value && wa.value.length !== 10) { $('cfgError').textContent = 'El WhatsApp debe tener 10 dígitos.'; pop($('cfgError')); wa.focus(); return; }
    var btn = $('cfgSave'); btn.disabled = true;
    api('PUT', { correos: mails, whatsapp: wa.value ? lada.value + wa.value : '' })
      .then(function () { close(); toast('Configuración guardada.'); })
      .catch(function (er) { $('cfgError').textContent = er.message; pop($('cfgError')); })
      .finally(function () { btn.disabled = false; });
  });
})();