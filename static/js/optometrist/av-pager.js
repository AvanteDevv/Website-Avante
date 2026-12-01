/* =========================================================
   AV-PAGER — paginación de las listas de Optometría (la misma
   barra de Historial clínico: "Mostrando 1–20 de 119" · flechas ·
   "Página 1 de 6").

   Uso:
     var pager = AvPager.create(contenedor, { size: 20, onChange: render });
     var visibles = pager.slice(lista);   // la página actual (y pinta la barra)
     pager.reset();                        // al buscar o filtrar: vuelve a la 1
   ========================================================= */
window.AvPager = (function(){
  var PREV = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="15 18 9 12 15 6"></polyline></svg>';
  var NEXT = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"></polyline></svg>';

  function create(mount, opts){
    opts = opts || {};
    var size = opts.size || 20, page = 0, total = 0;
    var el = document.createElement('div');
    el.className = 'av-pager';
    el.hidden = true;
    el.innerHTML =
      '<span class="av-pager-count"></span>' +
      '<div class="av-pager-nav">' +
        '<button type="button" class="av-page-arrow" data-dir="-1" aria-label="Página anterior">' + PREV + '</button>' +
        '<span class="av-page-current"></span>' +
        '<button type="button" class="av-page-arrow" data-dir="1" aria-label="Página siguiente">' + NEXT + '</button>' +
      '</div><span></span>';
    mount.appendChild(el);
    var countEl = el.querySelector('.av-pager-count');
    var curEl = el.querySelector('.av-page-current');
    var prev = el.querySelector('[data-dir="-1"]');
    var next = el.querySelector('[data-dir="1"]');

    el.addEventListener('click', function(e){
      var b = e.target.closest('.av-page-arrow');
      if (!b || b.disabled) return;
      var dir = Number(b.getAttribute('data-dir'));
      page += dir;
      curEl.classList.remove('is-next', 'is-prev'); void curEl.offsetWidth;
      curEl.classList.add(dir > 0 ? 'is-next' : 'is-prev');
      if (opts.onChange) opts.onChange(dir);
      // Que la lista quede a la vista al cambiar de página.
      var top = (opts.scrollTo || mount).getBoundingClientRect().top;
      if (top < 0) window.scrollBy({ top: top - 90, behavior: 'smooth' });
    });

    function slice(list){
      total = list.length;
      var pages = Math.max(1, Math.ceil(total / size));
      if (page > pages - 1) page = pages - 1;
      if (page < 0) page = 0;
      var from = page * size, to = Math.min(total, from + size);
      el.hidden = total <= size;
      countEl.textContent = total ? 'Mostrando ' + (from + 1) + '–' + to + ' de ' + total : '';
      curEl.textContent = 'Página ' + (page + 1) + ' de ' + pages;
      prev.disabled = page <= 0;
      next.disabled = page >= pages - 1;
      return list.slice(from, to);
    }
    return { slice: slice, reset: function(){ page = 0; }, el: el };
  }
  return { create: create };
})();