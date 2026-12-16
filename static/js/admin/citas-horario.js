/* =========================================================
   Citas · solo ADMIN: horario de citas, días cerrados y código por SMS
   (el engrane junto a "Crear cita"). Se separó de admin/citas.js para
   usarlo en la página de citas de Recepción cuando entra el admin.
   ========================================================= */
(function(){
  var openBtn = document.getElementById('horarioBtn');
  var overlay = document.getElementById('horarioModalOverlay');
  var closeBtn = document.getElementById('horarioModalClose');
  var form = document.getElementById('horariosForm');
  if (!openBtn || !overlay || !form) return;

  function openModal(){
    overlay.classList.add('open');
    document.body.style.overflow = 'hidden';
    loadSavedHours();
  }

  // El horario guardado se lee de /api/horarios (lo mismo que usa
  // Agendar) cada vez que se abre el modal: así siempre muestra lo que
  // está guardado de verdad, aunque la página no lo traiga en el HTML.
  function loadSavedHours(){
    fetch('/api/horarios', { headers: { Accept: 'application/json' } })
      .then(function(res){ return res.ok ? res.json() : null; })
      .then(function(data){
        if (!data) return;
        if (data.open && pickerSetters.agendaOpen) pickerSetters.agendaOpen(String(data.open).slice(0, 5));
        if (data.close && pickerSetters.agendaClose) pickerSetters.agendaClose(String(data.close).slice(0, 5));
        if (Array.isArray(data.days)) setDays(data.days);
      })
      .catch(function(){ /* se queda con lo que tenga el formulario */ });
  }
  function closeModal(){
    overlay.classList.remove('open');
    document.body.style.overflow = '';
  }
  openBtn.addEventListener('click', openModal);
  closeBtn && closeBtn.addEventListener('click', closeModal);
  overlay.addEventListener('click', function(e){ if (e.target === overlay) closeModal(); });

  /* ---------- días que se abre (0 = domingo … 6 = sábado) ---------- */
  var daysWrap = document.getElementById('agendaDays');
  function setDays(days){
    if (!daysWrap) return;
    var on = days.map(Number);
    daysWrap.querySelectorAll('.agenda-day').forEach(function(b){
      b.setAttribute('aria-pressed', on.indexOf(Number(b.dataset.day)) !== -1 ? 'true' : 'false');
    });
  }
  function getDays(){
    if (!daysWrap) return null;
    return Array.prototype.slice.call(daysWrap.querySelectorAll('.agenda-day[aria-pressed="true"]'))
      .map(function(b){ return Number(b.dataset.day); });
  }
  if (daysWrap) {
    daysWrap.addEventListener('click', function(e){
      var b = e.target.closest('.agenda-day');
      if (!b) return;
      b.setAttribute('aria-pressed', b.getAttribute('aria-pressed') === 'true' ? 'false' : 'true');
    });
  }

  /* ---------- días cerrados (día inhábil, inventario, un evento…) ---------- */
  var cdList = document.getElementById('cdList');
  var cdDate = document.getElementById('cdDate');
  var cdReason = document.getElementById('cdReason');
  var cdAdd = document.getElementById('cdAdd');
  var cdMsg = document.getElementById('cdMsg');
  var CD_DIAS = ['domingo', 'lunes', 'martes', 'miércoles', 'jueves', 'viernes', 'sábado'];
  var CD_MESES = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  function cdLabel(isoStr){
    var p = isoStr.split('-').map(Number);
    var d = new Date(p[0], p[1] - 1, p[2]);
    var txt = CD_DIAS[d.getDay()] + ' ' + d.getDate() + ' de ' + CD_MESES[d.getMonth()];
    if (d.getFullYear() !== new Date().getFullYear()) txt += ' de ' + d.getFullYear();
    return txt.charAt(0).toUpperCase() + txt.slice(1);
  }
  function cdShowMsg(text, kind){
    if (!cdMsg) return;
    cdMsg.textContent = text;
    cdMsg.className = 'closed-days-msg ' + (kind || '');
    cdMsg.hidden = !text;
  }
  function cdRender(items){
    if (!cdList) return;
    if (!items.length) {
      cdList.innerHTML = '<li class="closed-days-empty">No hay días cerrados próximos.</li>';
      return;
    }
    cdList.innerHTML = items.map(function(it){
      return '<li class="closed-day-item">' +
        '<span class="closed-day-ico" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18M10 14l4 4M14 14l-4 4"/></svg></span>' +
        '<span class="closed-day-text"><b>' + citaEscHtml(cdLabel(it.date)) + '</b>' +
        '<small>' + (it.reason ? citaEscHtml(it.reason) : 'Sin motivo') + '</small></span>' +
        '<button type="button" class="closed-day-del" data-del="' + it.date + '" title="Volver a abrir este día" aria-label="Volver a abrir ' + citaEscHtml(cdLabel(it.date)) + '">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18M6 6l12 12"/></svg></button>' +
        '</li>';
    }).join('');
  }
  function cdLoad(){
    return fetch('/admin/configuracion/dias-cerrados', { headers: { Accept: 'application/json' } })
      .then(function(res){ return res.ok ? res.json() : null; })
      .then(function(data){
        if (!data) return;
        var items = data.items || [];
        cdRender(items);
        citaSetClosedDays(items);
      })
      .catch(function(){ /* se queda como estaba */ });
  }
  if (cdAdd) {
    cdAdd.addEventListener('click', function(){
      var date = cdDate ? cdDate.value : '';
      if (!date) { cdShowMsg('Elige el día que va a estar cerrado.', 'error'); return; }
      var t = new Date();
      var todayStr = t.getFullYear() + '-' + String(t.getMonth() + 1).padStart(2, '0') + '-' + String(t.getDate()).padStart(2, '0');
      if (date < todayStr) { cdShowMsg('Esa fecha ya pasó.', 'error'); return; }
      cdAdd.disabled = true;
      fetch('/admin/configuracion/dias-cerrados', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ date: date, reason: cdReason ? cdReason.value.trim() : '' })
      })
        .then(function(res){
          return res.json().catch(function(){ return {}; }).then(function(d){
            if (!res.ok) throw new Error(d.error || 'No se pudo cerrar el día.');
            var n = Number(d.citas || 0);
            if (n > 0) cdShowMsg('Listo. Ojo: ese día ya hay ' + (n === 1 ? '1 cita agendada' : n + ' citas agendadas') + '; avísales o reagéndalas.', 'warn');
            else cdShowMsg('Listo: ' + cdLabel(date) + ' queda cerrado.', 'ok');
            if (cdReason) cdReason.value = '';
            if (cdDate) { cdDate.value = ''; var pk = document.getElementById('cdDatePicker'); if (pk && pk._label) pk._label(); }
            return cdLoad();
          });
        })
        .catch(function(err){ cdShowMsg(err.message || 'No se pudo cerrar el día.', 'error'); })
        .finally(function(){ cdAdd.disabled = false; });
    });
  }
  if (cdReason && cdAdd) {
    cdReason.addEventListener('keydown', function(e){ if (e.key === 'Enter') { e.preventDefault(); cdAdd.click(); } });
  }
  if (cdList) {
    cdList.addEventListener('click', function(e){
      var b = e.target.closest('[data-del]');
      if (!b) return;
      var date = b.dataset.del;
      if (!confirm('¿Volver a abrir el ' + cdLabel(date).toLowerCase() + '? Los clientes podrán agendar ese día.')) return;
      b.disabled = true;
      fetch('/admin/configuracion/dias-cerrados/' + encodeURIComponent(date), { method: 'DELETE' })
        .then(function(res){
          if (!res.ok) throw new Error('No se pudo abrir el día.');
          cdShowMsg(cdLabel(date) + ' vuelve a estar abierto.', 'ok');
          return cdLoad();
        })
        .catch(function(err){ b.disabled = false; cdShowMsg(err.message, 'error'); });
    });
  }
  /* ---------- Código por SMS: prender / apagar ----------
     GET/POST /admin/configuracion/sms. Se guarda al momento (aparte de
     "Guardar horario"). Apagado: agendar, Mis citas y crear cuenta ya
     no piden código, y la app Android del celular sigue conectada pero
     no recibe nada que mandar. */
  var smsToggle = document.getElementById('smsToggle');
  var smsState = document.getElementById('smsToggleState');
  var smsHint = document.getElementById('smsToggleHint');
  var smsMsg = document.getElementById('smsToggleMsg');
  function smsPaint(on){
    if (!smsToggle) return;
    smsToggle.checked = !!on;
    smsToggle.setAttribute('aria-checked', on ? 'true' : 'false');
    smsState.textContent = on ? 'Encendido' : 'Apagado';
    smsHint.textContent = on
      ? 'Al agendar o crear cuenta se pide el código de 4 dígitos que manda el celular por SMS.'
      : 'No se pide código: los clientes agendan y crean cuenta sin verificar el celular.';
  }
  function smsShowMsg(text, kind){
    if (!smsMsg) return;
    smsMsg.hidden = !text;
    smsMsg.textContent = text || '';
    smsMsg.className = 'closed-days-msg' + (kind ? ' ' + kind : '');
  }
  function smsLoad(){
    if (!smsToggle) return;
    fetch('/admin/configuracion/sms', { headers: { Accept: 'application/json' } })
      .then(function(res){ return res.ok ? res.json() : null; })
      .then(function(d){ if (d) smsPaint(d.enabled); })
      .catch(function(){});
  }
  if (smsToggle) {
    smsToggle.addEventListener('change', function(){
      var on = smsToggle.checked;
      if (!on && !confirm('¿Apagar el código por SMS? Los clientes podrán agendar y crear cuenta sin verificar su celular.')) { smsPaint(true); return; }
      smsToggle.disabled = true;
      smsShowMsg('', '');
      fetch('/admin/configuracion/sms', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: on })
      })
        .then(function(res){
          return res.json().catch(function(){ return {}; }).then(function(d){
            if (!res.ok) throw new Error(d.error || 'No se pudo guardar.');
            smsPaint(d.enabled);
            smsShowMsg(d.message || 'Guardado.', 'ok');
          });
        })
        .catch(function(err){ smsPaint(!on); smsShowMsg(err.message || 'No se pudo guardar.', 'error'); })
        .finally(function(){ smsToggle.disabled = false; });
    });
  }

  openBtn.addEventListener('click', function(){ cdShowMsg('', ''); cdLoad(); smsShowMsg('', ''); smsLoad(); });

  var statusEl = document.getElementById('horariosStatus');
  var submitBtn = document.getElementById('horariosSubmit');

  function formatTime12(t){
    var parts = t.split(':').map(Number);
    var h = parts[0], m = parts[1];
    var period = h >= 12 ? 'p.m.' : 'a.m.';
    var hh = h % 12; if (hh === 0) hh = 12;
    return hh + ':' + String(m).padStart(2, '0') + ' ' + period;
  }

  function buildOptions(){
    var opts = [];
    for (var mins = 0; mins < 24 * 60; mins += 30){
      var h = String(Math.floor(mins / 60)).padStart(2, '0');
      var mm = String(mins % 60).padStart(2, '0');
      opts.push(h + ':' + mm);
    }
    return opts;
  }
  var TIME_OPTIONS = buildOptions();

  var pickerSetters = {}; // id del input oculto -> setValue(t)

  function initPicker(pickerId, hiddenInputId){
    var picker = document.getElementById(pickerId);
    var hiddenInput = document.getElementById(hiddenInputId);
    if (!picker || !hiddenInput) return;

    var trigger = picker.querySelector('.time-picker-trigger');
    var valueEl = picker.querySelector('.time-picker-value');
    var menu = picker.querySelector('.time-picker-menu');

    menu.innerHTML = TIME_OPTIONS.map(function(t){
      return '<button type="button" class="time-picker-option' + (t === hiddenInput.value ? ' active' : '') + '" data-time="' + t + '">' + formatTime12(t) + '</button>';
    }).join('');

    function setValue(t){
      hiddenInput.value = t;
      valueEl.textContent = formatTime12(t);
      menu.querySelectorAll('.time-picker-option').forEach(function(opt){
        opt.classList.toggle('active', opt.dataset.time === t);
      });
      hiddenInput.dispatchEvent(new Event('change'));
    }
    if (hiddenInput.value) setValue(hiddenInput.value);
    pickerSetters[hiddenInputId] = setValue;

    function open(){
      closeAllPickers();
      picker.classList.add('is-open');
      var active = menu.querySelector('.time-picker-option.active');
      if (active) active.scrollIntoView({ block: 'center' });
    }
    function close(){ picker.classList.remove('is-open'); }

    trigger.addEventListener('click', function(e){
      e.stopPropagation();
      picker.classList.contains('is-open') ? close() : open();
    });

    menu.addEventListener('click', function(e){
      var btn = e.target.closest('.time-picker-option');
      if (!btn) return;
      setValue(btn.dataset.time);
      close();
    });
  }

  function closeAllPickers(){
    document.querySelectorAll('.time-picker.is-open').forEach(function(p){ p.classList.remove('is-open'); });
  }
  document.addEventListener('click', closeAllPickers);

  initPicker('agendaOpenPicker', 'agendaOpen');
  initPicker('agendaClosePicker', 'agendaClose');

  function showStatus(text, kind){
    statusEl.textContent = text;
    statusEl.className = 'settings-status show ' + kind;
    setTimeout(function(){ statusEl.classList.remove('show'); }, 3000);
  }

  form.addEventListener('submit', function(e){
    e.preventDefault();
    var openVal = document.getElementById('agendaOpen').value;
    var closeVal = document.getElementById('agendaClose').value;

    if (closeVal <= openVal){
      showStatus('La hora de cierre debe ser después de la de apertura.', 'error');
      return;
    }
    var days = getDays();
    if (days && !days.length){
      showStatus('Elige al menos un día en que se den citas.', 'error');
      return;
    }

    submitBtn.disabled = true;
    var payload = { open: openVal, close: closeVal };
    if (days) payload.days = days;
    fetch('/admin/configuracion/horarios', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    })
      .then(function(res){
        return res.json().catch(function(){ return {}; }).then(function(d){
          if (!res.ok) throw new Error(d.error || 'No se pudo guardar. Intenta de nuevo.');
          showStatus('Horario guardado.', 'ok');
        });
      })
      .catch(function(err){
        showStatus(err.message || 'No se pudo guardar. Intenta de nuevo.', 'error');
      })
      .finally(function(){
        submitBtn.disabled = false;
      });
  });
})();