package models

import (
	"database/sql"
	"log"
	"math"
	"strings"

	"avante-optics/db"
)

// LENTES DE CONTACTO en el inventario.
//
// Un lente de contacto es un artículo de la categoría "Lentes de contacto"
// (se crea sola al arrancar si no hay ninguna categoría con "contacto" en
// el nombre). En lugar de tipo de armazón, mica, color y material, lleva:
//   - lc_tipo:     "esferico" (solo miopía o hipermetropía), "torico"
//                  (miopía/hipermetropía con astigmatismo) o "plano" (sin
//                  graduación, cosmético: siempre lleva color).
//   - lc_esfera:   graduación esférica (-20.00 a +20.00, de 0.25 en 0.25).
//   - lc_cilindro: solo tóricos: el astigmatismo (-0.25 a -10.00).
//   - lc_eje:      solo tóricos: el eje del astigmatismo (1 a 180).
//   - lc_color:    "" = transparente; si es de color, el nombre del color.
// La marca es la misma columna "marca" de los demás artículos.

const (
	LCEsferico = "esferico"
	LCTorico   = "torico"
	LCPlano    = "plano" // sin graduación (cosmético): siempre de color
)

// ErrLenteContacto: un dato del lente de contacto no es válido (el
// handler lo regresa como 400 con el mensaje).
type ErrLenteContacto struct{ Msg string }

func (e *ErrLenteContacto) Error() string { return e.Msg }

// esCuarto: la graduación va de 0.25 en 0.25.
func esCuarto(v float64) bool {
	return math.Abs(v*4-math.Round(v*4)) < 1e-6
}

// normLenteContacto valida y limpia los datos del lente de contacto (y
// el contenido en ml de los líquidos). Si no trae tipo, no es lente de
// contacto y se borran todos los lc_*.
func normLenteContacto(a *InvArticulo) error {
	if a.ContenidoML != nil && (*a.ContenidoML <= 0 || *a.ContenidoML > 10000) {
		return &ErrLenteContacto{"el contenido va de 1 a 10,000 ml"}
	}
	a.LCTipo = strings.TrimSpace(strings.ToLower(a.LCTipo))
	a.LCColor = strings.TrimSpace(a.LCColor)
	if len([]rune(a.LCColor)) > 40 {
		a.LCColor = string([]rune(a.LCColor)[:40])
	}
	if a.LCTipo != LCEsferico && a.LCTipo != LCTorico && a.LCTipo != LCPlano {
		a.LCTipo, a.LCEsfera, a.LCCilindro, a.LCEje, a.LCColor = "", nil, nil, nil, ""
		return nil
	}
	// Plano: sin graduación. Un lente plano transparente no tiene caso,
	// así que el color es obligatorio.
	if a.LCTipo == LCPlano {
		a.LCEsfera, a.LCCilindro, a.LCEje = nil, nil, nil
		if a.LCColor == "" {
			return &ErrLenteContacto{"un lente plano (sin graduación) lleva color: elígelo"}
		}
		return nil
	}
	if a.LCEsfera == nil {
		return &ErrLenteContacto{"escribe la graduación (esfera) del lente de contacto"}
	}
	if *a.LCEsfera < -20 || *a.LCEsfera > 20 || !esCuarto(*a.LCEsfera) {
		return &ErrLenteContacto{"la esfera va de -20.00 a +20.00, de 0.25 en 0.25"}
	}
	if a.LCTipo == LCEsferico {
		a.LCCilindro, a.LCEje = nil, nil
		return nil
	}
	if a.LCCilindro == nil || a.LCEje == nil {
		return &ErrLenteContacto{"un lente tórico lleva cilindro y eje"}
	}
	// El cilindro se maneja en negativo; si lo escriben positivo se voltea.
	if *a.LCCilindro > 0 {
		v := -*a.LCCilindro
		a.LCCilindro = &v
	}
	if *a.LCCilindro == 0 || *a.LCCilindro < -10 || !esCuarto(*a.LCCilindro) {
		return &ErrLenteContacto{"el cilindro va de -0.25 a -10.00, de 0.25 en 0.25"}
	}
	if *a.LCEje < 1 || *a.LCEje > 180 {
		return &ErrLenteContacto{"el eje va de 1 a 180"}
	}
	return nil
}

// saveLenteContacto guarda las columnas lc_* y contenido_ml del artículo
// (dentro de la transacción del alta o justo después de editar).
func saveLenteContacto(ex interface {
	Exec(string, ...interface{}) (sql.Result, error)
}, id int64, a InvArticulo) error {
	var esf, cil, eje interface{}
	if a.LCEsfera != nil {
		esf = round2(*a.LCEsfera)
	}
	if a.LCCilindro != nil {
		cil = round2(*a.LCCilindro)
	}
	if a.LCEje != nil {
		eje = *a.LCEje
	}
	var ml interface{}
	if a.ContenidoML != nil {
		ml = math.Round(*a.ContenidoML*10) / 10
	}
	// Precio express: solo cuenta si la categoría permite express y no es
	// servicio; si no, queda en 0.
	pe := round2(a.PrecioExpress)
	if pe < 0 {
		pe = 0
	}
	_, err := ex.Exec(`UPDATE inventory_items SET lc_tipo = ?, lc_esfera = ?, lc_cilindro = ?, lc_eje = ?, lc_color = ?, contenido_ml = ?,
			precio_express = IF(servicio = 0 AND COALESCE((SELECT ce.permite_express FROM inv_categorias ce WHERE ce.id = inventory_items.categoria_id), 0) = 1, ?, 0)
		WHERE id = ?`,
		a.LCTipo, esf, cil, eje, a.LCColor, ml, pe, id)
	return err
}

// EnsureLentesContactoCategoria crea la categoría "LENTES DE CONTACTO" si
// todavía no hay una "LENTE(S) DE CONTACTO" (ESTUCHE LENTE DE CONTACTO es
// otra cosa). Se llama al arrancar.
func EnsureLentesContactoCategoria() {
	var n int
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM inv_categorias WHERE LOWER(nombre) LIKE 'lente% de contacto'").Scan(&n); err != nil {
		log.Printf("inventario: no se pudo revisar la categoría de lentes de contacto: %v", err)
		return
	}
	if n > 0 {
		return
	}
	if _, err := CreateInvCategoria(InvCategoria{Nombre: "LENTES DE CONTACTO"}); err != nil {
		log.Printf("inventario: no se pudo crear la categoría de lentes de contacto: %v", err)
	}
}
