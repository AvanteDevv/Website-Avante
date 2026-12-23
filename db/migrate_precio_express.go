package db

import "log"

// EnsurePrecioExpress — lente express con precio (Punto de venta):
//   - inv_categorias.permite_express: la categoría (MICAS) admite express.
//   - inventory_items.precio_express: lo que cuesta hacer esa mica express
//     (0 = no se puede hacer express).
//   - pos_sale_items.cargo_express: el renglón "Express · …" que se agrega
//     a la venta junto a la mica (sin artículo de inventario).
//
// La primera vez, las categorías que se llaman MICA… quedan con express
// activado (se puede apagar en Inventario › Categorías).
func EnsurePrecioExpress() {
	var n int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'inv_categorias' AND COLUMN_NAME = 'permite_express'`).Scan(&n); err != nil {
		log.Printf("precio express: %v", err)
		return
	}
	nueva := n == 0
	if err := addColumnIfMissing("inv_categorias", "permite_express", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		log.Printf("precio express: columna inv_categorias.permite_express: %v", err)
		return
	}
	if nueva {
		if res, err := DB.Exec("UPDATE inv_categorias SET permite_express = 1 WHERE UPPER(nombre) LIKE 'MICA%'"); err == nil {
			k, _ := res.RowsAffected()
			log.Printf("precio express: %d categoría(s) MICA… con express activado", k)
		}
	}
	if err := addColumnIfMissing("inventory_items", "precio_express", "DECIMAL(10,2) NOT NULL DEFAULT 0"); err != nil {
		log.Printf("precio express: columna inventory_items.precio_express: %v", err)
	}
	if err := addColumnIfMissing("pos_sale_items", "cargo_express", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		log.Printf("precio express: columna pos_sale_items.cargo_express: %v", err)
	}
}
