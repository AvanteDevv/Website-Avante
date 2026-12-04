/* =========================================================
   ADMIN · VACANTES — selector de horario (días y turnos)
   - Horario fijo: días de trabajo + los mismos turnos (uno o más,
     p. ej. 9:00 a 14:00 y 16:00 a 19:00).
   - Horario rotativo: cada día con sus posibles turnos.
   Lo usa vacantes.js:  VacHorario.load(v), VacHorario.setMode(m),
   VacHorario.get() → {dias:[{d, turnos:[[a,b]]}]} o null.
   El texto ("Lun a Vie · 9:00 a 17:00") lo arma el servidor; aquí
   solo se muestra la vista previa.
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function pop(el) { if (reduce || !el) return; el.classList.remove('is-pop'); void el.offsetWidth; el.classList.add('is-pop'); }

  var DIAS = [
    { k: 'lun', c: 'Lun', l: 'Lunes' }, { k: 'mar', c: 'Mar', l: 'Martes' }, { k: 'mie', c: 'Mié', l: 'Miércoles' },
    { k: 'jue', c: 'Jue', l: 'Jueves' }, { k: 'vie', c: 'Vie', l: 'Viernes' }, { k: 'sab', c: 'Sáb', l: 'Sábado' },
    { k: 'dom', c: 'Dom', l: 'Domingo' }
  ];
  var TIMES = [];
  for (var h = 5; h <= 23; h++) { ['00', '30'].forEach(function (m) { TIMES.push((h < 10 ? '0' : '') + h + ':' + m); }); }
  function txt(t) { return t.charAt(0) === '0' ? t.slice(1) : t; }
  function addH(t, hrs) { var h = Math.min(23, parseInt(t, 10) + hrs); return (h < 10 ? '0' : '') + h + t.slice(2); }

  var root = $('vacHor');
  if (!root) return;

  // Estado: se guardan los dos modos para no perder lo capturado al cambiar.
  var st;
  function reset() {
    st = {
      mode: 'fijo',
      fijo: { dias: ['lun', 'mar', 'mie', 'jue', 'vie', 'sab'], turnos: [['09:00', '18:00']] },
      rot: {}, oldText: '', touched: false
    };
    DIAS.forEach(function (d) { st.rot[d.k] = []; });
  }
  reset();

  /* ---------- selector de hora (popover) ---------- */
  var popEl = document.createElement('div');
  popEl.className = 'vac-time-pop';
  popEl.setAttribute('role', 'listbox');
  popEl.innerHTML = TIMES.map(function (t) { return '<button type="button" role="option" data-t="' + t + '">' + txt(t) + '</button>'; }).join('');
  document.body.appendChild(popEl);
  var popFor = null;
  function closePop() { popEl.classList.remove('is-open'); if (popFor) popFor.setAttribute('aria-expanded', 'false'); popFor = null; }
  function openPop(btn) {
    if (popFor === btn) { closePop(); return; }
    closePop();
    popFor = btn; btn.setAttribute('aria-expanded', 'true');
    var cur = btn.getAttribute('data-t');
    popEl.querySelectorAll('button').forEach(function (b) { b.classList.toggle('is-on', b.getAttribute('data-t') === cur); });
    var r = btn.getBoundingClientRect(), w = Math.max(r.width, 108), vh = window.innerHeight;
    popEl.style.width = w + 'px';
    popEl.style.left = Math.min(r.left, window.innerWidth - w - 8) + 'px';
    var below = vh - r.bottom > 230 || r.top < 230;
    popEl.style.top = (below ? r.bottom + 6 : r.top - 6 - 220) + 'px';
    popEl.classList.add('is-open');
    var on = popEl.querySelector('.is-on');
    if (on) popEl.scrollTop = on.offsetTop - 88;
  }
  popEl.addEventListener('mousedown', function (e) { e.preventDefault(); });
  popEl.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-t]');
    if (!b || !popFor) return;
    var btn = popFor, t = b.getAttribute('data-t');
    btn.setAttribute('data-t', t); btn.querySelector('span').textContent = txt(t);
    closePop(); pop(btn);
    var path = btn.getAttribute('data-path').split('.'); // fijo.i.0  |  rot.lun.i.1
    if (path[0] === 'fijo') st.fijo.turnos[+path[1]][+path[2]] = t;
    else st.rot[path[1]][+path[2]][+path[3]] = t;
    st.touched = true;
    preview();
  });
  document.addEventListener('click', function (e) { if (popFor && !popEl.contains(e.target) && !e.target.closest('.vac-time')) closePop(); });
  document.addEventListener('scroll', function (e) { if (popFor && !popEl.contains(e.target)) closePop(); }, true);
  window.addEventListener('resize', closePop);

  function timeBtn(t, path, label) {
    return '<button type="button" class="vac-time" data-t="' + t + '" data-path="' + path + '" aria-haspopup="listbox" aria-expanded="false" aria-label="' + label + '">' +
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg><span>' + txt(t) + '</span></button>';
  }
  function shiftHTML(tr, base, i, canDel) {
    return '<div class="vac-shift">' + timeBtn(tr[0], base + '.' + i + '.0', 'Entrada') + '<em>a</em>' + timeBtn(tr[1], base + '.' + i + '.1', 'Salida') +
      (canDel ? '<button type="button" class="vac-shift-del" data-del="' + base + '.' + i + '" aria-label="Quitar turno"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg></button>' : '') + '</div>';
  }
  var COPY = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1"/></svg>';
  var PLUS = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>';

  /* ---------- pintar ---------- */
  function render() {
    root.setAttribute('data-mode', st.mode);
    // Fijo
    $('vacHorDays').innerHTML = DIAS.map(function (d) {
      var on = st.fijo.dias.indexOf(d.k) !== -1;
      return '<button type="button" class="vac-day' + (on ? ' is-on' : '') + '" data-day="' + d.k + '" aria-pressed="' + on + '" title="' + d.l + '">' + d.c + '</button>';
    }).join('');
    $('vacHorFijoShifts').innerHTML = '<span class="vac-hor-sub">Turno' + (st.fijo.turnos.length > 1 ? 's' : '') + '</span>' +
      st.fijo.turnos.map(function (tr, i) { return shiftHTML(tr, 'fijo', i, st.fijo.turnos.length > 1); }).join('') +
      (st.fijo.turnos.length < 3 ? '<button type="button" class="vac-shift-add" data-add="fijo">' + PLUS + (st.fijo.turnos.length ? 'Horario partido' : 'Agregar turno') + '</button>' : '');
    // Rotativo
    $('vacHorRot').innerHTML = DIAS.map(function (d) {
      var ts = st.rot[d.k], on = ts.length > 0;
      return '<div class="vac-rot-row' + (on ? ' is-on' : '') + '">' +
        '<button type="button" class="vac-day vac-day--row' + (on ? ' is-on' : '') + '" data-rday="' + d.k + '" aria-pressed="' + on + '">' + d.l + '</button>' +
        '<div class="vac-rot-shifts">' + (on
          ? ts.map(function (tr, i) { return shiftHTML(tr, 'rot.' + d.k, i, true); }).join('') +
            (ts.length < 4 ? '<button type="button" class="vac-icon-btn" data-add="rot.' + d.k + '" title="Agregar turno" aria-label="Agregar turno a ' + d.l + '">' + PLUS + '</button>' : '') +
            '<button type="button" class="vac-icon-btn vac-icon-btn--ghost" data-copy="' + d.k + '" title="Copiar estos turnos a los demás días activos" aria-label="Copiar los turnos de ' + d.l + ' a los demás días activos">' + COPY + '</button>'
          : '<span class="vac-rot-off">Descanso · toca el día para agregar turnos</span>') + '</div></div>';
    }).join('');
    preview();
  }

  // Vista previa (misma regla que el servidor)
  function diasTxt(ix) {
    var seg = ix.every(function (v, i) { return !i || v === ix[i - 1] + 1; });
    var n = function (i) { return DIAS[i].c; };
    if (ix.length === 1) return n(ix[0]);
    if (seg && ix.length >= 3) return n(ix[0]) + ' a ' + n(ix[ix.length - 1]);
    var p = ix.map(n);
    return p.slice(0, -1).join(', ') + ' y ' + p[p.length - 1];
  }
  // Fijo: los turnos se suman (horario partido, "y"); rotativo: son opciones ("o").
  function turnosTxt(ts) { return ts.slice().sort(function (a, b) { return a[0] < b[0] ? -1 : 1; }).map(function (t) { return txt(t[0]) + ' a ' + txt(t[1]); }).join(st.mode === 'rotativo' ? ' o ' : ' y '); }
  function textOf(h) {
    if (!h) return '';
    var t0 = turnosTxt(h.dias[0].turnos), same = h.dias.every(function (d) { return turnosTxt(d.turnos) === t0; });
    var idx = h.dias.map(function (d) { return DIAS.findIndex(function (x) { return x.k === d.d; }); });
    if (same) return diasTxt(idx) + ' · ' + t0;
    var gs = [];
    h.dias.forEach(function (d, i) {
      var t = turnosTxt(d.turnos), g = gs[gs.length - 1];
      if (g && g.t === t) g.ix.push(idx[i]); else gs.push({ ix: [idx[i]], t: t });
    });
    return gs.map(function (g) { return diasTxt(g.ix) + ': ' + g.t; }).join(' · ');
  }
  function valid(ts) { return ts.filter(function (t) { return t[0] !== t[1]; }); }
  function get() {
    var dias = [];
    if (st.mode === 'fijo') {
      var ts = valid(st.fijo.turnos);
      if (ts.length) DIAS.forEach(function (d) { if (st.fijo.dias.indexOf(d.k) !== -1) dias.push({ d: d.k, turnos: ts.map(function (t) { return t.slice(); }) }); });
    } else {
      DIAS.forEach(function (d) { var ts = valid(st.rot[d.k]); if (ts.length) dias.push({ d: d.k, turnos: ts.map(function (t) { return t.slice(); }) }); });
    }
    return dias.length ? { dias: dias } : null;
  }
  function preview() {
    var h = get(), t = textOf(h), pv = $('vacHorPreview');
    var bad = (st.mode === 'fijo' ? st.fijo.turnos : [].concat.apply([], DIAS.map(function (d) { return st.rot[d.k]; })))
      .some(function (x) { return x[0] === x[1]; });
    pv.innerHTML = t ? 'Se verá así: <b></b>' + (bad ? ' <span class="vac-hor-warn">· Hay un turno con la misma hora de entrada y salida.</span>' : '') : '';
    if (t) pv.querySelector('b').textContent = t;
    var old = $('vacHorOld');
    old.hidden = !(st.oldText && !h);
    if (!old.hidden) old.textContent = 'Horario guardado antes: «' + st.oldText + '». Elige días y turnos para cambiarlo.';
    $('vacHorHelp').textContent = st.mode === 'fijo'
      ? 'Elige los días y la hora de entrada y salida.'
      : 'Activa cada día y agrega sus posibles turnos.';
  }

  // Animación de entrada para los turnos recién agregados
  function markNew(sel) {
    if (reduce) return;
    root.querySelectorAll(sel).forEach(function (btn) { var sh = btn.closest('.vac-shift'); if (sh) sh.classList.add('is-new'); });
  }

  /* ---------- eventos ---------- */
  root.addEventListener('click', function (e) {
    var b;
    if ((b = e.target.closest('.vac-time'))) { e.stopPropagation(); openPop(b); return; }
    if ((b = e.target.closest('[data-day]'))) {
      var k = b.getAttribute('data-day'), i = st.fijo.dias.indexOf(k);
      if (i === -1) st.fijo.dias.push(k); else st.fijo.dias.splice(i, 1);
      st.touched = true; render(); pop(root.querySelector('[data-day="' + k + '"]')); return;
    }
    if ((b = e.target.closest('[data-rday]'))) {
      var d = b.getAttribute('data-rday');
      if (st.rot[d].length) st.rot[d] = [];
      else {
        // Al activar un día se copian los turnos del día activo más cercano.
        var prev = null;
        DIAS.forEach(function (x) { if (st.rot[x.k].length) prev = st.rot[x.k]; });
        st.rot[d] = prev ? prev.map(function (t) { return t.slice(); }) : [['09:00', '15:00']];
      }
      st.touched = true; render(); pop(root.querySelector('[data-rday="' + d + '"]'));
      markNew('[data-path^="rot.' + d + '."]'); return;
    }
    if ((b = e.target.closest('[data-add]'))) {
      var p = b.getAttribute('data-add').split('.');
      var list = p[0] === 'fijo' ? st.fijo.turnos : st.rot[p[1]];
      var last = list[list.length - 1];
      var start = last ? addH(last[1], 1) : '09:00';
      list.push([start, addH(start, 4)]);
      st.touched = true; render();
      markNew('[data-path="' + (p[0] === 'fijo' ? 'fijo' : 'rot.' + p[1]) + '.' + (list.length - 1) + '.0"]'); return;
    }
    if ((b = e.target.closest('[data-del]'))) {
      var q = b.getAttribute('data-del').split('.'), sh = b.closest('.vac-shift');
      function quitar() {
        if (q[0] === 'fijo') st.fijo.turnos.splice(+q[1], 1); else st.rot[q[1]].splice(+q[2], 1);
        st.touched = true; render();
      }
      // El turno se encoge antes de quitarse.
      if (reduce || !sh) quitar(); else { sh.classList.add('is-out'); setTimeout(quitar, 190); }
      return;
    }
    if ((b = e.target.closest('[data-copy]'))) {
      var src = st.rot[b.getAttribute('data-copy')], n = 0;
      DIAS.forEach(function (x) { if (st.rot[x.k].length && st.rot[x.k] !== src) { st.rot[x.k] = src.map(function (t) { return t.slice(); }); n++; } });
      st.touched = true; render();
      if (!n) { var r = $('vacHorPreview'); r.insertAdjacentHTML('beforeend', ' <span class="vac-hor-warn">· Activa otros días para copiarles los turnos.</span>'); }
    }
  });

  window.VacHorario = {
    // v = vacante (o null para una nueva)
    load: function (v) {
      reset();
      st.mode = v && v.horario_tipo === 'rotativo' ? 'rotativo' : 'fijo';
      var h = v && v.horario;
      if (h && h.dias && h.dias.length) {
        h.dias.forEach(function (d) { st.rot[d.d] = d.turnos.map(function (t) { return t.slice(); }); });
        st.fijo.dias = h.dias.map(function (d) { return d.d; });
        st.fijo.turnos = h.dias[0].turnos.map(function (t) { return t.slice(); });
      } else if (v) {
        st.oldText = v.horario_texto || '';
        st.fijo.dias = []; // sin elegir: así no se cambia el horario viejo sin querer
      }
      if (st.mode === 'rotativo' && !(h && h.dias && h.dias.length)) {
        ['lun', 'mar', 'mie', 'jue', 'vie', 'sab'].forEach(function (k) { st.rot[k] = [['09:00', '15:00'], ['15:00', '21:00']]; });
        if (v) DIAS.forEach(function (d) { st.rot[d.k] = []; });
      }
      closePop(); render();
    },
    setMode: function (m) {
      st.mode = m === 'rotativo' ? 'rotativo' : 'fijo';
      // Primer cambio a rotativo sin nada capturado: propone turnos con los días del fijo.
      if (st.mode === 'rotativo' && DIAS.every(function (d) { return !st.rot[d.k].length; })) {
        st.fijo.dias.forEach(function (k) { st.rot[k] = st.fijo.turnos.length ? st.fijo.turnos.map(function (t) { return t.slice(); }) : [['09:00', '15:00']]; });
      }
      closePop(); render(); pop(root);
    },
    get: get,
    oldText: function () { return st.oldText; }
  };
  render();
})();