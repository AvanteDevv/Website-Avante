package handlers

import (
	"errors"
	"math"
	"net/http"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

// SetPreciosExpress — PUT /api/inventario/articulos/precio-express { ids: [..], precio }
// El mismo precio express a una o varias micas (0 = quitar el express).
func SetPreciosExpress(c *gin.Context) {
	var in struct {
		IDs    []int64 `json:"ids"`
		Precio float64 `json:"precio"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || len(in.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige al menos una mica."})
		return
	}
	if len(in.IDs) > 5000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Son demasiadas micas a la vez (máximo 5,000)."})
		return
	}
	if math.IsNaN(in.Precio) || in.Precio < 0 || in.Precio > 1000000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe un precio express válido."})
		return
	}
	n, err := models.SetPreciosExpress(in.IDs, in.Precio)
	if err != nil {
		invFail(c, "SetPreciosExpress", err, "No se pudo guardar el precio express.")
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
