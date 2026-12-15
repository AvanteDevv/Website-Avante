package models

import (
	"database/sql"
	"errors"
	"sort"
	"time"

	"avante-optics/db"
)

// NÓMINA (admin y auxiliar administrativo). Por ahora: los trabajadores de
// Admin → Trabajadores con su sueldo bruto y neto (capturados a mano) y la
// sección "Conocimiento" con los documentos de referencia (p. ej. la Ley
// Federal del Trabajo). El cálculo de la nómina se agrega después.

var ErrNominaDocNotFound = errors.New("documento no encontrado")

// Roles del equipo que aparecen en Nómina (los mismos de Trabajadores).
var nominaRoles = map[string]string{
	"admin":        "Administrador",
	"auxadmin":     "Auxiliar administrativo",
	"receptionist": "Recepción",
	"optometrist":  "Optometrista",
	"employee":     "Empleado",
}

func NominaRolValido(role string) bool { _, ok := nominaRoles[role]; return ok }

type NominaRow struct {
	Role          string     `json:"role"`
	RoleLabel     string     `json:"role_label"`
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	Sucursal      string     `json:"sucursal"`
	SucursalLabel string     `json:"sucursal_label"`
	Bruto         *float64   `json:"bruto"`
	Neto          *float64   `json:"neto"`
	UpdatedBy     string     `json:"updated_by,omitempty"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

func ListNomina() ([]NominaRow, error) {
	rows, err := db.DB.Query(`
		SELECT 'admin', id, name, email, COALESCE(sucursal, 'hermosillo') FROM admins
		UNION ALL
		SELECT 'optometrist', id, name, email, COALESCE(sucursal, 'hermosillo') FROM optometrists
		UNION ALL
		SELECT 'receptionist', id, name, email, COALESCE(sucursal, 'hermosillo') FROM receptionists
		UNION ALL
		SELECT 'employee', id, name, email, COALESCE(sucursal, 'hermosillo') FROM employees
		UNION ALL
		SELECT 'auxadmin', id, CONVERT(name USING utf8mb4) COLLATE utf8mb4_unicode_ci, CONVERT(email USING utf8mb4) COLLATE utf8mb4_unicode_ci,
			CONVERT(COALESCE(sucursal, 'hermosillo') USING utf8mb4) COLLATE utf8mb4_unicode_ci FROM aux_admins`)
	if err != nil {
		return nil, err
	}
	list := []NominaRow{}
	for rows.Next() {
		var r NominaRow
		if err := rows.Scan(&r.Role, &r.ID, &r.Name, &r.Email, &r.Sucursal); err != nil {
			rows.Close()
			return nil, err
		}
		if !SucursalValida(r.Sucursal) {
			r.Sucursal = SucursalDefault
		}
		r.SucursalLabel = SucursalLabel(r.Sucursal)
		r.RoleLabel = nominaRoles[r.Role]
		list = append(list, r)
	}
	rows.Close()

	type sueldo struct {
		bruto, neto sql.NullFloat64
		by          string
		at          time.Time
	}
	sueldos := map[string]sueldo{}
	srows, err := db.DB.Query("SELECT role, staff_id, bruto, neto, updated_by, updated_at FROM nomina_sueldos")
	if err == nil {
		for srows.Next() {
			var role string
			var id int64
			var s sueldo
			if srows.Scan(&role, &id, &s.bruto, &s.neto, &s.by, &s.at) == nil {
				sueldos[role+":"+itoa64(id)] = s
			}
		}
		srows.Close()
	}
	for i := range list {
		if s, ok := sueldos[list[i].Role+":"+itoa64(list[i].ID)]; ok {
			if s.bruto.Valid {
				v := s.bruto.Float64
				list[i].Bruto = &v
			}
			if s.neto.Valid {
				v := s.neto.Float64
				list[i].Neto = &v
			}
			at := s.at
			list[i].UpdatedBy, list[i].UpdatedAt = s.by, &at
		}
	}

	// Por sucursal, luego por nombre.
	orden := map[string]int{}
	for i, s := range Sucursales {
		orden[s.Key] = i
	}
	sort.SliceStable(list, func(i, j int) bool {
		if orden[list[i].Sucursal] != orden[list[j].Sucursal] {
			return orden[list[i].Sucursal] < orden[list[j].Sucursal]
		}
		return list[i].Name < list[j].Name
	})
	return list, nil
}

// StaffExiste: que el trabajador exista en su tabla.
func StaffExiste(role string, id int64) bool {
	tablas := map[string]string{"admin": "admins", "auxadmin": "aux_admins", "receptionist": "receptionists", "optometrist": "optometrists", "employee": "employees"}
	t, ok := tablas[role]
	if !ok {
		return false
	}
	var n int
	return db.DB.QueryRow("SELECT COUNT(*) FROM "+t+" WHERE id = ?", id).Scan(&n) == nil && n > 0
}

// SetNominaSueldo guarda el bruto y el neto (nil = sin capturar).
func SetNominaSueldo(role string, id int64, bruto, neto *float64, by string) error {
	_, err := db.DB.Exec(`INSERT INTO nomina_sueldos (role, staff_id, bruto, neto, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE bruto = VALUES(bruto), neto = VALUES(neto), updated_by = VALUES(updated_by), updated_at = VALUES(updated_at)`,
		role, id, nullF(bruto), nullF(neto), by, vacNow())
	return err
}

func nullF(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

/* ---------------- Conocimiento ---------------- */

type NominaDoc struct {
	ID          int64     `json:"id"`
	Titulo      string    `json:"titulo"`
	Descripcion string    `json:"descripcion"`
	FileKey     string    `json:"-"`
	FileNombre  string    `json:"file_nombre"`
	FileTipo    string    `json:"file_tipo"`
	FileSize    int64     `json:"file_size"`
	SubidoPor   string    `json:"subido_por"`
	CreatedAt   time.Time `json:"created_at"`
}

const nominaDocCols = "id, titulo, descripcion, file_key, file_nombre, file_tipo, file_size, subido_por, created_at"

func scanNominaDoc(s interface{ Scan(...any) error }) (*NominaDoc, error) {
	var d NominaDoc
	err := s.Scan(&d.ID, &d.Titulo, &d.Descripcion, &d.FileKey, &d.FileNombre, &d.FileTipo, &d.FileSize, &d.SubidoPor, &d.CreatedAt)
	return &d, err
}

func ListNominaDocs() ([]NominaDoc, error) {
	rows, err := db.DB.Query("SELECT " + nominaDocCols + " FROM nomina_docs ORDER BY created_at DESC, id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NominaDoc{}
	for rows.Next() {
		d, err := scanNominaDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func GetNominaDoc(id int64) (*NominaDoc, error) {
	d, err := scanNominaDoc(db.DB.QueryRow("SELECT "+nominaDocCols+" FROM nomina_docs WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return nil, ErrNominaDocNotFound
	}
	return d, err
}

func CreateNominaDoc(d NominaDoc) (*NominaDoc, error) {
	res, err := db.DB.Exec(`INSERT INTO nomina_docs (titulo, descripcion, file_key, file_nombre, file_tipo, file_size, subido_por, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, d.Titulo, d.Descripcion, d.FileKey, d.FileNombre, d.FileTipo, d.FileSize, d.SubidoPor, vacNow())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetNominaDoc(id)
}

func UpdateNominaDoc(id int64, titulo, descripcion string) error {
	res, err := db.DB.Exec("UPDATE nomina_docs SET titulo = ?, descripcion = ? WHERE id = ?", titulo, descripcion, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetNominaDoc(id); err != nil {
			return err
		}
	}
	return nil
}

func DeleteNominaDoc(id int64) (string, error) {
	d, err := GetNominaDoc(id)
	if err != nil {
		return "", err
	}
	_, err = db.DB.Exec("DELETE FROM nomina_docs WHERE id = ?", id)
	return d.FileKey, err
}
