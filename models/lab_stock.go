package models

import (
	"database/sql"
	"errors"
	"strings"

	"avante-optics/db"
)

/* =========================================================
   INVENTARIO DEL LABORATORIO
   Aparte del de la tienda. Micas terminadas y bases (semiterminados),
   con su cantidad y su mínimo, y el catálogo de donde se eligen
   (materiales, tipos de lente, tratamientos, marcas, tintes,
   polarizados). Por ahora se alimenta a mano: todavía no se descuenta al
   hacer un trabajo ni se hacen pedidos a la distribuidora.
   ========================================================= */

var (
	ErrLabStockNoExiste  = errors.New("ese producto del laboratorio ya no existe")
	ErrLabOpcionDup      = errors.New("esa opción ya está en el catálogo")
	ErrLabOpcionInvalida = errors.New("opción inválida")
)

// LabGrupos: los grupos del catálogo, en el orden en que se muestran.
var LabGrupos = []string{"material", "tipo_lente", "tratamiento", "marca", "tinte", "polarizado"}

func labGrupoValido(g string) bool {
	for _, x := range LabGrupos {
		if x == g {
			return true
		}
	}
	return false
}

type LabOpcion struct {
	ID     int64  `json:"id"`
	Grupo  string `json:"grupo"`
	Nombre string `json:"nombre"`
	Orden  int    `json:"orden"`
}

type LabStock struct {
	ID          int64    `json:"id"`
	Tipo        string   `json:"tipo"` // terminado | base
	Material    string   `json:"material"`
	TipoLente   string   `json:"tipo_lente"`
	Tratamiento string   `json:"tratamiento"`
	Marca       string   `json:"marca"`
	Esfera      *float64 `json:"esfera"`
	Cilindro    *float64 `json:"cilindro"`
	CurvaBase   *float64 `json:"curva_base"`
	Cantidad    int      `json:"cantidad"`
	Minimo      int      `json:"minimo"`
	Notas       string   `json:"notas"`
	UpdatedBy   string   `json:"updated_by"`
	UpdatedAt   string   `json:"updated_at"`
}

func ListLabOpciones() ([]LabOpcion, error) {
	rows, err := db.DB.Query("SELECT id, grupo, nombre, orden FROM lab_opciones ORDER BY grupo, orden, nombre")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LabOpcion{}
	for rows.Next() {
		var o LabOpcion
		if err := rows.Scan(&o.ID, &o.Grupo, &o.Nombre, &o.Orden); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func AddLabOpcion(grupo, nombre string) (*LabOpcion, error) {
	grupo, nombre = strings.TrimSpace(grupo), strings.Join(strings.Fields(nombre), " ")
	if !labGrupoValido(grupo) || nombre == "" || len([]rune(nombre)) > 80 {
		return nil, ErrLabOpcionInvalida
	}
	var dup int
	if db.DB.QueryRow("SELECT COUNT(*) FROM lab_opciones WHERE grupo = ? AND LOWER(nombre) = LOWER(?)", grupo, nombre).Scan(&dup) == nil && dup > 0 {
		return nil, ErrLabOpcionDup
	}
	res, err := db.DB.Exec(`INSERT INTO lab_opciones (grupo, nombre, orden)
		SELECT ?, ?, COALESCE(MAX(orden), 0) + 1 FROM lab_opciones WHERE grupo = ?`, grupo, nombre, grupo)
	if err != nil {
		if strings.Contains(err.Error(), "Duplicate") {
			return nil, ErrLabOpcionDup
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	o := &LabOpcion{ID: id, Grupo: grupo, Nombre: nombre}
	_ = db.DB.QueryRow("SELECT orden FROM lab_opciones WHERE id = ?", id).Scan(&o.Orden)
	return o, nil
}

// DeleteLabOpcion quita una opción del catálogo. Lo que ya está en el
// stock con ese nombre se queda como está (el texto se guardó).
func DeleteLabOpcion(id int64) error {
	_, err := db.DB.Exec("DELETE FROM lab_opciones WHERE id = ?", id)
	return err
}

const labStockCols = `id, tipo, material, tipo_lente, tratamiento, marca, esfera, cilindro, curva_base,
	cantidad, minimo, notas, updated_by, DATE_FORMAT(updated_at, '%Y-%m-%dT%H:%i:%s')`

func scanLabStock(sc interface{ Scan(...interface{}) error }) (LabStock, error) {
	var s LabStock
	var esf, cil, cb sql.NullFloat64
	err := sc.Scan(&s.ID, &s.Tipo, &s.Material, &s.TipoLente, &s.Tratamiento, &s.Marca, &esf, &cil, &cb,
		&s.Cantidad, &s.Minimo, &s.Notas, &s.UpdatedBy, &s.UpdatedAt)
	if esf.Valid {
		s.Esfera = &esf.Float64
	}
	if cil.Valid {
		s.Cilindro = &cil.Float64
	}
	if cb.Valid {
		s.CurvaBase = &cb.Float64
	}
	return s, err
}

func ListLabStock() ([]LabStock, error) {
	rows, err := db.DB.Query("SELECT " + labStockCols + " FROM lab_stock ORDER BY tipo DESC, material, tipo_lente, tratamiento, esfera, cilindro, curva_base, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LabStock{}
	for rows.Next() {
		s, err := scanLabStock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func GetLabStock(id int64) (*LabStock, error) {
	s, err := scanLabStock(db.DB.QueryRow("SELECT "+labStockCols+" FROM lab_stock WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return nil, ErrLabStockNoExiste
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func nf(p *float64) interface{} {
	if p == nil {
		return nil
	}
	return *p
}

// SaveLabStock da de alta (id 0) o edita un producto del laboratorio.
func SaveLabStock(s LabStock, by string) (*LabStock, error) {
	if s.ID == 0 {
		res, err := db.DB.Exec(`INSERT INTO lab_stock (tipo, material, tipo_lente, tratamiento, marca, esfera, cilindro, curva_base, cantidad, minimo, notas, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			s.Tipo, s.Material, s.TipoLente, s.Tratamiento, s.Marca, nf(s.Esfera), nf(s.Cilindro), nf(s.CurvaBase), s.Cantidad, s.Minimo, s.Notas, by)
		if err != nil {
			return nil, err
		}
		id, _ := res.LastInsertId()
		return GetLabStock(id)
	}
	res, err := db.DB.Exec(`UPDATE lab_stock SET tipo = ?, material = ?, tipo_lente = ?, tratamiento = ?, marca = ?, esfera = ?, cilindro = ?, curva_base = ?,
			cantidad = ?, minimo = ?, notas = ?, updated_by = ? WHERE id = ?`,
		s.Tipo, s.Material, s.TipoLente, s.Tratamiento, s.Marca, nf(s.Esfera), nf(s.Cilindro), nf(s.CurvaBase), s.Cantidad, s.Minimo, s.Notas, by, s.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetLabStock(s.ID); err != nil {
			return nil, err
		}
	}
	return GetLabStock(s.ID)
}

// SetLabStockCantidad cambia la cantidad (los botones − / + o escribirla).
func SetLabStockCantidad(id int64, cantidad int, by string) (*LabStock, error) {
	if cantidad < 0 {
		cantidad = 0
	}
	res, err := db.DB.Exec("UPDATE lab_stock SET cantidad = ?, updated_by = ? WHERE id = ?", cantidad, by, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetLabStock(id); err != nil {
			return nil, err
		}
	}
	return GetLabStock(id)
}

func DeleteLabStock(id int64) error {
	res, err := db.DB.Exec("DELETE FROM lab_stock WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrLabStockNoExiste
	}
	return nil
}
