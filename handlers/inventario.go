package handlers

import (
	"errors"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"avante-optics/models"
)

// ⚠️ Ajusta "avante-optics" en el import de arriba para que coincida con
// el nombre del módulo en tu go.mod.
//
// Panel de Inventario (páginas en /inventario/…, API en /api/inventario/…):
//
//	GET    /api/inventario/articulos               catálogo completo
//	POST   /api/inventario/articulos               agregar artículo
//	PUT    /api/inventario/articulos/:id           editar artículo (no cambia la existencia)
//	DELETE /api/inventario/articulos/:id           eliminar (solo con existencia 0)
//	POST   /api/inventario/articulos/:id/ajustar   entrada / salida / fijar existencia
//	GET    /api/inventario/departamentos           departamentos con sus categorías
//	POST   /api/inventario/departamentos           nuevo departamento
//	PUT    /api/inventario/departamentos/:id       renombrar
//	DELETE /api/inventario/departamentos/:id       borrar (sin artículos)
//	POST   /api/inventario/categorias              nueva categoría
//	PUT    /api/inventario/categorias/:id          editar categoría
//	DELETE /api/inventario/categorias/:id          borrar (sin artículos)
//	GET    /api/inventario/ajustes?desde=&hasta=   folios de ajuste
//	GET    /api/inventario/ajustes/:id             un ajuste con sus artículos
//	POST   /api/inventario/ajustes                 aplicar inventario físico
//	GET    /api/inventario/movimientos?item=&desde=&hasta=&tipo=&q=   kárdex
//	GET    /api/inventario/articulos/:id/rastreo?estado=   números de rastreo del artículo
//	GET    /api/inventario/rastreo/:numero          buscar un número de rastreo (AVT000123)

var (
	invClaveRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9./-]*$`)
	invFechaRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	invUnidad  = map[string]bool{"PZA": true, "CAJA": true, "PAR": true, "JGO": true, "PAQ": true, "SERV": true, "ML": true, "KIT": true}
)

func invUser(c *gin.Context) string {
	v, _ := c.Get("staff_name")
	s, _ := v.(string)
	return s
}

// invCanCost: solo el admin ve y captura el precio de compra (costo).
// La cuenta de Inventario da de alta y ajusta artículos, pero el costo lo
// pone el admin.
func invCanCost(c *gin.Context) bool {
	v, _ := c.Get("staff_role")
	r, _ := v.(string)
	return r == RoleAdmin
}

// invHideCost borra el costo de lo que se le manda a quien no es admin.
func invHideCost(c *gin.Context, items ...*models.InvArticulo) {
	if invCanCost(c) {
		return
	}
	for _, a := range items {
		if a != nil {
			a.PrecioCompra = 0
		}
	}
}

// invPage arma una página del panel. Se usa en dos lugares con la misma
// plantilla:
//   - /inventario/…        cuenta de Inventario (su propio sidebar)
//   - /admin/inventario/…  el admin, dentro de su panel (sidebar de admin
//     con las 4 secciones como elementos del sidebar)
func invPage(file, tab string, admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		data := gin.H{"InvTab": tab, "CanCost": invCanCost(c), "CanDeleteMov": invCanCost(c)}
		if admin {
			data["Panel"] = "admin"
			data["ActivePage"] = "admin-inv-" + tab // cada sección es su propio elemento del sidebar
			data["InvBase"] = "/admin/inventario"
		} else {
			data["Panel"] = "inventario"
			data["ActivePage"] = "inv-" + tab
			data["InvBase"] = "/inventario"
		}
		c.HTML(http.StatusOK, file, WithStaff(c, data))
	}
}

// Páginas del panel de Inventario (cuenta de Inventario).
var (
	InventarioArticulosPage   = invPage("articulos-inventario.html", "articulos", false)
	InventarioCategoriasPage  = invPage("categorias-inventario.html", "categorias", false)
	InventarioAjustesPage     = invPage("ajustes-inventario.html", "ajustes", false)
	InventarioMovimientosPage = invPage("movimientos-inventario.html", "movimientos", false)
)

// Las mismas páginas dentro del panel del admin (Admin → Inventario).
var (
	AdminInventarioArticulosPage   = invPage("articulos-inventario.html", "articulos", true)
	AdminInventarioCategoriasPage  = invPage("categorias-inventario.html", "categorias", true)
	AdminInventarioAjustesPage     = invPage("ajustes-inventario.html", "ajustes", true)
	AdminInventarioMovimientosPage = invPage("movimientos-inventario.html", "movimientos", true)
)

func invID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Identificador inválido."})
		return 0, false
	}
	return id, true
}

func invFail(c *gin.Context, where string, err error, msg string) {
	log.Printf("inventario.%s: %v", where, err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": msg})
}

/* ---------------- artículos ---------------- */

// InvListArticulos — GET /api/inventario/articulos
func InvListArticulos(c *gin.Context) {
	items, err := models.ListInvArticulos()
	if err != nil {
		invFail(c, "ListArticulos", err, "No se pudo cargar el inventario.")
		return
	}
	deps, err := models.ListInvDepartamentos()
	if err != nil {
		invFail(c, "ListArticulos.deps", err, "No se pudieron cargar los departamentos.")
		return
	}
	for i := range items {
		invHideCost(c, &items[i])
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "departamentos": deps, "can_cost": invCanCost(c)})
}

type invArticuloBody struct {
	Clave          string  `json:"clave"`
	ClaveAlterna   string  `json:"clave_alterna"`
	Descripcion    string  `json:"descripcion"`
	Marca          string  `json:"marca"`
	DepartamentoID int64   `json:"departamento_id"`
	CategoriaID    int64   `json:"categoria_id"`
	UnidadCompra   string  `json:"unidad_compra"`
	UnidadVenta    string  `json:"unidad_venta"`
	Factor         float64 `json:"factor"`
	Servicio       bool    `json:"servicio"`
	SinRastreo     bool    `json:"sin_rastreo"`
	IVA            bool    `json:"iva"`
	PrecioCompra   float64 `json:"precio_compra"`
	Precio1        float64 `json:"precio_1"`
	Precio2        float64 `json:"precio_2"`
	Precio3        float64 `json:"precio_3"`
	Precio4        float64 `json:"precio_4"`
	Mayoreo2       int     `json:"mayoreo_2"`
	Mayoreo3       int     `json:"mayoreo_3"`
	Mayoreo4       int     `json:"mayoreo_4"`
	Existencia     int     `json:"existencia"`
	Minimo         int     `json:"minimo"`
	Maximo         int     `json:"maximo"`
	Localizacion   string  `json:"localizacion"`
	PromoPct       float64 `json:"promo_pct"` // % de promoción (Punto de venta)
	// Armazones
	TipoArmazon    string   `json:"tipo_armazon"`
	ColorPrincipal string   `json:"color_principal"`
	ColoresExtra   []string `json:"colores_extra"`
	MicaTipo       string   `json:"mica_tipo"`
	Materiales     []string `json:"materiales"`
	// Lentes de contacto (los valida models.normLenteContacto)
	LCTipo     string   `json:"lc_tipo"`
	LCEsfera   *float64 `json:"lc_esfera"`
	LCCilindro *float64 `json:"lc_cilindro"`
	LCEje      *int     `json:"lc_eje"`
	LCColor    string   `json:"lc_color"`
	// Líquidos: contenido en ml
	ContenidoML *float64 `json:"contenido_ml"`
	// Precio express de la mica (0 = no se puede hacer express).
	PrecioExpress float64 `json:"precio_express"`
}

func invMoneyOK(vs ...float64) bool {
	for _, v := range vs {
		if v < 0 || v > 9999999 || math.IsNaN(v) {
			return false
		}
	}
	return true
}

// bindInvArticulo lee y valida el artículo. Si algo está mal ya respondió.
func bindInvArticulo(c *gin.Context) (models.InvArticulo, bool) {
	var b invArticuloBody
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return models.InvArticulo{}, false
	}
	bad := func(msg string) (models.InvArticulo, bool) {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return models.InvArticulo{}, false
	}
	b.Clave = models.NormalizeInventoryClave(b.Clave)
	b.ClaveAlterna = models.NormalizeInventoryClave(b.ClaveAlterna)
	b.Descripcion = strings.Join(strings.Fields(b.Descripcion), " ")
	b.Marca = strings.ToUpper(strings.Join(strings.Fields(b.Marca), " "))
	b.UnidadCompra = strings.ToUpper(strings.TrimSpace(b.UnidadCompra))
	b.UnidadVenta = strings.ToUpper(strings.TrimSpace(b.UnidadVenta))
	b.Localizacion = strings.ToUpper(strings.Join(strings.Fields(b.Localizacion), " "))
	if b.UnidadCompra == "" {
		b.UnidadCompra = "PZA"
	}
	if b.UnidadVenta == "" {
		b.UnidadVenta = "PZA"
	}
	if b.Factor <= 0 {
		b.Factor = 1
	}
	switch {
	case b.Clave == "":
		return bad("Escribe la clave del artículo.")
	case len([]rune(b.Clave)) > 60 || !invClaveRe.MatchString(b.Clave):
		return bad("La clave solo puede llevar letras, números, guiones (-), puntos (.) y diagonales (/).")
	case b.ClaveAlterna != "" && (len([]rune(b.ClaveAlterna)) > 60 || !invClaveRe.MatchString(b.ClaveAlterna)):
		return bad("La clave alterna solo puede llevar letras, números, guiones, puntos y diagonales.")
	case b.Descripcion == "":
		return bad("Escribe la descripción del artículo.")
	case len([]rune(b.Descripcion)) > 200:
		return bad("La descripción es muy larga (máximo 200 caracteres).")
	case len([]rune(b.Marca)) > 60:
		return bad("La marca es muy larga (máximo 60 caracteres).")
	case !invUnidad[b.UnidadCompra] || !invUnidad[b.UnidadVenta]:
		return bad("Elige una unidad de compra y de venta válida.")
	case b.Factor > 10000:
		return bad("Revisa el factor.")
	case !invMoneyOK(b.PrecioCompra, b.Precio1, b.Precio2, b.Precio3, b.Precio4):
		return bad("Revisa los precios: no pueden ser negativos.")
	case b.Mayoreo2 < 0 || b.Mayoreo3 < 0 || b.Mayoreo4 < 0:
		return bad("Las unidades de mayoreo no pueden ser negativas.")
	case b.Existencia < 0 || b.Existencia > 1000000:
		return bad("Revisa la existencia inicial.")
	case b.Minimo < 0 || b.Maximo < 0:
		return bad("El inventario mínimo y máximo no pueden ser negativos.")
	case b.Maximo > 0 && b.Minimo > b.Maximo:
		return bad("El inventario mínimo no puede ser mayor que el máximo.")
	case len([]rune(b.Localizacion)) > 60:
		return bad("La localización es muy larga (máximo 60 caracteres).")
	case b.PrecioExpress < 0 || b.PrecioExpress > 1000000 || math.IsNaN(b.PrecioExpress):
		return bad("El precio express no es válido.")
	case b.PromoPct < 0 || b.PromoPct > 100 || math.IsNaN(b.PromoPct):
		return bad("La promoción va de 0 a 100 %.")
	}
	// Armazón: tipo (de los estilos del probador) y colores.
	b.TipoArmazon = strings.TrimSpace(b.TipoArmazon)
	if b.TipoArmazon != "" && !models.TryonSlugExists(b.TipoArmazon) {
		return bad("Ese tipo de armazón ya no existe; elige otro.")
	}
	cleanColor := func(s string) string { return strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " ") }
	b.ColorPrincipal = cleanColor(b.ColorPrincipal)
	extras := []string{}
	for _, c := range b.ColoresExtra {
		c = cleanColor(c)
		if c == "" || strings.EqualFold(c, b.ColorPrincipal) {
			continue
		}
		dup := false
		for _, x := range extras {
			if strings.EqualFold(x, c) {
				dup = true
			}
		}
		if !dup {
			extras = append(extras, c)
		}
	}
	switch {
	case len([]rune(b.ColorPrincipal)) > 30:
		return bad("El nombre del color es muy largo.")
	case len(extras) > 2:
		return bad("La combinación lleva máximo 2 colores además del principal.")
	case len(extras) > 0 && b.ColorPrincipal == "":
		return bad("Elige primero el color principal.")
	case b.MicaTipo != "" && b.MicaTipo != "oftalmico" && b.MicaTipo != "sol":
		return bad("Elige si es oftálmico o de sol.")
	}
	mats, okMats := models.CleanMateriales(b.Materiales)
	if !okMats {
		return bad("Elige máximo 4 materiales (y nombres cortos).")
	}
	for _, x := range extras {
		if len([]rune(x)) > 30 {
			return bad("El nombre del color es muy largo.")
		}
	}
	return models.InvArticulo{
		Clave: b.Clave, ClaveAlterna: b.ClaveAlterna, Descripcion: b.Descripcion, Marca: b.Marca,
		DepartamentoID: b.DepartamentoID, CategoriaID: b.CategoriaID,
		UnidadCompra: b.UnidadCompra, UnidadVenta: b.UnidadVenta, Factor: b.Factor,
		Servicio: b.Servicio, SinRastreo: b.SinRastreo, IVA: b.IVA,
		PrecioCompra: b.PrecioCompra, Precio1: b.Precio1, Precio2: b.Precio2, Precio3: b.Precio3, Precio4: b.Precio4,
		Mayoreo2: b.Mayoreo2, Mayoreo3: b.Mayoreo3, Mayoreo4: b.Mayoreo4,
		Existencia: b.Existencia, Minimo: b.Minimo, Maximo: b.Maximo, Localizacion: b.Localizacion, PromoPct: b.PromoPct,
		TipoArmazon: b.TipoArmazon, ColorPrincipal: b.ColorPrincipal, ColoresExtra: extras, MicaTipo: b.MicaTipo, Materiales: mats,
		LCTipo: b.LCTipo, LCEsfera: b.LCEsfera, LCCilindro: b.LCCilindro, LCEje: b.LCEje, LCColor: b.LCColor,
		ContenidoML: b.ContenidoML, PrecioExpress: b.PrecioExpress,
	}, true
}

func invArticuloErr(c *gin.Context, where string, err error, clave string) {
	switch {
	case errors.Is(err, models.ErrDemasiadasPiezas):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Máximo 10,000 piezas por movimiento (cada una lleva su número de rastreo)."})
	case errors.Is(err, models.ErrInventoryClaveTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "Ya existe un artículo con la clave " + clave + "."})
	case errors.Is(err, models.ErrInventoryNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese artículo ya no existe."})
	case errors.Is(err, models.ErrInvDepNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Ese departamento ya no existe."})
	case errors.Is(err, models.ErrInvCatNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Esa categoría ya no existe."})
	case errors.As(err, new(*models.ErrLenteContacto)):
		c.JSON(http.StatusBadRequest, gin.H{"error": strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."})
	case strings.Contains(err.Error(), "categoría no es del departamento"), strings.Contains(err.Error(), "servicio"):
		c.JSON(http.StatusBadRequest, gin.H{"error": strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."})
	default:
		invFail(c, where, err, "No se pudo guardar el artículo.")
	}
}

// InvCreateArticulo — POST /api/inventario/articulos
func InvCreateArticulo(c *gin.Context) {
	a, ok := bindInvArticulo(c)
	if !ok {
		return
	}
	if !invCanCost(c) {
		a.PrecioCompra = 0 // el costo lo pone el admin
	}
	if !a.Servicio && invLimiteExcedido(c, a.Existencia, a.Descripcion, 0) {
		return
	}
	item, err := models.CreateInvArticulo(a, invUser(c))
	if err != nil {
		invArticuloErr(c, "CreateArticulo", err, a.Clave)
		return
	}
	invHideCost(c, item)
	c.JSON(http.StatusCreated, gin.H{"item": item})
}

// InvUpdateArticulo — PUT /api/inventario/articulos/:id
func InvUpdateArticulo(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	a, ok := bindInvArticulo(c)
	if !ok {
		return
	}
	a.ID = id
	item, err := models.UpdateInvArticulo(a, !invCanCost(c))
	if err != nil {
		invArticuloErr(c, "UpdateArticulo", err, a.Clave)
		return
	}
	invHideCost(c, item)
	c.JSON(http.StatusOK, gin.H{"item": item})
}

// InvDeleteArticulo — DELETE /api/inventario/articulos/:id
func InvDeleteArticulo(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	fotoKeys := models.InvFotoKeysOfItem(id)
	err := models.DeleteInvArticulo(id)
	if err == nil {
		invDeleteFotoFiles(fotoKeys)
	}
	switch {
	case errors.Is(err, models.ErrInventoryNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese artículo ya no existe."})
	case errors.Is(err, models.ErrInvTieneExistencia):
		c.JSON(http.StatusConflict, gin.H{"error": "Solo se pueden eliminar artículos con existencia 0. Primero haz una salida con Ajustar."})
	case err != nil:
		invFail(c, "DeleteArticulo", err, "No se pudo eliminar el artículo.")
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

// InvDeleteArticulosVarios — POST /api/inventario/articulos/eliminar {ids}
// Solo admin: borra definitivamente los artículos elegidos aunque tengan
// existencia (los movimientos del kárdex se conservan).
func InvDeleteArticulosVarios(c *gin.Context) {
	if !invCanCost(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Solo el administrador puede eliminar varios artículos."})
		return
	}
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	ids := make([]int64, 0, len(in.IDs))
	seen := map[int64]bool{}
	for _, id := range in.IDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige al menos un artículo."})
		return
	}
	if len(ids) > 5000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Máximo 5,000 artículos a la vez."})
		return
	}
	n, keys, err := models.DeleteInvArticulosAdmin(ids)
	if err != nil {
		invFail(c, "DeleteArticulosVarios", err, "No se pudieron eliminar los artículos.")
		return
	}
	invDeleteFotoFiles(keys)
	c.JSON(http.StatusOK, gin.H{"ok": true, "eliminados": n})
}

// InvAjustarArticulo — POST /api/inventario/articulos/:id/ajustar
// {modo: "entrada"|"salida"|"fijar", cantidad, comentario}
func InvAjustarArticulo(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	var in struct {
		Modo       string `json:"modo"`
		Cantidad   int    `json:"cantidad"`
		Comentario string `json:"comentario"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	in.Comentario = strings.Join(strings.Fields(in.Comentario), " ")
	switch {
	case in.Modo != "entrada" && in.Modo != "salida" && in.Modo != "fijar":
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige si es entrada, salida o fijar existencia."})
		return
	case in.Modo != "fijar" && in.Cantidad <= 0:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe cuántas piezas."})
		return
	case in.Cantidad < 0 || in.Cantidad > 1000000:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Revisa la cantidad."})
		return
	case len([]rune(in.Comentario)) > 250:
		c.JSON(http.StatusBadRequest, gin.H{"error": "El comentario es muy largo."})
		return
	}
	// Límite de piezas: cuántas se AGREGAN (entrada, o fijar por encima de lo que hay).
	if in.Modo != "salida" {
		if cur, err := models.GetInvArticulo(id); err == nil {
			suben := in.Cantidad
			if in.Modo == "fijar" {
				suben = in.Cantidad - cur.Existencia
			}
			if invLimiteExcedido(c, suben, cur.Descripcion, 0) {
				return
			}
		}
	}
	r, err := models.AjustarInvArticulo(id, in.Modo, in.Cantidad, in.Comentario, invUser(c))
	switch {
	case errors.Is(err, models.ErrInventoryNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese artículo ya no existe."})
	case errors.Is(err, models.ErrInvServicio):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Los servicios no llevan existencia."})
	case errors.Is(err, models.ErrDemasiadasPiezas):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Máximo 10,000 piezas por movimiento (cada una lleva su número de rastreo)."})
	case errors.Is(err, models.ErrInvSinExistencia):
		c.JSON(http.StatusConflict, gin.H{"error": "No puedes sacar más piezas de las que hay (" + strings.TrimPrefix(err.Error(), models.ErrInvSinExistencia.Error()+": ") + ")."})
	case err != nil:
		invFail(c, "AjustarArticulo", err, "No se pudo hacer el ajuste.")
	default:
		invHideCost(c, r.Articulo)
		c.JSON(http.StatusOK, gin.H{"ajuste": r})
	}
}

/* ---------------- departamentos y categorías ---------------- */

// InvListDepartamentos — GET /api/inventario/departamentos
func InvListDepartamentos(c *gin.Context) {
	deps, err := models.ListInvDepartamentos()
	if err != nil {
		invFail(c, "ListDepartamentos", err, "No se pudieron cargar los departamentos.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"departamentos": deps})
}

func invNombre(c *gin.Context, what string) (string, bool) {
	var in struct {
		Nombre string `json:"nombre"`
	}
	_ = c.ShouldBindJSON(&in)
	n := models.NormalizeInvNombre(in.Nombre)
	if n == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el nombre del " + what + "."})
		return "", false
	}
	if len([]rune(n)) > 60 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El nombre es muy largo (máximo 60 caracteres)."})
		return "", false
	}
	return n, true
}

// InvCreateDepartamento — POST /api/inventario/departamentos {nombre}
func InvCreateDepartamento(c *gin.Context) {
	n, ok := invNombre(c, "departamento")
	if !ok {
		return
	}
	id, err := models.CreateInvDepartamento(n)
	if errors.Is(err, models.ErrInvDepDuplicado) {
		c.JSON(http.StatusConflict, gin.H{"error": "Ya existe el departamento " + n + "."})
		return
	}
	if err != nil {
		invFail(c, "CreateDepartamento", err, "No se pudo guardar el departamento.")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "nombre": n})
}

// InvRenameDepartamento — PUT /api/inventario/departamentos/:id {nombre}
func InvRenameDepartamento(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	n, ok := invNombre(c, "departamento")
	if !ok {
		return
	}
	err := models.RenameInvDepartamento(id, n)
	switch {
	case errors.Is(err, models.ErrInvDepDuplicado):
		c.JSON(http.StatusConflict, gin.H{"error": "Ya existe el departamento " + n + "."})
	case errors.Is(err, models.ErrInvDepNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese departamento ya no existe."})
	case err != nil:
		invFail(c, "RenameDepartamento", err, "No se pudo guardar el departamento.")
	default:
		c.JSON(http.StatusOK, gin.H{"id": id, "nombre": n})
	}
}

// InvDeleteDepartamento — DELETE /api/inventario/departamentos/:id
func InvDeleteDepartamento(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	err := models.DeleteInvDepartamento(id)
	switch {
	case errors.Is(err, models.ErrInvDepEnUso):
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede borrar: hay artículos en este departamento. Muévelos a otro primero."})
	case errors.Is(err, models.ErrInvDepNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese departamento ya no existe."})
	case err != nil:
		invFail(c, "DeleteDepartamento", err, "No se pudo borrar el departamento.")
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func bindInvCategoria(c *gin.Context) (models.InvCategoria, bool) {
	var in struct {
		DepartamentoID int64   `json:"departamento_id"`
		Nombre         string  `json:"nombre"`
		Comision       float64 `json:"comision"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return models.InvCategoria{}, false
	}
	n := models.NormalizeInvNombre(in.Nombre)
	switch {
	case n == "":
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el nombre de la categoría."})
		return models.InvCategoria{}, false
	case len([]rune(n)) > 60:
		c.JSON(http.StatusBadRequest, gin.H{"error": "El nombre es muy largo (máximo 60 caracteres)."})
		return models.InvCategoria{}, false
	case in.Comision < 0 || in.Comision > 100:
		c.JSON(http.StatusBadRequest, gin.H{"error": "La comisión va de 0 a 100 %."})
		return models.InvCategoria{}, false
	}
	return models.InvCategoria{DepartamentoID: in.DepartamentoID, Nombre: n, Comision: in.Comision}, true
}

func invCategoriaErr(c *gin.Context, where string, err error, nombre string) {
	switch {
	case errors.Is(err, models.ErrInvCatDuplicada):
		c.JSON(http.StatusConflict, gin.H{"error": "Ya existe la categoría " + nombre + "."})
	case errors.Is(err, models.ErrInvDepNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Ese departamento ya no existe."})
	case errors.Is(err, models.ErrInvCatNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Esa categoría ya no existe."})
	default:
		invFail(c, where, err, "No se pudo guardar la categoría.")
	}
}

// InvListCategorias — GET /api/inventario/categorias → { categorias }
// Una sola lista (ya no se usan departamentos).
func InvListCategorias(c *gin.Context) {
	cats, err := models.ListInvCategorias()
	if err != nil {
		invFail(c, "ListCategorias", err, "No se pudieron cargar las categorías.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"categorias": cats})
}

// InvCreateCategoria — POST /api/inventario/categorias {departamento_id, nombre, comision}
func InvCreateCategoria(c *gin.Context) {
	cat, ok := bindInvCategoria(c)
	if !ok {
		return
	}
	id, err := models.CreateInvCategoria(cat)
	if err != nil {
		invCategoriaErr(c, "CreateCategoria", err, cat.Nombre)
		return
	}
	cat.ID = id
	c.JSON(http.StatusCreated, gin.H{"categoria": cat})
}

// InvUpdateCategoria — PUT /api/inventario/categorias/:id
func InvUpdateCategoria(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	cat, ok := bindInvCategoria(c)
	if !ok {
		return
	}
	cat.ID = id
	if err := models.UpdateInvCategoria(cat); err != nil {
		invCategoriaErr(c, "UpdateCategoria", err, cat.Nombre)
		return
	}
	c.JSON(http.StatusOK, gin.H{"categoria": cat})
}

// InvDeleteCategoria — DELETE /api/inventario/categorias/:id
func InvDeleteCategoria(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	err := models.DeleteInvCategoria(id)
	switch {
	case errors.Is(err, models.ErrInvCatEnUso):
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede borrar: hay artículos en esta categoría. Cámbialos de categoría primero."})
	case errors.Is(err, models.ErrInvCatNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Esa categoría ya no existe."})
	case err != nil:
		invFail(c, "DeleteCategoria", err, "No se pudo borrar la categoría.")
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

/* ---------------- ajustes (inventario físico) ---------------- */

func invRango(c *gin.Context) (string, string, bool) {
	desde, hasta := c.Query("desde"), c.Query("hasta")
	if desde == "" {
		desde = models.PosToday()
	}
	if hasta == "" {
		hasta = desde
	}
	if !invFechaRe.MatchString(desde) || !invFechaRe.MatchString(hasta) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Fechas inválidas."})
		return "", "", false
	}
	if desde > hasta {
		desde, hasta = hasta, desde
	}
	return desde, hasta, true
}

// InvListAjustes — GET /api/inventario/ajustes?desde=&hasta=
func InvListAjustes(c *gin.Context) {
	desde, hasta, ok := invRango(c)
	if !ok {
		return
	}
	items, err := models.ListInvAjustes(desde, hasta)
	if err != nil {
		invFail(c, "ListAjustes", err, "No se pudieron cargar los ajustes.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "desde": desde, "hasta": hasta, "hoy": models.PosToday()})
}

// InvGetAjuste — GET /api/inventario/ajustes/:id
func InvGetAjuste(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	d, err := models.GetInvAjuste(id)
	if errors.Is(err, models.ErrInvAjusteNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "No existe el ajuste " + strconv.FormatInt(id, 10) + "."})
		return
	}
	if err != nil {
		invFail(c, "GetAjuste", err, "No se pudo cargar el ajuste.")
		return
	}
	// share: liga del reporte para mandarlo por WhatsApp o correo.
	c.JSON(http.StatusOK, gin.H{"ajuste": d, "share": AjustePublicPath(id)})
}

// InvAplicarAjuste — POST /api/inventario/ajustes
// {comentario, lineas: [{item_id, contado}]}
func InvAplicarAjuste(c *gin.Context) {
	var in struct {
		Comentario string             `json:"comentario"`
		Lineas     []models.InvConteo `json:"lineas"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	in.Comentario = strings.Join(strings.Fields(in.Comentario), " ")
	if len(in.Lineas) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Agrega al menos un artículo al conteo."})
		return
	}
	if len(in.Lineas) > 3000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Son demasiados artículos para un solo ajuste (máximo 3000)."})
		return
	}
	if len([]rune(in.Comentario)) > 250 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El comentario es muy largo."})
		return
	}
	for _, l := range in.Lineas {
		if l.ItemID <= 0 || l.Contado < 0 || l.Contado > 1000000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Revisa las cantidades contadas (no pueden ser negativas)."})
			return
		}
	}
	// Límite de piezas: el artículo que más sube y cuántos más pasan del límite.
	if lim := invLimitePiezas(); lim > 0 && c.GetHeader("X-Confirmar-Limite") != "1" {
		peor, peorDesc, otros := 0, "", 0
		ids := make([]int64, 0, len(in.Lineas))
		for _, l := range in.Lineas {
			ids = append(ids, l.ItemID)
		}
		ex, _ := models.InvExistencias(ids)
		for _, l := range in.Lineas {
			cur, ok := ex[l.ItemID]
			if !ok {
				continue
			}
			if suben := l.Contado - cur.Existencia; suben > lim {
				if suben > peor {
					peor, peorDesc = suben, cur.Descripcion
				}
				otros++
			}
		}
		if peor > 0 && invLimiteExcedido(c, peor, peorDesc, otros-1) {
			return
		}
	}
	r, err := models.AplicarInventarioFisico(in.Lineas, in.Comentario, invUser(c))
	if errors.Is(err, models.ErrDemasiadasPiezas) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Un artículo sube más de 10,000 piezas en este conteo; revisa la cantidad."})
		return
	}
	if err != nil {
		if strings.Contains(err.Error(), "quítalo") {
			c.JSON(http.StatusBadRequest, gin.H{"error": strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."})
			return
		}
		invFail(c, "AplicarAjuste", err, "No se pudo aplicar el ajuste.")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"ajuste": r})
}

/* ---------------- kárdex ---------------- */

// InvListMovimientos — GET /api/inventario/movimientos?item=&desde=&hasta=&tipo=&q=
func InvListMovimientos(c *gin.Context) {
	f := models.InvMovFilter{Tipo: c.Query("tipo"), Q: strings.TrimSpace(c.Query("q"))}
	if s := c.Query("item"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Artículo inválido."})
			return
		}
		f.ItemID = id
	}
	switch f.Tipo {
	case "", models.InvMovInicial, models.InvMovEntrada, models.InvMovSalida, models.InvMovAjuste, models.InvMovVenta:
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Tipo de movimiento inválido."})
		return
	}
	if c.Query("desde") != "" || c.Query("hasta") != "" {
		d, h, ok := invRango(c)
		if !ok {
			return
		}
		f.Desde, f.Hasta = d, h
	}
	// El reporte (PDF / Excel) pide todo el periodo: hasta 10,000 renglones.
	limit := 1000
	if c.Query("reporte") == "1" {
		limit = 10000
	}
	items, tot, err := models.ListInvMovimientos(f, limit)
	if err != nil {
		invFail(c, "ListMovimientos", err, "No se pudieron cargar los movimientos.")
		return
	}
	resp := gin.H{"items": items, "totales": tot, "hoy": models.PosToday()}
	if f.ItemID > 0 {
		if a, err := models.GetInvArticulo(f.ItemID); err == nil {
			invHideCost(c, a)
			resp["articulo"] = a
		}
	}
	c.JSON(http.StatusOK, resp)
}

// InvDeleteMovimientos — POST /api/inventario/movimientos/eliminar
// {"ids":[…], "revertir":true}. Solo admin: borra definitivamente los
// movimientos (pruebas) y, si revertir, deshace su efecto en la existencia.
func InvDeleteMovimientos(c *gin.Context) {
	if !invCanCost(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Solo el administrador puede eliminar movimientos."})
		return
	}
	var in struct {
		IDs      []int64 `json:"ids"`
		Revertir bool    `json:"revertir"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	ids := make([]int64, 0, len(in.IDs))
	seen := map[int64]bool{}
	for _, id := range in.IDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige al menos un movimiento."})
		return
	}
	if len(ids) > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Máximo 1,000 movimientos a la vez."})
		return
	}
	r, err := models.DeleteInvMovimientos(ids, in.Revertir, invUser(c))
	if err != nil {
		if strings.Contains(err.Error(), "quedaría con existencia") {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error() + "."})
			return
		}
		invFail(c, "DeleteMovimientos", err, "No se pudieron eliminar los movimientos.")
		return
	}
	log.Printf("inventario: %v borró %d movimientos y %d tickets (revertir=%v): %v", c.GetString("staff_email"), r.Eliminados, r.Tickets, in.Revertir, ids)
	c.JSON(http.StatusOK, r)
}

/* ---------------- números de rastreo ---------------- */

// InvListRastreo — GET /api/inventario/articulos/:id/rastreo?estado=
func InvListRastreo(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	estado := c.Query("estado")
	switch estado {
	case "", models.PiezaDisponible, models.PiezaVendida, models.PiezaBaja:
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Estado inválido."})
		return
	}
	a, err := models.GetInvArticulo(id)
	if errors.Is(err, models.ErrInventoryNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese artículo ya no existe."})
		return
	}
	if err != nil {
		invFail(c, "ListRastreo", err, "No se pudieron cargar los números de rastreo.")
		return
	}
	items, tot, err := models.ListInvPiezas(id, estado)
	if err != nil {
		invFail(c, "ListRastreo", err, "No se pudieron cargar los números de rastreo.")
		return
	}
	invHideCost(c, a)
	c.JSON(http.StatusOK, gin.H{"items": items, "totales": tot, "articulo": a})
}

// InvGetRastreo — GET /api/inventario/rastreo/:numero
func InvGetRastreo(c *gin.Context) {
	p, err := models.GetInvPieza(c.Param("numero"))
	if errors.Is(err, models.ErrRastreoNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "No existe el número de rastreo " + strings.ToUpper(c.Param("numero")) + "."})
		return
	}
	if err != nil {
		invFail(c, "GetRastreo", err, "No se pudo buscar el número de rastreo.")
		return
	}
	a, err := models.GetInvArticulo(p.ItemID)
	if err != nil && !errors.Is(err, models.ErrInventoryNotFound) {
		invFail(c, "GetRastreo", err, "No se pudo buscar el número de rastreo.")
		return
	}
	invHideCost(c, a)
	c.JSON(http.StatusOK, gin.H{"pieza": p, "articulo": a})
}

/* ---------------- armazones: tipos y colores ---------------- */

// InvTiposArmazon — GET /api/inventario/tipos-armazon: los estilos del
// probador virtual (Elementor → Ecommerce), para el campo "Tipo de armazón".
func InvTiposArmazon(c *gin.Context) {
	items, err := models.ListInvTiposArmazon()
	if err != nil {
		invFail(c, "TiposArmazon", err, "No se pudieron cargar los tipos de armazón.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func invTipoArmNombre(c *gin.Context) (string, bool) {
	var b struct {
		Nombre string `json:"nombre"`
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return "", false
	}
	n := strings.Join(strings.Fields(b.Nombre), " ")
	if n == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el nombre del tipo de armazón."})
		return "", false
	}
	if len([]rune(n)) > 60 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El nombre es muy largo (máximo 60 caracteres)."})
		return "", false
	}
	return n, true
}

func invTipoArmErr(c *gin.Context, where string, err error) {
	switch {
	case errors.Is(err, models.ErrTipoArmDuplicado):
		c.JSON(http.StatusConflict, gin.H{"error": "Ya existe ese tipo de armazón."})
	case errors.Is(err, models.ErrTryonNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese tipo de armazón ya no existe."})
	case errors.Is(err, models.ErrTipoArmEnUso):
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede borrar: hay artículos con ese tipo. Cámbialos primero (en Artículos → Editar)."})
	case errors.Is(err, models.ErrTipoArmConImagen):
		c.JSON(http.StatusConflict, gin.H{"error": "Ese tipo ya sale en el probador virtual; quítalo desde Elementor → Ecommerce."})
	case errors.Is(err, models.ErrTipoArmUltimo):
		c.JSON(http.StatusConflict, gin.H{"error": "Debe quedar al menos un tipo de armazón."})
	default:
		invFail(c, where, err, "No se pudo guardar el tipo de armazón.")
	}
}

// InvCreateTipoArmazon — POST /api/inventario/tipos-armazon {nombre}
func InvCreateTipoArmazon(c *gin.Context) {
	n, ok := invTipoArmNombre(c)
	if !ok {
		return
	}
	e, err := models.CreateInvTipoArmazon(n)
	if err != nil {
		invTipoArmErr(c, "CreateTipoArmazon", err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"item": e})
}

// InvRenameTipoArmazon — PUT /api/inventario/tipos-armazon/:id {nombre}
func InvRenameTipoArmazon(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	n, ok := invTipoArmNombre(c)
	if !ok {
		return
	}
	e, err := models.RenameInvTipoArmazon(id, n)
	if err != nil {
		invTipoArmErr(c, "RenameTipoArmazon", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"item": e})
}

// InvDeleteTipoArmazon — DELETE /api/inventario/tipos-armazon/:id
func InvDeleteTipoArmazon(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	if err := models.DeleteInvTipoArmazon(id); err != nil {
		invTipoArmErr(c, "DeleteTipoArmazon", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// InvListColores — GET /api/inventario/colores (paleta).
func InvListColores(c *gin.Context) {
	items, err := models.ListInvColores()
	if err != nil {
		invFail(c, "ListColores", err, "No se pudieron cargar los colores.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

var invHexRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// InvCreateColor — POST /api/inventario/colores {nombre, hex}
func InvCreateColor(c *gin.Context) {
	var b struct {
		Nombre string `json:"nombre"`
		Hex    string `json:"hex"`
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	nombre := strings.Join(strings.Fields(strings.ReplaceAll(b.Nombre, ",", " ")), " ")
	if nombre == "" || len([]rune(nombre)) > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el nombre del color (máximo 30 letras)."})
		return
	}
	if r := []rune(nombre); len(r) > 0 {
		nombre = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	hex := strings.ToLower(strings.TrimSpace(b.Hex))
	if !invHexRe.MatchString(hex) {
		hex = "#888888"
	}
	col, err := models.CreateInvColor(nombre, hex)
	if errors.Is(err, models.ErrInvColorTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "El color «" + nombre + "» ya está en la lista."})
		return
	}
	if err != nil {
		invFail(c, "CreateColor", err, "No se pudo agregar el color.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "item": col})
}

// InvListMateriales — GET /api/inventario/materiales
func InvListMateriales(c *gin.Context) {
	items, err := models.ListInvMateriales()
	if err != nil {
		invFail(c, "ListMateriales", err, "No se pudieron cargar los materiales.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// InvCreateMaterial — POST /api/inventario/materiales {nombre}
func InvCreateMaterial(c *gin.Context) {
	var b struct {
		Nombre           string `json:"nombre"`
		Identificador    string `json:"identificador"`    // ARMT | ARZL
		Subidentificador string `json:"subidentificador"` // texto libre (ACETATO, TR90…)
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	nombre := strings.Join(strings.Fields(strings.ReplaceAll(b.Nombre, ",", " ")), " ")
	if nombre == "" || len([]rune(nombre)) > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el nombre del material (máximo 30 letras)."})
		return
	}
	ident := strings.ToUpper(strings.TrimSpace(b.Identificador))
	if ident != "ARMT" && ident != "ARZL" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige si el material es metal (ARMT) o pasta (ARZL)."})
		return
	}
	if r := []rune(nombre); len(r) > 0 {
		nombre = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	m, err := models.CreateInvMaterial(nombre, ident, invSubIdent(b.Subidentificador))
	if errors.Is(err, models.ErrInvMaterialTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "El material «" + nombre + "» ya está en la lista."})
		return
	}
	if err != nil {
		invFail(c, "CreateMaterial", err, "No se pudo agregar el material.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "item": m})
}

/* ---------- Precio y promoción por grupo ---------- */

// InvListReglas — GET /api/inventario/reglas
func InvListReglas(c *gin.Context) {
	items, err := models.ListInvReglas()
	if err != nil {
		invFail(c, "ListReglas", err, "No se pudieron cargar las reglas.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// InvApplyGrupo — POST /api/inventario/grupo
// {campo: categoria|material, valor, accion: precio|promo|quitar_promo, monto, recordar}
func InvApplyGrupo(c *gin.Context) {
	var b struct {
		Campo    string  `json:"campo"`
		Valor    string  `json:"valor"`
		Accion   string  `json:"accion"`
		Monto    float64 `json:"monto"`
		Recordar bool    `json:"recordar"`
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	switch {
	case b.Accion == "precio" && (b.Monto <= 0 || !invMoneyOK(b.Monto)):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el precio de venta (mayor a $0)."})
		return
	case b.Accion == "promo" && (b.Monto <= 0 || b.Monto > 100 || math.IsNaN(b.Monto)):
		c.JSON(http.StatusBadRequest, gin.H{"error": "La promoción va de 1 a 100 %."})
		return
	case b.Accion != "precio" && b.Accion != "promo" && b.Accion != "quitar_promo":
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige qué quieres hacer."})
		return
	}
	n, err := models.ApplyInvGrupo(b.Campo, b.Valor, b.Accion, b.Monto, b.Recordar, invUser(c))
	if errors.Is(err, models.ErrInvGrupoInvalido) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige la categoría o el material."})
		return
	}
	if err != nil {
		invFail(c, "ApplyGrupo", err, "No se pudo aplicar el cambio.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "afectados": n})
}

// InvDeleteRegla — DELETE /api/inventario/reglas/:id
func InvDeleteRegla(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	if err := models.DeleteInvRegla(id); err != nil {
		invFail(c, "DeleteRegla", err, "No se pudo quitar la regla.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// InvDeleteMaterial — DELETE /api/inventario/materiales/:id. Solo lo quita
// de la lista; los artículos que ya lo tienen lo conservan.
func InvDeleteMaterial(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	err := models.DeleteInvMaterial(id)
	if errors.Is(err, models.ErrInvMaterialNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese material ya no existe."})
		return
	}
	if err != nil {
		invFail(c, "DeleteMaterial", err, "No se pudo quitar el material.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// InvListMovBorrados — GET /api/inventario/movimientos/borrados?q=
// Solo admin: qué movimientos / tickets se borraron, quién y cuándo.
func InvListMovBorrados(c *gin.Context) {
	if !invCanCost(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Solo el administrador puede ver los movimientos borrados."})
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := models.ListInvMovBorrados(c.Query("q"), limit)
	if err != nil {
		invFail(c, "ListMovBorrados", err, "No se pudieron cargar los movimientos borrados.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// invSubIdent: el subidentificador del material en mayúsculas, sin
// espacios de más (máximo 30 letras).
func invSubIdent(s string) string {
	s = strings.ToUpper(strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " "))
	if r := []rune(s); len(r) > 30 {
		s = string(r[:30])
	}
	return s
}

// InvUpdateMaterial — PUT /api/inventario/materiales/:id
// {identificador, subidentificador}
func InvUpdateMaterial(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	var b struct {
		Identificador    string `json:"identificador"`
		Subidentificador string `json:"subidentificador"`
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	ident := strings.ToUpper(strings.TrimSpace(b.Identificador))
	if ident != "ARMT" && ident != "ARZL" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige si el material es metal (ARMT) o pasta (ARZL)."})
		return
	}
	m, err := models.UpdateInvMaterial(id, ident, invSubIdent(b.Subidentificador))
	if errors.Is(err, models.ErrInvMaterialNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese material ya no existe."})
		return
	}
	if err != nil {
		invFail(c, "UpdateMaterial", err, "No se pudo guardar el material.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "item": m})
}

// InvDeleteColor — DELETE /api/inventario/colores/:id. Solo lo quita de la
// paleta; los artículos que ya lo tienen lo conservan.
func InvDeleteColor(c *gin.Context) {
	id, ok := invID(c)
	if !ok {
		return
	}
	err := models.DeleteInvColor(id)
	if errors.Is(err, models.ErrInvColorNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese color ya no existe."})
		return
	}
	if err != nil {
		invFail(c, "DeleteColor", err, "No se pudo quitar el color.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// InvVersion — GET /api/inventario/version
// Firma del inventario: las pantallas la consultan cada pocos segundos y,
// si cambió, recargan solas (tiempo real sin tener que darle refresh).
func InvVersion(c *gin.Context) {
	v, err := models.InvVersion()
	if err != nil {
		invFail(c, "Version", err, "No se pudo revisar el inventario.")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"v": v})
}
