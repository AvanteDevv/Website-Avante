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
	fecha                                         string // YYYY-MM-DD
	clientID                                      int64
}

func getCitaDatos(apptID int64) (*citaDatos, error) {
	var d citaDatos
	var cid sql.NullInt64
	err := db.DB.QueryRow(`SELECT nombre, COALESCE(apellido, ''), COALESCE(celular, ''), COALESCE(correo, ''),
			COALESCE(fecha_nacimiento, ''), client_id, DATE_FORMAT(appt_date, '%Y-%m-%d') FROM appointments WHERE id = ?`, apptID).
		Scan(&d.nombre, &d.apellido, &d.celular, &d.correo, &d.nacimiento, &cid, &d.fecha)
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

// CitaSugerencia: el cliente que probablemente es y por qué.
//   - "mismo":    mismo celular y mismo nombre.
//   - "parecido": mismo celular y nombre parecido (lo escribió mal).
//   - "nombre":   mismo nombre, otro celular (o sin celular).
//   - "familiar": mismo celular pero OTRO nombre: casi siempre es un
//     familiar que comparte el celular, no la misma persona.
//
// OtraCita: ese cliente ya tiene otra cita ligada el mismo día.
type CitaSugerencia struct {
	Cliente  *PosClient     `json:"cliente"`
	Motivo   string         `json:"motivo"`
	OtraCita *CitaConflicto `json:"otra_cita,omitempty"`
}

type CitaConflicto struct {
	ID     int64  `json:"id"`
	Hora   string `json:"hora"`
	Nombre string `json:"nombre"`
}

// SugerirClienteCita: el cliente que probablemente es. nil = ninguno. No
// liga nada.
func SugerirClienteCita(apptID int64) (*CitaSugerencia, error) {
	d, err := getCitaDatos(apptID)
	if err != nil {
		return nil, err
	}
	want := NormalizePatientName(d.nombre + " " + d.apellido)
	var id int64
	motivo := ""
	if cel := last10(d.celular); len(cel) == 10 {
		// De los que tienen ese celular: el del mismo nombre, luego uno de
		// nombre parecido; si ninguno, el más reciente (posible familiar).
		rows, err := db.DB.Query("SELECT id, nombre FROM pos_clients WHERE celular = ? ORDER BY id DESC", cel)
		if err == nil {
			var parecido, otro int64
			for rows.Next() {
				var cid int64
				var n string
				if rows.Scan(&cid, &n) != nil {
					continue
				}
				nn := NormalizePatientName(n)
				switch {
				case nn == want && id == 0:
					id = cid
				case parecido == 0 && nombresParecidos(nn, want):
					parecido = cid
				case otro == 0:
					otro = cid
				}
			}
			rows.Close()
			switch {
			case id > 0:
				motivo = "mismo"
			case parecido > 0:
				id, motivo = parecido, "parecido"
			case otro > 0:
				id, motivo = otro, "familiar"
			}
		}
	}
	if id == 0 || motivo == "familiar" {
		// ¿Está registrado con el mismo nombre (otro celular)? Gana sobre
		// el familiar.
		if nid := findPosClientFor(d.nombre+" "+d.apellido, ""); nid > 0 {
			id, motivo = nid, "nombre"
		}
	}
	if id == 0 {
		return nil, nil
	}
	cli, err := GetPosClient(id)
	if err != nil || cli == nil {
		return nil, err
	}
	return &CitaSugerencia{Cliente: cli, Motivo: motivo, OtraCita: OtraCitaDelDia(apptID, id)}, nil
}

// OtraCitaDelDia: otra cita (no cancelada) del mismo día ya ligada a ese
// cliente. Si se liga esta también, habría dos citas con su nombre.
func OtraCitaDelDia(apptID, clientID int64) *CitaConflicto {
	var c CitaConflicto
	err := db.DB.QueryRow(`SELECT b.id, COALESCE(TIME_FORMAT(b.appt_time, '%H:%i'), ''), TRIM(CONCAT(b.nombre, ' ', COALESCE(b.apellido, '')))
		FROM appointments a JOIN appointments b ON b.appt_date = a.appt_date AND b.id <> a.id
		WHERE a.id = ? AND b.client_id = ? AND COALESCE(b.status, '') <> 'cancelada'
		ORDER BY b.appt_time LIMIT 1`, apptID, clientID).Scan(&c.ID, &c.Hora, &c.Nombre)
	if err != nil {
		return nil
	}
	return &c
}

// nombresParecidos: comparten el primer nombre, o alguna palabra (de 4
// letras o más) igual o con 1–2 letras de diferencia. "luis carranzza" y
// "luis alfredo carranza jimenez" sí; "ana familiar" y "prueba flujo" no.
func nombresParecidos(a, b string) bool {
	wa, wb := strings.Fields(a), strings.Fields(b)
	if len(wa) == 0 || len(wb) == 0 {
		return false
	}
	if wa[0] == wb[0] {
		return true
	}
	for _, x := range wa {
		if len([]rune(x)) < 4 {
			continue
		}
		for _, y := range wb {
			if len([]rune(y)) >= 4 && distLetras(x, y) <= 2 {
				return true
			}
		}
	}
	return false
}

func distLetras(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min3(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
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
