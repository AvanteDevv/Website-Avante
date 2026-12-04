package models

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// HORARIO DE LA VACANTE (selector del admin).
// Horario fijo: los mismos turnos en los días elegidos.
// Horario rotativo: cada día con sus posibles turnos.
// Se guarda en vacantes.horario_json y el texto (horario_texto) se arma solo.

type HorarioDia struct {
	Dia    string      `json:"d"`      // lun, mar, mie, jue, vie, sab, dom
	Turnos [][2]string `json:"turnos"` // [["09:00","17:00"], …]
}

type Horario struct {
	Dias []HorarioDia `json:"dias"`
}

// Días en orden, con su nombre corto y largo.
var HorarioDias = []struct{ Key, Corto, Largo string }{
	{"lun", "Lun", "Lunes"},
	{"mar", "Mar", "Martes"},
	{"mie", "Mié", "Miércoles"},
	{"jue", "Jue", "Jueves"},
	{"vie", "Vie", "Viernes"},
	{"sab", "Sáb", "Sábado"},
	{"dom", "Dom", "Domingo"},
}

func diaIdx(k string) int {
	for i, d := range HorarioDias {
		if d.Key == k {
			return i
		}
	}
	return -1
}

var horaRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// Limpiar valida días y horas; regresa nil si no quedó nada.
func (h *Horario) Limpiar() *Horario {
	if h == nil {
		return nil
	}
	seen := map[string]bool{}
	out := &Horario{}
	for _, d := range h.Dias {
		if diaIdx(d.Dia) < 0 || seen[d.Dia] {
			continue
		}
		turnos := [][2]string{}
		vistos := map[string]bool{}
		for _, t := range d.Turnos {
			if !horaRe.MatchString(t[0]) || !horaRe.MatchString(t[1]) || t[0] == t[1] {
				continue
			}
			if k := t[0] + t[1]; !vistos[k] && len(turnos) < 6 {
				vistos[k] = true
				turnos = append(turnos, t)
			}
		}
		if len(turnos) == 0 {
			continue
		}
		sort.Slice(turnos, func(i, j int) bool { return turnos[i][0] < turnos[j][0] })
		seen[d.Dia] = true
		out.Dias = append(out.Dias, HorarioDia{Dia: d.Dia, Turnos: turnos})
	}
	if len(out.Dias) == 0 {
		return nil
	}
	sort.Slice(out.Dias, func(i, j int) bool { return diaIdx(out.Dias[i].Dia) < diaIdx(out.Dias[j].Dia) })
	return out
}

func (h *Horario) JSON() interface{} {
	if h == nil {
		return nil
	}
	b, _ := json.Marshal(h)
	return string(b)
}

func ParseHorario(s string) *Horario {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var h Horario
	if json.Unmarshal([]byte(s), &h) != nil {
		return nil
	}
	return h.Limpiar()
}

// "09:00" → "9:00"
func horaTxt(h string) string {
	if strings.HasPrefix(h, "0") {
		return h[1:]
	}
	return h
}

// turnosTxt: en horario fijo los turnos se suman ("9:00 a 14:00 y 16:00 a
// 19:00", horario partido); en rotativo son opciones ("… o …").
func turnosTxt(ts [][2]string, rotativo bool) string {
	p := []string{}
	for _, t := range ts {
		p = append(p, horaTxt(t[0])+" a "+horaTxt(t[1]))
	}
	if rotativo {
		return strings.Join(p, " o ")
	}
	return strings.Join(p, " y ")
}

// grupo de días seguidos con los mismos turnos
type horGrupo struct {
	dias   []int
	turnos string
}

func (h *Horario) grupos(rot bool) []horGrupo {
	gs := []horGrupo{}
	for _, d := range h.Dias {
		i, t := diaIdx(d.Dia), turnosTxt(d.Turnos, rot)
		if n := len(gs); n > 0 && gs[n-1].turnos == t {
			gs[n-1].dias = append(gs[n-1].dias, i)
			continue
		}
		gs = append(gs, horGrupo{dias: []int{i}, turnos: t})
	}
	return gs
}

// diasTxt: [0,1,2,3,4] → "Lun a Vie"; [0,2] → "Lun y Mié"; [0,1] → "Lun y Mar"
func diasTxt(ds []int) string {
	seguidos := true
	for i := 1; i < len(ds); i++ {
		if ds[i] != ds[i-1]+1 {
			seguidos = false
		}
	}
	n := func(i int) string { return HorarioDias[i].Corto }
	switch {
	case len(ds) == 1:
		return n(ds[0])
	case seguidos && len(ds) >= 3:
		return n(ds[0]) + " a " + n(ds[len(ds)-1])
	}
	p := []string{}
	for _, d := range ds {
		p = append(p, n(d))
	}
	return strings.Join(p[:len(p)-1], ", ") + " y " + p[len(p)-1]
}

// Texto: "Lun a Sáb · 9:00 a 17:00" o, si cambian por día,
// "Lun a Vie: 9:00 a 15:00 o 15:00 a 21:00 · Sáb: 10:00 a 14:00".
func (h *Horario) Texto(rotativo bool) string {
	if h == nil || len(h.Dias) == 0 {
		return ""
	}
	// Mismos turnos todos los días (aunque no sean seguidos).
	t0 := turnosTxt(h.Dias[0].Turnos, rotativo)
	iguales := true
	idx := []int{}
	for _, d := range h.Dias {
		idx = append(idx, diaIdx(d.Dia))
		if turnosTxt(d.Turnos, rotativo) != t0 {
			iguales = false
		}
	}
	if iguales {
		return diasTxt(idx) + " · " + t0
	}
	p := []string{}
	for _, g := range h.grupos(rotativo) {
		p = append(p, diasTxt(g.dias)+": "+g.turnos)
	}
	return strings.Join(p, " · ")
}

// Semana: los 7 días para la tabla de la página pública.
type HorarioFila struct {
	Dia    string
	Turnos []string
}

func (h *Horario) Semana() []HorarioFila {
	if h == nil {
		return nil
	}
	m := map[string][][2]string{}
	for _, d := range h.Dias {
		m[d.Dia] = d.Turnos
	}
	out := []HorarioFila{}
	for _, d := range HorarioDias {
		f := HorarioFila{Dia: d.Largo}
		for _, t := range m[d.Key] {
			f.Turnos = append(f.Turnos, horaTxt(t[0])+" – "+horaTxt(t[1]))
		}
		out = append(out, f)
	}
	return out
}
