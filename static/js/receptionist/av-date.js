/* =========================================================
   AV-DATE — convierte un <input type="date"> en el calendario
   animado del panel (el mismo .cb-datepicker de "Crear cita" y de
   los filtros Desde / Hasta de Citas).
   El <input> real se queda escondido y sigue siendo la fuente de
   verdad: el código que ya lee .value, lo cambia o escucha
   "change" no cambia nada.

   Uso:
     AvDate.enhance(input, { align: 'end' })   // menú pegado a la derecha
     AvDate.enhance(input, { typed: true })    // también se escribe a mano
       (dd/mm/aaaa, las diagonales se ponen solas — como la fecha de
       nacimiento de "Crear cita"); al tocar "mes año" se elige el año.
       También con <input type="date" data-av-typed>.
     AvDate.pair(desde, hasta)                 // marca el rango entre los dos
     AvDate.enhanceAll(contenedor)             // todos los input[data-av-date]
   Con <input type="month"> sale el selector de mes (12 meses del año,
   flechas para cambiar de año) con la misma animación.
   Respeta min / max del input. Estilos en citas-recepcion.css.
   ========================================================= */
window.AvDate = (function () {
  'use strict';
  var MESES = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'];
  var CAL = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/></svg>';
  var CARET = '<svg class="cf-dp-caret" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"></polyline></svg>';
  var PREV = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="15 18 9 12 15 6"></polyline></svg>';
  var NEXT = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"></polyline></svg>';
  var nativeValue = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
  var open = null;

  function pad(n) { return (n < 10 ? '0' : '') + n; }
  function iso(d) { return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()); }
  function parse(s) { var m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s || ''); return m ? new Date(+m[1], +m[2] - 1, +m[3]) : null; }
  function txt(s) { var d = parse(s); return d ? pad(d.getDate()) + '/' + pad(d.getMonth() + 1) + '/' + d.getFullYear() : 'dd/mm/aaaa'; }
  var MES_CORTO = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  function isoM(d) { return d.getFullYear() + '-' + pad(d.getMonth() + 1); }
  function parseM(s) { var m = /^(\d{4})-(\d{2})/.exec(s || ''); return m ? new Date(+m[1], +m[2] - 1, 1) : null; }
  function txtM(s) { var d = parseM(s); if (!d) return 'Elige un mes'; var m = MESES[d.getMonth()]; return m.charAt(0).toUpperCase() + m.slice(1) + ' de ' + d.getFullYear(); }

  // Un modal con transform (la animación de abrir) hace que position:fixed
  // se mida desde el modal y no desde la ventana: se compensa.
  function fixedOrigin(el) {
    for (var p = el.parentElement; p && p !== document.body && p !== document.documentElement; p = p.parentElement) {
      var cs = getComputedStyle(p);
      if (cs.transform !== 'none' || cs.filter !== 'none' || cs.perspective !== 'none' ||
          (cs.backdropFilter && cs.backdropFilter !== 'none') || /transform|filter/.test(cs.willChange) || /paint|layout|strict|content/.test(cs.contain)) {
        var r = p.getBoundingClientRect();
        return { x: r.left + p.clientLeft, y: r.top + p.clientTop };
      }
    }
    return { x: 0, y: 0 };
  }

  function closeAll(except) {
    document.querySelectorAll('.av-date.is-open').forEach(function (w) { if (w !== except && w._av) w._av.close(); });
  }
  document.addEventListener('mousedown', function (e) { if (open && !e.target.closest('.av-date')) closeAll(); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && open) { e.stopPropagation(); closeAll(); } }, true);
  window.addEventListener('resize', function () { closeAll(); });
  window.addEventListener('scroll', function (e) { if (open && !(e.target && e.target.closest && e.target.closest('.cb-datepicker-menu'))) closeAll(); }, true);

  function enhance(input, opts) {
    if (!input || input._avDate) return input && input._avDate;
    opts = opts || {};
    var isMonth = opts.month || input.getAttribute('type') === 'month';
    var typed = !isMonth && (opts.typed || input.hasAttribute('data-av-typed'));
    var wrap = document.createElement('div');
    wrap.className = 'cb-datepicker cf-dp av-date' + (isMonth ? ' av-date--month' : '') + (typed ? ' av-date--typed' : '') + (opts.align === 'end' ? ' cf-dp--end' : '');
    wrap.innerHTML =
      (typed
        ? '<div class="cb-datepicker-trigger cb-dp-typed">' +
            '<button type="button" class="cb-dp-cal av-date-open" aria-haspopup="dialog" aria-expanded="false" aria-label="Abrir calendario" title="Elegir en el calendario">' + CAL + '</button>' +
            '<input type="text" class="cb-dp-input av-date-typed" placeholder="dd/mm/aaaa" inputmode="numeric" maxlength="10" autocomplete="off" aria-label="Fecha (dd/mm/aaaa)">' +
            CARET.replace('class="cf-dp-caret"', 'class="cf-dp-caret av-date-open"') + '</div>'
        : '<button type="button" class="cb-datepicker-trigger av-date-open" aria-haspopup="dialog" aria-expanded="false">' + CAL +
            '<span class="cb-datepicker-value"></span>' + CARET + '</button>') +
      '<div class="cb-datepicker-menu" role="dialog">' +
        '<div class="cb-datepicker-nav"><button type="button" data-nav="-1" aria-label="Mes anterior">' + PREV + '</button>' +
          (typed ? '<button type="button" class="av-date-label av-date-yearbtn" title="Elegir el año"></button>' : '<span class="av-date-label"></span>') +
          '<button type="button" data-nav="1" aria-label="' + (isMonth ? 'Año siguiente' : 'Mes siguiente') + '">' + NEXT + '</button></div>' +
        (isMonth ? '' : '<div class="cb-datepicker-weekdays"><span>do</span><span>lu</span><span>ma</span><span>mi</span><span>ju</span><span>vi</span><span>sá</span></div>') +
        '<div class="cb-datepicker-grid' + (isMonth ? ' av-date-months' : '') + '"></div>' +
        '<div class="cb-datepicker-actions">' + (typed ? '<button type="button" data-act="borrar">Borrar</button>' : '<button type="button" data-act="hoy">' + (isMonth ? 'Este mes' : 'Hoy') + '</button>') + '</div>' +
      '</div>';
    input.parentNode.insertBefore(wrap, input);
    wrap.appendChild(input);
    input.classList.add('av-date-native');
    input.tabIndex = -1;
    input.setAttribute('aria-hidden', 'true');

    var trig = wrap.querySelector('.cb-datepicker-trigger');
    var btn = typed ? wrap.querySelector('.cb-dp-cal') : trig;
    var typedIn = typed ? wrap.querySelector('.av-date-typed') : null;
    var yearMode = false; // escribiendo: "mes año" → lista de años
    var menu = wrap.querySelector('.cb-datepicker-menu');
    var grid = wrap.querySelector('.cb-datepicker-grid');
    var label = wrap.querySelector('.av-date-label');
    var valEl = wrap.querySelector('.cb-datepicker-value');
    if (isMonth) wrap.querySelector('[data-nav="-1"]').setAttribute('aria-label', 'Año anterior');
    var view = (isMonth ? parseM(input.value) : parse(input.value)) || new Date();
    view = new Date(view.getFullYear(), view.getMonth(), 1);
    var api = { wrap: wrap, partner: null, sync: sync, close: close, render: render };
    input._avDate = api;
    wrap._av = api;

    // Si el código cambia input.value, el calendario se entera.
    Object.defineProperty(input, 'value', {
      configurable: true,
      get: function () { return nativeValue.get.call(this); },
      set: function (v) { nativeValue.set.call(this, v); sync(); if (api.partner) api.partner.render(); }
    });

    function sync() {
      var v = input.value;
      if (valEl) valEl.textContent = isMonth ? txtM(v) : txt(v);
      if (typedIn && document.activeElement !== typedIn) {
        typedIn.value = v ? txt(v) : '';
        wrap.classList.remove('is-bad');
      }
      if (typedIn) typedIn.disabled = input.disabled;
      wrap.classList.toggle('is-empty', !v);
      wrap.classList.toggle('is-disabled', input.disabled);
      btn.disabled = input.disabled;
      if (wrap.classList.contains('is-open')) render();
    }
    function render() {
      if (isMonth) return renderMonths();
      if (yearMode) return renderYears();
      label.textContent = MESES[view.getMonth()] + ' ' + view.getFullYear();
      var first = new Date(view.getFullYear(), view.getMonth(), 1);
      var start = new Date(first); start.setDate(1 - first.getDay());
      var sel = input.value, today = iso(new Date());
      var min = input.min || '', max = input.max || '';
      var other = api.partner ? api.partner.inputValue() : '';
      var lo = sel && other ? (sel < other ? sel : other) : '', hi = sel && other ? (sel < other ? other : sel) : '';
      var html = '';
      for (var i = 0; i < 42; i++) {
        var d = new Date(start); d.setDate(start.getDate() + i);
        var k = iso(d);
        var cls = 'cb-datepicker-day';
        if (d.getMonth() !== view.getMonth()) cls += ' is-outside';
        if (k === today) cls += ' is-today';
        if (k === sel) cls += ' is-selected';
        else if (lo && k > lo && k < hi) cls += ' is-inrange';
        else if (other && k === other) cls += ' is-inrange';
        if ((min && k < min) || (max && k > max)) cls += ' is-disabled';
        html += '<button type="button" class="' + cls + '" data-d="' + k + '" style="--i:' + i + '">' + d.getDate() + '</button>';
      }
      grid.innerHTML = html;
    }
    // Escribiendo una fecha (p. ej. nacimiento): elegir el año de 12 en 12.
    function renderYears() {
      var y0 = view.getFullYear() - (((view.getFullYear() % 12) + 12) % 12);
      label.textContent = y0 + ' – ' + (y0 + 11);
      var selY = (input.value || '').slice(0, 4), nowY = String(new Date().getFullYear());
      var minY = (input.min || '').slice(0, 4), maxY = (input.max || '').slice(0, 4);
      var html = '';
      for (var i = 0; i < 12; i++) {
        var y = String(y0 + i);
        var cls = 'cb-datepicker-day av-date-month av-date-year';
        if (y === nowY) cls += ' is-today';
        if (y === selY) cls += ' is-selected';
        if ((minY && y < minY) || (maxY && y > maxY)) cls += ' is-disabled';
        html += '<button type="button" class="' + cls + '" data-y="' + y + '" style="--i:' + (i * 3) + '">' + y + '</button>';
      }
      grid.innerHTML = html;
      grid.classList.add('av-date-months');
    }
    function setYearMode(on) {
      yearMode = on;
      wrap.classList.toggle('is-years', on);
      grid.classList.toggle('av-date-months', on);
      var wk = wrap.querySelector('.cb-datepicker-weekdays');
      if (wk) wk.style.display = on ? 'none' : '';
      render();
    }
    // Selector de mes: los 12 meses del año que se está viendo.
    function renderMonths() {
      var y = view.getFullYear();
      label.textContent = String(y);
      var sel = (input.value || '').slice(0, 7), now = isoM(new Date());
      var min = (input.min || '').slice(0, 7), max = (input.max || '').slice(0, 7);
      var html = '';
      for (var m = 0; m < 12; m++) {
        var k = y + '-' + pad(m + 1);
        var cls = 'cb-datepicker-day av-date-month';
        if (k === now) cls += ' is-today';
        if (k === sel) cls += ' is-selected';
        if ((min && k < min) || (max && k > max)) cls += ' is-disabled';
        html += '<button type="button" class="' + cls + '" data-d="' + k + '" style="--i:' + (m * 3) + '">' + MES_CORTO[m] + '</button>';
      }
      grid.innerHTML = html;
    }
    function place() {
      // Fijo a la ventana: así no lo recorta un modal ni una tabla con scroll.
      var r = trig.getBoundingClientRect();
      var w = Math.min(280, window.innerWidth - 16);
      menu.style.position = 'fixed';
      menu.style.width = w + 'px';
      var left = opts.align === 'end' ? r.right - w : r.left;
      left = Math.max(8, Math.min(left, window.innerWidth - w - 8));
      var o = fixedOrigin(menu);
      menu.style.left = (left - o.x) + 'px';
      menu.style.right = 'auto';
      var h = menu.offsetHeight || (isMonth ? 250 : 330);
      var up = r.bottom + 8 + h > window.innerHeight && r.top - 8 - h > 0;
      menu.style.top = ((up ? r.top - 8 - h : r.bottom + 8) - o.y) + 'px';
      menu.style.transformOrigin = (up ? 'bottom ' : 'top ') + (opts.align === 'end' ? 'right' : 'left');
      wrap.classList.toggle('is-up', up);
    }
    function openMenu() {
      closeAll(wrap);
      var d = isMonth ? (parseM(input.value) || new Date())
        : (parse(input.value) || (api.partner && parse(api.partner.inputValue())) || new Date());
      view = new Date(d.getFullYear(), d.getMonth(), 1);
      if (yearMode) setYearMode(false); else render();
      wrap.classList.add('is-open');
      btn.setAttribute('aria-expanded', 'true');
      place();
      open = wrap;
    }
    function close() {
      wrap.classList.remove('is-open');
      btn.setAttribute('aria-expanded', 'false');
      if (open === wrap) open = null;
    }
    function pick(k) {
      var changed = input.value !== k;
      input.value = k;
      close();
      trig.classList.remove('is-picked'); void trig.offsetWidth; trig.classList.add('is-picked');
      if (typedIn) { typedIn.value = k ? txt(k) : ''; wrap.classList.remove('is-bad'); }
      if (changed) {
        input.dispatchEvent(new Event('input', { bubbles: true }));
        input.dispatchEvent(new Event('change', { bubbles: true }));
      }
      btn.focus();
    }
    api.inputValue = function () { return input.value; };

    // preventDefault: el calendario suele ir dentro de un <label>.
    Array.prototype.forEach.call(wrap.querySelectorAll('.av-date-open'), function (el) {
      el.addEventListener('click', function (e) {
        e.preventDefault();
        if (wrap.classList.contains('is-open')) close(); else openMenu();
      });
    });
    // Escribir a mano: solo números; las diagonales se ponen solas
    // (16101985 → 16/10/1985). Completa y válida → se guarda.
    if (typedIn) {
      var fromText = function (t) {
        var m = /^(\d{1,2})\/(\d{1,2})\/(\d{4})$/.exec((t || '').trim());
        if (!m) return null;
        var d = +m[1], mo = +m[2] - 1, y = +m[3];
        var dt = new Date(y, mo, d);
        if (dt.getFullYear() !== y || dt.getMonth() !== mo || dt.getDate() !== d) return null; // 31/02…
        var k = iso(dt);
        if ((input.min && k < input.min) || (input.max && k > input.max) || y < 1900) return null;
        return k;
      };
      var setVal = function (k) {
        if (input.value === k) return;
        nativeValue.set.call(input, k);
        if (api.partner) api.partner.render();
        if (wrap.classList.contains('is-open') && k) { var p = parse(k); view = new Date(p.getFullYear(), p.getMonth(), 1); setYearMode(false); }
        input.dispatchEvent(new Event('input', { bubbles: true }));
        input.dispatchEvent(new Event('change', { bubbles: true }));
      };
      typedIn.addEventListener('input', function () {
        var digits = typedIn.value.replace(/\D/g, '').slice(0, 8);
        var out = digits.slice(0, 2) + (digits.length > 2 ? '/' + digits.slice(2, 4) : '') + (digits.length > 4 ? '/' + digits.slice(4) : '');
        if (out !== typedIn.value) typedIn.value = out;
        var k = fromText(out);
        wrap.classList.toggle('is-bad', out.length === 10 && !k);
        wrap.classList.toggle('is-empty', !out);
        if (k) setVal(k);
        else if (!out) setVal('');
      });
      typedIn.addEventListener('blur', function () {
        var v = typedIn.value.trim();
        if (v && !fromText(v)) { wrap.classList.add('is-bad'); return; }
        wrap.classList.remove('is-bad');
        if (!v && input.value) setVal('');
      });
      typedIn.addEventListener('keydown', function (e) {
        if (e.key === 'ArrowDown' && !wrap.classList.contains('is-open')) { e.preventDefault(); openMenu(); }
        if (e.key === 'Enter') { e.preventDefault(); typedIn.blur(); close(); }
      });
    }
    menu.addEventListener('click', function (e) {
      e.preventDefault();
      e.stopPropagation();
      if (e.target.closest('.av-date-yearbtn')) { setYearMode(!yearMode); return; }
      var yb = e.target.closest('[data-y]');
      if (yb) {
        if (yb.classList.contains('is-disabled')) return;
        view = new Date(+yb.getAttribute('data-y'), view.getMonth(), 1);
        setYearMode(false);
        return;
      }
      var nav = e.target.closest('[data-nav]');
      if (nav) {
        var step = Number(nav.getAttribute('data-nav'));
        view = isMonth ? new Date(view.getFullYear() + step, view.getMonth(), 1)
          : yearMode ? new Date(view.getFullYear() + step * 12, view.getMonth(), 1)
          : new Date(view.getFullYear(), view.getMonth() + step, 1);
        grid.classList.remove('is-slide-l', 'is-slide-r'); void grid.offsetWidth;
        grid.classList.add(nav.getAttribute('data-nav') === '1' ? 'is-slide-l' : 'is-slide-r');
        render();
        return;
      }
      if (e.target.closest('[data-act="hoy"]')) { pick(isMonth ? isoM(new Date()) : iso(new Date())); return; }
      if (e.target.closest('[data-act="borrar"]')) { pick(''); return; }
      var day = e.target.closest('[data-d]');
      if (day && !day.classList.contains('is-disabled')) pick(day.getAttribute('data-d'));
    });
    btn.addEventListener('keydown', function (e) {
      if ((e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') && !wrap.classList.contains('is-open')) { e.preventDefault(); openMenu(); }
    });
    input.addEventListener('change', sync);
    new MutationObserver(sync).observe(input, { attributes: true, attributeFilter: ['disabled', 'min', 'max'] });
    sync();
    return api;
  }

  // Desde / Hasta: cada uno marca el rango hasta la fecha del otro.
  function pair(a, b) {
    var A = enhance(a), B = enhance(b, { align: 'end' });
    if (!A || !B) return;
    A.partner = B; B.partner = A;
  }

  function enhanceAll(root) {
    (root || document).querySelectorAll('input[type="date"][data-av-date], input[type="month"][data-av-date]').forEach(function (i) {
      enhance(i, { align: i.getAttribute('data-av-date') === 'end' ? 'end' : '' });
    });
  }

  return { enhance: enhance, pair: pair, enhanceAll: enhanceAll, closeAll: function () { closeAll(); } };
})();