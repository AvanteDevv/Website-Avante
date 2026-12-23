package handlers

import (
	"errors"
	"math"
	"net/http"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

// GetExpressServicio — GET /api/inventario/express y
// /api/receptionist/pos/express → { activo, precio }
func GetExpressServicio(c *gin.Context) {
	c.JSON(http.StatusOK, models.GetExpressServicio())
}

// SetExpressServicio — PUT /api/inventario/express { activo, precio }
// Lo ponen el admin y la cuenta de Inventario.
func SetExpressServicio(c *gin.Context) {
	var in models.ExpressServicio
	if err := c.ShouldBindJSON(&in); err != nil || math.IsNaN(in.Precio) || in.Precio < 0 || in.Precio > 1000000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe un precio válido."})
		return
	}
	if in.Activo && in.Precio <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Para ofrecer el servicio express ponle precio."})
		return
	}
	out, err := models.SetExpressServicio(in)
	if err != nil {
		invFail(c, "SetExpressServicio", err, "No se pudo guardar.")
		return
	}
	c.JSON(http.StatusOK, out)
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
