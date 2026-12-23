package handlers

import (
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"avante-optics/models"

	"github.com/gin-gonic/gin"
)

/* Inventario del laboratorio (micas terminadas, bases y su catálogo).
   Página: /laboratorio/inventario (y /admin/laboratorio/inventario).
   API (admin y laboratorio):
     GET    /api/laboratorio/stock              { opciones, items }
     POST   /api/laboratorio/stock              alta
     PUT    /api/laboratorio/stock/:id          editar
     PATCH  /api/laboratorio/stock/:id/cantidad { cantidad }
     DELETE /api/laboratorio/stock/:id
     POST   /api/laboratorio/opciones           { grupo, nombre }
     DELETE /api/laboratorio/opciones/:id                                  */

func labInventarioPage(panel, active string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.HTML(http.StatusOK, "laboratorio-inventario.html", WithStaff(c, gin.H{
			"ActivePage": active, "Panel": panel,
		}))
	}
}

var (
	LabInventarioPage      = labInventarioPage("laboratorio", "lab-inventario")
	AdminLabInventarioPage = labInventarioPage("admin", "admin-lab-inventario")
)

func labStockID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Producto inválido."})
		return 0, false
	}
	return id, true
}

func labStockFail(c *gin.Context, where string, err error) {
	if errors.Is(err, models.ErrLabStockNoExiste) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese producto ya no existe (alguien lo borró). Recarga la página."})
		return
	}
	log.Printf("laboratorio.%s: %v", where, err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar. Intenta de nuevo."})
}

func labQuien(c *gin.Context) string {
	if n := strings.TrimSpace(c.GetString("staff_name")); n != "" {
		return n
	}
	return "Laboratorio"
}

// LabListStock — GET /api/laboratorio/stock
func LabListStock(c *gin.Context) {
	ops, err := models.ListLabOpciones()
	if err != nil {
		labStockFail(c, "ListOpciones", err)
		return
	}
	items, err := models.ListLabStock()
	if err != nil {
		labStockFail(c, "ListStock", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"opciones": ops, "grupos": models.LabGrupos, "items": items})
}

type labStockInput struct {
	Tipo        string   `json:"tipo"`
	Material    string   `json:"material"`
	TipoLente   string   `json:"tipo_lente"`
	Tratamiento string   `json:"tratamiento"`
	Marca       string   `json:"marca"`
	Esfera      *float64 `json:"esfera"`
	Cilindro    *float64 `json:"cilindro"`
	CurvaBase   *float64 `json:"curva_base"`
	Cantidad    int      `json:"cantidad"`
	Minimo      int      `json:"minimo"`
	Notas       string   `json:"notas"`
}

func cuartos(p *float64, min, max float64) bool {
	if p == nil {
		return true
	}
	v := *p
	return !math.IsNaN(v) && v >= min && v <= max && math.Abs(v*4-math.Round(v*4)) < 1e-6
}

func (b labStockInput) toModel(id int64) (models.LabStock, string) {
	clean := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	s := models.LabStock{ID: id, Tipo: b.Tipo, Material: clean(b.Material), TipoLente: clean(b.TipoLente),
		Tratamiento: clean(b.Tratamiento), Marca: clean(b.Marca), Cantidad: b.Cantidad, Minimo: b.Minimo, Notas: strings.TrimSpace(b.Notas)}
	switch {
	case s.Tipo != "terminado" && s.Tipo != "base":
		return s, "Elige si es mica terminada o base."
	case s.Material == "":
		return s, "Elige el material."
	case s.TipoLente == "":
		return s, "Elige el tipo de lente."
	case len([]rune(s.Material)) > 80 || len([]rune(s.TipoLente)) > 80 || len([]rune(s.Tratamiento)) > 80 || len([]rune(s.Marca)) > 80:
		return s, "Algún dato es demasiado largo."
	case len([]rune(s.Notas)) > 255:
		return s, "Las notas son demasiado largas (máximo 255 letras)."
	case s.Cantidad < 0 || s.Cantidad > 99999 || s.Minimo < 0 || s.Minimo > 99999:
		return s, "La cantidad y el mínimo van de 0 a 99,999."
	}
	if s.Tipo == "terminado" {
		if !cuartos(b.Esfera, -30, 30) {
			return s, "La esfera va de −30.00 a +30.00, en pasos de 0.25."
		}
		if !cuartos(b.Cilindro, -10, 10) {
			return s, "El cilindro va de −10.00 a +10.00, en pasos de 0.25."
		}
		s.Esfera, s.Cilindro = b.Esfera, b.Cilindro
	} else {
		if b.CurvaBase != nil && (math.IsNaN(*b.CurvaBase) || *b.CurvaBase < 0 || *b.CurvaBase > 14) {
			return s, "La curva base va de 0 a 14."
		}
		s.CurvaBase = b.CurvaBase
	}
	return s, ""
}

func labSaveStock(c *gin.Context, id int64) {
	var b labStockInput
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	s, msg := b.toModel(id)
	if msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}
	out, err := models.SaveLabStock(s, labQuien(c))
	if err != nil {
		labStockFail(c, "SaveStock", err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func LabCreateStock(c *gin.Context) { labSaveStock(c, 0) }

func LabUpdateStock(c *gin.Context) {
	if id, ok := labStockID(c); ok {
		labSaveStock(c, id)
	}
}

func LabStockCantidad(c *gin.Context) {
	id, ok := labStockID(c)
	if !ok {
		return
	}
	var in struct {
		Cantidad *int `json:"cantidad"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Cantidad == nil || *in.Cantidad < 0 || *in.Cantidad > 99999 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "La cantidad va de 0 a 99,999."})
		return
	}
	out, err := models.SetLabStockCantidad(id, *in.Cantidad, labQuien(c))
	if err != nil {
		labStockFail(c, "StockCantidad", err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func LabDeleteStock(c *gin.Context) {
	id, ok := labStockID(c)
	if !ok {
		return
	}
	if err := models.DeleteLabStock(id); err != nil {
		labStockFail(c, "DeleteStock", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func LabAddOpcion(c *gin.Context) {
	var in struct {
		Grupo  string `json:"grupo"`
		Nombre string `json:"nombre"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	o, err := models.AddLabOpcion(in.Grupo, in.Nombre)
	switch {
	case errors.Is(err, models.ErrLabOpcionDup):
		c.JSON(http.StatusConflict, gin.H{"error": "«" + strings.TrimSpace(in.Nombre) + "» ya está en la lista."})
	case errors.Is(err, models.ErrLabOpcionInvalida):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el nombre (máximo 80 letras)."})
	case err != nil:
		labStockFail(c, "AddOpcion", err)
	default:
		c.JSON(http.StatusOK, o)
	}
}

func LabDeleteOpcion(c *gin.Context) {
	id, ok := labStockID(c)
	if !ok {
		return
	}
	if err := models.DeleteLabOpcion(id); err != nil {
		labStockFail(c, "DeleteOpcion", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
