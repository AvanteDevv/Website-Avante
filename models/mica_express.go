package models

import (
	"strings"

	"avante-optics/db"
)

/* =========================================================
   MICAS EXPRESS
   Las categorías con "Micas · express" (Inventario › Categorías) son de
   micas: sus artículos no llevan datos de armazón y cada uno se puede
   marcar como express (la versión urgente, con su propio precio). Al
   venderla en el Punto de venta, la venta sale como express: urgente
   para el optometrista y con la etiqueta «Express» en el laboratorio.
   ========================================================= */

// EsExpressSQL — expresión SQL (0/1): el artículo es una mica express (de
// una categoría de micas y no servicio).
func EsExpressSQL(t string) string {
	return "(" + t + ".servicio = 0 AND " + t + ".es_express = 1 AND COALESCE((SELECT ce.permite_express FROM inv_categorias ce WHERE ce.id = " + t + ".categoria_id), 0) = 1)"
}

// SetArticulosExpress marca (o desmarca) varias micas como express. Solo
// toca artículos de categorías de micas.
func SetArticulosExpress(ids []int64, on bool) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := []interface{}{on}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := db.DB.Exec(`UPDATE inventory_items i JOIN inv_categorias c ON c.id = i.categoria_id
		SET i.es_express = ?
		WHERE c.permite_express = 1 AND i.servicio = 0 AND i.id IN (`+ph+`)`, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// SetInvCategoriaExpress prende/apaga "Micas · express" en una categoría.
// Al apagarla, sus artículos dejan de contar como express (EsExpressSQL).
func SetInvCategoriaExpress(id int64, on bool) error {
	res, err := db.DB.Exec("UPDATE inv_categorias SET permite_express = ? WHERE id = ?", on, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var k int
		if db.DB.QueryRow("SELECT COUNT(*) FROM inv_categorias WHERE id = ?", id).Scan(&k) == nil && k == 0 {
			return ErrInvCatNotFound
		}
	}
	return nil
}
