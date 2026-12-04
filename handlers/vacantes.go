package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"avante-optics/models"
)

// BOLSA DE TRABAJO
//   - Admin:   GET /admin/vacantes (tabla) + /api/admin/vacantes (CRUD).
//   - Pública: GET /bolsa-de-trabajo (buscador + lista de vacantes).

// AdminVacantesPage — GET /admin/vacantes
func AdminVacantesPage(c *gin.Context) {
	c.HTML(http.StatusOK, "vacantes.html", WithStaff(c, gin.H{
		"ActivePage": "admin-vacantes",
		"Sucursales": models.Sucursales,
		"Tipos":      models.VacanteTipos,
		"Periodos":   models.VacantePeriodos,
	}))
}

// AdminListVacantes — GET /api/admin/vacantes
func AdminListVacantes(c *gin.Context) {
	list, err := models.ListVacantes(false)
	if err != nil {
		log.Printf("vacantes: listar: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar las vacantes."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func vacanteID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Vacante no válida."})
		return 0, false
	}
	return id, true
}

func bindVacante(c *gin.Context) (models.VacanteInput, bool) {
	var in models.VacanteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos no válidos."})
		return in, false
	}
	if msg := in.Limpiar(); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return in, false
	}
	return in, true
}

// AdminCreateVacante — POST /api/admin/vacantes
func AdminCreateVacante(c *gin.Context) {
	in, ok := bindVacante(c)
	if !ok {
		return
	}
	name, _ := c.Get("staff_name")
	por, _ := name.(string)
	v, err := models.CreateVacante(in, por)
	if err != nil {
		log.Printf("vacantes: crear: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar la vacante."})
		return
	}
	c.JSON(http.StatusCreated, v)
}

// AdminUpdateVacante — PUT /api/admin/vacantes/:id
func AdminUpdateVacante(c *gin.Context) {
	id, ok := vacanteID(c)
	if !ok {
		return
	}
	in, ok := bindVacante(c)
	if !ok {
		return
	}
	v, err := models.UpdateVacante(id, in)
	if errors.Is(err, models.ErrVacanteNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "La vacante ya no existe."})
		return
	}
	if err != nil {
		log.Printf("vacantes: editar %d: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar la vacante."})
		return
	}
	c.JSON(http.StatusOK, v)
}

// AdminPublicarVacante — PATCH /api/admin/vacantes/:id/publicada {publicada}
func AdminPublicarVacante(c *gin.Context) {
	id, ok := vacanteID(c)
	if !ok {
		return
	}
	var body struct {
		Publicada bool `json:"publicada"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos no válidos."})
		return
	}
	if err := models.SetVacantePublicada(id, body.Publicada); err != nil {
		if errors.Is(err, models.ErrVacanteNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "La vacante ya no existe."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cambiar."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// AdminDeleteVacante — DELETE /api/admin/vacantes/:id
func AdminDeleteVacante(c *gin.Context) {
	id, ok := vacanteID(c)
	if !ok {
		return
	}
	if err := models.DeleteVacante(id); err != nil {
		if errors.Is(err, models.ErrVacanteNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "La vacante ya no existe."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo eliminar."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// BolsaDeTrabajo — GET /bolsa-de-trabajo (pública)
func BolsaDeTrabajo(c *gin.Context) {
	list, err := models.ListVacantes(true)
	if err != nil {
		log.Printf("bolsa de trabajo: %v", err)
		list = []models.Vacante{}
	}
	c.HTML(http.StatusOK, "bolsa-de-trabajo.html", WithUser(c, gin.H{
		"ActivePage": "bolsa-de-trabajo",
		"Vacantes":   list,
		"Tipos":      models.VacanteTipos,
		"Sucursales": models.Sucursales,
		"Cerrada":    c.Query("cerrada") == "1",
	}))
}
