package admin

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"avante-optics/handlers"
	"avante-optics/models"
)

// Dashboard (solo admin): estadísticas de Recepción, Optometría, Inventario y Punto
// de venta en una sola página con pestañas. Antes "Resumen".

// Dashboard — GET /admin/dashboard
func Dashboard(c *gin.Context) {
	c.HTML(http.StatusOK, "dashboard-admin.html", handlers.WithStaff(c, gin.H{
		"ActivePage": "admin-dashboard",
	}))
}

// DashboardData — GET /api/admin/dashboard?desde=YYYY-MM-DD&hasta=YYYY-MM-DD
// Sin fechas: el mes en curso hasta hoy. Máximo un año y un día.
func DashboardData(c *gin.Context) {
	hoy := models.PosToday()
	desde, hasta := c.Query("desde"), c.Query("hasta")
	a, errA := time.Parse("2006-01-02", desde)
	z, errZ := time.Parse("2006-01-02", hasta)
	if errA != nil || errZ != nil {
		h, _ := time.Parse("2006-01-02", hoy)
		a, z = time.Date(h.Year(), h.Month(), 1, 0, 0, 0, 0, time.UTC), h
	}
	if z.Before(a) {
		a, z = z, a
	}
	if z.Sub(a) > 366*24*time.Hour {
		a = z.AddDate(-1, 0, 0)
	}
	d, err := models.GetDashboard(a.Format("2006-01-02"), z.Format("2006-01-02"))
	if err != nil {
		log.Printf("dashboard: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron calcular las estadísticas."})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, d)
}
