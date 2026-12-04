package db

import "log"

// EnsureAvisosHTMLColumn agrega a los avisos del equipo la columna del
// mensaje con formato (editor de texto en /admin/comunicacion). La columna
// "body" sigue guardando el texto plano (campanita, toasts y respaldo).
func EnsureAvisosHTMLColumn() {
	if err := addColumnIfMissing("staff_announcements", "body_html", "MEDIUMTEXT NULL AFTER body"); err != nil {
		log.Printf("avisos: columna body_html: %v", err)
	}
}
