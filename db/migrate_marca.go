package db

import "log"

// EnsureMarcaTable: imágenes de marca que el admin cambia desde
// /admin/configuracion (por ahora solo "logo-panel": el logo del
// sidebar de todos los roles del panel y del inicio de sesión).
// Se guardan en la base de datos —son pocas y ligeras (≤ 2 MB)— para
// no depender del bucket.
func EnsureMarcaTable() {
	_, err := DB.Exec(`CREATE TABLE IF NOT EXISTS marca_assets (
		clave      VARCHAR(40) PRIMARY KEY,
		tipo       VARCHAR(60) NOT NULL,
		data       MEDIUMBLOB NOT NULL,
		updated_by VARCHAR(120) NOT NULL DEFAULT '',
		updated_at DATETIME NOT NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
	if err != nil {
		log.Printf("marca: no se pudo crear la tabla: %v", err)
		return
	}
	log.Println("marca: tabla lista")
}
