package db

import "log"

// EnsureSettingsTable: tabla clave-valor de ajustes generales (horario de
// citas, límite de piezas del inventario, …). En producción ya existe;
// esto solo la crea en una base nueva.
func EnsureSettingsTable() {
	_, err := DB.Exec("CREATE TABLE IF NOT EXISTS settings (`key` VARCHAR(50) PRIMARY KEY, value VARCHAR(255) NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci")
	if err != nil {
		log.Printf("settings: no se pudo crear la tabla: %v", err)
	}
}
