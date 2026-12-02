/* =========================================================
   BOLSA DE TRABAJO (pública)
   - Buscador: filtra la lista mientras escribes (sin acentos).
   - Chips: filtra por tipo de empleo.
   - Cada vacante se abre / cierra como acordeón.
   - "Publicada hace …" a partir de la fecha de la vacante.
   ========================================================= */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  var jobs = Array.prototype.slice.call(document.querySelectorAll('.bt-job'));
  // Retraso escalonado de la animación de entrada (antes iba inline en el HTML).
  jobs.forEach(function (j, i) { j.style.setProperty('--i', i); });
  var input = $('btSearch'), clear = $('btClear'), chips = $('btChips');
  var countEl = $('btCount'), empty = $('btEmpty');
  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  var tipo = '', q = '';

  function norm(s) { return String(s || '').toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, ''); }
  jobs.forEach(function (j) { j._hay = norm(j.getAttribute('data-search')); });

  // "Publicada hoy / ayer / hace 3 días / el 4 de nov"
  var MESES = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
  jobs.forEach(function (j) {
    var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(j.getAttribute('data-fecha') || '');
    var el = j.querySelector('[data-when]');
    if (!m || !el) return;
    var d = new Date(+m[1], +m[2] - 1, +m[3]), t = new Date(); t.setHours(0, 0, 0, 0);
    var days = Math.round((t - d) / 864e5);
    el.textContent = days <= 0 ? 'Publicada hoy' : days === 1 ? 'Publicada ayer' : days < 30 ? 'Publicada hace ' + days + ' días' : 'Publicada el ' + d.getDate() + ' de ' + MESES[d.getMonth()];
  });

  function render() {
    var words = norm(q).split(/\s+/).filter(Boolean);
    var shown = 0;
    jobs.forEach(function (j) {
      var okTipo = !tipo || (' ' + j.getAttribute('data-tipos') + ' ').indexOf(' ' + tipo + ' ') !== -1;
      var okQ = words.every(function (w) { return j._hay.indexOf(w) !== -1; });
      var on = okTipo && okQ;
      var was = !j.hidden;
      j.hidden = !on;
      if (on) {
        if (!was && !reduce) { j.classList.remove('is-in'); j.style.setProperty('--j', shown); void j.offsetWidth; j.classList.add('is-in'); }
        shown++;
      }
    });
    var uno = shown === 1;
    if (countEl) countEl.textContent = shown + (uno ? ' vacante ' : ' vacantes ') + (q || tipo ? (uno ? 'encontrada' : 'encontradas') : (uno ? 'abierta' : 'abiertas'));
    if (empty) {
      empty.hidden = shown > 0;
      if (jobs.length) {
        $('btEmptyTitle').textContent = 'No hay vacantes que coincidan';
        $('btEmptyText').textContent = 'Prueba con otra palabra o quita el filtro.';
      }
    }
    if (clear) clear.hidden = !q;
  }

  if (input) {
    input.addEventListener('input', function () { q = input.value.trim(); render(); });
    input.addEventListener('keydown', function (e) { if (e.key === 'Escape') { input.value = ''; q = ''; render(); } });
  }
  if (clear) clear.addEventListener('click', function () { input.value = ''; q = ''; render(); input.focus(); });
  if (chips) chips.addEventListener('click', function (e) {
    var b = e.target.closest('.bt-chip');
    if (!b) return;
    chips.querySelectorAll('.bt-chip').forEach(function (x) { x.classList.toggle('is-on', x === b); });
    if (!reduce) { b.classList.remove('is-pop'); void b.offsetWidth; b.classList.add('is-pop'); }
    tipo = b.getAttribute('data-tipo') || '';
    render();
  });

  // Acordeón
  document.addEventListener('click', function (e) {
    var head = e.target.closest('.bt-job-head');
    if (!head) return;
    var job = head.closest('.bt-job');
    var open = !job.classList.contains('is-open');
    job.classList.toggle('is-open', open);
    head.setAttribute('aria-expanded', open ? 'true' : 'false');
  });

  // Si llegan con ?q= en la URL, ya buscado.
  try {
    var pre = new URLSearchParams(location.search).get('q');
    if (pre && input) { input.value = pre; q = pre.trim(); }
  } catch (err) {}
  if (q) render();
  // Con una sola vacante, se muestra abierta.
  if (jobs.length === 1) jobs[0].querySelector('.bt-job-head').click();
})();