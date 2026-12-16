package models

import (
	"strings"
	"time"

	"avante-optics/db"
)

// Pestaña OPTOMETRÍA del Dashboard del admin: exámenes de la vista,
// órdenes de laboratorio y garantías del periodo, por optometrista, y
// cómo van los pacientes (nuevos, recurrentes y revisiones).
// (Exámenes y órdenes antes salían en la pestaña de Recepción.)

type DashOptometria struct {
	Examenes      int         `json:"examenes"`
	ExamenesPrev  int         `json:"examenes_prev"`
	OrdenesLab    int         `json:"ordenes_lab"`
	OrdenesPrev   int         `json:"ordenes_prev"`
	Garantias     int         `json:"garantias"`
	ConCita       int         `json:"con_cita"`
	Nuevos        int         `json:"nuevos"`
	Recurrentes   int         `json:"recurrentes"`
	SinOrden      int         `json:"sin_orden"`     // ventas del periodo que "no llevan orden"
	Pendientes    int         `json:"pendientes"`    // hoy: ventas que esperan su orden de laboratorio
	Vencidas      int         `json:"vencidas"`      // hoy: pacientes con la revisión vencida
	PorVencer     int         `json:"por_vencer"`    // hoy: les toca en los próximos 30 días
	Pacientes     int         `json:"pacientes"`     // con al menos un examen (total)
	Serie         []DashSerie `json:"serie"`         // A = exámenes, B = órdenes, C = garantías
	Optometristas []DashItem  `json:"optometristas"` // N = exámenes, M = órdenes de laboratorio
	Horas         []DashItem  `json:"horas"`         // exámenes por hora
}

func dashOptometria(d *Dashboard) error {
	o := &d.Optometria
	o.Serie = dashBuckets(d.Desde, d.Hasta, d.Modo)
	a1, z1 := d.Desde+" 00:00:00", d.Hasta+" 23:59:59"
	a0, z0 := d.PrevDesde+" 00:00:00", d.PrevHasta+" 23:59:59"
	// eye_exams y lab_order_sheets guardan created_at con la hora de la
	// base (UTC en Railway; el driver la lee con loc=Local). El periodo es en hora de Hermosillo, así que
	// para filtrar en SQL se pasa a UTC y para contar se pasa a Hermosillo
	// (si no, los exámenes de las 9 am salían a las 4 pm).
	a1u, z1u, a0u, z0u := dashUTC(a1), dashUTC(z1), dashUTC(a0), dashUTC(z0)
	inPeriod := func(t time.Time) bool {
		s := t.Format("2006-01-02")
		return s >= d.Desde && s <= d.Hasta
	}

	type porOpto struct{ exams, ordenes int }
	opto := map[string]*porOpto{}
	optoOf := func(name string) *porOpto {
		name = strings.TrimSpace(name)
		if name == "" {
			name = "Sin nombre"
		}
		if opto[name] == nil {
			opto[name] = &porOpto{}
		}
		return opto[name]
	}

	// Exámenes de la vista
	exams, err := ListEyeExamsLite()
	if err != nil {
		return err
	}
	enPeriodo := map[int64]bool{}
	horas := map[int]int{}
	for _, e := range exams {
		at := e.CreatedAt.In(posLoc)
		if !inPeriod(at) {
			continue
		}
		enPeriodo[e.ID] = true
		o.Examenes++
		if e.AppointmentID > 0 {
			o.ConCita++
		}
		optoOf(e.CreatedByName).exams++
		ts := at.Format("2006-01-02 15:04:05")
		if i := dashSerieIdx(&o.Serie, dashKey(ts, d.Modo), d.Modo); i >= 0 {
			o.Serie[i].A++
		}
		horas[at.Hour()]++
	}
	o.ExamenesPrev = dashCount("SELECT COUNT(*) FROM eye_exams WHERE created_at BETWEEN ? AND ?", a0u, z0u)
	for h := 0; h < 24; h++ {
		if n := horas[h]; n > 0 {
			o.Horas = append(o.Horas, DashItem{K: dashPad(h), Label: dashHora(h), N: float64(n)})
		}
	}

	// Pacientes: nuevos (su primer examen cae en el periodo) y recurrentes
	// (vinieron en el periodo y ya tenían exámenes antes). Revisiones: hoy.
	if pats, err := ListPatientSummaries(); err == nil {
		hoy := PosToday()
		en30 := ""
		if t, err := time.Parse("2006-01-02", hoy); err == nil {
			en30 = t.AddDate(0, 0, 30).Format("2006-01-02")
		}
		o.Pacientes = len(pats)
		for _, p := range pats {
			vino := false
			for _, id := range p.examIDs {
				if enPeriodo[id] {
					vino = true
					break
				}
			}
			if vino {
				if inPeriod(p.FirstAt.In(posLoc)) {
					o.Nuevos++
				} else {
					o.Recurrentes++
				}
			}
			if !p.NextRevision.IsZero() {
				nr := p.NextRevision.Format("2006-01-02")
				if nr < hoy {
					o.Vencidas++
				} else if en30 != "" && nr <= en30 {
					o.PorVencer++
				}
			}
		}
	}

	// Órdenes de laboratorio y garantías
	rows, err := db.DB.Query(`SELECT kind, COALESCE(created_by_name, ''), created_at FROM lab_order_sheets
		WHERE created_at BETWEEN ? AND ?`, a1u, z1u)
	if err != nil {
		return err
	}
	for rows.Next() {
		var kind, by string
		var at time.Time
		if err := rows.Scan(&kind, &by, &at); err != nil {
			rows.Close()
			return err
		}
		at = at.In(posLoc)
		i := dashSerieIdx(&o.Serie, dashKey(at.Format("2006-01-02 15:04:05"), d.Modo), d.Modo)
		if kind == "garantia" {
			o.Garantias++
			if i >= 0 {
				o.Serie[i].C++
			}
			continue
		}
		o.OrdenesLab++
		optoOf(by).ordenes++
		if i >= 0 {
			o.Serie[i].B++
		}
	}
	rows.Close()
	o.OrdenesPrev = dashCount("SELECT COUNT(*) FROM lab_order_sheets WHERE kind = 'laboratorio' AND created_at BETWEEN ? AND ?", a0u, z0u)

	o.SinOrden = dashCount("SELECT COUNT(*) FROM orders WHERE pos_sale_id IS NOT NULL AND lab_sin_hoja = 1 AND created_at BETWEEN ? AND ?", a1, z1)
	if p, err := ListVentasPendientesOrden(); err == nil {
		o.Pendientes = len(p)
	}

	for name, x := range opto {
		o.Optometristas = append(o.Optometristas, DashItem{K: name, Label: name, N: float64(x.exams), M: float64(x.ordenes)})
	}
	o.Optometristas = sortItems(o.Optometristas, 0)
	return nil
}

// dashUTC pasa "YYYY-MM-DD hh:mm:ss" de hora de Hermosillo a la hora en
// que lo guarda la base (la del servidor: UTC en Railway), para filtrar
// columnas con DEFAULT CURRENT_TIMESTAMP como eye_exams.created_at.
// Se usa time.Local porque es la misma zona con la que el driver lee
// esas fechas (loc=Local), así funciona igual en local y en Railway.
func dashUTC(local string) string {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", local, posLoc)
	if err != nil {
		return local
	}
	return t.In(time.Local).Format("2006-01-02 15:04:05")
}
