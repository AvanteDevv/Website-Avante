package models

import (
	"strings"

	"avante-optics/db"
)

/* =========================================================
   PRECIO EXPRESS DE LAS MICAS
   Las categorías con "Permite lente express" (Inventario › Categorías)
   dejan ponerle a cada artículo su precio express. En el Punto de venta,
   al prender ⚡ Lente express en esa mica se agrega el cobro aparte.
   ========================================================= */

type MicaExpress struct {
	ID            int64   `json:"id"`
	Clave         string  `json:"clave"`
	Descripcion   string  `json:"descripcion"`
	Marca         string  `json:"marca"`
	CategoriaID   int64   `json:"categoria_id"`
	Categoria     string  `json:"categoria"`
	MicaTipo      string  `json:"mica_tipo"`
	Precio        float64 `json:"precio"`
	PrecioExpress float64 `json:"precio_express"`
	Existencia    int     `json:"existencia"`
}

type CategoriaExpress struct {
	ID     int64  `json:"id"`
	Nombre string `json:"nombre"`
}

// ListMicasExpress: las categorías con express activado y sus artículos
// (sin servicios).
func ListMicasExpress() ([]CategoriaExpress, []MicaExpress, error) {
	cats := []CategoriaExpress{}
	rows, err := db.DB.Query("SELECT id, nombre FROM inv_categorias WHERE permite_express = 1 ORDER BY nombre")
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var c CategoriaExpress
		if rows.Scan(&c.ID, &c.Nombre) == nil {
			cats = append(cats, c)
		}
	}
	rows.Close()
	items := []MicaExpress{}
	if len(cats) == 0 {
		return cats, items, nil
	}
	rows, err = db.DB.Query(`SELECT i.id, COALESCE(i.clave, ''), i.descripcion, COALESCE(i.marca, ''), i.categoria_id, c.nombre,
			COALESCE(i.mica_tipo, ''), i.precio_venta, i.precio_express, i.cantidad_actual
		FROM inventory_items i JOIN inv_categorias c ON c.id = i.categoria_id
		WHERE c.permite_express = 1 AND i.servicio = 0
		ORDER BY i.descripcion, i.id`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m MicaExpress
		if err := rows.Scan(&m.ID, &m.Clave, &m.Descripcion, &m.Marca, &m.CategoriaID, &m.Categoria,
			&m.MicaTipo, &m.Precio, &m.PrecioExpress, &m.Existencia); err != nil {
			return nil, nil, err
		}
		items = append(items, m)
	}
	return cats, items, rows.Err()
}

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
