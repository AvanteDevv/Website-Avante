package handlers

import (
	"errors"
	"log"
	"net/http"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

/* =========================================================
   CLIENTES (sidebar de recepción y admin)
   Lista de todos los clientes registrados del Punto de venta con su
   ficha: datos (editables), compras, créditos, citas, pedidos y
   exámenes de la vista.
   ========================================================= */

// ReceptionistClientesPage — GET /receptionist/clientes
func ReceptionistClientesPage(c *gin.Context) {
	c.HTML(http.StatusOK, "clientes-recepcion.html", WithStaff(c, gin.H{
		"ActivePage": "receptionist-clientes",
	}))
}

// AdminClientesPage — GET /admin/clientes: la misma página con el
// sidebar del admin.
func AdminClientesPage(c *gin.Context) {
	c.HTML(http.StatusOK, "clientes-recepcion.html", WithStaff(c, gin.H{
		"ActivePage": "admin-clientes",
		"Panel":      "admin",
	}))
}

// PosClientesDirectorio — GET /api/receptionist/pos/clientes/directorio
func PosClientesDirectorio(c *gin.Context) {
	items, err := models.ListPosClientesDirectorio()
	if err != nil {
		log.Printf("pos.ClientesDirectorio: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar los clientes."})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"items": items, "hoy": models.PosToday()})
}

// PosClienteActividad — GET /api/receptionist/pos/clientes/:id/actividad
// Sus citas y los pedidos (claves de rastreo) de sus compras.
func PosClienteActividad(c *gin.Context) {
	id, ok := posID(c, "id")
	if !ok {
		return
	}
	a, err := models.GetPosClienteActividad(id)
	if errors.Is(err, models.ErrPosClientNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese cliente ya no existe."})
		return
	}
	if err != nil {
		log.Printf("pos.ClienteActividad: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar sus citas y pedidos."})
		return
	}
	c.JSON(http.StatusOK, a)
}
