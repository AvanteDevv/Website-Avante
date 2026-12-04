package models

import (
	"database/sql"
	"errors"
	"net/mail"
	"regexp"
	"strings"

	"avante-optics/db"
)

// POSTULACIONES: lo que llega del formulario "Postularme por correo" de
// /bolsa-de-trabajo/:id (con CV). Tabla: db.EnsurePostulacionesTable.
// El admin las ve en /admin/vacantes → pestaña Postulaciones.

// Estados de una postulación.
var PostulacionEstados = []Sucursal{
	{"nueva", "Nueva"},
	{"revisada", "Revisada"},
	{"contactada", "Contactada"},
	{"descartada", "Descartada"},
}

var ErrPostulacionNotFound = errors.New("postulación no encontrada")

type Postulacion struct {
	ID            int64  `json:"id"`
	VacanteID     int64  `json:"vacante_id"`
	VacanteTitulo string `json:"vacante_titulo"`
	Sucursal      string `json:"sucursal"`
	SucursalLabel string `json:"sucursal_label"`
	Nombre        string `json:"nombre"`
	Correo        string `json:"correo"`
	Telefono      string `json:"telefono"`
	Mensaje       string `json:"mensaje"`
	CVKey         string `json:"-"`
	TieneCV       bool   `json:"tiene_cv"`
	CVNombre      string `json:"cv_nombre"`
	CVTipo        string `json:"cv_tipo"`
	CVSize        int64  `json:"cv_size"`
	CVToken       string `json:"-"`
	Canal         string `json:"canal"` // correo | whatsapp
	Estado        string `json:"estado"`
	EstadoLabel   string `json:"estado_label"`
	CorreoEnviado bool   `json:"correo_enviado"`
	CreatedAt     string `json:"created_at"` // "YYYY-MM-DDTHH:MM:SS"
}

// PostulacionInput: los campos de texto del formulario público.
type PostulacionInput struct {
	Nombre   string
	Correo   string
	Telefono string
	Mensaje  string
}

var postTelRe = regexp.MustCompile(`\D`)

// Limpiar valida y normaliza. Regresa un mensaje para el usuario si algo falta.
func (in *PostulacionInput) Limpiar() string {
	in.Nombre = vacCut(strings.Join(strings.Fields(in.Nombre), " "), 120)
	in.Correo = strings.ToLower(vacCut(in.Correo, 160))
	in.Mensaje = vacCut(in.Mensaje, 2000)
	tel := postTelRe.ReplaceAllString(in.Telefono, "")
	if in.Nombre == "" {
		return "Escribe tu nombre completo."
	}
	if a, err := mail.ParseAddress(in.Correo); err != nil || a.Address != in.Correo || !strings.Contains(in.Correo[strings.LastIndex(in.Correo, "@"):], ".") {
		return "Escribe un correo válido."
	}
	// Teléfono: 10 dígitos (México); acepta que lo escriban con 52 / +52 / 1.
	switch {
	case len(tel) == 12 && strings.HasPrefix(tel, "52"):
		tel = tel[2:]
	case len(tel) == 11 && strings.HasPrefix(tel, "1"):
		in.Telefono = "+" + tel
		return ""
	}
	if len(tel) != 10 {
		return "El teléfono debe tener 10 dígitos."
	}
	in.Telefono = "+52" + tel
	return ""
}

const postCols = `id, vacante_id, vacante_titulo, sucursal, nombre, correo, telefono, mensaje, cv_key, cv_nombre, cv_tipo,
	cv_size, cv_token, canal, estado, correo_enviado, DATE_FORMAT(created_at, '%Y-%m-%dT%H:%i:%s')`

func scanPostulacion(sc interface{ Scan(...interface{}) error }) (*Postulacion, error) {
	var p Postulacion
	if err := sc.Scan(&p.ID, &p.VacanteID, &p.VacanteTitulo, &p.Sucursal, &p.Nombre, &p.Correo, &p.Telefono, &p.Mensaje,
		&p.CVKey, &p.CVNombre, &p.CVTipo, &p.CVSize, &p.CVToken, &p.Canal, &p.Estado, &p.CorreoEnviado, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.TieneCV = p.CVKey != ""
	if p.Canal != "whatsapp" {
		p.Canal = "correo"
	}
	p.SucursalLabel = SucursalLabel(p.Sucursal)
	p.EstadoLabel = labelOf(PostulacionEstados, p.Estado)
	if p.EstadoLabel == "" {
		p.Estado, p.EstadoLabel = "nueva", "Nueva"
	}
	return &p, nil
}

// CreatePostulacion guarda la postulación (el CV ya se subió al bucket).
func CreatePostulacion(v *Vacante, in PostulacionInput, canal, cvKey, cvNombre, cvTipo, cvToken string, cvSize int64) (*Postulacion, error) {
	if canal != "whatsapp" {
		canal = "correo"
	}
	now := vacNow()
	res, err := db.DB.Exec(`INSERT INTO postulaciones (vacante_id, vacante_titulo, sucursal, nombre, correo, telefono, mensaje,
		cv_key, cv_nombre, cv_tipo, cv_size, cv_token, canal, estado, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'nueva', ?, ?)`,
		v.ID, vacCut(v.Titulo, 160), v.Sucursal, in.Nombre, in.Correo, in.Telefono, in.Mensaje,
		cvKey, vacCut(cvNombre, 160), vacCut(cvTipo, 120), cvSize, cvToken, canal, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetPostulacion(id)
}

// GetPostulacionPorToken: para el enlace del CV que va en WhatsApp (/cv/:token).
func GetPostulacionPorToken(tok string) (*Postulacion, error) {
	if len(tok) < 24 {
		return nil, ErrPostulacionNotFound
	}
	p, err := scanPostulacion(db.DB.QueryRow("SELECT "+postCols+" FROM postulaciones WHERE cv_token = ?", tok))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPostulacionNotFound
	}
	return p, err
}

func GetPostulacion(id int64) (*Postulacion, error) {
	p, err := scanPostulacion(db.DB.QueryRow("SELECT "+postCols+" FROM postulaciones WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPostulacionNotFound
	}
	return p, err
}

// ListPostulaciones: todas, más nuevas primero.
func ListPostulaciones() ([]Postulacion, error) {
	rows, err := db.DB.Query("SELECT " + postCols + " FROM postulaciones ORDER BY created_at DESC, id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Postulacion{}
	for rows.Next() {
		p, err := scanPostulacion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// SetPostulacionEstado: nueva / revisada / contactada / descartada.
func SetPostulacionEstado(id int64, estado string) error {
	if !validKey(PostulacionEstados, estado) {
		return errors.New("estado no válido")
	}
	res, err := db.DB.Exec("UPDATE postulaciones SET estado = ?, updated_at = ? WHERE id = ?", estado, vacNow(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetPostulacion(id); err != nil {
			return err
		}
	}
	return nil
}

// MarcarPostulacionCorreo: el aviso con el CV sí llegó al correo de la óptica.
func MarcarPostulacionCorreo(id int64) {
	db.DB.Exec("UPDATE postulaciones SET correo_enviado = 1 WHERE id = ?", id)
}

// DeletePostulacion borra el registro y regresa la key del CV para
// borrarlo también del bucket.
func DeletePostulacion(id int64) (string, error) {
	p, err := GetPostulacion(id)
	if err != nil {
		return "", err
	}
	if _, err := db.DB.Exec("DELETE FROM postulaciones WHERE id = ?", id); err != nil {
		return "", err
	}
	return p.CVKey, nil
}

// URL pública de la vacante: /bolsa-de-trabajo/12-optometrista
func (v Vacante) URL() string {
	return "/bolsa-de-trabajo/" + itoa64(v.ID) + "-" + vacSlug(v.Titulo)
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

var vacSlugRepl = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")

func vacSlug(s string) string {
	s = vacSlugRepl.Replace(strings.ToLower(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if len(out) > 70 {
		out = strings.TrimRight(out[:70], "-")
	}
	if out == "" {
		out = "vacante"
	}
	return out
}
