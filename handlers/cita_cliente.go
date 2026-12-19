package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

// CitasClientes — GET /admin/citas/clientes
// Qué cliente del Punto de venta tiene ligado cada cita: { items: { "id": {…} } }.
func CitasClientes(c *gin.Context) {
	m, err := models.ListCitaClientes()
	if err != nil {
		log.Printf("citas.clientes: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar los clientes de las citas."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": m})
}

// CitaClienteSugerido — GET /admin/citas/:id/cliente/sugerido
// El cliente que probablemente es (mismo celular o nombre); null = ninguno.
func CitaClienteSugerido(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	sug, err := models.SugerirClienteCita(id)
	if err != nil {
		citaClienteError(c, err)
		return
	}
	if sug == nil {
		c.JSON(http.StatusOK, gin.H{"cliente": nil})
		return
	}
	c.JSON(http.StatusOK, sug)
}

type citaClienteInput struct {
	ClientID int64 `json:"client_id"` // ligar a este cliente
	Nuevo    bool  `json:"nuevo"`     // crear el cliente con los datos de la cita
	Quitar   bool  `json:"quitar"`    // desligar
	Forzar   bool  `json:"forzar"`    // ligar aunque ya tenga otra cita ese día
}

// CitaClienteLigar — PUT /admin/citas/:id/cliente
// Liga la cita a un cliente que ya existe, la desliga, o crea al cliente
// en el Punto de venta con los datos de la cita.
func CitaClienteLigar(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var in citaClienteInput
	if err := c.ShouldBindJSON(&in); err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	switch {
	case in.Quitar:
		if err := models.LigarCitaCliente(id, 0); err != nil {
			citaClienteError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"cliente": nil})
	case in.Nuevo:
		cli, ya, err := models.ClienteNuevoDesdeCita(id, staffName(c))
		if err != nil {
			citaClienteError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"cliente": cli, "ya_existia": ya})
	case in.ClientID > 0:
		// Ese cliente ya tiene otra cita ligada el mismo día: si se liga
		// esta también, la cita tomaría su nombre y habría dos iguales.
		// Casi siempre es un familiar con el mismo celular. Se pregunta.
		if !in.Forzar {
			if otra := models.OtraCitaDelDia(id, in.ClientID); otra != nil {
				c.JSON(http.StatusConflict, gin.H{"error": "Ese cliente ya tiene otra cita ese día.", "conflicto": otra})
				return
			}
		}
		if err := models.LigarCitaCliente(id, in.ClientID); err != nil {
			citaClienteError(c, err)
			return
		}
		// La cita toma el nombre del cliente (las de la web traen el que
		// escribió la persona, con errores o sin segundo apellido).
		renombrada, err := models.CopiarClienteACita(id, in.ClientID)
		if err != nil {
			log.Printf("cita %d: no se copió el cliente %d: %v", id, in.ClientID, err)
		}
		cli, _ := models.GetPosClient(in.ClientID)
		c.JSON(http.StatusOK, gin.H{"cliente": cli, "renombrada": renombrada})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige al cliente."})
	}
}

func citaClienteError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, models.ErrCitaNoExiste):
		c.JSON(http.StatusNotFound, gin.H{"error": "Esa cita ya no existe."})
	case errors.Is(err, models.ErrClienteNoExiste):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Ese cliente ya no existe."})
	default:
		log.Printf("citas.cliente: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar el cliente de la cita."})
	}
}
