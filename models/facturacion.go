package models

import (
	"database/sql"
	"errors"
	"net/mail"
	"regexp"
	"strings"

	"avante-optics/db"
)

// FACTURACIÓN: solicitudes que llegan del formulario público /facturacion
// (ticket + datos fiscales). Tabla: db.EnsureFacturacionTable.
// El admin las ve en /admin/facturacion.

// Catálogo de régimen fiscal del SAT (c_RegimenFiscal, CFDI 4.0).
// Fisica / Moral: para qué tipo de RFC aplica cada uno.
type RegimenFiscal struct {
	Clave  string `json:"clave"`
	Nombre string `json:"nombre"`
	Fisica bool   `json:"fisica"`
	Moral  bool   `json:"moral"`
}

var RegimenesFiscales = []RegimenFiscal{
	{"601", "General de Ley Personas Morales", false, true},
	{"603", "Personas Morales con Fines no Lucrativos", false, true},
	{"605", "Sueldos y Salarios e Ingresos Asimilados a Salarios", true, false},
	{"606", "Arrendamiento", true, false},
	{"607", "Régimen de Enajenación o Adquisición de Bienes", true, false},
	{"608", "Demás ingresos", true, false},
	{"610", "Residentes en el Extranjero sin Establecimiento Permanente en México", true, true},
	{"611", "Ingresos por Dividendos (socios y accionistas)", true, false},
	{"612", "Personas Físicas con Actividades Empresariales y Profesionales", true, false},
	{"614", "Ingresos por intereses", true, false},
	{"615", "Régimen de los ingresos por obtención de premios", true, false},
	{"616", "Sin obligaciones fiscales", true, false},
	{"620", "Sociedades Cooperativas de Producción que optan por diferir sus ingresos", false, true},
	{"621", "Incorporación Fiscal", true, false},
	{"622", "Actividades Agrícolas, Ganaderas, Silvícolas y Pesqueras", false, true},
	{"623", "Opcional para Grupos de Sociedades", false, true},
	{"624", "Coordinados", false, true},
	{"625", "Actividades Empresariales con ingresos a través de Plataformas Tecnológicas", true, false},
	{"626", "Régimen Simplificado de Confianza", true, true},
}

// Usos de CFDI para una compra en la óptica, con los regímenes fiscales
// con los que se pueden usar (catálogo c_UsoCFDI del SAT), más las reglas
// de la óptica:
//   - Sueldos y salarios (605) no puede ser "Gastos en general".
//   - Persona física con actividades empresariales y profesionales (612) no
//     puede ser "Honorarios médicos".
type UsoCFDI struct {
	Key       string
	Label     string
	Regimenes []string
}

var UsosCFDI = []UsoCFDI{
	{"G03", "G03 · Gastos en general", []string{"601", "603", "606", "612", "620", "621", "622", "623", "624", "625", "626"}},
	{"G01", "G01 · Adquisición de mercancías", []string{"601", "603", "606", "612", "620", "621", "622", "623", "624", "625", "626"}},
	{"D01", "D01 · Honorarios médicos, dentales y gastos hospitalarios", []string{"605", "606", "607", "608", "611", "614", "615", "625"}},
	{"S01", "S01 · Sin efectos fiscales", nil}, // todos
}

// RegimenesCSV: "601,603,…" (vacío = todos) — para el formulario.
func (u UsoCFDI) RegimenesCSV() string { return strings.Join(u.Regimenes, ",") }

// UsoPermitido: ¿ese uso de CFDI se puede con ese régimen?
func UsoPermitido(uso, regimen string) bool {
	for _, u := range UsosCFDI {
		if u.Key != uso {
			continue
		}
		if len(u.Regimenes) == 0 {
			return true
		}
		for _, r := range u.Regimenes {
			if r == regimen {
				return true
			}
		}
		return false
	}
	return false
}

func usoLabel(k string) string {
	for _, u := range UsosCFDI {
		if u.Key == k {
			return u.Label
		}
	}
	return ""
}

// Forma de pago del ticket (catálogo c_FormaPago del SAT).
var FormasPagoFactura = []Sucursal{
	{"01", "Efectivo"},
	{"28", "Tarjeta de débito"},
	{"04", "Tarjeta de crédito"},
	{"03", "Transferencia"},
}

var FacturaEstados = []Sucursal{
	{"pendiente", "Pendiente"},
	{"facturada", "Facturada"},
}

var ErrFacturaNotFound = errors.New("solicitud de factura no encontrada")

func RegimenNombre(clave string) string {
	for _, r := range RegimenesFiscales {
		if r.Clave == clave {
			return r.Nombre
		}
	}
	return ""
}

type SolicitudFactura struct {
	ID            int64  `json:"id"`
	Nombre        string `json:"nombre"`
	RFC           string `json:"rfc"`
	Regimen       string `json:"regimen"`
	RegimenNombre string `json:"regimen_nombre"`
	CP            string `json:"cp"`
	UsoCFDI       string `json:"uso_cfdi"`
	UsoLabel      string `json:"uso_label"`
	FormaPago     string `json:"forma_pago"`
	FormaLabel    string `json:"forma_label"`
	Correo        string `json:"correo"`
	TicketKey     string `json:"-"`
	TieneTicket   bool   `json:"tiene_ticket"`
	TicketNombre  string `json:"ticket_nombre"`
	TicketTipo    string `json:"ticket_tipo"`
	TicketSize    int64  `json:"ticket_size"`
	TicketFolio   string `json:"ticket_folio"` // número de ticket (si no subió foto)
	VentaFolio    int64  `json:"venta_folio"`  // venta ligada a mano en el panel (0 = la del número)
	Estado        string `json:"estado"`
	CorreoEnviado bool   `json:"correo_enviado"`
	FacturadaAt   string `json:"facturada_at"`
	CreatedAt     string `json:"created_at"` // "YYYY-MM-DDTHH:MM:SS"
}

type FacturaInput struct {
	Nombre      string
	RFC         string
	Regimen     string
	CP          string
	UsoCFDI     string
	FormaPago   string
	Correo      string
	TicketFolio string
}

var folioLimpio = regexp.MustCompile(`[^A-Z0-9\-/ ]`)

// LimpiarFolio: número de ticket en mayúsculas, solo letras, números, - y /.
func (in *FacturaInput) LimpiarFolio() {
	f := strings.ToUpper(strings.TrimSpace(in.TicketFolio))
	f = folioLimpio.ReplaceAllString(f, "")
	f = strings.Join(strings.Fields(f), " ")
	if len(f) > 40 {
		f = f[:40]
	}
	in.TicketFolio = f
}

var (
	rfcRe = regexp.MustCompile(`^[A-ZÑ&]{3,4}[0-9]{6}[A-Z0-9]{3}$`)
	cpRe  = regexp.MustCompile(`^[0-9]{5}$`)
)

// Limpiar valida y normaliza. Regresa un mensaje para el usuario si algo falta.
func (in *FacturaInput) Limpiar() string {
	in.Nombre = vacCut(strings.Join(strings.Fields(in.Nombre), " "), 200)
	in.RFC = strings.ToUpper(strings.Join(strings.Fields(in.RFC), ""))
	in.RFC = strings.ReplaceAll(in.RFC, "-", "")
	in.Regimen = strings.TrimSpace(in.Regimen)
	in.CP = strings.TrimSpace(in.CP)
	in.UsoCFDI = strings.ToUpper(strings.TrimSpace(in.UsoCFDI))
	in.FormaPago = strings.TrimSpace(in.FormaPago)
	in.Correo = strings.ToLower(vacCut(in.Correo, 160))
	if in.UsoCFDI == "" {
		in.UsoCFDI = "G03"
	}
	if in.Nombre == "" {
		return "Escribe tu nombre completo o razón social, tal como aparece en tu constancia fiscal."
	}
	if !rfcRe.MatchString(in.RFC) {
		return "Revisa tu RFC: son 13 caracteres (persona física) o 12 (empresa)."
	}
	var reg *RegimenFiscal
	for i := range RegimenesFiscales {
		if RegimenesFiscales[i].Clave == in.Regimen {
			reg = &RegimenesFiscales[i]
		}
	}
	if reg == nil {
		return "Elige tu régimen fiscal."
	}
	moral := len([]rune(in.RFC)) == 12
	if (moral && !reg.Moral) || (!moral && !reg.Fisica) {
		if moral {
			return "Ese régimen fiscal no aplica para el RFC de una empresa."
		}
		return "Ese régimen fiscal no aplica para el RFC de una persona física."
	}
	if !cpRe.MatchString(in.CP) {
		return "El código postal debe tener 5 dígitos."
	}
	if usoLabel(in.UsoCFDI) == "" {
		return "Elige el uso del CFDI."
	}
	if !UsoPermitido(in.UsoCFDI, in.Regimen) {
		return "Ese uso del CFDI no se puede con tu régimen fiscal. Elige otro."
	}
	if !validKey(FormasPagoFactura, in.FormaPago) {
		return "Elige cómo pagaste: efectivo, tarjeta de débito, tarjeta de crédito o transferencia."
	}
	if a, err := mail.ParseAddress(in.Correo); err != nil || a.Address != in.Correo || !strings.Contains(in.Correo[strings.LastIndex(in.Correo, "@"):], ".") {
		return "Escribe un correo válido: ahí te enviaremos tu factura."
	}
	return ""
}

const facCols = `id, nombre, rfc, regimen, cp, uso_cfdi, forma_pago, correo, ticket_key, ticket_nombre, ticket_tipo, ticket_size, ticket_folio,
	COALESCE(venta_folio, 0), estado, correo_enviado, IFNULL(DATE_FORMAT(facturada_at, '%Y-%m-%dT%H:%i:%s'), ''), DATE_FORMAT(created_at, '%Y-%m-%dT%H:%i:%s')`

func scanFactura(sc interface{ Scan(...interface{}) error }) (*SolicitudFactura, error) {
	var f SolicitudFactura
	if err := sc.Scan(&f.ID, &f.Nombre, &f.RFC, &f.Regimen, &f.CP, &f.UsoCFDI, &f.FormaPago, &f.Correo, &f.TicketKey, &f.TicketNombre,
		&f.TicketTipo, &f.TicketSize, &f.TicketFolio, &f.VentaFolio, &f.Estado, &f.CorreoEnviado, &f.FacturadaAt, &f.CreatedAt); err != nil {
		return nil, err
	}
	f.TieneTicket = f.TicketKey != ""
	f.RegimenNombre = RegimenNombre(f.Regimen)
	f.UsoLabel = usoLabel(f.UsoCFDI)
	if f.UsoLabel == "" {
		f.UsoLabel = f.UsoCFDI
	}
	f.FormaLabel = labelOf(FormasPagoFactura, f.FormaPago)
	if f.FormaLabel == "" {
		f.FormaLabel = "—"
	}
	if !validKey(FacturaEstados, f.Estado) {
		f.Estado = "pendiente"
	}
	return &f, nil
}

func CreateSolicitudFactura(in FacturaInput, key, nombre, tipo string, size int64) (*SolicitudFactura, error) {
	now := vacNow()
	res, err := db.DB.Exec(`INSERT INTO solicitudes_factura (nombre, rfc, regimen, cp, uso_cfdi, forma_pago, correo,
		ticket_key, ticket_nombre, ticket_tipo, ticket_size, ticket_folio, estado, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pendiente', ?, ?)`,
		in.Nombre, in.RFC, in.Regimen, in.CP, in.UsoCFDI, in.FormaPago, in.Correo, key, vacCut(nombre, 200), vacCut(tipo, 80), size, in.TicketFolio, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetSolicitudFactura(id)
}

func GetSolicitudFactura(id int64) (*SolicitudFactura, error) {
	f, err := scanFactura(db.DB.QueryRow("SELECT "+facCols+" FROM solicitudes_factura WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFacturaNotFound
	}
	return f, err
}

func ListSolicitudesFactura() ([]SolicitudFactura, error) {
	rows, err := db.DB.Query("SELECT " + facCols + " FROM solicitudes_factura ORDER BY created_at DESC, id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SolicitudFactura{}
	for rows.Next() {
		f, err := scanFactura(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

// SetFacturaEstado: pendiente / facturada.
func SetFacturaEstado(id int64, estado string) error {
	if !validKey(FacturaEstados, estado) {
		return errors.New("estado no válido")
	}
	if _, err := GetSolicitudFactura(id); err != nil {
		return err
	}
	now := vacNow()
	var fa interface{}
	if estado == "facturada" {
		fa = now
	}
	_, err := db.DB.Exec("UPDATE solicitudes_factura SET estado = ?, facturada_at = ?, updated_at = ? WHERE id = ?", estado, fa, now, id)
	return err
}

func MarcarFacturaCorreo(id int64) {
	db.DB.Exec("UPDATE solicitudes_factura SET correo_enviado = 1 WHERE id = ?", id)
}

// DeleteSolicitudFactura borra el registro y regresa la key del ticket.
func DeleteSolicitudFactura(id int64) (string, error) {
	f, err := GetSolicitudFactura(id)
	if err != nil {
		return "", err
	}
	if _, err := db.DB.Exec("DELETE FROM solicitudes_factura WHERE id = ?", id); err != nil {
		return "", err
	}
	return f.TicketKey, nil
}

/* ---------------- correos que reciben las solicitudes ---------------- */

const settingFacturacionCorreos = "facturacion_correos"

// FacturacionCorreosMax: cuántos correos se pueden poner (caben en la tabla settings).
const FacturacionCorreosMax = 5

var ErrFacturacionCorreo = errors.New("correo no válido")

// FacturacionCorreos: los correos que puso el admin o el auxiliar
// administrativo en /admin/facturacion (vacío = usar el de respaldo).
func FacturacionCorreos() []string {
	v, err := GetSetting(settingFacturacionCorreos, "")
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, a := range strings.Split(v, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// LimpiarCorreoFactura valida un correo y lo regresa en minúsculas.
func LimpiarCorreoFactura(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 120 || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
		return "", false
	}
	return s, true
}

// SetFacturacionCorreos guarda la lista (sin repetidos, máximo 5).
func SetFacturacionCorreos(list []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, a := range list {
		c, ok := LimpiarCorreoFactura(a)
		if !ok {
			return nil, ErrFacturacionCorreo
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if len(out) > FacturacionCorreosMax {
		out = out[:FacturacionCorreosMax]
	}
	v := strings.Join(out, ",")
	for len(v) > 255 && len(out) > 0 { // la columna de settings es de 255
		out = out[:len(out)-1]
		v = strings.Join(out, ",")
	}
	return out, SetSetting(settingFacturacionCorreos, v)
}
