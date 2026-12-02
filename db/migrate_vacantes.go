package db

import "log"

// EnsureVacantesTable crea la tabla de la Bolsa de trabajo: las vacantes
// que el admin publica en /admin/vacantes y que se ven en
// /bolsa-de-trabajo. Se llama al arrancar.
func EnsureVacantesTable() {
	_, err := DB.Exec(`CREATE TABLE IF NOT EXISTS vacantes (
		id             BIGINT AUTO_INCREMENT PRIMARY KEY,
		titulo         VARCHAR(160) NOT NULL,
		descripcion    TEXT NOT NULL,
		sucursal       VARCHAR(20)  NOT NULL DEFAULT 'hermosillo',
		tipos          VARCHAR(120) NOT NULL DEFAULT '',
		salario_min    DECIMAL(12,2) NOT NULL DEFAULT 0,
		salario_max    DECIMAL(12,2) NOT NULL DEFAULT 0,
		salario_periodo VARCHAR(12) NOT NULL DEFAULT 'mensual',
		salario_oculto TINYINT(1)  NOT NULL DEFAULT 0,
		horario_tipo   VARCHAR(12)  NOT NULL DEFAULT 'fijo',
		horario_texto  VARCHAR(160) NOT NULL DEFAULT '',
		publicada      TINYINT(1)  NOT NULL DEFAULT 1,
		created_by     VARCHAR(120) NOT NULL DEFAULT '',
		created_at     DATETIME NOT NULL,
		updated_at     DATETIME NOT NULL,
		INDEX idx_vac_pub (publicada, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
	if err != nil {
		log.Printf("vacantes: no se pudo crear la tabla: %v", err)
		return
	}
	log.Println("vacantes: tabla lista")
}
