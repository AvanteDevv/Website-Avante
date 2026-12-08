package handlers

import (
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"avante-optics/models"
)

// LÍMITE DE PIEZAS — aviso contra cantidades irreales (p. ej. 7,000
// piezas de un mismo modelo de lente cuando lo normal son 1 a 3).
// El admin elige el número; si alguien agrega MÁS piezas que eso de un
// artículo en un solo movimiento (alta, entrada, fijar existencia o
// conteo), el panel le pregunta "¿Seguro que deseas agregar N piezas?".
// Para seguir, el panel reenvía con el header X-Confirmar-Limite: 1.
//   - GET /api/inventario/limite          {limite}  (0 = sin aviso)
//   - PUT /api/inventario/limite {limite} (solo admin)

const (
	settingInvLimite  = "inv_limite_piezas"
	invLimiteDefault  = 50
	invLimiteMaxValor = 100000
)

func invLimitePiezas() int {
	v, err := models.GetSetting(settingInvLimite, strconv.Itoa(invLimiteDefault))
	if err != nil {
		return invLimiteDefault
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return invLimiteDefault
	}
	return n
}

// invLimiteExcedido: si las piezas que se agregan pasan del límite y no
// vienen confirmadas, responde 409 con los datos para el aviso.
// Regresa true si ya respondió (hay que detenerse).
func invLimiteExcedido(c *gin.Context, piezas int, articulo string, otros int) bool {
	lim := invLimitePiezas()
	if lim <= 0 || piezas <= lim || c.GetHeader("X-Confirmar-Limite") == "1" {
		return false
	}
	c.JSON(http.StatusConflict, gin.H{
		"error":         "Son " + strconv.Itoa(piezas) + " piezas; el límite es " + strconv.Itoa(lim) + ". Confirma la cantidad.",
		"limite_piezas": true,
		"limite":        lim,
		"piezas":        piezas,
		"articulo":      articulo,
		"otros":         otros,
	})
	return true
}

// InvGetLimite — GET /api/inventario/limite
func InvGetLimite(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"limite": invLimitePiezas(), "default": invLimiteDefault})
}

// InvSetLimite — PUT /api/inventario/limite {limite} (solo admin)
func InvSetLimite(c *gin.Context) {
	if !invCanCost(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Solo el administrador puede cambiar el límite."})
		return
	}
	var in struct {
		Limite *int `json:"limite"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Limite == nil || *in.Limite < 0 || *in.Limite > invLimiteMaxValor {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe un número de piezas entre 1 y 100,000 (o desactiva el aviso)."})
		return
	}
	if err := models.SetSetting(settingInvLimite, strconv.Itoa(*in.Limite)); err != nil {
		log.Printf("inventario: guardar límite: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar el límite."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "limite": *in.Limite})
}
