package models

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"avante-optics/db"
)

// DASHBOARD del admin: las estadísticas que normalmente se exportan
// desde Recepción (citas, exámenes, Clarito+, caja), Inventario y el
// Punto de venta, juntas en una sola vista con tres pestañas.
//
// Todo se calcula para un periodo (desde/hasta, ambas incluidas) y se
// compara contra el periodo anterior del mismo largo. Las fechas de la
// base ya están en hora de Hermosillo (posNow), así que se filtra tal
// cual por día.

type DashSerie struct {
	K     string  `json:"k"`
	Label string  `json:"label"`
	A     float64 `json:"a"` // valor principal (citas / total vendido / entradas)
	B     float64 `json:"b"` // secundario (asistieron / ventas / salidas)
	C     float64 `json:"c"` // terciario (no asistieron / — / ventas)
	D     float64 `json:"d"` // cuarto (canceladas)
}

type DashItem struct {
	K     string  `json:"k"`
	Label string  `json:"label"`
	N     float64 `json:"n"`
	M     float64 `json:"m,omitempty"`
	Extra string  `json:"extra,omitempty"`
}

type DashRecepcion struct {
	Citas         int         `json:"citas"`
	CitasPrev     int         `json:"citas_prev"`
	Asistio       int         `json:"asistio"`
	AsistioPrev   int         `json:"asistio_prev"`
	NoAsistio     int         `json:"no_asistio"`
	Cancelada     int         `json:"cancelada"`
	PorAtender    int         `json:"por_atender"`
	Compro        int         `json:"compro"`
	NoCompro      int         `json:"no_compro"`
	SinRegistrar  int         `json:"sin_registrar"`
	Chequeos      int         `json:"chequeos"`
	Web           int         `json:"web"`
	Recepcion     int         `json:"recepcion"`
	Serie         []DashSerie `json:"serie"`
	PorTag        []DashItem  `json:"por_tag"`
	Como          []DashItem  `json:"como"`
	ComoTotal     int         `json:"como_total"`
	Horas         []DashItem  `json:"horas"`
	Dias          []DashItem  `json:"dias"` // asistencias y compras por día de la semana
	Examenes      int         `json:"examenes"`
	ExamenesPrev  int         `json:"examenes_prev"`
	OrdenesLab    int         `json:"ordenes_lab"`
	Garantias     int         `json:"garantias"`
	ClaritoNuevos []DashItem  `json:"clarito_nuevos"`
	CajaEntradas  float64     `json:"caja_entradas"`
	CajaSalidas   float64     `json:"caja_salidas"`
	CajaConceptos []DashItem  `json:"caja_conceptos"`
	Cortes        int         `json:"cortes"`
	CortesDif     float64     `json:"cortes_dif"`
	// ¿Compraron? por categoría: de los que asistieron (sin chequeos),
	// cuántos compraron, cuántos no y a cuántos no se les registró,
	// separado por etiqueta, por quién hizo la cita y por cómo nos conocieron.
	Conversion []DashConv `json:"conversion"`
	// Citas que asistieron (sin chequeos) y no tienen registrado si compraron.
	SinRegLista []DashSinReg `json:"sin_reg_lista"`
}

type DashSinReg struct {
	ID       int64  `json:"id"`
	Fecha    string `json:"fecha"`
	Hora     string `json:"hora"`
	Nombre   string `json:"nombre"`
	Celular  string `json:"celular"`
	Tag      string `json:"tag"` // mismas claves que DashConv.K
	TagLabel string `json:"tag_label"`
	Origen   string `json:"origen"` // "web" | "recepcion"
	Como     string `json:"como"`
	ComoLbl  string `json:"como_label"`
}

func dashComoLabel(k string) string {
	if k == "" {
		return "No contestaron"
	}
	if l := dashComo[k]; l != "" {
		return l
	}
	return strings.ToUpper(k[:1]) + strings.ReplaceAll(k[1:], "_", " ")
}

type DashConv struct {
	Grupo  string `json:"grupo"` // "tag" | "origen" | "como"
	K      string `json:"k"`
	Label  string `json:"label"`
	Si     int    `json:"si"`
	No     int    `json:"no"`
	SinReg int    `json:"sin_reg"`
}

type DashInventario struct {
	Articulos     int         `json:"articulos"`
	Servicios     int         `json:"servicios"`
	Unidades      int         `json:"unidades"`
	ValorCosto    float64     `json:"valor_costo"`
	ValorVenta    float64     `json:"valor_venta"`
	BajoMinimo    int         `json:"bajo_minimo"`
	SinExistencia int         `json:"sin_existencia"`
	Movs          []DashItem  `json:"movs"` // por tipo: N = movimientos, M = piezas
	Entradas      int         `json:"entradas"`
	Salidas       int         `json:"salidas"`
	Serie         []DashSerie `json:"serie"`
	TopSalidas    []DashItem  `json:"top_salidas"`
	BajoLista     []DashItem  `json:"bajo_lista"`
	Ajustes       int         `json:"ajustes"`
	// Lo que hay HOY en existencia (ya no hay departamentos):
	// N = piezas, M = modelos (artículos), Extra = color (hex) en colores.
	PorCategoria []DashItem `json:"por_categoria"` // categoría del artículo
	PorTipo      []DashItem `json:"por_tipo"`      // tipo de armazón: Redondo, Aviador…
	PorMaterial  []DashItem `json:"por_material"`  // Titanio, Acetato… (un armazón cuenta en cada uno de sus materiales)
	PorLente     []DashItem `json:"por_lente"`     // mica: oftálmico / de sol
	PorColor     []DashItem `json:"por_color"`     // color principal
	PorMarca     []DashItem `json:"por_marca"`     // las 12 marcas con más piezas
}

type DashPos struct {
	Ventas        int         `json:"ventas"`
	VentasPrev    int         `json:"ventas_prev"`
	Total         float64     `json:"total"`
	TotalPrev     float64     `json:"total_prev"`
	Descuentos    float64     `json:"descuentos"`
	Efectivo      float64     `json:"efectivo"`
	Tarjeta       float64     `json:"tarjeta"`
	Transferencia float64     `json:"transferencia"`
	Vales         float64     `json:"vales"`
	Cheque        float64     `json:"cheque"`
	Credito       float64     `json:"credito"`
	SaldoPeriodo  float64     `json:"saldo_periodo"`
	Propinas      float64     `json:"propinas"`
	Canceladas    int         `json:"canceladas"`
	CanceladoMto  float64     `json:"cancelado_monto"`
	Abonos        float64     `json:"abonos"`
	AbonosN       int         `json:"abonos_n"`
	Cartera       float64     `json:"cartera"`
	CarteraN      int         `json:"cartera_n"`
	Vencido       float64     `json:"vencido"`
	VencidoN      int         `json:"vencido_n"`
	Piezas        int         `json:"piezas"`
	Serie         []DashSerie `json:"serie"`
	Cajeros       []DashItem  `json:"cajeros"`
	TopProductos  []DashItem  `json:"top_productos"`
	Horas         []DashItem  `json:"horas"`
	// Análisis financiero: costo de lo vendido con el costo que tenga
	// cada artículo en el inventario (precio_costo). Lo que no tiene costo
	// capturado se cuenta aparte para saber qué tan completo está.
	CostoVendido   float64 `json:"costo_vendido"`
	VentaConCosto  float64 `json:"venta_con_costo"`
	VentaSinCosto  float64 `json:"venta_sin_costo"`
	PiezasSinCosto int     `json:"piezas_sin_costo"`
}

type Dashboard struct {
	Desde      string         `json:"desde"`
	Hasta      string         `json:"hasta"`
	PrevDesde  string         `json:"prev_desde"`
	PrevHasta  string         `json:"prev_hasta"`
	Modo       string         `json:"modo"` // hora | dia | mes
	Hoy        string         `json:"hoy"`
	Recepcion  DashRecepcion  `json:"recepcion"`
	Optometria DashOptometria `json:"optometria"`
	Inventario DashInventario `json:"inventario"`
	Pos        DashPos        `json:"pos"`
}

var dashMeses = []string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}
var dashDiasSem = []string{"Domingo", "Lunes", "Martes", "Miércoles", "Jueves", "Viernes", "Sábado"}

var dashTags = [][2]string{{"sitio_web", "Sitio web"}, {"sin_cita", "Vino sin cita"}, {"chequeo", "Chequeo"},
	{"telefono", "Por teléfono"}, {"whatsapp", "Por WhatsApp"}, {"", "Sin etiqueta"}}

var dashComo = map[string]string{"facebook": "Facebook", "instagram": "Instagram", "television": "Televisión",
	"tiktok": "TikTok", "sitio_web": "Sitio web", "google_maps": "Google Maps", "familiares": "Familiares",
	"amigos": "Amigos", "recomendado": "Me recomendaron", "casualidad": "Pasé por casualidad",
	"recurrente": "Cliente recurrente", "otro": "Otro"}

var dashMovLabel = map[string]string{"inicial": "Alta de artículo", "entrada": "Entradas", "salida": "Salidas",
	"ajuste": "Ajustes de inventario", "venta": "Ventas"}

// dashBuckets arma las claves vacías de la gráfica según el periodo.
func dashBuckets(desde, hasta, modo string) []DashSerie {
	out := []DashSerie{}
	a, _ := time.Parse("2006-01-02", desde)
	z, _ := time.Parse("2006-01-02", hasta)
	switch modo {
	case "hora":
		for h := 8; h <= 20; h++ {
			out = append(out, DashSerie{K: dashPad(h), Label: dashHora(h)})
		}
	case "dia":
		for d := a; !d.After(z); d = d.AddDate(0, 0, 1) {
			out = append(out, DashSerie{K: d.Format("2006-01-02"), Label: d.Format("2") + " " + dashMeses[d.Month()-1]})
		}
	default:
		for d := time.Date(a.Year(), a.Month(), 1, 0, 0, 0, 0, time.UTC); !d.After(z); d = d.AddDate(0, 1, 0) {
			out = append(out, DashSerie{K: d.Format("2006-01"), Label: dashMeses[d.Month()-1] + " " + d.Format("06")})
		}
	}
	return out
}

func dashPad(h int) string { return fmt.Sprintf("%02d", h) }

func dashHora(h int) string {
	s := "am"
	if h >= 12 {
		s = "pm"
	}
	x := h % 12
	if x == 0 {
		x = 12
	}
	return strconv.Itoa(x) + " " + s
}

// dashKey: clave del bucket para una fecha "YYYY-MM-DD HH:MM:SS".
func dashKey(ts, modo string) string {
	switch modo {
	case "hora":
		if len(ts) >= 13 {
			return ts[11:13]
		}
		return ""
	case "dia":
		if len(ts) >= 10 {
			return ts[:10]
		}
	default:
		if len(ts) >= 7 {
			return ts[:7]
		}
	}
	return ""
}

// dashSerieIdx: índice del bucket; mete en la serie una hora fuera de 8–20 (citas o ventas
// a deshoras) en su lugar.
func dashSerieIdx(serie *[]DashSerie, k, modo string) int {
	for i := range *serie {
		if (*serie)[i].K == k {
			return i
		}
	}
	if modo != "hora" || k == "" {
		return -1
	}
	h := 0
	for _, ch := range k {
		h = h*10 + int(ch-'0')
	}
	*serie = append(*serie, DashSerie{K: k, Label: dashHora(h)})
	sort.Slice(*serie, func(i, j int) bool { return (*serie)[i].K < (*serie)[j].K })
	for i := range *serie {
		if (*serie)[i].K == k {
			return i
		}
	}
	return -1
}

func sortItems(xs []DashItem, limit int) []DashItem {
	sort.SliceStable(xs, func(i, j int) bool {
		if xs[i].N != xs[j].N {
			return xs[i].N > xs[j].N
		}
		return xs[i].M > xs[j].M
	})
	if limit > 0 && len(xs) > limit {
		xs = xs[:limit]
	}
	return xs
}

// DashboardPeriodo: modo de agrupación y periodo anterior del mismo largo.
func DashboardPeriodo(desde, hasta string) (modo, pDesde, pHasta string) {
	a, _ := time.Parse("2006-01-02", desde)
	z, _ := time.Parse("2006-01-02", hasta)
	days := int(z.Sub(a).Hours()/24) + 1
	switch {
	case days <= 1:
		modo = "hora"
	case days <= 62:
		modo = "dia"
	default:
		modo = "mes"
	}
	// Si empieza el día 1 y no se sale del mes (mes completo o "este
	// mes" hasta hoy), se compara contra los mismos días del mes anterior:
	// 1–15 dic contra 1–15 nov; diciembre completo contra noviembre completo.
	if a.Day() == 1 && z.Month() == a.Month() && z.Year() == a.Year() {
		pa := a.AddDate(0, -1, 0)
		finPrev := a.AddDate(0, 0, -1)
		pz := pa.AddDate(0, 0, z.Day()-1)
		if z.AddDate(0, 0, 1).Day() == 1 || pz.After(finPrev) {
			pz = finPrev
		}
		return modo, pa.Format("2006-01-02"), pz.Format("2006-01-02")
	}
	// Desde el 1 de enero ("este año"): los mismos días del año pasado.
	if a.Month() == time.January && a.Day() == 1 && z.Year() == a.Year() {
		return modo, a.AddDate(-1, 0, 0).Format("2006-01-02"), z.AddDate(-1, 0, 0).Format("2006-01-02")
	}
	pz := a.AddDate(0, 0, -1)
	pa := pz.AddDate(0, 0, -(days - 1))
	return modo, pa.Format("2006-01-02"), pz.Format("2006-01-02")
}

// GetDashboard junta las tres secciones.
func GetDashboard(desde, hasta string) (*Dashboard, error) {
	modo, pd, ph := DashboardPeriodo(desde, hasta)
	d := &Dashboard{Desde: desde, Hasta: hasta, PrevDesde: pd, PrevHasta: ph, Modo: modo, Hoy: PosToday()}
	if err := dashRecepcion(d); err != nil {
		return nil, err
	}
	if err := dashOptometria(d); err != nil {
		return nil, err
	}
	if err := dashInventario(d); err != nil {
		return nil, err
	}
	if err := dashPos(d); err != nil {
		return nil, err
	}
	return d, nil
}

func dashCount(q string, args ...interface{}) int {
	var n int
	_ = db.DB.QueryRow(q, args...).Scan(&n)
	return n
}

/* ---------------- Recepción ---------------- */

func dashRecepcion(d *Dashboard) error {
	r := &d.Recepcion
	r.Serie = dashBuckets(d.Desde, d.Hasta, d.Modo)
	rows, err := db.DB.Query(`SELECT a.id, TRIM(CONCAT(COALESCE(a.nombre, ''), ' ', COALESCE(a.apellido, ''))), COALESCE(a.celular, ''),
			DATE_FORMAT(a.appt_date, '%Y-%m-%d'), COALESCE(a.appt_time, ''), COALESCE(a.status, ''),
			COALESCE(a.origen, ''), COALESCE(a.cuestionario, ''), COALESCE(t.tag, ''), f.compro
		FROM appointments a
		LEFT JOIN appointment_tags t ON t.appointment_id = a.id
		LEFT JOIN appointment_followups f ON f.appointment_id = a.id
		WHERE a.appt_date BETWEEN ? AND ?`, d.Desde, d.Hasta)
	if err != nil {
		return err
	}
	tagN := map[string]int{}
	como := map[string]int{}
	horas := map[int]int{}
	type diaAgg struct{ asis, compro int }
	dias := map[int]*diaAgg{}
	type convAgg struct{ si, no, sr int }
	conv := map[string]map[string]*convAgg{"tag": {}, "origen": {}, "como": {}}
	sumConv := func(grupo, k string, compro sql.NullInt64) {
		x := conv[grupo][k]
		if x == nil {
			x = &convAgg{}
			conv[grupo][k] = x
		}
		switch {
		case !compro.Valid:
			x.sr++
		case compro.Int64 == 1:
			x.si++
		default:
			x.no++
		}
	}
	for rows.Next() {
		var apptID int64
		var nombre, celular, fecha, hora, status, origen, cuest, tag string
		var compro sql.NullInt64
		if err := rows.Scan(&apptID, &nombre, &celular, &fecha, &hora, &status, &origen, &cuest, &tag, &compro); err != nil {
			rows.Close()
			return err
		}
		r.Citas++
		known := false
		for _, t := range dashTags {
			if t[0] != "" && t[0] == tag {
				known = true
			}
		}
		if !known {
			tag = ""
		}
		comoK := ""
		if strings.HasPrefix(strings.TrimSpace(cuest), "{") {
			var q map[string]interface{}
			if json.Unmarshal([]byte(cuest), &q) == nil {
				if v, ok := q["como_se_entero"].(string); ok {
					comoK = strings.TrimSpace(v)
				}
			}
		}
		hh := -1
		if len(hora) >= 2 {
			h := 0
			ok := true
			for _, ch := range strings.SplitN(hora, ":", 2)[0] {
				if ch < '0' || ch > '9' {
					ok = false
					break
				}
				h = h*10 + int(ch-'0')
			}
			if ok {
				hh = h
			}
		}
		key := ""
		if d.Modo == "hora" {
			if hh >= 0 {
				key = dashPad(hh)
			}
		} else {
			key = dashKey(fecha+" 00:00:00", d.Modo)
		}
		idx := dashSerieIdx(&r.Serie, key, d.Modo)
		if idx >= 0 {
			r.Serie[idx].A++
		}
		switch status {
		case "asistio":
			r.Asistio++
			if idx >= 0 {
				r.Serie[idx].B++
			}
			if t, err := time.Parse("2006-01-02", fecha); err == nil {
				wd := int(t.Weekday())
				if dias[wd] == nil {
					dias[wd] = &diaAgg{}
				}
				dias[wd].asis++
				if compro.Valid && compro.Int64 == 1 && tag != "chequeo" {
					dias[wd].compro++
				}
			}
			switch {
			case tag == "chequeo":
				r.Chequeos++
			case !compro.Valid:
				r.SinRegistrar++
			case compro.Int64 == 1:
				r.Compro++
			default:
				r.NoCompro++
			}
			if tag != "chequeo" {
				sumConv("tag", tag, compro)
				org := "web"
				if origen == "recepcion" {
					org = "recepcion"
				}
				sumConv("origen", org, compro)
				sumConv("como", comoK, compro)
				if !compro.Valid {
					tagLbl := "Sin etiqueta"
					for _, t := range dashTags {
						if t[0] == tag {
							tagLbl = t[1]
						}
					}
					hr := hora
					if len(hr) > 5 {
						hr = hr[:5]
					}
					r.SinRegLista = append(r.SinRegLista, DashSinReg{ID: apptID, Fecha: fecha, Hora: hr, Nombre: nombre, Celular: celular,
						Tag: tag, TagLabel: tagLbl, Origen: org, Como: comoK, ComoLbl: dashComoLabel(comoK)})
				}
			}
		case "no_asistio":
			r.NoAsistio++
			if idx >= 0 {
				r.Serie[idx].C++
			}
		case "cancelada":
			r.Cancelada++
			if idx >= 0 {
				r.Serie[idx].D++
			}
		default:
			r.PorAtender++
		}
		if status != "cancelada" && hh >= 0 {
			horas[hh]++
		}
		if origen == "recepcion" {
			r.Recepcion++
		} else {
			r.Web++
		}
		tagN[tag]++
		if comoK != "" {
			como[comoK]++
			r.ComoTotal++
		}
	}
	rows.Close()
	addConv := func(grupo, k, label string) {
		if x := conv[grupo][k]; x != nil {
			r.Conversion = append(r.Conversion, DashConv{Grupo: grupo, K: k, Label: label, Si: x.si, No: x.no, SinReg: x.sr})
		}
	}
	for _, t := range dashTags {
		if t[0] != "chequeo" {
			addConv("tag", t[0], t[1])
		}
	}
	addConv("origen", "web", "Por la web")
	addConv("origen", "recepcion", "Por recepción")
	comoKeys := []string{}
	for k := range conv["como"] {
		if k != "" {
			comoKeys = append(comoKeys, k)
		}
	}
	// Las que más asistentes tienen primero.
	sort.Slice(comoKeys, func(i, j int) bool {
		a, b := conv["como"][comoKeys[i]], conv["como"][comoKeys[j]]
		if na, nb := a.si+a.no+a.sr, b.si+b.no+b.sr; na != nb {
			return na > nb
		}
		return comoKeys[i] < comoKeys[j]
	})
	for _, k := range comoKeys {
		addConv("como", k, dashComoLabel(k))
	}
	// Las más recientes primero.
	sort.SliceStable(r.SinRegLista, func(i, j int) bool {
		a, b := r.SinRegLista[i], r.SinRegLista[j]
		if a.Fecha != b.Fecha {
			return a.Fecha > b.Fecha
		}
		return a.Hora > b.Hora
	})
	addConv("como", "", "No contestaron")
	for _, t := range dashTags {
		r.PorTag = append(r.PorTag, DashItem{K: t[0], Label: t[1], N: float64(tagN[t[0]])})
	}
	for k, n := range como {
		lbl := dashComo[k]
		if lbl == "" {
			lbl = strings.ToUpper(k[:1]) + strings.ReplaceAll(k[1:], "_", " ")
		}
		r.Como = append(r.Como, DashItem{K: k, Label: lbl, N: float64(n)})
	}
	r.Como = sortItems(r.Como, 0)
	for h, n := range horas {
		r.Horas = append(r.Horas, DashItem{K: dashPad(h), Label: dashHora(h), N: float64(n)})
	}
	sort.Slice(r.Horas, func(i, j int) bool { return r.Horas[i].K < r.Horas[j].K })
	for _, wd := range []int{1, 2, 3, 4, 5, 6, 0} {
		if x := dias[wd]; x != nil {
			r.Dias = append(r.Dias, DashItem{K: strconv.Itoa(wd), Label: dashDiasSem[wd], N: float64(x.compro), M: float64(x.asis)})
		}
	}

	_ = db.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(status = 'asistio'), 0) FROM appointments WHERE appt_date BETWEEN ? AND ?`,
		d.PrevDesde, d.PrevHasta).Scan(&r.CitasPrev, &r.AsistioPrev)

	a1, z1 := d.Desde+" 00:00:00", d.Hasta+" 23:59:59"
	a0, z0 := d.PrevDesde+" 00:00:00", d.PrevHasta+" 23:59:59"
	r.Examenes = dashCount("SELECT COUNT(*) FROM eye_exams WHERE created_at BETWEEN ? AND ?", a1, z1)
	r.ExamenesPrev = dashCount("SELECT COUNT(*) FROM eye_exams WHERE created_at BETWEEN ? AND ?", a0, z0)
	r.OrdenesLab = dashCount("SELECT COUNT(*) FROM lab_order_sheets WHERE kind = 'laboratorio' AND created_at BETWEEN ? AND ?", a1, z1)
	r.Garantias = dashCount("SELECT COUNT(*) FROM lab_order_sheets WHERE kind = 'garantia' AND created_at BETWEEN ? AND ?", a1, z1)

	hojaLbl := map[string]string{"miembros": "Miembros", "vip": "VIP", "contactos": "Contactos"}
	for _, h := range []string{"miembros", "vip", "contactos"} {
		n := dashCount("SELECT COUNT(*) FROM clarito_plus_registros WHERE hoja = ? AND created_at BETWEEN ? AND ?", h, a1, z1)
		tot := dashCount("SELECT COUNT(*) FROM clarito_plus_registros WHERE hoja = ?", h)
		r.ClaritoNuevos = append(r.ClaritoNuevos, DashItem{K: h, Label: hojaLbl[h], N: float64(n), M: float64(tot)})
	}

	crow, err := db.DB.Query(`SELECT concepto, tipo, COUNT(*), COALESCE(SUM(monto), 0) FROM caja_movimientos
		WHERE cancelado = 0 AND created_at BETWEEN ? AND ? GROUP BY concepto, tipo`, a1, z1)
	if err == nil {
		for crow.Next() {
			var con, tipo string
			var n int
			var m float64
			if crow.Scan(&con, &tipo, &n, &m) != nil {
				continue
			}
			lbl := con
			if cc, ok := CajaConceptos[con]; ok {
				lbl = cc.Label
			}
			if tipo == "entrada" {
				r.CajaEntradas += m
			} else {
				r.CajaSalidas += m
			}
			r.CajaConceptos = append(r.CajaConceptos, DashItem{K: con, Label: lbl, N: round2(m), M: float64(n), Extra: tipo})
		}
		crow.Close()
	}
	r.CajaConceptos = sortItems(r.CajaConceptos, 0)
	r.CajaEntradas, r.CajaSalidas = round2(r.CajaEntradas), round2(r.CajaSalidas)
	_ = db.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(diferencia), 0) FROM caja_cortes WHERE created_at BETWEEN ? AND ?", a1, z1).
		Scan(&r.Cortes, &r.CortesDif)
	r.CortesDif = round2(r.CortesDif)
	return nil
}

/* ---------------- Inventario ---------------- */

func dashInventario(d *Dashboard) error {
	v := &d.Inventario
	_ = db.DB.QueryRow(`SELECT COALESCE(SUM(servicio = 0), 0), COALESCE(SUM(servicio = 1), 0),
			COALESCE(SUM(CASE WHEN servicio = 0 AND cantidad_actual > 0 THEN cantidad_actual ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN servicio = 0 AND cantidad_actual > 0 THEN cantidad_actual * precio_costo ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN servicio = 0 AND cantidad_actual > 0 THEN cantidad_actual * precio_venta ELSE 0 END), 0),
			COALESCE(SUM(servicio = 0 AND inv_minimo > 0 AND cantidad_actual < inv_minimo), 0),
			COALESCE(SUM(servicio = 0 AND cantidad_actual <= 0), 0)
		FROM inventory_items`).Scan(&v.Articulos, &v.Servicios, &v.Unidades, &v.ValorCosto, &v.ValorVenta, &v.BajoMinimo, &v.SinExistencia)
	v.ValorCosto, v.ValorVenta = round2(v.ValorCosto), round2(v.ValorVenta)

	a1, z1 := d.Desde+" 00:00:00", d.Hasta+" 23:59:59"
	v.Serie = dashBuckets(d.Desde, d.Hasta, d.Modo)
	rows, err := db.DB.Query(`SELECT DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), tipo, cantidad,
			existencia_antes, existencia_despues
		FROM inv_movimientos WHERE created_at BETWEEN ? AND ?`, a1, z1)
	if err != nil {
		return err
	}
	byTipo := map[string]*DashItem{}
	for rows.Next() {
		var ts, tipo string
		var cant, antes, despues int
		if err := rows.Scan(&ts, &tipo, &cant, &antes, &despues); err != nil {
			rows.Close()
			return err
		}
		if byTipo[tipo] == nil {
			lbl := dashMovLabel[tipo]
			if lbl == "" {
				lbl = tipo
			}
			byTipo[tipo] = &DashItem{K: tipo, Label: lbl}
		}
		// cantidad ya viene con signo (+ entra, − sale); si un registro
		// viejo no la trae, se saca de la existencia antes/después.
		delta := cant
		if delta == 0 {
			delta = despues - antes
		}
		byTipo[tipo].N++
		ad := delta
		if ad < 0 {
			ad = -ad
		}
		byTipo[tipo].M += float64(ad)
		idx := dashSerieIdx(&v.Serie, dashKey(ts, d.Modo), d.Modo)
		if delta > 0 {
			v.Entradas += delta
			if idx >= 0 {
				v.Serie[idx].A += float64(delta)
			}
		} else if delta < 0 {
			v.Salidas += -delta
			if idx >= 0 {
				v.Serie[idx].B += float64(-delta)
			}
		}
	}
	rows.Close()
	for _, t := range []string{"venta", "entrada", "salida", "ajuste", "inicial"} {
		if x := byTipo[t]; x != nil {
			v.Movs = append(v.Movs, *x)
			delete(byTipo, t)
		}
	}
	for _, x := range byTipo {
		v.Movs = append(v.Movs, *x)
	}

	trow, err := db.DB.Query(`SELECT COALESCE(i.clave, ''), COALESCE(i.descripcion, ''), COALESCE(SUM(-m.cantidad), 0) AS piezas,
			COALESCE(i.cantidad_actual, 0)
		FROM inv_movimientos m JOIN inventory_items i ON i.id = m.item_id
		WHERE m.created_at BETWEEN ? AND ? AND m.tipo IN ('venta', 'salida')
		GROUP BY m.item_id HAVING piezas > 0 ORDER BY piezas DESC LIMIT 8`, a1, z1)
	if err == nil {
		for trow.Next() {
			var x DashItem
			var exist int
			if trow.Scan(&x.K, &x.Label, &x.N, &exist) == nil {
				x.M = float64(exist)
				v.TopSalidas = append(v.TopSalidas, x)
			}
		}
		trow.Close()
	}

	brow, err := db.DB.Query(`SELECT COALESCE(clave, ''), COALESCE(descripcion, ''), cantidad_actual, inv_minimo
		FROM inventory_items WHERE servicio = 0 AND inv_minimo > 0 AND cantidad_actual < inv_minimo
		ORDER BY (inv_minimo - cantidad_actual) DESC, descripcion LIMIT 12`)
	if err == nil {
		for brow.Next() {
			var x DashItem
			if brow.Scan(&x.K, &x.Label, &x.N, &x.M) == nil {
				v.BajoLista = append(v.BajoLista, x)
			}
		}
		brow.Close()
	}

	dashExistencias(v)
	v.Ajustes = dashCount("SELECT COUNT(*) FROM inv_ajustes WHERE created_at BETWEEN ? AND ?", a1, z1)
	return nil
}

/* ---------------- Punto de venta ---------------- */

func dashPos(d *Dashboard) error {
	p := &d.Pos
	a1, z1 := d.Desde+" 00:00:00", d.Hasta+" 23:59:59"
	a0, z0 := d.PrevDesde+" 00:00:00", d.PrevHasta+" 23:59:59"
	p.Serie = dashBuckets(d.Desde, d.Hasta, d.Modo)
	rows, err := db.DB.Query(`SELECT DATE_FORMAT(s.created_at, '%Y-%m-%d %H:%i:%s'), COALESCE(s.cajero, ''), s.total, s.descuento,
			s.efectivo - s.cambio, s.tarjeta, s.transferencia, s.vales, s.cheque, s.credito, s.propina, s.cancelada,
			COALESCE(cr.saldo, 0)
		FROM pos_sales s LEFT JOIN pos_credits cr ON cr.sale_id = s.id
		WHERE s.created_at BETWEEN ? AND ?`, a1, z1)
	if err != nil {
		return err
	}
	type caj struct {
		n int
		t float64
	}
	cajeros := map[string]*caj{}
	horas := map[string]float64{}
	for rows.Next() {
		var ts, cajero string
		var total, desc, ef, ta, tr, va, ch, cr, prop, saldo float64
		var canc bool
		if err := rows.Scan(&ts, &cajero, &total, &desc, &ef, &ta, &tr, &va, &ch, &cr, &prop, &canc, &saldo); err != nil {
			rows.Close()
			return err
		}
		if canc {
			p.Canceladas++
			p.CanceladoMto += total
			continue
		}
		p.Ventas++
		p.Total += total
		p.Descuentos += desc
		p.Efectivo += ef
		p.Tarjeta += ta
		p.Transferencia += tr
		p.Vales += va
		p.Cheque += ch
		p.Credito += cr
		p.SaldoPeriodo += saldo
		p.Propinas += prop
		if idx := dashSerieIdx(&p.Serie, dashKey(ts, d.Modo), d.Modo); idx >= 0 {
			p.Serie[idx].A += total
			p.Serie[idx].B++
			p.Serie[idx].C += ef
			p.Serie[idx].D += ta + tr
		}
		if len(ts) >= 13 {
			horas[ts[11:13]] += total
		}
		if cajero == "" {
			cajero = "—"
		}
		if cajeros[cajero] == nil {
			cajeros[cajero] = &caj{}
		}
		cajeros[cajero].n++
		cajeros[cajero].t += total
	}
	rows.Close()
	for _, f := range []*float64{&p.Total, &p.Descuentos, &p.Efectivo, &p.Tarjeta, &p.Transferencia, &p.Vales, &p.Cheque,
		&p.Credito, &p.SaldoPeriodo, &p.Propinas, &p.CanceladoMto} {
		*f = round2(*f)
	}
	for i := range p.Serie {
		p.Serie[i].A, p.Serie[i].C, p.Serie[i].D = round2(p.Serie[i].A), round2(p.Serie[i].C), round2(p.Serie[i].D)
	}
	for k, c := range cajeros {
		p.Cajeros = append(p.Cajeros, DashItem{Label: k, N: round2(c.t), M: float64(c.n)})
	}
	p.Cajeros = sortItems(p.Cajeros, 0)
	for k, t := range horas {
		h := 0
		for _, ch := range k {
			h = h*10 + int(ch-'0')
		}
		p.Horas = append(p.Horas, DashItem{K: k, Label: dashHora(h), N: round2(t)})
	}
	sort.Slice(p.Horas, func(i, j int) bool { return p.Horas[i].K < p.Horas[j].K })

	_ = db.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(total), 0) FROM pos_sales WHERE cancelada = 0 AND created_at BETWEEN ? AND ?`,
		a0, z0).Scan(&p.VentasPrev, &p.TotalPrev)
	p.TotalPrev = round2(p.TotalPrev)

	_ = db.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(monto), 0) FROM pos_credit_payments WHERE cancelado = 0 AND fecha BETWEEN ? AND ?`,
		d.Desde, d.Hasta).Scan(&p.AbonosN, &p.Abonos)
	p.Abonos = round2(p.Abonos)
	_ = db.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(cr.saldo), 0),
			COALESCE(SUM(cr.vence IS NOT NULL AND cr.vence < ?), 0),
			COALESCE(SUM(CASE WHEN cr.vence IS NOT NULL AND cr.vence < ? THEN cr.saldo ELSE 0 END), 0)
		FROM pos_credits cr JOIN pos_sales s ON s.id = cr.sale_id
		WHERE s.cancelada = 0 AND cr.saldo > 0`, d.Hoy, d.Hoy).Scan(&p.CarteraN, &p.Cartera, &p.VencidoN, &p.Vencido)
	p.Cartera, p.Vencido = round2(p.Cartera), round2(p.Vencido)

	trow, err := db.DB.Query(`SELECT COALESCE(NULLIF(it.clave, ''), ''), it.descripcion, SUM(it.cantidad), SUM(it.importe)
		FROM pos_sale_items it JOIN pos_sales s ON s.id = it.sale_id
		WHERE s.cancelada = 0 AND s.created_at BETWEEN ? AND ?
		GROUP BY it.descripcion, it.clave ORDER BY SUM(it.importe) DESC LIMIT 8`, a1, z1)
	if err == nil {
		for trow.Next() {
			var x DashItem
			if trow.Scan(&x.K, &x.Label, &x.M, &x.N) == nil {
				x.N = round2(x.N)
				p.TopProductos = append(p.TopProductos, x)
			}
		}
		trow.Close()
	}
	p.Piezas = dashCount(`SELECT COALESCE(SUM(it.cantidad), 0) FROM pos_sale_items it JOIN pos_sales s ON s.id = it.sale_id
		WHERE s.cancelada = 0 AND it.cargo_express = 0 AND s.created_at BETWEEN ? AND ?`, a1, z1)
	// Costo de lo vendido (para el punto de equilibrio). Usa el costo
	// actual de cada artículo; los renglones sin costo (o el cobro del
	// servicio express) van en "sin costo".
	_ = db.DB.QueryRow(`SELECT
			COALESCE(SUM(CASE WHEN COALESCE(inv.precio_costo, 0) > 0 THEN it.cantidad * inv.precio_costo ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN COALESCE(inv.precio_costo, 0) > 0 THEN it.importe ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN COALESCE(inv.precio_costo, 0) > 0 THEN 0 ELSE it.importe END), 0),
			COALESCE(SUM(CASE WHEN COALESCE(inv.precio_costo, 0) > 0 OR it.cargo_express = 1 THEN 0 ELSE it.cantidad END), 0)
		FROM pos_sale_items it
		JOIN pos_sales s ON s.id = it.sale_id
		LEFT JOIN inventory_items inv ON inv.id = it.inventory_id
		WHERE s.cancelada = 0 AND s.created_at BETWEEN ? AND ?`, a1, z1).
		Scan(&p.CostoVendido, &p.VentaConCosto, &p.VentaSinCosto, &p.PiezasSinCosto)
	p.CostoVendido, p.VentaConCosto, p.VentaSinCosto = round2(p.CostoVendido), round2(p.VentaConCosto), round2(p.VentaSinCosto)
	return nil
}
