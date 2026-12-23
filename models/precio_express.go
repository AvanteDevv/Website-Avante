package models

import (
	"strings"

	"avante-optics/db"
)

/* =========================================================
   PRECIO EXPRESS DE LAS MICAS
   Las categorías con "Permite lente express" (Inventario › Categorías)
   dejan ponerle a cada artículo su precio express (al editarlo, o a
   varios a la vez desde Artículos). En el Punto de venta, al prender
   ⚡ Lente express en esa mica se agrega el cobro aparte.
   ========================================================= */

// SetPreciosExpress pone el mismo precio express a varios artículos (0 =
// ya no se pueden hacer express). Solo toca los de categorías con express.
func SetPreciosExpress(ids []int64, precio float64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := []interface{}{round2(precio)}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := db.DB.Exec(`UPDATE inventory_items i JOIN inv_categorias c ON c.id = i.categoria_id
		SET i.precio_express = ?
		WHERE c.permite_express = 1 AND i.servicio = 0 AND i.id IN (`+ph+`)`, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// SetInvCategoriaExpress prende/apaga "Permite lente express" en una
// categoría. Al apagarla, los precios express de sus artículos se quedan
// guardados pero ya no se usan (PrecioExpressSQL).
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
