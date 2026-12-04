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
	// Descripción con formato (editor de texto del admin). La columna
	// "descripcion" sigue guardando el texto plano (búsqueda y respaldo).
	if err := addColumnIfMissing("vacantes", "descripcion_html", "MEDIUMTEXT NULL AFTER descripcion"); err != nil {
		log.Printf("vacantes: columna descripcion_html: %v", err)
	}
	log.Println("vacantes: tabla lista")
	EnsurePostulacionesTable()
}

// EnsurePostulacionesTable: las personas que se postulan por correo desde
// /bolsa-de-trabajo/:id (con su CV). Se ven en /admin/vacantes → Postulaciones.
// vacante_titulo se guarda aparte para no perder a qué puesto se postuló si
// la vacante se borra después.
func EnsurePostulacionesTable() {
	_, err := DB.Exec(`CREATE TABLE IF NOT EXISTS postulaciones (
		id             BIGINT AUTO_INCREMENT PRIMARY KEY,
		vacante_id     BIGINT NOT NULL DEFAULT 0,
		vacante_titulo VARCHAR(160) NOT NULL DEFAULT '',
		sucursal       VARCHAR(20)  NOT NULL DEFAULT '',
		nombre         VARCHAR(120) NOT NULL,
		correo         VARCHAR(160) NOT NULL,
		telefono       VARCHAR(20)  NOT NULL DEFAULT '',
		mensaje        TEXT NOT NULL,
		cv_key         VARCHAR(255) NOT NULL DEFAULT '',
		cv_nombre      VARCHAR(160) NOT NULL DEFAULT '',
		cv_tipo        VARCHAR(120) NOT NULL DEFAULT '',
		cv_size        INT NOT NULL DEFAULT 0,
		estado         VARCHAR(12)  NOT NULL DEFAULT 'nueva',
		correo_enviado TINYINT(1)   NOT NULL DEFAULT 0,
		created_at     DATETIME NOT NULL,
		updated_at     DATETIME NOT NULL,
		INDEX idx_post_vac (vacante_id, created_at),
		INDEX idx_post_estado (estado, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
	if err != nil {
		log.Printf("postulaciones: no se pudo crear la tabla: %v", err)
		return
	}
	log.Println("postulaciones: tabla lista")
}
