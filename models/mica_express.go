package models

import (
	"strconv"

	"avante-optics/db"
)

/* =========================================================
   MICAS Y SERVICIO EXPRESS
   Las categorías con "Micas · express" (Inventario › Categorías) son de
   micas: sus artículos no llevan datos de armazón y, en el Punto de
   venta, cada mica muestra el toggle ⚡ Servicio express. Al prenderlo se
   cobra aparte el renglón "SERVICIO EXPRESS" y la venta sale como
   express: urgente para el optometrista y con la etiqueta «Express» en
   el laboratorio. El precio del servicio y si está disponible (depende
   del material que haya) se ponen en Inventario › Artículos → Express.
   ========================================================= */

const (
	settingExpressPrecio = "express_precio"
	settingExpressActivo = "express_activo"
)

// MicaCatSQL — expresión SQL (0/1): la categoría es de micas. Cuenta en
// automático si su nombre empieza con "MICA" (MICAS, MICAS CR39…), y
// también si la marcaron a mano en Inventario › Categorías.
func MicaCatSQL(c string) string {
	return "(" + c + ".permite_express = 1 OR UPPER(TRIM(" + c + ".nombre)) LIKE 'MICA%')"
}

// EsMicaSQL — expresión SQL (0/1): el artículo es una mica (de una
// categoría de micas), ya sea producto o servicio: hay micas que se
// dan de alta como servicio porque las hace el laboratorio.
func EsMicaSQL(t string) string {
	return "(COALESCE((SELECT " + MicaCatSQL("ce") + " FROM inv_categorias ce WHERE ce.id = " + t + ".categoria_id), 0) = 1)"
}

// ExpressServicio: el servicio express del Punto de venta.
type ExpressServicio struct {
	Activo bool    `json:"activo"`
	Precio float64 `json:"precio"`
}

// GetExpressServicio lee el precio y si está disponible (apagado por
// defecto hasta que le pongan precio).
func GetExpressServicio() ExpressServicio {
	var e ExpressServicio
	if v, err := GetSetting(settingExpressPrecio, "0"); err == nil {
		if p, err := strconv.ParseFloat(v, 64); err == nil && p > 0 {
			e.Precio = round2(p)
		}
	}
	if v, err := GetSetting(settingExpressActivo, "0"); err == nil {
		e.Activo = v == "1" && e.Precio > 0
	}
	return e
}

func SetExpressServicio(e ExpressServicio) (ExpressServicio, error) {
	if err := SetSetting(settingExpressPrecio, strconv.FormatFloat(round2(e.Precio), 'f', 2, 64)); err != nil {
		return e, err
	}
	act := "0"
	if e.Activo && e.Precio > 0 {
		act = "1"
	}
	if err := SetSetting(settingExpressActivo, act); err != nil {
		return e, err
	}
	return GetExpressServicio(), nil
}

// SetInvCategoriaExpress prende/apaga "Micas · express" en una categoría.
func SetInvCategoriaExpress(id int64, on bool) error {
	res, err := db.DB.Exec("UPDATE inv_categorias SET permite_express = ? WHERE id = ?", on, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var k int
		if db.DB.QueryRow("SELECT COUNT(*) FROM inv_categorias WHERE id = ?", id).Scan(&k) == nil && k == 0 {
			return ErrInvCatNotFound
		}
	}
	return nil
}
