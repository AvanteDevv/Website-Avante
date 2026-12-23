package handlers

import (
	"errors"
	"net/http"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

// SetArticulosExpress — PUT /api/inventario/articulos/express { ids: [..], express }
// Marca o desmarca varias micas como express (Artículos → seleccionados).
func SetArticulosExpress(c *gin.Context) {
	var in struct {
		IDs     []int64 `json:"ids"`
		Express bool    `json:"express"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || len(in.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige al menos una mica."})
		return
	}
	if len(in.IDs) > 5000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Son demasiadas micas a la vez (máximo 5,000)."})
		return
	}
	n, err := models.SetArticulosExpress(in.IDs, in.Express)
	if err != nil {
		invFail(c, "SetArticulosExpress", err, "No se pudo guardar.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"actualizadas": n})
}

// InvCategoriaExpress — PUT /api/inventario/categorias/:id/express { permite }
func InvCategoriaExpress(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	var in struct {
		Permite bool `json:"permite"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	err := models.SetInvCategoriaExpress(id, in.Permite)
	switch {
	case errors.Is(err, models.ErrInvCatNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Esa categoría ya no existe."})
	case err != nil:
		invFail(c, "CategoriaExpress", err, "No se pudo guardar.")
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true, "permite": in.Permite})
	}
}
