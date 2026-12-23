package db

import "log"

// EnsureMicaExpress — micas express:
//   - inv_categorias.permite_express: la categoría es de micas (sus
//     artículos no llevan datos de armazón y se pueden marcar express).
//   - inventory_items.es_express: esa mica es la versión express (urgente).
//     Su precio es el normal; al venderla, la venta sale como express.
//
// La primera vez, las categorías que se llaman MICA… quedan activadas
// (se puede cambiar en Inventario › Categorías).
func EnsureMicaExpress() {
	var n int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'inv_categorias' AND COLUMN_NAME = 'permite_express'`).Scan(&n); err != nil {
		log.Printf("mica express: %v", err)
		return
	}
	nueva := n == 0
	if err := addColumnIfMissing("inv_categorias", "permite_express", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		log.Printf("mica express: columna inv_categorias.permite_express: %v", err)
		return
	}
	if nueva {
		if res, err := DB.Exec("UPDATE inv_categorias SET permite_express = 1 WHERE UPPER(nombre) LIKE 'MICA%'"); err == nil {
			k, _ := res.RowsAffected()
			log.Printf("mica express: %d categoría(s) MICA… activadas", k)
		}
	}
	if err := addColumnIfMissing("inventory_items", "es_express", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		log.Printf("mica express: columna inventory_items.es_express: %v", err)
	}
}
