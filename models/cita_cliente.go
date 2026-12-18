package models

import (
	"database/sql"
	"errors"
	"log"
	"strings"

	"avante-optics/db"
)

// CITA ↔ CLIENTE DEL PUNTO DE VENTA
//
// Cada cita se liga a un cliente de pos_clients (appointments.client_id):
//   - Al crear la cita, recepción elige "Ya es cliente" (lo busca en la
//     base) o "Cliente nuevo" (se crea en el Punto de venta con los datos
//     de la cita, para que la próxima vez ya aparezca).
//   - Las citas de la página web llegan sin ligar: en el modal de la cita
//     recepción la liga (sugerencia por celular y nombre, buscar, o crear).
//   - El Punto de venta usa ese enlace al elegir una cita de hoy.

var ErrCitaNoExiste = errors.New("esa cita ya no existe")
var ErrClienteNoExiste = errors.New("ese cliente ya no existe")

// CitaCliente: a qué cliente está ligada una cita (para la tabla y el modal).
type CitaCliente struct {
	ClientID int64  `json:"client_id"`
	Numero   string `json:"numero"`
	Nombre   string `json:"nombre"`
	Celular  string `json:"celular"`
	Clave    string `json:"clave"` // folio Clarito+ ("" = no es miembro)
}

// ListCitaClientes: todas las citas ligadas → su cliente.
func ListCitaClientes() (map[int64]CitaCliente, error) {
	rows, err := db.DB.Query(`SELECT a.id, c.id, c.numero, c.nombre, c.celular, c.clave
		FROM appointments a JOIN pos_clients c ON c.id = a.client_id
		WHERE a.client_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]CitaCliente{}
	for rows.Next() {
		var id int64
		var x CitaCliente
		if err := rows.Scan(&id, &x.ClientID, &x.Numero, &x.Nombre, &x.Celular, &x.Clave); err != nil {
			return nil, err
		}
		out[id] = x
	}
	return out, rows.Err()
}

type citaDatos struct {
	nombre, apellido, celular, correo, nacimiento string
	clientID                                      int64
}

func getCitaDatos(apptID int64) (*citaDatos, error) {
	var d citaDatos
	var cid sql.NullInt64
	err := db.DB.QueryRow(`SELECT nombre, COALESCE(apellido, ''), COALESCE(celular, ''), COALESCE(correo, ''),
			COALESCE(fecha_nacimiento, ''), client_id FROM appointments WHERE id = ?`, apptID).
		Scan(&d.nombre, &d.apellido, &d.celular, &d.correo, &d.nacimiento, &cid)
	if err == sql.ErrNoRows {
		return nil, ErrCitaNoExiste
	}
	if err != nil {
		return nil, err
	}
	d.clientID = cid.Int64
	if len(d.nacimiento) > 10 {
		d.nacimiento = d.nacimiento[:10]
	}
	return &d, nil
}

// SugerirClienteCita: el cliente que probablemente es (mismo celular, o
// mismo nombre). nil = ninguno. No liga nada.
func SugerirClienteCita(apptID int64) (*PosClient, error) {
	d, err := getCitaDatos(apptID)
	if err != nil {
		return nil, err
	}
	id := findPosClientFor(strings.TrimSpace(d.nombre+" "+d.apellido), d.celular)
	if id == 0 {
		return nil, nil
	}
	return GetPosClient(id)
}

// LigarCitaCliente liga la cita al cliente (clientID 0 = la desliga).
func LigarCitaCliente(apptID, clientID int64) error {
	var arg interface{}
	if clientID > 0 {
		var n int
		if err := db.DB.QueryRow("SELECT COUNT(*) FROM pos_clients WHERE id = ?", clientID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrClienteNoExiste
		}
		arg = clientID
	}
	res, err := db.DB.Exec("UPDATE appointments SET client_id = ? WHERE id = ?", arg, apptID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var x int
		if db.DB.QueryRow("SELECT COUNT(*) FROM appointments WHERE id = ?", apptID).Scan(&x); x == 0 {
			return ErrCitaNoExiste
		}
	}
	return nil
}

// mismoCliente: el cliente que ya existe con ese celular Y el mismo nombre
// (para no duplicarlo si por error lo marcan como nuevo). 0 = no hay.
func mismoCliente(nombre, celular string) int64 {
	cel := last10(celular)
	want := NormalizePatientName(nombre)
	if len(cel) != 10 || want == "" {
		return 0
	}
	rows, err := db.DB.Query("SELECT id, nombre FROM pos_clients WHERE celular = ? ORDER BY id DESC", cel)
	if err != nil {
		return 0
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var n string
		if rows.Scan(&id, &n) == nil && NormalizePatientName(n) == want {
			return id
		}
	}
	return 0
}

// ClienteNuevoDesdeCita crea al cliente en el Punto de venta con los datos
// de la cita (nombre, celular, correo, nacimiento) y liga la cita. Si ya
// había uno con el mismo celular y nombre, liga ese en lugar de duplicarlo
// (yaExistia = true).
func ClienteNuevoDesdeCita(apptID int64, createdBy string) (cli *PosClient, yaExistia bool, err error) {
	d, err := getCitaDatos(apptID)
	if err != nil {
		return nil, false, err
	}
	nombre := strings.Join(strings.Fields(d.nombre+" "+d.apellido), " ")
	if id := mismoCliente(nombre, d.celular); id > 0 {
		if err := LigarCitaCliente(apptID, id); err != nil {
			return nil, false, err
		}
		c, err := GetPosClient(id)
		return c, true, err
	}
	var nuevo *PosClient
	for i := 0; i < 3; i++ { // el No. de cliente es único: si alguien lo ganó, se pide otro
		num, _ := NextPosClientNumero()
		nuevo, err = CreatePosClient(PosClient{
			Numero: num, Nombre: nombre, Celular: last10(d.celular), Correo: strings.TrimSpace(d.correo),
			Nacimiento: d.nacimiento, Tipo: "Particular",
		}, createdBy)
		if err != ErrPosClientDuplicate {
			break
		}
	}
	if err != nil {
		return nil, false, err
	}
	if err := LigarCitaCliente(apptID, nuevo.ID); err != nil {
		return nil, false, err
	}
	return nuevo, false, nil
}

// BackfillCitaClientes liga las citas que ya existían cuando se creó
// appointments.client_id, solo cuando no hay duda: un cliente con el mismo
// celular Y el mismo nombre (una familia puede compartir celular). Las
// demás se ligan a mano desde el modal de la cita.
func BackfillCitaClientes() {
	rows, err := db.DB.Query(`SELECT id, TRIM(CONCAT(nombre, ' ', COALESCE(apellido, ''))), COALESCE(celular, '')
		FROM appointments WHERE client_id IS NULL`)
	if err != nil {
		log.Printf("citas: no se pudieron ligar las citas anteriores: %v", err)
		return
	}
	type cita struct {
		id         int64
		nom, celul string
	}
	var todas []cita
	for rows.Next() {
		var c cita
		if rows.Scan(&c.id, &c.nom, &c.celul) == nil {
			todas = append(todas, c)
		}
	}
	rows.Close()
	n := 0
	for _, c := range todas {
		if id := mismoCliente(c.nom, c.celul); id > 0 {
			if _, err := db.DB.Exec("UPDATE appointments SET client_id = ? WHERE id = ?", id, c.id); err == nil {
				n++
			}
		}
	}
	log.Printf("citas: %d de %d citas anteriores quedaron ligadas a su cliente del Punto de venta", n, len(todas))
}

// splitClienteNombre separa el nombre completo del cliente en nombre y
// apellidos como lo hace el modal de Crear cita: 2 palabras = nombre +
// apellido; 3 = nombre + 2 apellidos; 4 o más = las 2 últimas son apellidos.
func splitClienteNombre(full string) (string, string) {
	w := strings.Fields(full)
	switch {
	case len(w) == 0:
		return "", ""
	case len(w) == 1:
		return w[0], ""
	case len(w) <= 3:
		return w[0], strings.Join(w[1:], " ")
	}
	return strings.Join(w[:len(w)-2], " "), strings.Join(w[len(w)-2:], " ")
}

// CopiarClienteACita: al ligar una cita (p. ej. de la web) a un cliente que
// ya existe, la cita toma su nombre tal como está en el Punto de venta. El
// celular, correo y nacimiento de la cita se respetan; solo se llenan si
// venían vacíos. Devuelve true si cambió el nombre.
func CopiarClienteACita(apptID, clientID int64) (bool, error) {
	d, err := getCitaDatos(apptID)
	if err != nil {
		return false, err
	}
	var nom, cel, correo, nac string
	err = db.DB.QueryRow(`SELECT nombre, COALESCE(celular, ''), COALESCE(correo, ''), COALESCE(nacimiento, '')
		FROM pos_clients WHERE id = ?`, clientID).Scan(&nom, &cel, &correo, &nac)
	if err == sql.ErrNoRows {
		return false, ErrClienteNoExiste
	}
	if err != nil {
		return false, err
	}
	nombre, apellido := splitClienteNombre(nom)
	if nombre == "" {
		return false, nil
	}
	if len(nac) > 10 {
		nac = nac[:10]
	}
	_, err = db.DB.Exec(`UPDATE appointments SET nombre = ?, apellido = ?,
			celular = IF(COALESCE(celular, '') = '' AND ? <> '', ?, celular),
			correo = IF(COALESCE(correo, '') = '' AND ? <> '', ?, correo),
			fecha_nacimiento = IF(COALESCE(fecha_nacimiento, '') = '' AND ? <> '', ?, fecha_nacimiento)
		WHERE id = ?`,
		nombre, apellido, cel, cel, strings.TrimSpace(correo), strings.TrimSpace(correo), nac, nac, apptID)
	if err != nil {
		return false, err
	}
	cambio := NormalizePatientName(d.nombre+" "+d.apellido) != NormalizePatientName(nombre+" "+apellido) ||
		strings.TrimSpace(d.nombre) != nombre || strings.TrimSpace(d.apellido) != apellido
	return cambio, nil
}
