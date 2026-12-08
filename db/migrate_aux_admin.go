package db

import "log"

// EnsureAuxAdminsTable: cuentas de "Auxiliar administrativo". Entran por el
// mismo inicio de sesión del panel y solo ven Facturación (las solicitudes
// que llegan de /facturacion). Se crean desde Admin → Trabajadores, con su
// sucursal como cualquier otra cuenta del equipo.
func EnsureAuxAdminsTable() {
	_, err := DB.Exec(`CREATE TABLE IF NOT EXISTS aux_admins (
		id            BIGINT AUTO_INCREMENT PRIMARY KEY,
		name          VARCHAR(120) NOT NULL,
		email         VARCHAR(190) NOT NULL UNIQUE,
		password_hash VARCHAR(255) NOT NULL,
		sucursal      VARCHAR(20)  NOT NULL DEFAULT 'hermosillo',
		created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB`) // sin collation fija: la misma de la base, como las demás cuentas
	if err != nil {
		log.Printf("aux_admins: no se pudo crear la tabla: %v", err)
		return
	}
	log.Println("aux_admins: tabla lista")
}
