package db

import "log"

// EnsureStaffSucursal agrega la columna "sucursal" a las cuentas del
// equipo (admins, recepción, optometría y empleados): hermosillo,
// nogales o empalme. Las cuentas que ya existían quedan en Hermosillo
// (el valor por defecto). Se llama al arrancar.
func EnsureStaffSucursal() {
	for _, t := range []string{"admins", "receptionists", "optometrists", "employees"} {
		var exists int
		if err := DB.QueryRow(`SELECT COUNT(*) FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?`, t).Scan(&exists); err != nil || exists == 0 {
			continue
		}
		if err := addColumnIfMissing(t, "sucursal", "VARCHAR(20) NOT NULL DEFAULT 'hermosillo'"); err != nil {
			log.Printf("sucursal: no se pudo agregar %s.sucursal: %v", t, err)
		}
	}
}
