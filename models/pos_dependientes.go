package models

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"avante-optics/db"
)

/* =========================================================
   DEPENDIENTES (personas a las que un cliente les compra)
   Un dependiente es un cliente más (pos_clients) con titular_id = el
   cliente que paga y su parentesco (Hijo, Esposa…). En la venta queda
   como paciente (pos_sales.paciente_id): quien usa los lentes. Así la
   orden de laboratorio y su historial clínico son de él, y el dinero
   (pagos, créditos, abonos) sigue siendo del titular. Si un día viene
   solo, ya existe como cliente con sus compras.
   ========================================================= */

var (
	ErrPosPacienteInvalido = errors.New("esa persona no es dependiente de este cliente")
	ErrPosDependienteDatos = errors.New("escribe el nombre de la persona")
	ErrPosDependienteCiclo = errors.New("no se puede ligar: es el mismo cliente o su titular")
)

// Parentescos que se ofrecen (se guarda el texto tal cual).
var PosParentescos = []string{"Hijo", "Hija", "Esposo", "Esposa", "Papá", "Mamá", "Hermano", "Hermana", "Nieto", "Nieta", "Sobrino", "Sobrina", "Otro"}

type PosDependiente struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	Nombre     string `json:"nombre"`
	Celular    string `json:"celular"`
	Parentesco string `json:"parentesco"`
	Nacimiento string `json:"nacimiento"` // "YYYY-MM-DD" o ""
	Edad       int    `json:"edad"`       // -1 = sin fecha
	Compras    int    `json:"compras"`    // ventas en que fue el paciente
}

// PosEdad: años cumplidos a partir de "YYYY-MM-DD" (-1 si no hay fecha).
func PosEdad(nac string) int {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(nac), posLoc)
	if err != nil {
		return -1
	}
	now := time.Now().In(posLoc)
	e := now.Year() - t.Year()
	if now.YearDay() < t.YearDay() {
		e--
	}
	if e < 0 {
		return -1
	}
	return e
}

func normParentesco(p string) string {
	p = strings.TrimSpace(p)
	for _, x := range PosParentescos {
		if strings.EqualFold(x, p) {
			return x
		}
	}
	if p == "" {
		return "Otro"
	}
	if len([]rune(p)) > 30 {
		p = string([]rune(p)[:30])
	}
	return p
}

// ListPosDependientes: las personas ligadas al cliente (las más recientes
// primero).
func ListPosDependientes(titularID int64) ([]PosDependiente, error) {
	rows, err := db.DB.Query(`SELECT c.id, c.numero, c.nombre, c.celular, c.parentesco, c.nacimiento,
			(SELECT COUNT(*) FROM pos_sales s WHERE s.paciente_id = c.id AND s.cancelada = 0)
		FROM pos_clients c WHERE c.titular_id = ? ORDER BY c.id DESC`, titularID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PosDependiente{}
	for rows.Next() {
		var d PosDependiente
		if err := rows.Scan(&d.ID, &d.Numero, &d.Nombre, &d.Celular, &d.Parentesco, &d.Nacimiento, &d.Compras); err != nil {
			return nil, err
		}
		d.Edad = PosEdad(d.Nacimiento)
		out = append(out, d)
	}
	return out, rows.Err()
}

// CreatePosDependiente da de alta a una persona del cliente (como cliente
// nuevo con su No. de cliente, ligado al titular).
func CreatePosDependiente(titularID int64, nombre, parentesco, nacimiento, celular, createdBy string) (*PosDependiente, error) {
	nombre = strings.ToUpper(strings.Join(strings.Fields(nombre), " "))
	if nombre == "" {
		return nil, ErrPosDependienteDatos
	}
	if len([]rune(nombre)) > 120 {
		nombre = string([]rune(nombre)[:120])
	}
	if _, err := time.Parse("2006-01-02", nacimiento); err != nil {
		nacimiento = ""
	}
	celular = strings.TrimSpace(celular)
	if len(celular) > 20 {
		celular = celular[:20]
	}
	var tit int64
	if err := db.DB.QueryRow("SELECT id FROM pos_clients WHERE id = ?", titularID).Scan(&tit); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPosClientNotFound
		}
		return nil, err
	}
	par := normParentesco(parentesco)
	// El No. de cliente es único: si otro lo tomó al mismo tiempo, se
	// intenta con el siguiente.
	for try := 0; try < 4; try++ {
		num, err := NextPosClientNumero()
		if err != nil {
			return nil, err
		}
		res, err := db.DB.Exec(`INSERT INTO pos_clients (numero, nombre, celular, nacimiento, titular_id, parentesco, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, num, nombre, celular, nacimiento, titularID, par, createdBy)
		if err != nil {
			if strings.Contains(err.Error(), "1062") {
				continue
			}
			return nil, err
		}
		id, _ := res.LastInsertId()
		return &PosDependiente{ID: id, Numero: num, Nombre: nombre, Celular: celular, Parentesco: par, Nacimiento: nacimiento, Edad: PosEdad(nacimiento)}, nil
	}
	return nil, ErrPosClientDuplicate
}

// LinkPosDependiente liga a un cliente que ya existe (p. ej. la hija que
// ya estaba registrada) como persona del titular. Su fecha de nacimiento
// y su celular se quedan como estaban, salvo que se manden (y solo si se
// mandan con algo).
func LinkPosDependiente(titularID, clientID int64, parentesco, nacimiento, celular string) (*PosDependiente, error) {
	if clientID == titularID {
		return nil, ErrPosDependienteCiclo
	}
	var titTitular sql.NullInt64
	if err := db.DB.QueryRow("SELECT titular_id FROM pos_clients WHERE id = ?", titularID).Scan(&titTitular); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPosClientNotFound
		}
		return nil, err
	}
	// Que el titular no sea, a su vez, persona de este cliente (A↔B).
	if titTitular.Valid && titTitular.Int64 == clientID {
		return nil, ErrPosDependienteCiclo
	}
	var n int
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM pos_clients WHERE id = ?", clientID).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrPosClientNotFound
	}
	sets, args := []string{"titular_id = ?", "parentesco = ?"}, []interface{}{titularID, normParentesco(parentesco)}
	if _, err := time.Parse("2006-01-02", nacimiento); err == nil {
		sets, args = append(sets, "nacimiento = ?"), append(args, nacimiento)
	}
	if c := strings.TrimSpace(celular); c != "" {
		if len(c) > 20 {
			c = c[:20]
		}
		sets, args = append(sets, "celular = ?"), append(args, c)
	}
	args = append(args, clientID)
	if _, err := db.DB.Exec("UPDATE pos_clients SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		return nil, err
	}
	var d PosDependiente
	err := db.DB.QueryRow(`SELECT c.id, c.numero, c.nombre, c.celular, c.parentesco, c.nacimiento,
			(SELECT COUNT(*) FROM pos_sales s WHERE s.paciente_id = c.id AND s.cancelada = 0)
		FROM pos_clients c WHERE c.id = ?`, clientID).Scan(&d.ID, &d.Numero, &d.Nombre, &d.Celular, &d.Parentesco, &d.Nacimiento, &d.Compras)
	if err != nil {
		return nil, err
	}
	d.Edad = PosEdad(d.Nacimiento)
	return &d, nil
}

// posPaciente revisa que el paciente sea dependiente del cliente y regresa
// su nombre y parentesco.
func posPaciente(q interface {
	QueryRow(query string, args ...interface{}) *sql.Row
}, clientID, pacienteID int64) (string, string, error) {
	var nom, par string
	err := q.QueryRow("SELECT nombre, parentesco FROM pos_clients WHERE id = ? AND titular_id = ?", pacienteID, clientID).Scan(&nom, &par)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrPosPacienteInvalido
	}
	return nom, par, err
}

// SetPosSalePaciente cambia para quién es una venta ya hecha (0 = para el
// mismo cliente). También cambia el nombre en su pedido del laboratorio.
func SetPosSalePaciente(folio, pacienteID int64) (*PosSaleDetail, error) {
	var clientID sql.NullInt64
	var cliente string
	err := db.DB.QueryRow("SELECT client_id, cliente FROM pos_sales WHERE id = ?", folio).Scan(&clientID, &cliente)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPosSaleNotFound
	}
	if err != nil {
		return nil, err
	}
	var pacArg interface{}
	nom, par := "", ""
	if pacienteID > 0 && (!clientID.Valid || pacienteID != clientID.Int64) {
		if !clientID.Valid {
			return nil, ErrPosPacienteInvalido
		}
		if nom, par, err = posPaciente(db.DB, clientID.Int64, pacienteID); err != nil {
			return nil, err
		}
		pacArg = pacienteID
	}
	if _, err := db.DB.Exec("UPDATE pos_sales SET paciente_id = ?, paciente = ?, paciente_parentesco = ? WHERE id = ?", pacArg, nom, par, folio); err != nil {
		return nil, err
	}
	paraLab := cliente
	if nom != "" {
		paraLab = nom
	}
	_, _ = db.DB.Exec("UPDATE orders SET customer_name = ? WHERE pos_sale_id = ?", paraLab, folio)
	return GetPosSale(folio)
}
