package handlers

import (
	"log"
	"net/http"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

// AdminDashboardMarketing — GET /api/admin/dashboard/marketing
// Pestaña Marketing del Dashboard (solo admin): gráfica poblacional por
// edad, generaciones y cumpleaños próximos, con la fecha de nacimiento
// que captura recepción (clientes del punto de venta y citas).
func AdminDashboardMarketing(c *gin.Context) {
	m, err := models.GetDashMarketing()
	if err != nil {
		log.Printf("dashboard marketing: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cargar."})
		return
	}
	c.JSON(http.StatusOK, m)
}
