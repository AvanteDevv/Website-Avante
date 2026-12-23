package db

import "log"

// EnsureMicaExpress — micas y servicio express:
//   - inv_categorias.permite_express: la categoría es de micas (sus
//     artículos no llevan datos de armazón y en el Punto de venta pueden
//     llevar el servicio express).
//   - pos_sale_items.cargo_express: el renglón "SERVICIO EXPRESS" que se
//     agrega a la venta debajo de la mica (sin artículo de inventario).
//     Su precio y si está disponible se ponen en Inventario › Artículos
//     → botón Express (tabla settings).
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
	if err := addColumnIfMissing("pos_sale_items", "cargo_express", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		log.Printf("mica express: columna pos_sale_items.cargo_express: %v", err)
	}
}
