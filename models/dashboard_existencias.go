package models

import (
	"sort"
	"strings"

	"avante-optics/db"
)

// dashExistencias: cuánto hay HOY de cada tipo de armazón, material,
// lente (mica), color y marca (pestaña Inventario del Dashboard). Solo
// artículos que no son servicio y tienen piezas. Antes era "Existencia por
// departamento", pero los departamentos ya no se usan.
func dashExistencias(v *DashInventario) {
	nombreTipo := map[string]string{}
	if rows, err := db.DB.Query(`SELECT slug, nombre FROM tryon_estilos`); err == nil {
		for rows.Next() {
			var s, n string
			if rows.Scan(&s, &n) == nil {
				nombreTipo[s] = n
			}
		}
		rows.Close()
	}
	hexColor := map[string]string{}
	if rows, err := db.DB.Query(`SELECT nombre, hex FROM inv_colores`); err == nil {
		for rows.Next() {
			var n, h string
			if rows.Scan(&n, &h) == nil {
				hexColor[strings.ToLower(n)] = h
			}
		}
		rows.Close()
	}

	type acc struct {
		label, hex string
		piezas     float64
		modelos    float64
	}
	groups := map[string]map[string]*acc{"cat": {}, "tipo": {}, "mat": {}, "lente": {}, "color": {}, "marca": {}}
	add := func(g, key, label string, piezas float64) {
		k := strings.ToLower(strings.TrimSpace(key))
		a := groups[g][k]
		if a == nil {
			a = &acc{label: label}
			groups[g][k] = a
		}
		a.piezas += piezas
		a.modelos++
	}

	rows, err := db.DB.Query(`SELECT COALESCE(i.tipo_armazon, ''), COALESCE(i.materiales, ''), COALESCE(i.mica_tipo, ''),
			COALESCE(i.color_principal, ''), COALESCE(i.marca, ''), i.cantidad_actual, COALESCE(c.nombre, '')
		FROM inventory_items i LEFT JOIN inv_categorias c ON c.id = i.categoria_id
		WHERE i.servicio = 0 AND i.cantidad_actual > 0`)
	if err != nil {
		return
	}
	for rows.Next() {
		var tipo, mats, mica, color, marca, cat string
		var n float64
		if rows.Scan(&tipo, &mats, &mica, &color, &marca, &n, &cat) != nil {
			continue
		}
		if cat = strings.TrimSpace(cat); cat == "" {
			add("cat", "", "Sin categoría", n)
		} else {
			add("cat", cat, cat, n)
		}
		tipo, color, marca = strings.TrimSpace(tipo), strings.TrimSpace(color), strings.TrimSpace(marca)
		if tipo == "" {
			add("tipo", "", "Sin tipo", n)
		} else if nm := nombreTipo[tipo]; nm != "" {
			add("tipo", tipo, nm, n)
		} else {
			add("tipo", tipo, tipo, n)
		}
		any := false
		seen := map[string]bool{}
		for _, m := range strings.Split(mats, ",") {
			m = strings.TrimSpace(m)
			if m == "" || seen[strings.ToLower(m)] {
				continue
			}
			seen[strings.ToLower(m)] = true
			any = true
			add("mat", m, m, n)
		}
		if !any {
			add("mat", "", "Sin material", n)
		}
		switch mica {
		case "oftalmico":
			add("lente", mica, "Oftálmico", n)
		case "sol":
			add("lente", mica, "De sol", n)
		case "":
			add("lente", "", "Sin especificar", n)
		default:
			add("lente", mica, mica, n)
		}
		if color == "" {
			add("color", "", "Sin color", n)
		} else {
			add("color", color, color, n)
			if a := groups["color"][strings.ToLower(color)]; a != nil && a.hex == "" {
				a.hex = hexColor[strings.ToLower(color)]
			}
		}
		if marca == "" {
			add("marca", "", "Sin marca", n)
		} else {
			add("marca", marca, marca, n)
		}
	}
	rows.Close()

	list := func(g string, limit int) []DashItem {
		out := []DashItem{}
		for k, a := range groups[g] {
			out = append(out, DashItem{K: k, Label: a.label, N: a.piezas, M: a.modelos, Extra: a.hex})
		}
		sort.SliceStable(out, func(i, j int) bool {
			// "Sin …" al final; lo demás de más a menos piezas
			si, sj := out[i].K == "", out[j].K == ""
			if si != sj {
				return sj
			}
			if out[i].N != out[j].N {
				return out[i].N > out[j].N
			}
			return out[i].Label < out[j].Label
		})
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		return out
	}
	v.PorCategoria = list("cat", 0)
	v.PorTipo = list("tipo", 0)
	v.PorMaterial = list("mat", 0)
	v.PorLente = list("lente", 0)
	v.PorColor = list("color", 0)
	v.PorMarca = list("marca", 12)
}
