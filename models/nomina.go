package models

import (
	"database/sql"
	"errors"
	"math"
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
	Bruto         *float64   `json:"bruto"` // sueldo mensual bruto
	Neto          *float64   `json:"neto"`
	Ingreso       string     `json:"ingreso"` // YYYY-MM-DD ("" = sin capturar)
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
		ingreso     sql.NullString
		by          string
		at          time.Time
	}
	sueldos := map[string]sueldo{}
	srows, err := db.DB.Query("SELECT role, staff_id, bruto, neto, DATE_FORMAT(ingreso, '%Y-%m-%d'), updated_by, updated_at FROM nomina_sueldos")
	if err == nil {
		for srows.Next() {
			var role string
			var id int64
			var s sueldo
			if srows.Scan(&role, &id, &s.bruto, &s.neto, &s.ingreso, &s.by, &s.at) == nil {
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
			if s.ingreso.Valid {
				list[i].Ingreso = s.ingreso.String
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

// SetNominaIngreso guarda la fecha de ingreso ("" = quitarla).
func SetNominaIngreso(role string, id int64, ingreso, by string) error {
	var v any
	if ingreso != "" {
		v = ingreso
	}
	_, err := db.DB.Exec(`INSERT INTO nomina_sueldos (role, staff_id, ingreso, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE ingreso = VALUES(ingreso), updated_by = VALUES(updated_by), updated_at = VALUES(updated_at)`,
		role, id, v, by, vacNow())
	return err
}

/* ---------------- Aguinaldo ----------------
   Fórmula del Excel de Avante (se revisará la razón después). El
   MENSUAL es el sueldo NETO (es el que usan; el bruto se queda capturado
   pero no entra al cálculo):
     DIARIO    = MENSUAL / 30
     AGUINALDO = DIARIO × 0.0410958904109589 × DÍAS TRABAJADOS
   (0.0410958904109589 = 15 / 365: 15 días de aguinaldo por año.)
   Días trabajados del año: desde el 1 de enero (o la fecha de ingreso si
   entró ese año) al 31 de diciembre, máximo 365. Se pueden escribir a
   mano (faltas, incapacidades…). */

const AguinaldoFactor = 0.0410958904109589

type AguinaldoRow struct {
	Role          string   `json:"role"`
	RoleLabel     string   `json:"role_label"`
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Sucursal      string   `json:"sucursal"`
	SucursalLabel string   `json:"sucursal_label"`
	Ingreso       string   `json:"ingreso"`
	Dias          int      `json:"dias"`        // los que se usan
	DiasAuto      int      `json:"dias_auto"`   // los calculados con el ingreso
	DiasManual    bool     `json:"dias_manual"` // escritos a mano
	Mensual       *float64 `json:"mensual"`
	Diario        *float64 `json:"diario"`
	Aguinaldo     *float64 `json:"aguinaldo"`
	SinIngreso    bool     `json:"sin_ingreso"` // falta la fecha: se toma el año completo
	NoAplica      bool     `json:"no_aplica"`   // entró después de ese año
}

type AguinaldoResumen struct {
	Anio     int            `json:"anio"`
	Factor   float64        `json:"factor"`
	Items    []AguinaldoRow `json:"items"`
	Total    float64        `json:"total"`
	Mensual  float64        `json:"mensual"`
	ConMonto int            `json:"con_monto"`
}

// DiasAguinaldo: días trabajados en ese año según la fecha de ingreso.
func DiasAguinaldo(anio int, ingreso string) (int, bool) {
	ini := time.Date(anio, 1, 1, 0, 0, 0, 0, time.UTC)
	fin := time.Date(anio, 12, 31, 0, 0, 0, 0, time.UTC)
	if ingreso != "" {
		if t, err := time.Parse("2006-01-02", ingreso); err == nil {
			if t.After(fin) {
				return 0, false
			}
			if t.After(ini) {
				ini = t
			}
		}
	}
	d := int(fin.Sub(ini).Hours()/24) + 1
	if d > 365 {
		d = 365
	}
	return d, true
}

func ListAguinaldo(anio int) (*AguinaldoResumen, error) {
	staff, err := ListNomina()
	if err != nil {
		return nil, err
	}
	manual := map[string]int{}
	if rows, err := db.DB.Query("SELECT role, staff_id, dias FROM nomina_aguinaldo WHERE anio = ? AND dias IS NOT NULL", anio); err == nil {
		for rows.Next() {
			var role string
			var id int64
			var d int
			if rows.Scan(&role, &id, &d) == nil {
				manual[role+":"+itoa64(id)] = d
			}
		}
		rows.Close()
	}
	r := &AguinaldoResumen{Anio: anio, Factor: AguinaldoFactor, Items: []AguinaldoRow{}}
	for _, s := range staff {
		a := AguinaldoRow{Role: s.Role, RoleLabel: s.RoleLabel, ID: s.ID, Name: s.Name, Sucursal: s.Sucursal,
			SucursalLabel: s.SucursalLabel, Ingreso: s.Ingreso, SinIngreso: s.Ingreso == "", Mensual: s.Neto}
		dias, aplica := DiasAguinaldo(anio, s.Ingreso)
		a.DiasAuto, a.Dias, a.NoAplica = dias, dias, !aplica
		if d, ok := manual[s.Role+":"+itoa64(s.ID)]; ok {
			a.Dias, a.DiasManual = d, true
		}
		if s.Neto != nil && !a.NoAplica {
			diario := *s.Neto / 30
			ag := math.Round(diario*AguinaldoFactor*float64(a.Dias)*100) / 100
			dr := math.Round(diario*100) / 100
			a.Diario, a.Aguinaldo = &dr, &ag
			r.Total += ag
			r.Mensual += *s.Neto
			r.ConMonto++
		}
		r.Items = append(r.Items, a)
	}
	r.Total = math.Round(r.Total*100) / 100
	return r, nil
}

// SetAguinaldoDias: días trabajados a mano (nil = volver al cálculo).
func SetAguinaldoDias(anio int, role string, id int64, dias *int, by string) error {
	var v any
	if dias != nil {
		v = *dias
	}
	_, err := db.DB.Exec(`INSERT INTO nomina_aguinaldo (anio, role, staff_id, dias, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE dias = VALUES(dias), updated_by = VALUES(updated_by), updated_at = VALUES(updated_at)`,
		anio, role, id, v, by, vacNow())
	return err
}
