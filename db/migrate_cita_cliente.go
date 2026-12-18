package db

import "log"

// EnsureCitaCliente agrega appointments.client_id: el cliente del Punto de
// venta (pos_clients) al que pertenece la cita. Así un cliente que vuelve
// cada año (o cada pocos meses) es el mismo cliente en todas sus citas y
// no un "cliente nuevo" cada vez. NULL = la cita todavía no se liga.
//
// Regresa true la primera vez (cuando acaba de crear la columna), para que
// main ligue las citas anteriores (models.BackfillCitaClientes).
func EnsureCitaCliente() bool {
	var n int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'appointments' AND COLUMN_NAME = 'client_id'`).Scan(&n); err != nil {
		log.Printf("citas: no se pudo revisar appointments.client_id: %v", err)
		return false
	}
	if n > 0 {
		return false
	}
	if _, err := DB.Exec("ALTER TABLE appointments ADD COLUMN client_id BIGINT NULL, ADD INDEX idx_appt_client (client_id)"); err != nil {
		log.Printf("citas: no se pudo agregar appointments.client_id: %v", err)
		return false
	}
	log.Println("citas: columna appointments.client_id lista")
	return true
}
