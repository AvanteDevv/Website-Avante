package db

import "log"

// EnsureLabStock — inventario propio del laboratorio (aparte del de la
// tienda):
//   - lab_opciones: el catálogo (materiales, tipos de lente, tratamientos,
//     marcas, tintes, polarizados) que se elige al dar de alta el stock.
//   - lab_stock: lo que tiene el laboratorio: micas terminadas y bases
//     (semiterminados), con su cantidad y su mínimo.
//
// La primera vez se llena con lo que se recopiló del laboratorio. Por
// ahora solo se alimenta a mano: todavía no se descuenta al hacer un
// trabajo ni se hacen pedidos a la distribuidora.
func EnsureLabStock() {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS lab_opciones (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			grupo VARCHAR(20) NOT NULL,
			nombre VARCHAR(80) NOT NULL,
			orden INT NOT NULL DEFAULT 0,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uq_lab_opcion (grupo, nombre)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS lab_stock (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			tipo VARCHAR(12) NOT NULL,
			material VARCHAR(80) NOT NULL DEFAULT '',
			tipo_lente VARCHAR(80) NOT NULL DEFAULT '',
			tratamiento VARCHAR(80) NOT NULL DEFAULT '',
			marca VARCHAR(80) NOT NULL DEFAULT '',
			esfera DECIMAL(5,2) NULL,
			cilindro DECIMAL(5,2) NULL,
			curva_base DECIMAL(4,2) NULL,
			cantidad INT NOT NULL DEFAULT 0,
			minimo INT NOT NULL DEFAULT 0,
			notas VARCHAR(255) NOT NULL DEFAULT '',
			updated_by VARCHAR(120) NOT NULL DEFAULT '',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_lab_stock_tipo (tipo)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
	for _, s := range stmts {
		if _, err := DB.Exec(s); err != nil {
			log.Printf("laboratorio: inventario: %v", err)
			return
		}
	}
	var n int
	if DB.QueryRow("SELECT COUNT(*) FROM lab_opciones").Scan(&n) == nil && n == 0 {
		seed := map[string][]string{
			"material":    {"CR39", "Policarbonato", "High index 1.56", "High index 1.60", "High index 1.67", "Trivex"},
			"tipo_lente":  {"Visión sencilla", "Bifocal", "Progresivo"},
			"tratamiento": {"Blanco", "Antirreflejante convencional", "Antirreflejante blue", "Fotocromático", "Fotocromático con antirreflejante"},
			"tinte":       {"Negro", "Gris", "Café", "Amarillo", "Verde G15", "Rosa", "Azul", "Rojo", "Naranja", "Combinado"},
			"polarizado":  {"Gris", "Café", "Verde", "Espejeado"},
		}
		for g, list := range seed {
			for i, nom := range list {
				if _, err := DB.Exec("INSERT IGNORE INTO lab_opciones (grupo, nombre, orden) VALUES (?, ?, ?)", g, nom, i+1); err != nil {
					log.Printf("laboratorio: catálogo: %v", err)
				}
			}
		}
		log.Println("laboratorio: catálogo del inventario precargado")
	}
	if DB.QueryRow("SELECT COUNT(*) FROM lab_stock").Scan(&n) == nil && n == 0 {
		type fila struct{ tipo, material, lente, trat string }
		for _, f := range []fila{
			{"terminado", "CR39", "Visión sencilla", "Blanco"},
			{"terminado", "CR39", "Visión sencilla", "Antirreflejante convencional"},
			{"terminado", "CR39", "Visión sencilla", "Fotocromático"},
			{"terminado", "CR39", "Visión sencilla", "Fotocromático con antirreflejante"},
			{"base", "CR39", "Visión sencilla", "Blanco"},
			{"base", "CR39", "Bifocal", "Blanco"},
			{"base", "CR39", "Progresivo", "Blanco"},
		} {
			if _, err := DB.Exec("INSERT INTO lab_stock (tipo, material, tipo_lente, tratamiento, updated_by) VALUES (?, ?, ?, ?, 'Sistema')",
				f.tipo, f.material, f.lente, f.trat); err != nil {
				log.Printf("laboratorio: stock inicial: %v", err)
			}
		}
	}
}
