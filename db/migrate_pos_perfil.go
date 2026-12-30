package db

import "log"

// EnsurePosClientePerfil agrega a los clientes del Punto de venta los
// datos de su perfil (los mismos de Clarito+): correo, fecha de
// nacimiento, dirección, particular o empresa (y cuál), pasatiempo y
// profesión. La "clave" del cliente ahora es su folio de miembro
// Clarito+ (vacía = no es miembro).
func EnsurePosClientePerfil() {
	cols := []struct{ col, ddl string }{
		{"correo", "VARCHAR(160) NOT NULL DEFAULT ''"},
		{"nacimiento", "VARCHAR(10) NOT NULL DEFAULT ''"},
		{"direccion", "VARCHAR(255) NOT NULL DEFAULT ''"},
		{"tipo", "VARCHAR(10) NOT NULL DEFAULT 'Particular'"},
		{"empresa", "VARCHAR(120) NOT NULL DEFAULT ''"},
		{"pasatiempo", "VARCHAR(120) NOT NULL DEFAULT ''"},
		{"profesion", "VARCHAR(120) NOT NULL DEFAULT ''"},
	}
	for _, c := range cols {
		if err := addColumnIfMissing("pos_clients", c.col, c.ddl); err != nil {
			log.Printf("pos: no se pudo agregar pos_clients.%s: %v", c.col, err)
		}
	}
	// De qué cita vino la venta (para marcar en Citas que compró).
	if err := addColumnIfMissing("pos_sales", "cita_id", "BIGINT NULL"); err != nil {
		log.Printf("pos: no se pudo agregar pos_sales.cita_id: %v", err)
	}
	// Dependientes: personas a las que un cliente les compra (hijos,
	// esposa…). Son clientes también, ligados a su titular. Y en la venta,
	// el paciente (quien usa los lentes) cuando no es el cliente que paga.
	deps := []struct{ table, col, ddl string }{
		{"pos_clients", "titular_id", "BIGINT NULL"},
		{"pos_clients", "parentesco", "VARCHAR(30) NOT NULL DEFAULT ''"},
		{"pos_sales", "paciente_id", "BIGINT NULL"},
		{"pos_sales", "paciente", "VARCHAR(120) NOT NULL DEFAULT ''"},
		{"pos_sales", "paciente_parentesco", "VARCHAR(30) NOT NULL DEFAULT ''"},
	}
	for _, c := range deps {
		if err := addColumnIfMissing(c.table, c.col, c.ddl); err != nil {
			log.Printf("pos: no se pudo agregar %s.%s: %v", c.table, c.col, err)
		}
	}
	log.Println("pos: perfil de clientes listo")
}
