package models

import (
	"errors"
	"strings"

	"avante-optics/db"
)

// SUCURSALES: cada cuenta del equipo (admin, recepción, optometría y
// empleados) pertenece a una sucursal. La columna "sucursal" la agrega
// db.EnsureStaffSucursal; por defecto es Hermosillo.

type Sucursal struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

var Sucursales = []Sucursal{
	{"hermosillo", "Hermosillo"},
	{"nogales", "Nogales"},
	{"empalme", "Empalme"},
}

const SucursalDefault = "hermosillo"

var ErrSucursalInvalida = errors.New("sucursal no válida")

// staffSucursalTables: rol → tabla de la cuenta.
var staffSucursalTables = map[string]string{
	"admin":        "admins",
	"receptionist": "receptionists",
	"optometrist":  "optometrists",
	"employee":     "employees",
	"auxadmin":     "aux_admins",
}

// SucursalValida dice si la clave es una de las sucursales.
func SucursalValida(k string) bool {
	for _, s := range Sucursales {
		if s.Key == k {
			return true
		}
	}
	return false
}

// SucursalLabel: "nogales" → "Nogales" (vacío o desconocida → Hermosillo).
func SucursalLabel(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	for _, s := range Sucursales {
		if s.Key == k {
			return s.Label
		}
	}
	return "Hermosillo"
}

// RolTieneSucursal: solo las cuentas del equipo llevan sucursal.
func RolTieneSucursal(role string) bool { _, ok := staffSucursalTables[role]; return ok }

// StaffSucursal regresa la clave de la sucursal de una cuenta del equipo
// ("" si el rol no lleva sucursal).
func StaffSucursal(role string, id int64) string {
	t, ok := staffSucursalTables[role]
	if !ok || id <= 0 {
		return ""
	}
	var s string
	if err := db.DB.QueryRow("SELECT COALESCE(sucursal, '') FROM "+t+" WHERE id = ?", id).Scan(&s); err != nil || s == "" {
		return SucursalDefault
	}
	return s
}

// SetStaffSucursal cambia la sucursal de una cuenta del equipo.
func SetStaffSucursal(role string, id int64, suc string) error {
	t, ok := staffSucursalTables[role]
	if !ok {
		return nil
	}
	if !SucursalValida(suc) {
		return ErrSucursalInvalida
	}
	_, err := db.DB.Exec("UPDATE "+t+" SET sucursal = ? WHERE id = ?", suc, id)
	return err
}

// SetStaffSucursalByEmail: igual, pero ubicando la cuenta por su correo
// (recién creada, cuando todavía no se tiene el id a la mano).
func SetStaffSucursalByEmail(role, email, suc string) error {
	t, ok := staffSucursalTables[role]
	if !ok {
		return nil
	}
	if !SucursalValida(suc) {
		return ErrSucursalInvalida
	}
	_, err := db.DB.Exec("UPDATE "+t+" SET sucursal = ? WHERE email = ?", suc, email)
	return err
}
