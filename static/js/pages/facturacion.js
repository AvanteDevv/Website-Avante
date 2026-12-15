/* =========================================================
   FACTURACIÓN (pública) — /facturacion
   - Ticket: foto (JPG/PNG/WEBP/HEIC) o PDF, máx. 10 MB, con vista
     previa de la foto.
   - RFC en mayúsculas; según sea de persona física (13) o empresa (12)
     solo se muestran los regímenes fiscales que le aplican.
   - Envía con barra de progreso: POST /api/facturacion
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }
  function esc(s) { return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;'); }
  function kb(n) { return n >= 1048576 ? (n / 1048576).toFixed(1).replace('.0', '') + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'; }

  var form = $('facForm');
  if (!form) return;
  var err = $('facError'), btn = $('facSubmit'), fileIn = $('facTicket'), drop = $('facDrop');
  var dropText = $('facDropText'), dropIco = $('facDropIco'), dropClear = $('facDropClear');
  var rfc = $('facRFC'), cp = $('facCP'), reg = $('facRegimen'), regHelp = $('facRegHelp');
  var MAX = 10 * 1024 * 1024, OK = /\.(jpe?g|png|webp|heic|heif|pdf)$/i;
  var ICO_HTML = dropIco.innerHTML, TXT_HTML = dropText.innerHTML, preview = '';

  if (window.AvSelect) { AvSelect.enhance(reg); AvSelect.enhance($('facUso')); }

  function setError(msg, field) {
    err.textContent = msg || '';
    form.querySelectorAll('.is-bad').forEach(function (x) { x.classList.remove('is-bad'); });
    if (field) {
      var target = field.classList.contains('av-native') ? field.parentNode.querySelector('.av-select-btn') : field;
      target.classList.add('is-bad');
      if (target.focus && target.tagName !== 'LABEL') target.focus();
    }
    if (msg) pop(err);
  }
  form.addEventListener('input', function (e) { e.target.classList.remove('is-bad'); });

  /* ---------- ticket ---------- */
  function showFile() {
    var f = fileIn.files && fileIn.files[0];
    if (preview) { URL.revokeObjectURL(preview); preview = ''; }
    drop.classList.toggle('has-file', !!f);
    dropClear.hidden = !f;
    if (!f) { dropIco.innerHTML = ICO_HTML; dropIco.classList.remove('has-thumb'); dropText.innerHTML = TXT_HTML; return; }
    var isImg = /^image\/(jpeg|png|webp)$/.test(f.type);
    if (isImg) {
      preview = URL.createObjectURL(f);
      dropIco.innerHTML = '<img src="' + preview + '" alt="">';
      dropIco.classList.add('has-thumb');
    } else {
      dropIco.classList.remove('has-thumb');
      dropIco.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="m9 15 2 2 4-4"/></svg>';
    }
    dropText.innerHTML = '<b>' + esc(f.name) + '</b><small>' + kb(f.size) + ' · toca para cambiarlo</small>';
    drop.classList.remove('is-bad');
    if (/ticket/i.test(err.textContent)) setError('');
    pop(drop);
  }
  fileIn.addEventListener('change', showFile);
  dropClear.addEventListener('click', function (e) { e.preventDefault(); e.stopPropagation(); fileIn.value = ''; showFile(); });
  ['dragenter', 'dragover'].forEach(function (ev) { drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.add('is-drag'); }); });
  ['dragleave', 'drop'].forEach(function (ev) { drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.remove('is-drag'); }); });
  drop.addEventListener('drop', function (e) {
    var f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
    if (!f) return;
    try { var dt = new DataTransfer(); dt.items.add(f); fileIn.files = dt.files; } catch (x) { return; }
    showFile();
  });

  /* ---------- RFC → regímenes que aplican ---------- */
  var RFC_RE = /^[A-ZÑ&]{3,4}\d{6}[A-Z0-9]{3}$/;
  var HELP = regHelp.textContent;
  function tipoRFC() {
    var v = rfc.value;
    if (!RFC_RE.test(v)) return '';
    return v.length === 12 ? 'm' : 'f';
  }
  function filtrarRegimen() {
    var t = tipoRFC();
    var opts = Array.prototype.slice.call(reg.options);
    opts.forEach(function (o) {
      if (!o.value) return;
      var ok = !t || o.getAttribute('data-' + t) === '1';
      o.disabled = !ok;
    });
    if (reg.selectedOptions[0] && reg.selectedOptions[0].disabled) reg.value = '';
    regHelp.textContent = t === 'm' ? 'RFC de empresa: te mostramos los regímenes de persona moral.'
      : t === 'f' ? 'RFC de persona física: te mostramos los regímenes que te aplican.' : HELP;
    if (reg._av) reg._av.sync();
    if (typeof filtrarUso === 'function') filtrarUso();
  }
  rfc.addEventListener('input', function () {
    var pos = rfc.selectionStart;
    var v = rfc.value.toUpperCase().replace(/[^A-ZÑ&0-9]/g, '').slice(0, 13);
    if (v !== rfc.value) { rfc.value = v; try { rfc.setSelectionRange(pos, pos); } catch (x) {} }
    filtrarRegimen();
  });
  cp.addEventListener('input', function () { var v = cp.value.replace(/\D/g, '').slice(0, 5); if (v !== cp.value) cp.value = v; });
  reg.addEventListener('change', function () {
    var b = reg.parentNode.querySelector('.av-select-btn'); if (b) b.classList.remove('is-bad');
    filtrarUso();
  });

  /* ---------- Régimen → usos del CFDI que se pueden ---------- */
  // Reglas del SAT y de la óptica (p. ej. sueldos y salarios no puede ser
  // "Gastos en general"; persona física con actividades no puede ser
  // "Honorarios médicos"). El servidor también lo revisa.
  var uso = $('facUso'), usoHelp = $('facUsoHelp');
  function usoOk(o, r) {
    var lista = o.getAttribute('data-r') || '';
    return !r || !lista || (',' + lista + ',').indexOf(',' + r + ',') !== -1;
  }
  function filtrarUso() {
    var r = reg.value, antes = uso.value;
    Array.prototype.forEach.call(uso.options, function (o) { o.disabled = !usoOk(o, r); });
    var cur = uso.selectedOptions[0];
    if (!cur || cur.disabled) {
      var first = Array.prototype.filter.call(uso.options, function (o) { return !o.disabled; })[0];
      if (first) uso.value = first.value;
    }
    if (uso._av) uso._av.sync();
    var cambio = r && antes && uso.value !== antes;
    usoHelp.hidden = !cambio;
    if (cambio) {
      usoHelp.textContent = 'Con tu régimen no se puede “' + (uso.querySelector('option[value="' + antes + '"]') || {}).textContent + '”; lo cambiamos a “' + uso.selectedOptions[0].textContent + '”.';
      pop(usoHelp);
    }
  }

  /* ---------- Forma de pago ---------- */
  var pago = $('facPago');
  pago.addEventListener('change', function (e) {
    pago.querySelectorAll('.fac-pago-opt').forEach(function (l) { l.classList.toggle('is-on', l.querySelector('input').checked); });
    pago.classList.remove('is-bad');
    var on = pago.querySelector('.fac-pago-opt.is-on'); pop(on);
    if (/pagaste/i.test(err.textContent)) setError('');
  });

  /* ---------- Ticket: foto/PDF o número ---------- */
  // Si no tiene la foto del ticket, escribe el número. Solo se manda uno:
  // el campo del modo que no se usa queda deshabilitado (no viaja en el form).
  var modo = 'foto', modoEl = $('facModo'), modoGlow = modoEl.querySelector('.fac-modo-glow');
  var folioBox = $('facFolioBox'), folio = $('facFolio'), ticketSub = $('facTicketSub');
  var SUB_FOTO = ticketSub.textContent;
  function moveModo(instant) {
    var on = modoEl.querySelector('button.is-on');
    if (!on || !on.offsetWidth) return;
    if (instant) modoGlow.style.transition = 'none';
    modoGlow.style.width = on.offsetWidth + 'px';
    modoGlow.style.transform = 'translateX(' + on.offsetLeft + 'px)';
    modoGlow.style.opacity = '1';
    if (instant) { void modoGlow.offsetWidth; modoGlow.style.transition = ''; }
  }
  function setModo(m, focus) {
    modo = m;
    modoEl.querySelectorAll('button[data-modo]').forEach(function (b) {
      var on = b.getAttribute('data-modo') === m;
      b.classList.toggle('is-on', on); b.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    drop.hidden = m !== 'foto'; fileIn.disabled = m !== 'foto';
    folioBox.hidden = m !== 'numero'; folio.disabled = m !== 'numero';
    ticketSub.textContent = m === 'foto' ? SUB_FOTO : 'Si no tienes la foto a la mano, escribe el número de tu ticket.';
    pop(m === 'foto' ? drop : folioBox);
    moveModo();
    if (/ticket/i.test(err.textContent)) setError('');
    if (focus && m === 'numero') setTimeout(function () { folio.focus(); }, 60);
  }
  modoEl.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-modo]');
    if (!b || b.classList.contains('is-on')) return;
    pop(b);
    setModo(b.getAttribute('data-modo'), true);
  });
  folio.disabled = true;
  // El aviso del número (no existe, cancelado, ya pedido) también va debajo del campo.
  var folioHelp = folioBox.querySelector('.fac-help'), FOLIO_HELP = folioHelp ? folioHelp.textContent : '';
  function folioMsg(msg) {
    if (!folioHelp) return;
    folioHelp.textContent = msg || FOLIO_HELP;
    folioHelp.classList.toggle('is-bad-msg', !!msg);
    if (msg) pop(folioHelp);
  }
  folio.addEventListener('input', function () { if (folioHelp && folioHelp.classList.contains('is-bad-msg')) folioMsg(''); });
  folio.addEventListener('input', function () {
    // Solo números: así viene en el ticket ("No. TICKET: 14857").
    var v = folio.value.replace(/\D/g, '').slice(0, 12);
    if (v !== folio.value) folio.value = v;
  });
  requestAnimationFrame(function () { moveModo(true); });
  window.addEventListener('resize', function () { moveModo(true); });
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () { moveModo(true); });

  function validar() {
    if (modo === 'numero') {
      if (!/^\d+$/.test(folio.value.trim())) return setError('Escribe el número de tu ticket (o sube la foto).', folio), false;
    } else {
      var f = fileIn.files && fileIn.files[0];
      if (!f) return setError('Sube la foto o el PDF de tu ticket. Si no la tienes, elige “Número de ticket”.', drop), false;
      if (!OK.test(f.name)) return setError('El ticket debe ser una foto (JPG, PNG, WEBP o HEIC) o un PDF.', drop), false;
      if (f.size > MAX) return setError('Tu ticket pesa más de 10 MB. Sube una foto más ligera.', drop), false;
    }
    var nombre = $('facNombre');
    if (!nombre.value.trim()) return setError('Escribe tu nombre completo o razón social.', nombre), false;
    if (!RFC_RE.test(rfc.value)) return setError('Revisa tu RFC: son 13 caracteres (persona física) o 12 (empresa).', rfc), false;
    if (!/^\d{5}$/.test(cp.value)) return setError('El código postal debe tener 5 dígitos.', cp), false;
    if (!reg.value) return setError('Elige tu régimen fiscal.', reg), false;
    if (!pago.querySelector('input:checked')) {
      setError('Elige cómo pagaste: efectivo, tarjeta de débito, tarjeta de crédito o transferencia.');
      pago.classList.add('is-bad'); pop(pago);
      pago.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'center' });
      return false;
    }
    var correo = $('facCorreo');
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(correo.value.trim())) return setError('Escribe un correo válido: ahí te enviaremos tu factura.', correo), false;
    return true;
  }

  form.addEventListener('submit', function (e) {
    e.preventDefault();
    setError('');
    if (!validar()) return;
    var label = btn.querySelector('span'), labelTxt = label.textContent;
    var fd = new FormData(form);
    btn.disabled = true; btn.classList.add('is-busy'); label.textContent = 'Enviando…';
    btn.style.setProperty('--p', '0%');
    var xhr = new XMLHttpRequest();
    xhr.open('POST', form.getAttribute('action'));
    xhr.setRequestHeader('Accept', 'application/json');
    xhr.upload.onprogress = function (ev) {
      if (!ev.lengthComputable) return;
      var p = Math.round(ev.loaded / ev.total * 100);
      btn.style.setProperty('--p', p + '%');
      label.textContent = p < 100 ? 'Enviando… ' + p + '%' : 'Enviando…';
    };
    function fin() { btn.disabled = false; btn.classList.remove('is-busy'); label.textContent = labelTxt; btn.style.removeProperty('--p'); }
    xhr.onload = function () {
      var j = {};
      try { j = JSON.parse(xhr.responseText || '{}'); } catch (x) {}
      fin();
      if (xhr.status >= 200 && xhr.status < 300) {
        $('facDoneFolio').textContent = j.folio ? '#' + j.folio : '';
        $('facDoneMail').textContent = $('facCorreo').value.trim();
        $('facBox').hidden = true;
        var done = $('facDone'); done.hidden = false; pop(done);
        var box = $('facturar');
        if (box && box.getBoundingClientRect().top < 0) box.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'start' });
        return;
      }
      // Si el número de ticket no existe (o está cancelado / ya pedido), se marca ese campo.
      setError(j.error || 'No se pudo enviar tu solicitud. Intenta de nuevo.', j.field === 'ticket_folio' ? folio : null);
      if (j.field === 'ticket_folio') folioMsg(j.error);
    };
    xhr.onerror = function () { fin(); setError('Sin conexión. Revisa tu internet e intenta de nuevo.'); };
    xhr.send(fd);
  });

  // "Facturar otro ticket": mismos datos fiscales, solo cambia el ticket.
  $('facOtra').addEventListener('click', function () {
    fileIn.value = ''; showFile(); folio.value = '';
    $('facDone').hidden = true;
    var box = $('facBox'); box.hidden = false; pop(box);
    drop.focus && drop.focus();
  });
})();