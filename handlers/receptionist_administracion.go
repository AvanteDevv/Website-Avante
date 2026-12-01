package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Recepción → Administración. Dos pestañas: "Clarito" y "Documentación".
// La pestaña abierta va en la URL (?tab=clarito | ?tab=documentacion)
// para poder mandar el link directo. (La de "Reportes" se quitó; un link
// viejo con ?tab=reportes abre Clarito.)

// ReceptionistAdministracionPage — GET /receptionist/administracion
func ReceptionistAdministracionPage(c *gin.Context) {
	tab := c.Query("tab")
	if tab != "documentacion" {
		tab = "clarito"
	}
	c.HTML(http.StatusOK, "administracion-recepcion.html", WithStaff(c, gin.H{
		"ActivePage": "receptionist-administracion",
		"Tab":        tab,
	}))
}
