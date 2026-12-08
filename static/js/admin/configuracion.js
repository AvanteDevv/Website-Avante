/* =========================================================
   ADMIN — Configuración: elementos por página (Pedidos, Citas,
   Base de datos). Se guarda en localStorage — cada admin puede
   tener su propia preferencia en su propio navegador.
   ========================================================= */
(function(){
  var KEY = 'avanteAdminPageSize';
  var form = document.getElementById('paginacionForm');
  if (!form) return;

  var wrap = document.getElementById('pageSizeSelect');
  var btn = document.getElementById('pageSizeBtn');
  var menu = document.getElementById('pageSizeMenu');
  var label = document.getElementById('pageSizeLabel');
  var hiddenInput = document.getElementById('pageSizeInput');
  var statusEl = document.getElementById('paginacionStatus');
  var submitBtn = document.getElementById('paginacionSubmit');

  var current = localStorage.getItem(KEY) || '8';
  hiddenInput.value = current;
  label.textContent = current;
  menu.querySelectorAll('.admin-role-option').forEach(function(opt){
    opt.classList.toggle('active', opt.dataset.value === current);
  });

  function closeMenu(){
    wrap.classList.remove('is-open');
    btn.setAttribute('aria-expanded', 'false');
  }
  function openMenu(){
    wrap.classList.add('is-open');
    btn.setAttribute('aria-expanded', 'true');
  }

  btn.addEventListener('click', function(e){
    e.stopPropagation();
    wrap.classList.contains('is-open') ? closeMenu() : openMenu();
  });

  menu.querySelectorAll('.admin-role-option').forEach(function(opt){
    opt.addEventListener('click', function(){
      menu.querySelectorAll('.admin-role-option').forEach(function(o){ o.classList.remove('active'); });
      opt.classList.add('active');
      hiddenInput.value = opt.dataset.value;
      label.textContent = opt.dataset.value;
      closeMenu();
    });
  });

  document.addEventListener('click', function(e){
    if (!wrap.contains(e.target)) closeMenu();
  });

  function showStatus(text, kind){
    statusEl.textContent = text;
    statusEl.className = 'settings-status show ' + kind;
    setTimeout(function(){ statusEl.classList.remove('show'); }, 2500);
  }

  form.addEventListener('submit', function(e){
    e.preventDefault();
    submitBtn.disabled = true;
    try {
      localStorage.setItem(KEY, hiddenInput.value);
      showStatus('Paginación actualizada.', 'ok');
    } catch (err) {
      showStatus('No se pudo guardar. Intenta de nuevo.', 'error');
    }
    submitBtn.disabled = false;
  });
})();

/* =========================================================
   ADMIN — Configuración: logo del panel.
     GET    /api/admin/configuracion/logo  {personalizado}
     POST   /api/admin/configuracion/logo  (multipart "logo")
     DELETE /api/admin/configuracion/logo  (vuelve al original)
   La vista previa cambia al elegir el archivo; se guarda con
   "Guardar logo". El sidebar de esta página se actualiza al
   instante; en las demás, al recargar.
   ========================================================= */
(function(){
  var panel = document.getElementById('logoPanel');
  if (!panel) return;
  var MAX = 2 * 1024 * 1024;
  var TIPOS = ['image/png', 'image/jpeg', 'image/webp'];
  var input = document.getElementById('logoFile');
  var drop = document.getElementById('logoDrop');
  var title = document.getElementById('logoDropTitle');
  var sub = document.getElementById('logoDropSub');
  var saveBtn = document.getElementById('logoSave');
  var cancelBtn = document.getElementById('logoCancel');
  var resetBtn = document.getElementById('logoReset');
  var tag = document.getElementById('logoTag');
  var statusEl = document.getElementById('logoStatus');
  var file = null, objURL = '', personalizado = false;
  var DEF_TITLE = title.textContent, DEF_SUB = sub.textContent;

  function imgs(all) {
    return Array.prototype.slice.call(document.querySelectorAll(all
      ? '.logo-prev-img, .cuenta-brand-logo'
      : '.logo-prev-img'));
  }
  function setSrc(src, all) {
    imgs(all).forEach(function (im) {
      im.src = src;
      im.classList.remove('is-swap'); void im.offsetWidth; im.classList.add('is-swap');
    });
  }
  var stT;
  function status(text, kind) {
    statusEl.textContent = text;
    statusEl.className = 'settings-status show ' + kind;
    clearTimeout(stT); stT = setTimeout(function () { statusEl.classList.remove('show'); }, 3200);
  }
  function kb(n) { return n >= 1048576 ? (n / 1048576).toFixed(1) + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'; }
  function syncButtons() {
    saveBtn.disabled = !file;
    cancelBtn.hidden = !file;
    resetBtn.hidden = !!file || !personalizado;
    tag.hidden = !personalizado;
    drop.classList.toggle('has-file', !!file);
    title.textContent = file ? file.name : DEF_TITLE;
    sub.textContent = file ? kb(file.size) + ' · haz clic para cambiarlo' : DEF_SUB;
  }
  function freshURL() { return '/marca/logo-panel?v=' + Date.now(); }

  function pick(f) {
    if (!f) return;
    if (TIPOS.indexOf(f.type) === -1) { status('El logo debe ser PNG, JPG o WEBP.', 'error'); return; }
    if (f.size > MAX) { status('La imagen pesa más de 2 MB.', 'error'); return; }
    file = f;
    if (objURL) URL.revokeObjectURL(objURL);
    objURL = URL.createObjectURL(f);
    setSrc(objURL, false);
    syncButtons();
  }
  function clearPick(restorePreview) {
    file = null; input.value = '';
    if (objURL) { URL.revokeObjectURL(objURL); objURL = ''; }
    if (restorePreview) setSrc(freshURL(), false);
    syncButtons();
  }

  input.addEventListener('change', function () { pick(input.files && input.files[0]); });
  drop.addEventListener('keydown', function (e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); input.click(); } });
  ['dragenter', 'dragover'].forEach(function (ev) {
    drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.add('is-over'); });
  });
  ['dragleave', 'drop'].forEach(function (ev) {
    drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.remove('is-over'); });
  });
  drop.addEventListener('drop', function (e) { pick(e.dataTransfer && e.dataTransfer.files[0]); });
  cancelBtn.addEventListener('click', function () { clearPick(true); });

  function req(method, body) {
    return fetch('/api/admin/configuracion/logo', { method: method, credentials: 'same-origin', body: body, headers: { Accept: 'application/json' } })
      .then(function (r) {
        return r.json().catch(function () { return {}; }).then(function (j) {
          if (!r.ok) throw new Error(j.error || 'No se pudo completar.');
          return j;
        });
      });
  }

  saveBtn.addEventListener('click', function () {
    if (!file) return;
    var fd = new FormData();
    fd.append('logo', file);
    saveBtn.disabled = true;
    saveBtn.textContent = 'Guardando…';
    req('POST', fd).then(function () {
      personalizado = true;
      clearPick(false);
      setSrc(freshURL(), true);
      status('Logo actualizado para todo el equipo.', 'ok');
    }).catch(function (e) {
      status(e.message, 'error');
    }).finally(function () {
      saveBtn.textContent = 'Guardar logo';
      syncButtons();
    });
  });

  resetBtn.addEventListener('click', function () {
    resetBtn.disabled = true;
    req('DELETE').then(function () {
      personalizado = false;
      setSrc(freshURL(), true);
      status('Se restauró el logo original.', 'ok');
    }).catch(function (e) {
      status(e.message, 'error');
    }).finally(function () {
      resetBtn.disabled = false;
      syncButtons();
    });
  });

  req('GET').then(function (d) { personalizado = !!d.personalizado; syncButtons(); }).catch(function () {});
})();