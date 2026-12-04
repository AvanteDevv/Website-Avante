/* =========================================================
   BOLSA DE TRABAJO — detalle de la vacante (/bolsa-de-trabajo/:id)
   - "Publicada hace …".
   - Formulario: valida, sube el CV
     (PDF / Word, máx. 5 MB) con barra de progreso y muestra la
     confirmación. POST /api/bolsa-de-trabajo/:id/postular
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }

  // "Publicada hoy / ayer / hace 3 días / el 4 de nov"
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  var when = $('bvWhen');
  if (when) {
    var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(when.getAttribute('data-fecha') || '');
    if (m) {
      var d = new Date(+m[1], +m[2] - 1, +m[3]), t = new Date(); t.setHours(0, 0, 0, 0);
      var days = Math.round((t - d) / 864e5);
      when.textContent = days <= 0 ? 'Publicada hoy' : days === 1 ? 'Publicada ayer' : days < 30 ? 'Publicada hace ' + days + ' días' : 'Publicada el ' + d.getDate() + ' de ' + MESES[d.getMonth()];
    }
  }

  var form = $('bvForm');
  if (!form) return;
  var err = $('bvError'), btn = $('bvSubmit'), btnWa = $('bvSubmitWa'), fileIn = $('bvCV'), drop = $('bvDrop');
  var dropText = $('bvDropText'), dropClear = $('bvDropClear'), tel = $('bvTel');
  var MAX = 5 * 1024 * 1024, OK_EXT = /\.(pdf|docx?)$/i;

  function setError(msg, field) {
    err.textContent = msg || '';
    form.querySelectorAll('.is-bad').forEach(function (x) { x.classList.remove('is-bad'); });
    if (field) { field.classList.add('is-bad'); if (field.focus && field.tagName !== 'LABEL') field.focus(); }
    if (msg) pop(err);
  }
  form.addEventListener('input', function (e) { if (e.target.closest('.is-bad')) e.target.closest('.is-bad').classList.remove('is-bad'); else e.target.classList.remove('is-bad'); });

  // Teléfono: solo números
  tel.addEventListener('input', function () { var v = tel.value.replace(/\D/g, '').slice(0, 10); if (v !== tel.value) tel.value = v; });

  // Archivo del CV
  function kb(n) { return n >= 1048576 ? (n / 1048576).toFixed(1).replace('.0', '') + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'; }
  function esc(s) { return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;'); }
  function showFile() {
    var f = fileIn.files && fileIn.files[0];
    drop.classList.toggle('has-file', !!f);
    dropClear.hidden = !f;
    dropText.innerHTML = f
      ? '<b>' + esc(f.name) + '</b><small>' + kb(f.size) + ' · toca para cambiarlo</small>'
      : '<b>Sube tu CV</b><small>PDF o Word · máximo 5 MB</small>';
    if (f) { drop.classList.remove('is-bad'); if (/CV/.test(err.textContent)) setError(''); pop(drop); }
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

  function validar() {
    var nombre = $('bvNombre'), correo = $('bvCorreo');
    if (!nombre.value.trim()) return setError('Escribe tu nombre completo.', nombre), false;
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(correo.value.trim())) return setError('Escribe un correo válido.', correo), false;
    if (tel.value.length !== 10) return setError('El teléfono debe tener 10 dígitos.', tel), false;
    var f = fileIn.files && fileIn.files[0];
    if (!f) return setError('Adjunta tu CV (PDF o Word).', drop), false;
    if (!OK_EXT.test(f.name)) return setError('El CV debe ser PDF o Word (.pdf, .doc, .docx).', drop), false;
    if (f.size > MAX) return setError('Tu CV pesa más de 5 MB. Sube uno más ligero.', drop), false;
    return true;
  }

  // Dos botones: "Enviar por correo" y "Enviar por WhatsApp". Los dos
  // piden lo mismo (datos + CV). Por WhatsApp, el servidor guarda el CV y
  // regresa el enlace del chat con los datos y el enlace al CV ya escritos.
  var canal = 'correo';
  [btn, btnWa].forEach(function (b) { b.addEventListener('click', function () { canal = b.getAttribute('data-canal'); }); });

  form.addEventListener('submit', function (e) {
    e.preventDefault();
    if (e.submitter && e.submitter.getAttribute('data-canal')) canal = e.submitter.getAttribute('data-canal');
    setError('');
    if (!validar()) return;
    var active = canal === 'whatsapp' ? btnWa : btn, label = active.querySelector('span'), labelTxt = label.textContent;
    // En computadora la pestaña de WhatsApp se abre ya (en el clic) para que
    // el navegador no la bloquee; en celular se abre la app al terminar.
    var waWin = null;
    if (canal === 'whatsapp' && !/Android|iPhone|iPad|iPod/i.test(navigator.userAgent)) {
      try { waWin = window.open('', '_blank'); if (waWin) waWin.document.write('<p style="font-family:sans-serif;padding:24px">Abriendo WhatsApp…</p>'); } catch (x) { waWin = null; }
    }
    var fd = new FormData(form);
    fd.set('telefono', $('bvLada').value + tel.value);
    fd.set('canal', canal);
    btn.disabled = btnWa.disabled = true; active.classList.add('is-busy'); label.textContent = 'Enviando…';
    active.style.setProperty('--p', '0%');

    var xhr = new XMLHttpRequest();
    xhr.open('POST', form.getAttribute('action'));
    xhr.setRequestHeader('Accept', 'application/json');
    xhr.upload.onprogress = function (ev) {
      if (!ev.lengthComputable) return;
      var p = Math.round(ev.loaded / ev.total * 100);
      active.style.setProperty('--p', p + '%');
      label.textContent = p < 100 ? 'Enviando… ' + p + '%' : 'Enviando…';
    };
    function fin() {
      btn.disabled = btnWa.disabled = false; active.classList.remove('is-busy'); label.textContent = labelTxt; active.style.removeProperty('--p');
      if (waWin) { try { waWin.close(); } catch (x) {} waWin = null; }
    }
    xhr.onload = function () {
      var j = {};
      try { j = JSON.parse(xhr.responseText || '{}'); } catch (x) {}
      if (xhr.status >= 200 && xhr.status < 300) {
        if (j.wa_url) {
          $('bvDoneTxt').innerHTML = 'Guardamos tu CV. Ahora <b>envía el mensaje</b> que se abrió en WhatsApp para terminar tu postulación.';
          var link = $('bvDoneWa'); link.href = j.wa_url; link.hidden = false;
          if (waWin) { try { waWin.location.href = j.wa_url; } catch (x) {} }
          else setTimeout(function () { window.location.href = j.wa_url; }, 350);
        } else {
          $('bvDoneMail').textContent = $('bvCorreo').value.trim();
        }
        $('bvApplyBox').hidden = true;
        var done = $('bvDone'); done.hidden = false; pop(done);
        var box = $('postular');
        if (box && box.scrollIntoView) box.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'start' });
        return;
      }
      fin();
      setError(j.error || 'No se pudo enviar tu postulación. Intenta de nuevo.');
    };
    xhr.onerror = function () { fin(); setError('Sin conexión. Revisa tu internet e intenta de nuevo.'); };
    xhr.send(fd);
  });
})();