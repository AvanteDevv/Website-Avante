package models

import (
	"strings"

	"avante-optics/db"
)

// InvExistenciaDesc: existencia actual y descripción (para el aviso del
// límite de piezas en los conteos).
type InvExistenciaDesc struct {
	Existencia  int
	Descripcion string
}

// InvExistencias trae existencia y descripción de varios artículos en una
// sola consulta (en tandas de 500).
func InvExistencias(ids []int64) (map[int64]InvExistenciaDesc, error) {
	out := map[int64]InvExistenciaDesc{}
	for start := 0; start < len(ids); start += 500 {
		end := start + 500
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		args := make([]interface{}, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		ph := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		rows, err := db.DB.Query("SELECT id, cantidad_actual, descripcion FROM inventory_items WHERE id IN ("+ph+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var e InvExistenciaDesc
			if err := rows.Scan(&id, &e.Existencia, &e.Descripcion); err != nil {
				rows.Close()
				return nil, err
			}
			out[id] = e
		}
		rows.Close()
	}
	return out, nil
}
