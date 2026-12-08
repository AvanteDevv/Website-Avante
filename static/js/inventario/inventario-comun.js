/* =========================================================
   INVENTARIO — utilidades compartidas por las páginas del panel
   (Artículos, Departamentos, Ajustes, Movimientos).
   window.Inv = { $, esc, norm, mxn, num, round2, api, toast,
                  openModal, closeModal, fecha, fechaHora, hoyISO,
                  periodo, datePicker, debounce }
   ========================================================= */
window.Inv = (function () {
  var mxn = new Intl.NumberFormat('es-MX', { style: 'currency', currency: 'MXN', minimumFractionDigits: 2 });
  var numFmt = new Intl.NumberFormat('es-MX');
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  var MESES_LARGOS = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];

  function $(id) { return document.getElementById(id); }
  function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
  function norm(s) { return String(s || '').toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, ''); }
  function round2(n) { return Math.round((Number(n) || 0) * 100) / 100; }
  function num(n) { return numFmt.format(Number(n) || 0); }
  function pad(n) { return (n < 10 ? '0' : '') + n; }
  function iso(d) { return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()); }
  function hoyISO() { return iso(new Date()); }

  // "2026-10-06T13:05:00" → "6 oct 2026"
  function fecha(s) {
    var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s || '');
    return m ? Number(m[3]) + ' ' + MESES[Number(m[2]) - 1] + ' ' + m[1] : '—';
  }
  // → "6 oct 2026 · 1:05 p. m."
  function fechaHora(s) {
    var m = /^(\d{4})-(\d{2})-(\d{2})[T ](\d{2}):(\d{2})/.exec(s || '');
    if (!m) return fecha(s);
    var h = Number(m[4]), ap = h >= 12 ? 'p. m.' : 'a. m.';
    h = h % 12 || 12;
    return fecha(s) + ' · ' + h + ':' + m[5] + ' ' + ap;
  }

  function api(url, opts) {
    opts = opts || {};
    var init = { method: opts.method || 'GET', credentials: 'same-origin', headers: { Accept: 'application/json' } };
    if (opts.body) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(opts.body); }
    if (opts.confirmarLimite) init.headers['X-Confirmar-Limite'] = '1';
    return fetch(url, init).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        // Límite de piezas: el servidor pide confirmar una cantidad fuera de lo normal.
        if (r.status === 409 && d.limite_piezas && !opts.confirmarLimite) {
          return confirmLimite(d).then(function (ok) {
            if (!ok) {
              var err = new Error('No se guardó. Revisa la cantidad de piezas.');
              err.cancelado = true;
              throw err;
            }
            var o2 = {}; for (var k in opts) o2[k] = opts[k];
            o2.confirmarLimite = true;
            return api(url, o2);
          });
        }
        if (!r.ok) throw new Error(d.error || 'Algo salió mal. Intenta de nuevo.');
        return d;
      });
    });
  }

  /* ---------- Aviso: "¿Seguro que deseas agregar 7,000 piezas?" ---------- */
  var limOv = null, limResolve = null;
  function confirmLimite(d) {
    if (!limOv) {
      limOv = document.createElement('div');
      limOv.className = 'admin-modal-overlay inv-lim-overlay';
      limOv.innerHTML =
        '<div class="admin-modal-card admin-modal-card--sm inv-lim-card" role="alertdialog" aria-modal="true" aria-labelledby="invLimTitle" aria-describedby="invLimText">' +
          '<div class="admin-modal-body inv-lim-body">' +
            '<span class="inv-lim-ico" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><path d="M12 9v4M12 17h.01"/></svg></span>' +
            '<h3 id="invLimTitle"></h3>' +
            '<p class="inv-lim-text" id="invLimText"></p>' +
            '<div class="inv-lim-meta" id="invLimMeta"></div>' +
            '<div class="admin-confirm-actions inv-lim-actions">' +
              '<button type="button" class="btn small" data-lim="no">Revisar cantidad</button>' +
              '<button type="button" class="btn small solid inv-lim-yes" data-lim="si"></button>' +
            '</div>' +
          '</div>' +
        '</div>';
      document.body.appendChild(limOv);
      limOv.addEventListener('click', function (e) {
        var b = e.target.closest('[data-lim]');
        if (b) { limDone(b.getAttribute('data-lim') === 'si'); return; }
        if (e.target === limOv) limDone(false);
      });
      document.addEventListener('keydown', function (e) {
        if (e.key === 'Escape' && limOv.classList.contains('open')) { e.stopImmediatePropagation(); limDone(false); }
      }, true);
    }
    var n = num(d.piezas), lim = num(d.limite);
    limOv.querySelector('#invLimTitle').textContent = '¿Seguro que deseas agregar ' + n + ' piezas?';
    limOv.querySelector('#invLimText').innerHTML = (d.articulo ? 'De <b>' + esc(d.articulo) + '</b> se ' : 'Se ') +
      'agregarían <b>' + n + '</b> piezas en un solo movimiento. Es más de lo normal: el límite que puso el administrador es de <b>' + lim + '</b>.';
    limOv.querySelector('#invLimMeta').textContent = d.otros > 0
      ? 'En este conteo hay ' + (d.otros === 1 ? 'otro artículo' : d.otros + ' artículos más') + ' que también pasan del límite.'
      : 'Si fue un error de captura (un cero de más, el escáner repitió), regresa y corrígelo.';
    limOv.querySelector('.inv-lim-yes').textContent = 'Sí, agregar ' + n;
    openModal(limOv);
    var card = limOv.querySelector('.inv-lim-card');
    card.classList.remove('is-shake'); void card.offsetWidth; card.classList.add('is-shake');
    setTimeout(function () { var no = limOv.querySelector('[data-lim="no"]'); if (no) no.focus(); }, 60);
    return new Promise(function (res) { limResolve = res; });
  }
  function limDone(ok) {
    if (!limOv) return;
    closeModal(limOv);
    var r = limResolve; limResolve = null;
    if (r) r(ok);
  }

  var toastEl = null;
  function toast(msg, kind) {
    if (!toastEl) { toastEl = document.createElement('div'); toastEl.className = 'inv-toast'; toastEl.setAttribute('role', 'status'); document.body.appendChild(toastEl); }
    toastEl.textContent = msg;
    toastEl.classList.toggle('is-error', kind === 'error');
    toastEl.classList.remove('is-on'); void toastEl.offsetWidth; toastEl.classList.add('is-on');
    clearTimeout(toastEl._t);
    toastEl._t = setTimeout(function () { toastEl.classList.remove('is-on'); }, kind === 'error' ? 4200 : 2800);
  }

  function openModal(ov) {
    ov.classList.add('open');
    document.body.style.overflow = 'hidden';
    var body = ov.querySelector('.admin-modal-body');
    if (body) body.scrollTop = 0;
  }
  function closeModal(ov) {
    ov.classList.remove('open');
    if (!document.querySelector('.admin-modal-overlay.open')) document.body.style.overflow = '';
  }
  // Filtros blancos (.inv-chips): "pop" al elegir uno.
  var reduceMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  document.addEventListener('click', function (e) {
    var chip = e.target.closest && e.target.closest('.inv-chips > button');
    if (!chip || reduceMotion || chip.disabled) return;
    chip.classList.remove('is-pop'); void chip.offsetWidth; chip.classList.add('is-pop');
  });
  document.addEventListener('animationend', function (e) {
    if (e.animationName === 'invChipPop' && e.target.classList) e.target.classList.remove('is-pop');
  });

  // Clic afuera / X / Esc cierran cualquier modal del panel.
  document.addEventListener('click', function (e) {
    var close = e.target.closest('[data-close-modal]');
    if (close) { closeModal(close.closest('.admin-modal-overlay')); return; }
    if (e.target.classList && e.target.classList.contains('admin-modal-overlay') && e.target.classList.contains('open')) closeModal(e.target);
  });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    var open = document.querySelectorAll('.admin-modal-overlay.open');
    if (open.length) closeModal(open[open.length - 1]);
  });

  function debounce(fn, ms) {
    var t;
    return function () { var a = arguments, self = this; clearTimeout(t); t = setTimeout(function () { fn.apply(self, a); }, ms); };
  }

  // Periodo → [desde, hasta] (YYYY-MM-DD). "todo" = ['', ''].
  function periodo(p, desde, hasta) {
    var t = new Date(); t = new Date(t.getFullYear(), t.getMonth(), t.getDate());
    function add(d, n) { var x = new Date(d); x.setDate(x.getDate() + n); return x; }
    switch (p) {
      case 'hoy': return [iso(t), iso(t)];
      case 'ayer': return [iso(add(t, -1)), iso(add(t, -1))];
      case '7d': return [iso(add(t, -6)), iso(t)];
      case '30d': return [iso(add(t, -29)), iso(t)];
      case 'mes': return [iso(new Date(t.getFullYear(), t.getMonth(), 1)), iso(t)];
      case 'mespasado': return [iso(new Date(t.getFullYear(), t.getMonth() - 1, 1)), iso(new Date(t.getFullYear(), t.getMonth(), 0))];
      case 'rango': {
        var a = desde || iso(t), b = hasta || iso(t);
        return a > b ? [b, a] : [a, b];
      }
      default: return ['', ''];
    }
  }

  /* ---------- calendario (el mismo .cb-datepicker de "Crear cita") ----------
     Inv.datePicker(contenedor, { value, onChange, alignEnd }) → { get, set } */
  var openPickers = [];
  document.addEventListener('click', function () { openPickers.forEach(function (p) { p.classList.remove('is-open'); }); });
  function datePicker(host, opts) {
    opts = opts || {};
    var value = opts.value || '';
    host.innerHTML =
      '<div class="cb-datepicker cf-dp' + (opts.alignEnd ? ' cf-dp--end' : '') + '">' +
        '<button type="button" class="cb-datepicker-trigger">' +
          '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/></svg>' +
          '<span class="cb-datepicker-value">dd/mm/aaaa</span>' +
          '<svg class="cf-dp-caret" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"></polyline></svg>' +
        '</button>' +
        '<div class="cb-datepicker-menu">' +
          '<div class="cb-datepicker-nav">' +
            '<button type="button" data-nav="-1" aria-label="Mes anterior"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="15 18 9 12 15 6"></polyline></svg></button>' +
            '<span class="cf-dp-month">—</span>' +
            '<button type="button" data-nav="1" aria-label="Mes siguiente"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"></polyline></svg></button>' +
          '</div>' +
          '<div class="cb-datepicker-weekdays"><span>do</span><span>lu</span><span>ma</span><span>mi</span><span>ju</span><span>vi</span><span>sá</span></div>' +
          '<div class="cb-datepicker-grid"></div>' +
          '<div class="cb-datepicker-actions"><button type="button" data-act="hoy">Hoy</button></div>' +
        '</div>' +
      '</div>';
    var picker = host.firstChild;
    openPickers.push(picker);
    var valueEl = picker.querySelector('.cb-datepicker-value');
    var monthEl = picker.querySelector('.cf-dp-month');
    var grid = picker.querySelector('.cb-datepicker-grid');
    var vy, vm;
    function label() {
      if (!value) { valueEl.textContent = 'dd/mm/aaaa'; return; }
      var p = value.split('-');
      valueEl.textContent = p[2] + '/' + p[1] + '/' + p[0];
    }
    function render() {
      var name = MESES_LARGOS[vm];
      monthEl.textContent = name.charAt(0).toUpperCase() + name.slice(1) + ' de ' + vy;
      var first = new Date(vy, vm, 1).getDay();
      var dim = new Date(vy, vm + 1, 0).getDate();
      var dimPrev = new Date(vy, vm, 0).getDate();
      var cells = Math.ceil((first + dim) / 7) * 7;
      var today = hoyISO();
      var range = opts.range ? opts.range() : null;
      var html = '';
      for (var i = 0; i < cells; i++) {
        var d, y = vy, m = vm, out = false;
        if (i < first) { d = dimPrev - (first - 1 - i); m -= 1; out = true; }
        else if (i >= first + dim) { d = i - (first + dim) + 1; m += 1; out = true; }
        else d = i - first + 1;
        var ci = iso(new Date(y, m, d));
        var cls = 'cb-datepicker-day';
        if (out) cls += ' is-outside';
        if (ci === today) cls += ' is-today';
        if (ci === value) cls += ' is-selected';
        else if (range && range[0] && range[1] && ci > range[0] && ci < range[1]) cls += ' is-inrange';
        html += '<button type="button" class="' + cls + '" data-iso="' + ci + '">' + d + '</button>';
      }
      grid.innerHTML = html;
    }
    function set(v, silent) {
      value = v || '';
      label();
      if (!silent && opts.onChange) opts.onChange(value);
    }
    picker.addEventListener('click', function (e) { e.stopPropagation(); });
    picker.querySelector('.cb-datepicker-trigger').addEventListener('click', function () {
      if (picker.classList.contains('is-open')) { picker.classList.remove('is-open'); return; }
      openPickers.forEach(function (p) { p.classList.remove('is-open'); });
      var base = value ? value.split('-').map(Number) : null, t = new Date();
      vy = base ? base[0] : t.getFullYear();
      vm = base ? base[1] - 1 : t.getMonth();
      render();
      picker.classList.add('is-open');
    });
    picker.querySelectorAll('[data-nav]').forEach(function (b) {
      b.addEventListener('click', function () {
        vm += Number(b.getAttribute('data-nav'));
        if (vm < 0) { vm = 11; vy -= 1; }
        if (vm > 11) { vm = 0; vy += 1; }
        render();
      });
    });
    picker.querySelector('[data-act="hoy"]').addEventListener('click', function () { set(hoyISO()); picker.classList.remove('is-open'); });
    grid.addEventListener('click', function (e) {
      var day = e.target.closest('.cb-datepicker-day');
      if (!day) return;
      set(day.getAttribute('data-iso'));
      picker.classList.remove('is-open');
    });
    label();
    return { get: function () { return value; }, set: function (v) { set(v, true); } };
  }

  /* ---------- dropdown animado (el mismo .admin-role-select de Crear cita) ----------
     Inv.select(contenedor, { options: [{value, label, hint}], value, placeholder, onChange })
       → { get, set(value, silent), setOptions(options) } */
  var openSelects = [];
  document.addEventListener('click', function () { openSelects.forEach(function (s) { s.classList.remove('is-open'); }); });
  function select(host, opts) {
    opts = opts || {};
    var options = opts.options || [];
    var value = opts.value == null ? '' : String(opts.value);
    host.innerHTML =
      '<div class="admin-role-select inv-select">' +
        '<button type="button" class="admin-role-select-btn" aria-haspopup="listbox"><span class="inv-select-label"></span>' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"></polyline></svg></button>' +
        '<div class="admin-role-select-menu inv-select-menu" role="listbox"></div>' +
      '</div>';
    var wrap = host.firstChild, btn = wrap.firstChild, menu = wrap.lastChild, lbl = btn.querySelector('.inv-select-label');
    openSelects.push(wrap);
    function render() {
      menu.innerHTML = options.map(function (o) {
        var on = String(o.value) === value;
        return '<button type="button" class="admin-role-option' + (on ? ' active' : '') + (o.action ? ' inv-select-action' : '') + '" role="option" aria-selected="' + on + '" data-value="' + esc(o.value) + '">' +
          esc(o.label) + (o.hint ? '<small>' + esc(o.hint) + '</small>' : '') + '</button>';
      }).join('');
      var cur = options.filter(function (o) { return String(o.value) === value; })[0];
      lbl.textContent = cur ? cur.label : (opts.placeholder || 'Elegir…');
      lbl.classList.toggle('is-placeholder', !cur);
    }
    wrap.addEventListener('click', function (e) { e.stopPropagation(); });
    btn.addEventListener('click', function () {
      var open = !wrap.classList.contains('is-open');
      openSelects.forEach(function (s) { s.classList.remove('is-open'); });
      openPickers.forEach(function (p) { p.classList.remove('is-open'); });
      wrap.classList.toggle('is-open', open);
      if (open) { var a = menu.querySelector('.active'); if (a) menu.scrollTop = a.offsetTop - 40; }
    });
    menu.addEventListener('click', function (e) {
      var o = e.target.closest('.admin-role-option');
      if (!o) return;
      wrap.classList.remove('is-open');
      var v = o.getAttribute('data-value');
      var opt = options.filter(function (x) { return String(x.value) === v; })[0];
      if (opt && opt.action) { opt.action(); return; }
      value = v; render();
      if (opts.onChange) opts.onChange(value);
    });
    render();
    return {
      get: function () { return value; },
      set: function (v, silent) { value = v == null ? '' : String(v); render(); if (!silent && opts.onChange) opts.onChange(value); },
      setOptions: function (o) { options = o || []; render(); }
    };
  }

  // Dónde vive el panel: /inventario (cuenta de Inventario) o
  // /admin/inventario (el admin). Y si quien lo usa puede ver/poner el
  // precio de compra (solo el admin).
  var pageEl = document.querySelector('[data-inv-base]');
  var base = (pageEl && pageEl.getAttribute('data-inv-base')) || '/inventario';
  var canCost = !!(pageEl && pageEl.getAttribute('data-can-cost') === '1');

  // Números de rastreo: AVT seguido de números (AVT000123).
  var RASTREO_RE = /^AVT\d{3,}$/i;
  function isRastreo(s) { return RASTREO_RE.test(String(s || '').trim()); }
  function lookupRastreo(num) {
    return api('/api/inventario/rastreo/' + encodeURIComponent(String(num).trim().toUpperCase()));
  }

  /* ---------- botones segmentados (.inv-seg): el fondo azul se desliza
     al botón activo, igual que las pestañas del artículo y "Día /
     Calendario / Tabla" de Citas. Funciona con cualquier código que solo
     cambie la clase is-on de los botones (o de los <a>). ---------- */
  function segGlow(seg) {
    if (!seg || seg._glow) return;
    var glow = document.createElement('span');
    glow.className = 'inv-seg-glow';
    glow.setAttribute('aria-hidden', 'true');
    seg.insertBefore(glow, seg.firstChild);
    seg._glow = glow;
    seg.classList.add('has-glow');
    var first = true;
    function place() {
      var on = seg.querySelector(':scope > .is-on');
      if (!on || !on.offsetWidth) { glow.style.opacity = '0'; return; }
      if (first) glow.style.transition = 'none';
      glow.style.opacity = '1';
      glow.style.width = on.offsetWidth + 'px';
      glow.style.height = on.offsetHeight + 'px';
      glow.style.transform = 'translate(' + on.offsetLeft + 'px,' + on.offsetTop + 'px)';
      if (first) { void glow.offsetWidth; glow.style.transition = ''; first = false; }
    }
    seg._place = place;
    new MutationObserver(place).observe(seg, { subtree: true, attributes: true, attributeFilter: ['class'] });
    if (window.ResizeObserver) new ResizeObserver(place).observe(seg);
    window.addEventListener('resize', place);
    place();
  }
  function segGlowAll(root) {
    (root || document).querySelectorAll('.inv-seg').forEach(segGlow);
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', function () { segGlowAll(); });
  else setTimeout(segGlowAll, 0);

  // Librerías para exportar (PDF / Excel), solo cuando se usan.
  var LIBS = {
    xlsx: 'https://cdnjs.cloudflare.com/ajax/libs/xlsx/0.18.5/xlsx.full.min.js',
    jspdf: 'https://cdnjs.cloudflare.com/ajax/libs/jspdf/2.5.1/jspdf.umd.min.js',
    autotable: 'https://cdn.jsdelivr.net/npm/jspdf-autotable@3.8.4/dist/jspdf.plugin.autotable.min.js'
  };
  var libP = {};
  function lib(name) {
    if (name === 'jspdf' && window.jspdf && window.jspdf.jsPDF) return Promise.resolve();
    if (name === 'xlsx' && window.XLSX) return Promise.resolve();
    if (!libP[name]) libP[name] = new Promise(function (ok, fail) {
      var sc = document.createElement('script');
      sc.src = LIBS[name]; sc.onload = ok;
      sc.onerror = function () { delete libP[name]; fail(new Error('No se pudo cargar la herramienta para exportar. Revisa tu internet.')); };
      document.head.appendChild(sc);
    });
    return libP[name];
  }
  function pdfLibs() { return lib('jspdf').then(function () { return lib('autotable'); }); }
  function ahoraLocal() { var d = new Date(); return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 19); }

  /* ---------- Tiempo real ----------
     watch(fn): fn() se llama en cuanto alguien cambia el inventario
     (alta, edición, ajuste, venta, cancelación, borrado), para TODOS los
     que tengan la pantalla abierta, sin darle refresh.
       · Aviso al instante: el servidor lo empuja por
         /api/inventario/eventos (EventSource) en cuanto alguien guarda.
       · Respaldo: también se revisa la firma del inventario
         (/api/inventario/version) cada 30 s — o cada 6 s si el aviso en
         vivo no está conectado —, así nada se queda atrás.
     fn puede regresar false si en ese momento no conviene recargar (un
     modal abierto, renglones marcados): se reintenta cada 2 s. */
  var watchers = [], lastV = null, pending = false, watchTimer = null, checking = false, es = null, live = false, retryTimer = null;
  function runWatchers() {
    if (!pending || document.visibilityState !== 'visible') return;
    var ok = watchers.every(function (fn) { try { return fn() !== false; } catch (e) { return true; } });
    if (ok) { pending = false; lastV = null; }
    else if (!retryTimer) retryTimer = setTimeout(function () { retryTimer = null; runWatchers(); }, 2000);
  }
  function checkVersion() {
    if (checking || document.visibilityState !== 'visible') return;
    checking = true;
    fetch('/api/inventario/version', { credentials: 'same-origin', cache: 'no-store', headers: { Accept: 'application/json' } })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) {
        if (!d || !d.v) return;
        if (lastV !== null && d.v !== lastV) pending = true;
        lastV = d.v;
        runWatchers();
      })
      .catch(function () {})
      .finally(function () { checking = false; });
  }
  function schedulePoll() {
    clearInterval(watchTimer);
    watchTimer = setInterval(checkVersion, live ? 30000 : 6000);
  }
  function connectLive() {
    if (!window.EventSource || es) return;
    es = new EventSource('/api/inventario/eventos');
    es.addEventListener('hola', function () { if (!live) { live = true; schedulePoll(); } });
    es.addEventListener('inventario', function () { pending = true; runWatchers(); });
    es.onerror = function () {
      // EventSource reintenta solo; mientras, se revisa más seguido.
      if (live) { live = false; schedulePoll(); }
    };
  }
  function watch(fn) {
    watchers.push(fn);
    if (watchTimer) return;
    checkVersion();
    schedulePoll();
    connectLive();
    document.addEventListener('visibilitychange', function () {
      if (document.visibilityState !== 'visible') return;
      if (pending) runWatchers(); else checkVersion();
    });
  }
  // Para marcar que esta pestaña ya está al día.
  function touch() { lastV = null; }

  return {
    watch: watch, touch: touch,
    lib: lib, pdfLibs: pdfLibs, ahoraLocal: ahoraLocal, segGlow: segGlow, segGlowAll: segGlowAll,
    isRastreo: isRastreo, lookupRastreo: lookupRastreo,
    base: base, canCost: canCost,
    select: select,
    $: $, esc: esc, norm: norm, mxn: mxn, num: num, round2: round2, api: api, toast: toast,
    openModal: openModal, closeModal: closeModal, fecha: fecha, fechaHora: fechaHora,
    hoyISO: hoyISO, iso: iso, periodo: periodo, datePicker: datePicker, debounce: debounce
  };
})();