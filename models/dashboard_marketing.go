package models

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"avante-optics/db"
)

// Pestaña MARKETING del Dashboard del admin: cómo es la clientela por
// edad (gráfica poblacional), por generación y quién cumple años pronto.
//
// La fecha de nacimiento sale de lo que llena recepción:
//   - pos_clients.nacimiento (clientes del punto de venta / Clarito+)
//   - appointments.fecha_nacimiento (citas)
// Una misma persona puede estar en los dos lados (o tener varias citas),
// así que se juntan por celular (últimos 10 dígitos), luego correo y al
// final nombre. Si la persona aparece varias veces, gana el cliente del
// punto de venta y, entre citas, la más reciente.

type DashMarketing struct {
	Personas    int          `json:"personas"`    // clientes distintos (con o sin fecha)
	ConFecha    int          `json:"con_fecha"`   // con fecha de nacimiento válida
	SinFecha    int          `json:"sin_fecha"`   // sin fecha (o con una fecha que no sirve)
	Promedio    float64      `json:"promedio"`    // edad promedio
	Mediana     float64      `json:"mediana"`     // edad mediana
	Menores     int          `json:"menores"`     // menores de 18
	Mayores40   int          `json:"mayores_40"`  // 40 años o más (edad de vista cansada)
	CumpleMes   int          `json:"cumple_mes"`  // cumplen años este mes
	GrupoTop    string       `json:"grupo_top"`   // grupo de edad con más clientes
	GrupoTopN   int          `json:"grupo_top_n"` //
	Edades      []DashItem   `json:"edades"`      // grupos de 5 años: 0–4 … 75–79, 80+
	Etapas      []DashItem   `json:"etapas"`      // niños, adolescentes, jóvenes, adultos…
	Generacion  []DashItem   `json:"generacion"`  // Gen Alfa, Z, Millennials, X, Boomers, Silenciosa
	Fuentes     []DashItem   `json:"fuentes"`     // de dónde salió la fecha
	Cumpleanos  []DashCumple `json:"cumpleanos"`  // próximos 30 días
	Actualizado string       `json:"actualizado"` // fecha de hoy (YYYY-MM-DD)
}

type DashCumple struct {
	Nombre  string `json:"nombre"`
	Celular string `json:"celular"`
	Fecha   string `json:"fecha"`  // YYYY-MM-DD del próximo cumpleaños
	Cumple  int    `json:"cumple"` // años que cumple
	Dias    int    `json:"dias"`   // días que faltan (0 = hoy)
	Fuente  string `json:"fuente"` // "Cliente" | "Cita"
}

type mktPersona struct {
	nombre, celular, fuente string
	nac                     time.Time
	ok                      bool
}

var mktNoDigit = regexp.MustCompile(`\D+`)

func mktKey(nombre, celular, correo string) string {
	if d := mktNoDigit.ReplaceAllString(celular, ""); len(d) >= 10 {
		return "t:" + d[len(d)-10:]
	}
	if c := strings.ToLower(strings.TrimSpace(correo)); strings.Contains(c, "@") {
		return "c:" + c
	}
	n := strings.Join(strings.Fields(strings.ToLower(nombre)), " ")
	if n == "" {
		return ""
	}
	return "n:" + n
}

// mktFecha acepta "YYYY-MM-DD" y "DD/MM/YYYY"; descarta fechas que no
// pueden ser (futuras o de más de 110 años).
func mktFecha(s string, hoy time.Time) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		s = s[:10]
	}
	var t time.Time
	var err error
	if strings.Contains(s, "/") {
		t, err = time.ParseInLocation("02/01/2006", s, hoy.Location())
	} else {
		t, err = time.ParseInLocation("2006-01-02", s, hoy.Location())
	}
	if err != nil || t.After(hoy) || mktEdad(t, hoy) > 110 {
		return time.Time{}, false
	}
	return t, true
}

func mktEdad(nac, hoy time.Time) int {
	e := hoy.Year() - nac.Year()
	if hoy.Month() < nac.Month() || (hoy.Month() == nac.Month() && hoy.Day() < nac.Day()) {
		e--
	}
	return e
}

func mktGeneracion(anio int) int {
	switch {
	case anio >= 2013:
		return 0
	case anio >= 1997:
		return 1
	case anio >= 1981:
		return 2
	case anio >= 1965:
		return 3
	case anio >= 1946:
		return 4
	}
	return 5
}

func mktEtapa(edad int) int {
	switch {
	case edad <= 12:
		return 0
	case edad <= 17:
		return 1
	case edad <= 29:
		return 2
	case edad <= 39:
		return 3
	case edad <= 59:
		return 4
	}
	return 5
}

// GetDashMarketing arma la pestaña Marketing (no depende del periodo).
func GetDashMarketing() (*DashMarketing, error) {
	hoy := time.Now()
	hoy = time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, hoy.Location())

	personas := map[string]*mktPersona{}
	orden := []string{}
	add := func(nombre, celular, correo, nac, fuente string) {
		k := mktKey(nombre, celular, correo)
		if k == "" {
			return
		}
		t, ok := mktFecha(nac, hoy)
		if p := personas[k]; p != nil {
			// Ya estaba: solo se le completa la fecha si no tenía.
			if !p.ok && ok {
				p.nac, p.ok = t, true
			}
			return
		}
		personas[k] = &mktPersona{nombre: strings.TrimSpace(nombre), celular: strings.TrimSpace(celular), fuente: fuente, nac: t, ok: ok}
		orden = append(orden, k)
	}

	rows, err := db.DB.Query(`SELECT nombre, celular, correo, nacimiento FROM pos_clients ORDER BY id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n, cel, cor, nac string
		if err := rows.Scan(&n, &cel, &cor, &nac); err != nil {
			rows.Close()
			return nil, err
		}
		add(n, cel, cor, nac, "Cliente")
	}
	rows.Close()

	rows, err = db.DB.Query(`SELECT TRIM(CONCAT(COALESCE(nombre, ''), ' ', COALESCE(apellido, ''))), COALESCE(celular, ''),
		COALESCE(correo, ''), COALESCE(fecha_nacimiento, '') FROM appointments ORDER BY appt_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n, cel, cor, nac string
		if err := rows.Scan(&n, &cel, &cor, &nac); err != nil {
			rows.Close()
			return nil, err
		}
		add(n, cel, cor, nac, "Cita")
	}
	rows.Close()

	m := &DashMarketing{Actualizado: hoy.Format("2006-01-02")}
	const nGrupos = 17 // 0–4 … 75–79, 80+
	grupos := make([]int, nGrupos)
	gens := make([]int, 6)
	etapas := make([]int, 6)
	fuentes := map[string]int{}
	edades := []int{}
	suma := 0
	for _, k := range orden {
		p := personas[k]
		m.Personas++
		if !p.ok {
			m.SinFecha++
			continue
		}
		e := mktEdad(p.nac, hoy)
		m.ConFecha++
		edades = append(edades, e)
		suma += e
		g := e / 5
		if g >= nGrupos {
			g = nGrupos - 1
		}
		grupos[g]++
		gens[mktGeneracion(p.nac.Year())]++
		etapas[mktEtapa(e)]++
		fuentes[p.fuente]++
		if e < 18 {
			m.Menores++
		}
		if e >= 40 {
			m.Mayores40++
		}
		if p.nac.Month() == hoy.Month() {
			m.CumpleMes++
		}
		// Próximo cumpleaños (el 29 de febrero se festeja el 1 de marzo
		// en años que no son bisiestos: así lo normaliza time.Date).
		prox := time.Date(hoy.Year(), p.nac.Month(), p.nac.Day(), 0, 0, 0, 0, hoy.Location())
		if prox.Before(hoy) {
			prox = time.Date(hoy.Year()+1, p.nac.Month(), p.nac.Day(), 0, 0, 0, 0, hoy.Location())
		}
		if dias := int(prox.Sub(hoy).Hours()/24 + 0.5); dias <= 30 {
			m.Cumpleanos = append(m.Cumpleanos, DashCumple{
				Nombre: p.nombre, Celular: p.celular, Fecha: prox.Format("2006-01-02"),
				Cumple: prox.Year() - p.nac.Year(), Dias: dias, Fuente: p.fuente,
			})
		}
	}
	if m.ConFecha > 0 {
		m.Promedio = float64(suma) / float64(m.ConFecha)
		sort.Ints(edades)
		n := len(edades)
		if n%2 == 1 {
			m.Mediana = float64(edades[n/2])
		} else {
			m.Mediana = float64(edades[n/2-1]+edades[n/2]) / 2
		}
	}
	for i, n := range grupos {
		label := strconv.Itoa(i*5) + "–" + strconv.Itoa(i*5+4)
		if i == nGrupos-1 {
			label = "80+"
		}
		m.Edades = append(m.Edades, DashItem{Label: label, N: float64(n)})
		if n > m.GrupoTopN {
			m.GrupoTop, m.GrupoTopN = label, n
		}
	}
	genLabels := []string{"Generación Alfa (2013 en adelante)", "Generación Z (1997–2012)", "Millennials (1981–1996)",
		"Generación X (1965–1980)", "Baby boomers (1946–1964)", "Generación silenciosa (antes de 1946)"}
	for i, n := range gens {
		m.Generacion = append(m.Generacion, DashItem{Label: genLabels[i], N: float64(n)})
	}
	etLabels := []string{"Niños (0–12)", "Adolescentes (13–17)", "Jóvenes (18–29)", "Adultos (30–39)",
		"Adultos (40–59)", "Adultos mayores (60+)"}
	for i, n := range etapas {
		m.Etapas = append(m.Etapas, DashItem{Label: etLabels[i], N: float64(n)})
	}
	for _, f := range []string{"Cliente", "Cita"} {
		label := "Clientes del punto de venta"
		if f == "Cita" {
			label = "Citas"
		}
		m.Fuentes = append(m.Fuentes, DashItem{Label: label, N: float64(fuentes[f])})
	}
	sort.SliceStable(m.Cumpleanos, func(i, j int) bool { return m.Cumpleanos[i].Dias < m.Cumpleanos[j].Dias })
	if len(m.Cumpleanos) > 100 {
		m.Cumpleanos = m.Cumpleanos[:100]
	}
	return m, nil
}
