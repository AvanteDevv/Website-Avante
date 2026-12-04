package models

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"avante-optics/db"
)

// BOLSA DE TRABAJO: vacantes que el admin crea en /admin/vacantes y que
// se publican en /bolsa-de-trabajo. Tabla: db.EnsureVacantesTable.

// Tipos de empleo (se pueden combinar: p. ej. medio tiempo + remoto).
var VacanteTipos = []Sucursal{
	{"tiempo_completo", "Tiempo completo"},
	{"medio_tiempo", "Medio tiempo"},
	{"remoto", "Remoto"},
	{"honorarios", "Por honorarios"},
}

// Periodo del salario.
var VacantePeriodos = []Sucursal{
	{"hora", "Por hora"},
	{"semanal", "Semanal"},
	{"mensual", "Mensual"},
	{"anual", "Anual"},
}

var vacantePeriodoSufijo = map[string]string{
	"hora": "por hora", "semanal": "a la semana", "mensual": "al mes", "anual": "al año",
}

var (
	ErrVacanteNotFound = errors.New("vacante no encontrada")
	ErrVacanteDatos    = errors.New("datos de la vacante no válidos")
)

type Vacante struct {
	ID             int64    `json:"id"`
	Titulo         string   `json:"titulo"`
	Descripcion    string   `json:"descripcion"`
	DescHTML       string   `json:"descripcion_html"` // con formato (editor); vacío en vacantes viejas
	Sucursal       string   `json:"sucursal"`
	Tipos          []string `json:"tipos"`
	SalarioMin     float64  `json:"salario_min"`
	SalarioMax     float64  `json:"salario_max"`
	SalarioPeriodo string   `json:"salario_periodo"`
	SalarioOculto  bool     `json:"salario_oculto"`
	HorarioTipo    string   `json:"horario_tipo"` // fijo | rotativo
	HorarioTexto   string   `json:"horario_texto"`
	Horario        *Horario `json:"horario"`
	Publicada      bool     `json:"publicada"`
	CreatedBy      string   `json:"created_by"`
	CreatedAt      string   `json:"created_at"` // "YYYY-MM-DDTHH:MM:SS"
	UpdatedAt      string   `json:"updated_at"`

	// Textos ya armados para mostrar (no se guardan).
	SucursalLabel string          `json:"sucursal_label"`
	TiposLabels   []string        `json:"tipos_labels"`
	TiposItems    []Sucursal      `json:"-"` // clave + nombre (etiquetas de color en la página)
	SalarioTexto  string          `json:"salario_texto"`
	HorarioLabel  string          `json:"horario_label"`
	Enlace        string          `json:"url"` // /bolsa-de-trabajo/12-optometrista
	Parrafos      []VacanteBloque `json:"-"`
}

// VacanteBloque: un párrafo o una lista de la descripción (para la página
// pública: las líneas que empiezan con "-", "•" o "*" se vuelven viñetas).
type VacanteBloque struct {
	Lista  bool
	Lineas []string
}

func labelOf(list []Sucursal, k string) string {
	for _, x := range list {
		if x.Key == k {
			return x.Label
		}
	}
	return ""
}

func validKey(list []Sucursal, k string) bool { return labelOf(list, k) != "" }

func dinero(v float64) string {
	n := int64(math.Round(v))
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return "$" + string(out)
}

// completar llena los textos para mostrar.
func (v *Vacante) completar() {
	v.SucursalLabel = SucursalLabel(v.Sucursal)
	v.Enlace = v.URL()
	v.TiposLabels = []string{}
	v.TiposItems = []Sucursal{}
	for _, t := range v.Tipos {
		if l := labelOf(VacanteTipos, t); l != "" {
			v.TiposLabels = append(v.TiposLabels, l)
			v.TiposItems = append(v.TiposItems, Sucursal{t, l})
		}
	}
	suf := vacantePeriodoSufijo[v.SalarioPeriodo]
	switch {
	case v.SalarioOculto || (v.SalarioMin <= 0 && v.SalarioMax <= 0):
		v.SalarioTexto = "Sueldo a convenir"
	case v.SalarioMax > v.SalarioMin && v.SalarioMin > 0:
		v.SalarioTexto = dinero(v.SalarioMin) + " – " + dinero(v.SalarioMax) + " " + suf
	case v.SalarioMin > 0:
		v.SalarioTexto = dinero(v.SalarioMin) + " " + suf
	default:
		v.SalarioTexto = "Hasta " + dinero(v.SalarioMax) + " " + suf
	}
	if v.HorarioTipo == "rotativo" {
		v.HorarioLabel = "Horario rotativo"
	} else {
		v.HorarioLabel = "Horario fijo"
	}
	v.Parrafos = nil
	var cur *VacanteBloque
	for _, raw := range strings.Split(strings.ReplaceAll(v.Descripcion, "\r", ""), "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			cur = nil
			continue
		}
		lista := false
		for _, p := range []string{"- ", "• ", "* ", "-", "•"} {
			if strings.HasPrefix(ln, p) {
				ln, lista = strings.TrimSpace(strings.TrimPrefix(ln, p)), true
				break
			}
		}
		if ln == "" {
			continue
		}
		if cur == nil || cur.Lista != lista {
			v.Parrafos = append(v.Parrafos, VacanteBloque{Lista: lista})
			cur = &v.Parrafos[len(v.Parrafos)-1]
		}
		cur.Lineas = append(cur.Lineas, ln)
	}
}

// VacanteInput: lo que manda el formulario del admin.
type VacanteInput struct {
	Titulo         string   `json:"titulo"`
	Descripcion    string   `json:"descripcion"`
	DescHTML       string   `json:"descripcion_html"`
	Sucursal       string   `json:"sucursal"`
	Tipos          []string `json:"tipos"`
	SalarioMin     float64  `json:"salario_min"`
	SalarioMax     float64  `json:"salario_max"`
	SalarioPeriodo string   `json:"salario_periodo"`
	SalarioOculto  bool     `json:"salario_oculto"`
	HorarioTipo    string   `json:"horario_tipo"`
	HorarioTexto   string   `json:"horario_texto"`
	Horario        *Horario `json:"horario"` // días y turnos del selector (nil = sin detalle)
	Publicada      bool     `json:"publicada"`
}

func vacCut(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// Limpiar valida y normaliza. Regresa un mensaje para el usuario si algo falta.
func (in *VacanteInput) Limpiar() string {
	in.Titulo = vacCut(in.Titulo, 160)
	// Con formato: se limpia aquí (solo negritas, cursivas, subrayado,
	// listas y párrafos) y el texto plano sale de ahí mismo.
	in.DescHTML = LimpiarDescHTML(in.DescHTML)
	if in.DescHTML != "" {
		in.Descripcion = DescTextoPlano(in.DescHTML)
	}
	in.Descripcion = vacCut(in.Descripcion, 8000)
	// Con selector: el texto se arma solo con los días y turnos.
	in.Horario = in.Horario.Limpiar()
	if in.Horario != nil {
		in.HorarioTexto = in.Horario.Texto(in.HorarioTipo == "rotativo")
	}
	in.HorarioTexto = vacCut(in.HorarioTexto, 160)
	if in.Titulo == "" {
		return "Escribe el título de la vacante."
	}
	if in.Descripcion == "" {
		return "Escribe la descripción de la vacante."
	}
	if !SucursalValida(in.Sucursal) {
		in.Sucursal = SucursalDefault
	}
	seen := map[string]bool{}
	tipos := []string{}
	for _, t := range in.Tipos {
		if validKey(VacanteTipos, t) && !seen[t] {
			seen[t] = true
			tipos = append(tipos, t)
		}
	}
	if len(tipos) == 0 {
		return "Elige al menos un tipo de empleo."
	}
	in.Tipos = tipos
	if !validKey(VacantePeriodos, in.SalarioPeriodo) {
		in.SalarioPeriodo = "mensual"
	}
	if in.SalarioMin < 0 || in.SalarioMax < 0 || in.SalarioMin > 1e9 || in.SalarioMax > 1e9 {
		return "Revisa el salario."
	}
	if in.SalarioMax > 0 && in.SalarioMin > in.SalarioMax {
		in.SalarioMin, in.SalarioMax = in.SalarioMax, in.SalarioMin
	}
	if !in.SalarioOculto && in.SalarioMin <= 0 && in.SalarioMax <= 0 {
		return "Escribe el salario o marca «Sueldo a convenir»."
	}
	if in.HorarioTipo != "rotativo" {
		in.HorarioTipo = "fijo"
	}
	return ""
}

const vacanteCols = `id, titulo, descripcion, COALESCE(descripcion_html, ''), sucursal, tipos, salario_min, salario_max, salario_periodo, salario_oculto,
	horario_tipo, horario_texto, COALESCE(horario_json, ''), publicada, created_by,
	DATE_FORMAT(created_at, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%dT%H:%i:%s')`

func scanVacante(sc interface{ Scan(...interface{}) error }) (*Vacante, error) {
	var v Vacante
	var tipos, horJSON string
	if err := sc.Scan(&v.ID, &v.Titulo, &v.Descripcion, &v.DescHTML, &v.Sucursal, &tipos, &v.SalarioMin, &v.SalarioMax,
		&v.SalarioPeriodo, &v.SalarioOculto, &v.HorarioTipo, &v.HorarioTexto, &horJSON, &v.Publicada, &v.CreatedBy,
		&v.CreatedAt, &v.UpdatedAt); err != nil {
		return nil, err
	}
	v.Horario = ParseHorario(horJSON)
	v.Tipos = []string{}
	for _, t := range strings.Split(tipos, ",") {
		if t = strings.TrimSpace(t); t != "" {
			v.Tipos = append(v.Tipos, t)
		}
	}
	v.completar()
	return &v, nil
}

// ListVacantes: todas (admin) o solo las publicadas (página pública),
// más nuevas primero.
func ListVacantes(soloPublicadas bool) ([]Vacante, error) {
	q := "SELECT " + vacanteCols + " FROM vacantes"
	if soloPublicadas {
		q += " WHERE publicada = 1"
	}
	q += " ORDER BY created_at DESC, id DESC"
	rows, err := db.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Vacante{}
	for rows.Next() {
		v, err := scanVacante(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func GetVacante(id int64) (*Vacante, error) {
	v, err := scanVacante(db.DB.QueryRow("SELECT "+vacanteCols+" FROM vacantes WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVacanteNotFound
	}
	return v, err
}

func vacNow() string { return time.Now().In(posLoc).Format("2006-01-02 15:04:05") }

func CreateVacante(in VacanteInput, usuario string) (*Vacante, error) {
	now := vacNow()
	res, err := db.DB.Exec(`INSERT INTO vacantes (titulo, descripcion, descripcion_html, sucursal, tipos, salario_min, salario_max, salario_periodo,
		salario_oculto, horario_tipo, horario_texto, horario_json, publicada, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Titulo, in.Descripcion, in.DescHTML, in.Sucursal, strings.Join(in.Tipos, ","), round2(in.SalarioMin), round2(in.SalarioMax),
		in.SalarioPeriodo, in.SalarioOculto, in.HorarioTipo, in.HorarioTexto, in.Horario.JSON(), in.Publicada, vacCut(usuario, 120), now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetVacante(id)
}

func UpdateVacante(id int64, in VacanteInput) (*Vacante, error) {
	res, err := db.DB.Exec(`UPDATE vacantes SET titulo = ?, descripcion = ?, descripcion_html = ?, sucursal = ?, tipos = ?, salario_min = ?, salario_max = ?,
		salario_periodo = ?, salario_oculto = ?, horario_tipo = ?, horario_texto = ?, horario_json = ?, publicada = ?, updated_at = ? WHERE id = ?`,
		in.Titulo, in.Descripcion, in.DescHTML, in.Sucursal, strings.Join(in.Tipos, ","), round2(in.SalarioMin), round2(in.SalarioMax),
		in.SalarioPeriodo, in.SalarioOculto, in.HorarioTipo, in.HorarioTexto, in.Horario.JSON(), in.Publicada, vacNow(), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetVacante(id); err != nil {
			return nil, err
		}
	}
	return GetVacante(id)
}

// SetVacantePublicada pausa o vuelve a publicar una vacante.
func SetVacantePublicada(id int64, pub bool) error {
	res, err := db.DB.Exec("UPDATE vacantes SET publicada = ?, updated_at = ? WHERE id = ?", pub, vacNow(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetVacante(id); err != nil {
			return err
		}
	}
	return nil
}

func DeleteVacante(id int64) error {
	res, err := db.DB.Exec("DELETE FROM vacantes WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVacanteNotFound
	}
	return nil
}

// VacanteWhatsApp: a qué WhatsApp llega "Postularme" según la sucursal
// de la vacante (los mismos números del pie de página).
var VacanteWhatsApp = map[string]string{
	"hermosillo": "526622561704",
	"nogales":    "526316884527",
	"empalme":    "526621098934",
}

// WhatsAppURL: enlace de "Postularme" con el mensaje ya escrito.
func (v Vacante) WhatsAppURL() string {
	msg := "Hola, me interesa la vacante de " + v.Titulo + " (" + v.SucursalLabel + "). ¿Me pueden dar más información?"
	return "https://wa.me/" + v.WhatsAppNumero() + "?text=" + strings.ReplaceAll(url.QueryEscape(msg), "+", "%20")
}

// WhatsAppNumero: el que se configuró en /admin/vacantes → Configurar
// postulaciones; si no hay, el de la sucursal de la vacante.
func (v Vacante) WhatsAppNumero() string {
	if c := GetBolsaConfig(); c.WhatsApp != "" {
		return c.WhatsApp
	}
	num := VacanteWhatsApp[v.Sucursal]
	if num == "" {
		num = VacanteWhatsApp[SucursalDefault]
	}
	return num
}

func vacWaURL(num, msg string) string {
	return "https://wa.me/" + num + "?text=" + strings.ReplaceAll(url.QueryEscape(msg), "+", "%20")
}
