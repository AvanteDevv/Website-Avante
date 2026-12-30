package handlers

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"avante-optics/models"
)

// PosDependientes — GET /api/receptionist/pos/clientes/:id/dependientes
// Las personas a las que el cliente les compra (hijos, esposa…).
func PosDependientes(c *gin.Context) {
	id, ok := posID(c, "id")
	if !ok {
		return
	}
	list, err := models.ListPosDependientes(id)
	if err != nil {
		log.Printf("pos.Dependientes: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar sus personas."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"dependientes": list, "parentescos": models.PosParentescos})
}

// PosCreateDependiente — POST /api/receptionist/pos/clientes/:id/dependientes
func PosCreateDependiente(c *gin.Context) {
	id, ok := posID(c, "id")
	if !ok {
		return
	}
	var in struct {
		ClientID   int64  `json:"client_id"` // si ya estaba registrado: se liga
		Nombre     string `json:"nombre"`
		Parentesco string `json:"parentesco"`
		Nacimiento string `json:"nacimiento"`
		Celular    string `json:"celular"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos no válidos."})
		return
	}
	var d *models.PosDependiente
	var err error
	if in.ClientID > 0 {
		d, err = models.LinkPosDependiente(id, in.ClientID, in.Parentesco, in.Nacimiento, in.Celular)
	} else {
		d, err = models.CreatePosDependiente(id, in.Nombre, in.Parentesco, in.Nacimiento, in.Celular, posStaffName(c))
	}
	switch {
	case errors.Is(err, models.ErrPosDependienteCiclo):
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se puede: es el mismo cliente o es su titular."})
	case errors.Is(err, models.ErrPosDependienteDatos):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el nombre de la persona."})
	case errors.Is(err, models.ErrPosClientNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese cliente ya no existe."})
	case err != nil:
		log.Printf("pos.CreateDependiente: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar. Intenta de nuevo."})
	default:
		c.JSON(http.StatusCreated, gin.H{"dependiente": d})
	}
}

// PosSetSalePaciente — PUT /api/receptionist/pos/ventas/:id/paciente
// Corrige para quién es una venta ya hecha ({"paciente_id": 0} = para el
// mismo cliente). No cambia nada del dinero.
func PosSetSalePaciente(c *gin.Context) {
	id, ok := posID(c, "id")
	if !ok {
		return
	}
	var in struct {
		PacienteID int64 `json:"paciente_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos no válidos."})
		return
	}
	d, err := models.SetPosSalePaciente(id, in.PacienteID)
	switch {
	case errors.Is(err, models.ErrPosSaleNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Esa venta ya no existe."})
	case errors.Is(err, models.ErrPosPacienteInvalido):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Esa persona no es del cliente de la venta."})
	case err != nil:
		log.Printf("pos.SetSalePaciente: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar. Intenta de nuevo."})
	default:
		// La lista de "por hacer orden" del optometrista cambia de nombre.
		BroadcastLabPendiente()
		c.JSON(http.StatusOK, gin.H{"venta": d})
	}
}
