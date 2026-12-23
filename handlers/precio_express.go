package handlers

import (
	"errors"
	"math"
	"net/http"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

// Precios express: la misma página para el admin (Inventario), la cuenta
// de Inventario y recepción.
func preciosExpressPage(panel, active, base string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.HTML(http.StatusOK, "precios-express.html", WithStaff(c, gin.H{
			"Panel": panel, "ActivePage": active, "InvBase": base, "CanCost": invCanCost(c),
		}))
	}
}

var (
	AdminPreciosExpressPage      = preciosExpressPage("admin", "admin-inv-express", "/admin/inventario")
	InventarioPreciosExpressPage = preciosExpressPage("inventario", "inv-express", "/inventario")
	RecepcionPreciosExpressPage  = preciosExpressPage("recepcion", "receptionist-precios-express", "/inventario")
)

// ListPreciosExpress — GET /api/precios-express → { categorias, items }
func ListPreciosExpress(c *gin.Context) {
	cats, items, err := models.ListMicasExpress()
	if err != nil {
		invFail(c, "ListPreciosExpress", err, "No se pudieron cargar las micas.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"categorias": cats, "items": items})
}

// SetPreciosExpress — PUT /api/precios-express { ids: [..], precio }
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
