package db

import "log"

// EnsureNominaTables: Nómina (admin y auxiliar administrativo).
//   - nomina_sueldos: sueldo bruto y neto de cada trabajador (los de
//     Admin → Trabajadores; la llave es su rol + id). Por ahora se capturan
//     a mano; el cálculo de la nómina se agrega después.
//   - nomina_docs: "Conocimiento": los documentos de donde se sacan las
//     reglas (p. ej. la Ley Federal del Trabajo). El archivo va al
//     almacenamiento (S3), aquí solo sus datos.
func EnsureNominaTables() {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS nomina_sueldos (
			role        VARCHAR(20)   NOT NULL,
			staff_id    BIGINT        NOT NULL,
			bruto       DECIMAL(12,2) NULL,
			neto        DECIMAL(12,2) NULL,
			updated_by  VARCHAR(120)  NOT NULL DEFAULT '',
			updated_at  DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (role, staff_id)
		) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS nomina_docs (
			id          BIGINT AUTO_INCREMENT PRIMARY KEY,
			titulo      VARCHAR(200)  NOT NULL,
			descripcion VARCHAR(1000) NOT NULL DEFAULT '',
			file_key    VARCHAR(300)  NOT NULL,
			file_nombre VARCHAR(255)  NOT NULL DEFAULT '',
			file_tipo   VARCHAR(120)  NOT NULL DEFAULT '',
			file_size   BIGINT        NOT NULL DEFAULT 0,
			subido_por  VARCHAR(120)  NOT NULL DEFAULT '',
			created_at  DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB`,
	}
	stmts = append(stmts,
		// Días trabajados del aguinaldo escritos a mano (faltas, incapacidades…);
		// si no hay, se calculan con la fecha de ingreso.
		`CREATE TABLE IF NOT EXISTS nomina_aguinaldo (
			anio        INT          NOT NULL,
			role        VARCHAR(20)  NOT NULL,
			staff_id    BIGINT       NOT NULL,
			dias        INT          NULL,
			updated_by  VARCHAR(120) NOT NULL DEFAULT '',
			updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (anio, role, staff_id)
		) ENGINE=InnoDB`)
	for _, s := range stmts {
		if _, err := DB.Exec(s); err != nil {
			log.Printf("nómina: no se pudo crear la tabla: %v", err)
			return
		}
	}
	// Fecha de ingreso (para el aguinaldo y la antigüedad).
	if err := addColumnIfMissing("nomina_sueldos", "ingreso", "DATE NULL AFTER neto"); err != nil {
		log.Printf("nómina: columna ingreso: %v", err)
	}
	log.Println("nómina: tablas listas")
}
