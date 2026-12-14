package models

import (
	"sort"
	"strings"

	"avante-optics/db"
)

// BUSCAR PACIENTE en la Garantía y la Orden de laboratorio: al escribir el
// nombre se busca en los clientes del punto de venta (Base de datos), en
// los pacientes con examen de la vista y en las cuentas de la página, y al
// elegirlo se llenan sus datos (nombre, teléfono, dirección, correo y
// empresa del convenio). Antes solo buscaba en las cuentas de la página.

type DocPatient struct {
	UserID  int64  `json:"id,omitempty"` // cuenta de la página (si tiene)
	Name    string `json:"name"`
	Phone   string `json:"phone,omitempty"`
	Email   string `json:"email,omitempty"`
	Address string `json:"address,omitempty"`
	Empresa string `json:"empresa,omitempty"`
	Source  string `json:"source"` // cliente | paciente | cuenta
}

func docLast10(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if len(d) > 10 {
		d = d[len(d)-10:]
	}
	return d
}

// SearchDocPatients: hasta 10 personas que coinciden por nombre o teléfono.
func SearchDocPatients(term string) ([]DocPatient, error) {
	term = strings.TrimSpace(term)
	like := "%" + term + "%"
	byKey := map[string]*DocPatient{}
	order := []string{}
	add := func(p DocPatient) {
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			return
		}
		k := NormalizePatientName(p.Name)
		if ph := docLast10(p.Phone); len(ph) == 10 {
			// mismo nombre con otro teléfono = otra persona
			k += "|" + ph
		}
		cur := byKey[k]
		if cur == nil {
			// el mismo nombre sin teléfono se junta con el que sí lo tiene
			for kk, x := range byKey {
				if strings.SplitN(kk, "|", 2)[0] == NormalizePatientName(p.Name) && (docLast10(x.Phone) == "" || docLast10(p.Phone) == "") {
					cur = x
					break
				}
			}
		}
		if cur == nil {
			cp := p
			byKey[k] = &cp
			order = append(order, k)
			return
		}
		if cur.UserID == 0 {
			cur.UserID = p.UserID
		}
		if cur.Phone == "" {
			cur.Phone = p.Phone
		}
		if cur.Email == "" {
			cur.Email = p.Email
		}
		if cur.Address == "" {
			cur.Address = p.Address
		}
		if cur.Empresa == "" {
			cur.Empresa = p.Empresa
		}
	}

	// 1) Clientes del punto de venta (traen correo, dirección y empresa).
	rows, err := db.DB.Query(`SELECT COALESCE(nombre, ''), COALESCE(celular, ''), COALESCE(correo, ''), COALESCE(direccion, ''), COALESCE(empresa, '')
		FROM pos_clients WHERE nombre LIKE ? OR celular LIKE ? ORDER BY nombre LIMIT 10`, like, like)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p DocPatient
		if rows.Scan(&p.Name, &p.Phone, &p.Email, &p.Address, &p.Empresa) == nil {
			p.Source = "cliente"
			add(p)
		}
	}
	rows.Close()

	// 2) Pacientes con examen de la vista.
	rows, err = db.DB.Query(`SELECT patient_name, MAX(COALESCE(patient_phone, '')), MAX(COALESCE(user_id, 0))
		FROM eye_exams WHERE patient_name LIKE ? OR patient_phone LIKE ?
		GROUP BY patient_name ORDER BY MAX(created_at) DESC LIMIT 10`, like, like)
	if err == nil {
		for rows.Next() {
			var p DocPatient
			if rows.Scan(&p.Name, &p.Phone, &p.UserID) == nil {
				p.Source = "paciente"
				add(p)
			}
		}
		rows.Close()
	}

	// 3) Cuentas de la página.
	rows, err = db.DB.Query(`SELECT id, TRIM(CONCAT(COALESCE(name, ''), ' ', COALESCE(apellido, ''))), COALESCE(phone, ''), COALESCE(email, ''), COALESCE(direccion, '')
		FROM users WHERE name LIKE ? OR apellido LIKE ? OR phone LIKE ? OR CONCAT(COALESCE(name, ''), ' ', COALESCE(apellido, '')) LIKE ?
		ORDER BY name LIMIT 8`, like, like, like, like)
	if err == nil {
		for rows.Next() {
			var p DocPatient
			if rows.Scan(&p.UserID, &p.Name, &p.Phone, &p.Email, &p.Address) == nil {
				p.Source = "cuenta"
				add(p)
			}
		}
		rows.Close()
	}

	out := make([]DocPatient, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	// Primero los que empiezan con lo escrito.
	t := NormalizePatientName(term)
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.HasPrefix(NormalizePatientName(out[i].Name), t)
		b := strings.HasPrefix(NormalizePatientName(out[j].Name), t)
		return a && !b
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out, nil
}
