package models

import (
	"encoding/json"
	"regexp"
	"strings"

	"avante-optics/db"
)

// ESTADO DE UN EXAMEN DE LA VISTA (columna "Estado" de Examen de la vista).
// Hay exámenes que se guardaron solo con los datos del paciente que la
// hoja ya trae por defecto (nombre, teléfono, fecha), sin que el
// optometrista capturara nada, o que se quedaron a medias:
//   - "realizado":    tiene la graduación (alguna tabla de la hoja con
//                     datos). Si la plantilla no tiene tablas: la mitad o
//                     más de sus campos capturados.
//   - "no_terminado": se capturó algo además de los datos del paciente,
//                     pero no la graduación.
//   - "no_hecho":     solo trae los datos del paciente.

const (
	ExamRealizado   = "realizado"
	ExamNoTerminado = "no_terminado"
	ExamNoHecho     = "no_hecho"
)

type ExamEstado struct {
	Estado     string `json:"estado"`
	Capturados int    `json:"capturados"` // campos capturados (sin los del paciente)
	Total      int    `json:"total"`      // campos de la plantilla (sin los del paciente)
}

// Campos que la hoja llena sola: no cuentan como "capturados".
var examAutoField = regexp.MustCompile(`^(nombres?|apellidos?|nombre_?completo|paciente|telefono|tel|celular|whatsapp|fecha(_?(examen|hoy|consulta))?|folio)$`)

type examTplInfo struct {
	keys   []string // campos (text/choice) que no son del paciente
	tables []string // ids de las tablas
}

// ListExamEstados: el estado de cada examen (id → estado).
func ListExamEstados() (map[int64]ExamEstado, error) {
	tpls := map[int64]*examTplInfo{}
	if list, err := ListExamTemplates(); err == nil {
		for _, t := range list {
			var els []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				FieldKey string `json:"fieldKey"`
			}
			if json.Unmarshal(t.Elements, &els) != nil {
				continue
			}
			info := &examTplInfo{}
			seen := map[string]bool{}
			for _, e := range els {
				switch {
				case e.Type == "table":
					info.tables = append(info.tables, e.ID)
				case (e.Type == "text" || e.Type == "choice") && e.FieldKey != "":
					k := strings.ToLower(strings.TrimSpace(e.FieldKey))
					if examAutoField.MatchString(k) || seen[k] {
						continue
					}
					seen[k] = true
					info.keys = append(info.keys, e.FieldKey)
				}
			}
			tpls[t.ID] = info
		}
	}

	rows, err := db.DB.Query(`SELECT id, template_id, data FROM eye_exams`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]ExamEstado{}
	for rows.Next() {
		var id, tplID int64
		var raw []byte
		if err := rows.Scan(&id, &tplID, &raw); err != nil {
			return nil, err
		}
		var d struct {
			Fields map[string]any     `json:"fields"`
			Tables map[string][][]any `json:"tables"`
		}
		_ = json.Unmarshal(raw, &d)
		out[id] = examEstado(tpls[tplID], d.Fields, d.Tables)
	}
	return out, rows.Err()
}

func filledValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(x) != ""
	case bool:
		return x
	case []any:
		for _, y := range x {
			if filledValue(y) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func tableFilled(rows [][]any) bool {
	for _, r := range rows {
		for _, c := range r {
			if filledValue(c) {
				return true
			}
		}
	}
	return false
}

func examEstado(t *examTplInfo, fields map[string]any, tables map[string][][]any) ExamEstado {
	var e ExamEstado
	graduacion := false
	if t != nil {
		e.Total = len(t.keys) + len(t.tables)
		for _, k := range t.keys {
			if filledValue(fields[k]) {
				e.Capturados++
			}
		}
		for _, id := range t.tables {
			if tableFilled(tables[id]) {
				e.Capturados++
				graduacion = true
			}
		}
	} else {
		// Sin plantilla (se borró): se cuenta lo que traiga el examen.
		for k, v := range fields {
			if !examAutoField.MatchString(strings.ToLower(k)) && filledValue(v) {
				e.Capturados++
			}
		}
		for _, rows := range tables {
			if tableFilled(rows) {
				e.Capturados++
				graduacion = true
			}
		}
	}
	switch {
	case e.Capturados == 0:
		e.Estado = ExamNoHecho
	case graduacion:
		e.Estado = ExamRealizado
	case t != nil && len(t.tables) == 0 && e.Total > 0 && e.Capturados*2 >= e.Total:
		e.Estado = ExamRealizado
	default:
		e.Estado = ExamNoTerminado
	}
	return e
}
