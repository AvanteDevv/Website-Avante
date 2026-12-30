package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"avante-optics/auth"
	"avante-optics/db"
	"avante-optics/handlers"
	adminHandlers "avante-optics/handlers/admin"
	"avante-optics/mailer"
	"avante-optics/models"
	"avante-optics/reminders"
	"avante-optics/storage"
)

// ⚠️ Adjust "avante-optics" in the imports above to match the module name
// declared in your go.mod (first line: "module xxxxx").

// spanishMonths maps month number (1-12) to its Spanish name, so we don't
// need an external localization package just for this.
var spanishMonths = [...]string{
	"enero", "febrero", "marzo", "abril", "mayo", "junio",
	"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
}

// spanishDate formats a date as "4 de agosto de 2026", used in templates
// via {{fechaEs .CreatedAt}}.
func spanishDate(t time.Time) string {
	return fmt.Sprintf("%d de %s de %d", t.Day(), spanishMonths[t.Month()-1], t.Year())
}

// spanishDateTime formats a date+time as "4 ago 2026, 14:30", used in
// templates via {{fechaHoraEs .StartAt}}.
func spanishDateTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	mesCorto := spanishMonths[t.Month()-1][:3]
	return fmt.Sprintf("%d %s %d, %02d:%02d", t.Day(), mesCorto, t.Year(), t.Hour(), t.Minute())
}

// storeProduct es la forma que espera el JS de la tienda pública
// (index.js / ecommerce.js / detalle-producto.js) para cada tarjeta —
// name/brand/price/icon/desc tal cual ya usaban con los datos de
// ejemplo, más "images" con la imagen real subida en el panel de admin
// (se repite en las 3 posiciones del carrusel si solo hay una).
type storeProduct struct {
	ID       int64    `json:"id,omitempty"` // id del producto (para cobrar con el precio del servidor)
	Name     string   `json:"name"`
	Brand    string   `json:"brand"`
	Price    string   `json:"price"`
	OldPrice string   `json:"oldPrice,omitempty"`
	Expires  string   `json:"expires,omitempty"`
	Icon     string   `json:"icon"`
	Badge    string   `json:"badge,omitempty"`
	Desc     string   `json:"desc,omitempty"`
	Images   []string `json:"images"`
	LogoURL  string   `json:"logoUrl,omitempty"`
	// Probador virtual (del artículo del inventario vinculado).
	TryonEstilo string   `json:"tryonEstilo,omitempty"`
	TryonMica   string   `json:"tryonMica,omitempty"`
	TryonColor  string   `json:"tryonColor,omitempty"` // hex del color principal
	TryonColorN string   `json:"tryonColorNombre,omitempty"`
	Materiales  []string `json:"materiales,omitempty"`
}

// productNewBadgeWindow es cuánto tiempo después de agregado un producto
// sigue mostrándose como "Nuevo" automáticamente (si el admin no le puso
// una etiqueta manual). Ajusta este valor si quieres que dure más o menos.
const productNewBadgeWindow = 30 * 24 * time.Hour

// buildStoreProductsJSON arma window.AVANTE_PRODUCTS para inyectarlo en
// el <script> de index.html/ecommerce.html/detalle-producto.html ANTES
// de que carguen sus respectivos JS — así el render de esos archivos
// (que asume que PRODUCTS ya existe de forma síncrona) no tiene que
// cambiar de estructura, solo leer esta variable si viene con datos.
func buildStoreProductsJSON() template.JS {
	products, err := models.GetAllProducts()
	if err != nil {
		return template.JS("[]")
	}

	tryon := models.GetProductsTryon()
	out := make([]storeProduct, 0, len(products))
	for _, p := range products {
		sp := storeProduct{
			ID:      p.ID,
			Name:    p.Title,
			Brand:   p.Brand,
			Price:   fmt.Sprintf("$%.2f", p.Price),
			Icon:    p.Icon,
			Badge:   p.Badge,
			Desc:    p.Description,
			Images:  p.ShownImages(),
			LogoURL: p.LogoURL,
		}
		sp.TryonEstilo = p.TipoArmazon
		sp.Materiales = p.Materiales
		sp.TryonMica = p.MicaTipo
		if t, ok := tryon[p.ID]; ok {
			// Lo del inventario manda (si el artículo lo tiene capturado).
			if t.Estilo != "" {
				sp.TryonEstilo = t.Estilo
			}
			if t.Mica != "" {
				sp.TryonMica = t.Mica
			}
			sp.TryonColor, sp.TryonColorN = t.ColorHex, t.Color
			if len(t.Materiales) > 0 {
				sp.Materiales = t.Materiales
			}
		}
		if p.OldPrice > 0 {
			sp.OldPrice = fmt.Sprintf("$%.2f", p.OldPrice)
		}
		if !p.PromoEndsAt.IsZero() {
			sp.Expires = p.PromoEndsAt.Format(time.RFC3339)
		}

		// Si el admin no escribió una etiqueta a mano, se autocompleta:
		// primero "Promoción" si tiene precio anterior (ya es la señal de
		// que está en descuento — no hace falta un campo aparte para
		// marcarlo), y si no, "Nuevo" mientras esté dentro de la ventana
		// de días recién agregado.
		if sp.Badge == "" {
			switch {
			case p.OldPrice > 0:
				sp.Badge = "Promoción"
			case time.Since(p.CreatedAt) <= productNewBadgeWindow:
				sp.Badge = "Nuevo"
			}
		}

		out = append(out, sp)
	}

	b, err := json.Marshal(out)
	if err != nil {
		return template.JS("[]")
	}
	return template.JS(b)
}

// bazarPuesto es el estado de un lugar del mapa del Bazar Cultural
// (ver /bazar.html). Por ahora vive solo en memoria del proceso —
// se reinicia si el servidor se reinicia. Si más adelante quieres que
// sobreviva reinicios/despliegues, cambia bazarState por una tabla en
// la BD (models) y estos tres handlers por consultas a ella.
type bazarPuesto struct {
	Ocupado    bool   `json:"ocupado"`
	Nombre     string `json:"nombre,omitempty"`
	Expediente string `json:"expediente,omitempty"`
}

var (
	bazarMu    sync.Mutex
	bazarState = map[string]*bazarPuesto{
		"1": {}, "2": {}, "3": {}, "4": {}, "5": {},
	}
)

// bazarSnapshot copia el estado actual para mandarlo como JSON sin
// exponer los punteros internos (y sin tener el mutex tomado mientras
// gin serializa la respuesta).
func bazarSnapshot() map[string]bazarPuesto {
	out := make(map[string]bazarPuesto, len(bazarState))
	for k, v := range bazarState {
		out[k] = *v
	}
	return out
}

func loadTemplates() *template.Template {
	funcs := template.FuncMap{
		"fechaEs":     spanishDate,
		"fechaHoraEs": spanishDateTime,
		"safeHTML": func(s string) template.HTML {
			return template.HTML(s)
		},
	}
	tmpl := template.Must(template.New("base").Funcs(funcs).ParseGlob("templates/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/partials/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/auth/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/client/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/admin/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/auth-admin/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/receptionist/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/optometrist/*.html"))
	// Panel de Inventario (artículos, departamentos, ajustes, movimientos).
	tmpl = template.Must(tmpl.ParseGlob("templates/inventario/*.html"))
	// Panel de Laboratorio (trabajos por estado + inventario).
	tmpl = template.Must(tmpl.ParseGlob("templates/laboratorio/*.html"))
	// Panel del empleado (Comunicación: avisos + chats + grupos).
	tmpl = template.Must(tmpl.ParseGlob("templates/employee/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/ecommerce/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/pages/*.html"))
	tmpl = template.Must(tmpl.ParseGlob("templates/legal/*.html"))
	return tmpl
}

func main() {
	// Guarda los logs en memoria para verlos en /admin/logs (sin Railway).
	handlers.CaptureLogs()

	// .env is optional: locally you use it for your Railway credentials;
	// in production (Railway/another host) the variables are already injected
	// directly into the environment, so if there is no .env, nothing happens.
	if err := godotenv.Load(); err != nil {
		log.Println("No se encontró .env — usando variables de entorno del sistema.")
	}

	db.Connect()
	defer db.DB.Close()

	// Crea la tabla de la bitácora si todavía no existe (no toca datos).
	db.EnsureActivityTable()
	// Crea la tabla de la plantilla del ticket si todavía no existe.
	db.EnsureTicketTemplateTable()
	// Crea la tabla del inventario si todavía no existe.
	db.EnsureInventoryTable()
	// Probador virtual: estilos de armazón con su imagen (Elementor → Ecommerce).
	db.EnsureProbadorTables()
	// Paleta de colores de armazones (Inventario → Artículo).
	db.EnsureInvColoresTable()
	// Productos de la tienda vinculados con su artículo del inventario.
	db.EnsureProductInvLink()
	// Pagos de la tienda en línea con Clip.
	db.EnsurePagosClipTable()
	// Formas de entrega de la tienda (sucursal / domicilio).
	db.EnsureEntregaTables()
	// Panel de Inventario: columnas nuevas de artículos, departamentos,
	// categorías, ajustes y kárdex (movimientos).
	db.EnsureInventarioProTables()
	models.EnsureLentesContactoCategoria()
	// Números de rastreo (AVT…) para la existencia que ya había.
	go models.BackfillInvPiezas()
	// Cuenta del panel de Inventario (inventario@avanteoptics.mx).
	db.EnsureInventoryUsersTable()
	// Cuenta del Blog (blogger@avanteoptics.mx): solo administra el Blog.
	db.EnsureBlogUsersTable()
	// Laboratorio: cuenta eleazar@avanteoptics.mx, artículo de inventario
	// y notas en cada pedido, e historial de cambios de estado.
	db.EnsureLaboratorioTables()
	// Etiquetas de cita (cómo llegó: sin cita, chequeo, teléfono, WhatsApp).
	db.EnsureAppointmentTagsTable()
	// Quién hizo la cita (el cliente desde la página o recepción).
	db.EnsureCitaOrigen()
	// Cita ↔ cliente del Punto de venta (la primera vez liga las anteriores).
	if db.EnsureCitaCliente() {
		models.BackfillCitaClientes()
	}
	// Las citas hechas en la página llevan la etiqueta "Sitio web" sola.
	db.EnsureSitioWebTags()
	// Seguimiento al asistir: si compró y cada cuánto le toca su revisión.
	db.EnsureAppointmentFollowupTable()
	// Días cerrados: fechas sueltas en que la óptica no abre.
	db.EnsureAgendaClosedDaysTable()
	// Punto de venta: clientes, ventas, créditos (lo que quedan a deber) y abonos.
	db.EnsurePosTables()
	// Clarito: registro de formatos guardados y su configuración
	// (los PDF viven en el bucket de Railway).
	db.EnsureClaritoTables()
	// Administración → Documentación: requisitos (UNISON, empresas…) que se
	// comparten con link o QR (los archivos viven en el bucket de Railway).
	db.EnsureDocumentacionTable()
	// Optometría: cita de la que salió cada examen (eye_exams.appointment_id)
	// y antecedentes del paciente (Historial clínico).
	db.EnsureOptometristTables()
	// Orden de laboratorio (hoja que se llena después de la historia clínica)
	db.EnsureOrdenLabTables()
	// Editar historia clínica / orden de laboratorio / garantía (quién editó)
	db.EnsureDocEditColumns()
	// Configuración de cada quien (avisos de cita: sonido, minutos antes)
	db.EnsureStaffPreferencesTable()
	db.EnsureInvFotosTable()
	db.EnsurePosPedidoColumn()
	// Corte de caja (cortes, movimientos de caja, propinas, cancelación de ventas)
	db.EnsureCajaTables()
	// Clarito+ (registros del programa de clientes preferentes)
	db.EnsureClaritoPlusTables()
	// Laboratorio: orden de laboratorio ligada a cada trabajo
	db.EnsureLabHojaColumn()
	// Entrega estimada y «lente express» por trabajo; «Recibido» → «A autorizar», sin «Aprobado».
	db.EnsureLabEntregaExpress()
	db.EnsureMicaExpress()
	db.EnsureLabStock()
	// Inventario: código de cada color (catálogo de la tienda) para la clave
	// automática de armazones, promoción por artículo y reglas de precio/promo.
	db.EnsureInvClavesPromo()
	db.EnsurePosClientePerfil()
	db.EnsureInvMovBorrados()
	// Historia clínica: campo de OBSERVACIONES (3 renglones), una sola vez.
	db.EnsureHistoriaObservaciones()
	// App "Avante Offline" (sin conexión): tablets vinculadas y columnas
	// client_uuid / offline_folio para sincronizar sin duplicar.
	db.EnsureOfflineTables()
	// Sucursal de cada cuenta del equipo (Hermosillo / Nogales / Empalme).
	// Al final: las tablas del staff ya existen para entonces.
	db.EnsureStaffSucursal()
	// Bolsa de trabajo: vacantes (/admin/vacantes y /bolsa-de-trabajo).
	db.EnsureVacantesTable()
	db.EnsureAvisosHTMLColumn()
	// Logo del panel (Configuración) y solicitudes de factura (/facturacion).
	db.EnsureMarcaTable()
	// Cuentas de "Auxiliar administrativo" (solo ven Facturación).
	db.EnsureAuxAdminsTable()
	db.EnsureNominaTables()
	db.EnsureSettingsTable()
	db.EnsureFacturacionTable()

	storage.Connect()
	// Clarito: sube una sola vez los 3 formatos de static/pdf/clarito al
	// bucket como plantillas (si todavía no hay ninguna).
	go handlers.SeedClaritoTemplates()

	// Recordatorios de citas por WhatsApp (24h y 1h antes) — corre en
	// segundo plano cada 15 min. Si faltan las variables de entorno de
	// WHATSAPP_*, cada envío individual falla y queda logueado, pero no
	// tumba el servidor.
	reminders.Start()

	auth.InitStore()

	// Login/registro con Google — lee GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET
	// y GOOGLE_REDIRECT_URL (por eso va después de godotenv.Load). Si falta
	// alguna, el botón de Google regresa a /iniciar-sesion?error=google_config
	// en vez de tumbar el servidor.
	auth.InitGoogleOAuth()
	if auth.GoogleOAuthConfig == nil {
		log.Println("[google_oauth] faltan GOOGLE_CLIENT_ID/GOOGLE_CLIENT_SECRET/GOOGLE_REDIRECT_URL — login con Google deshabilitado")
	}

	// Correo (códigos de verificación por email) — lee SMTP_USER/SMTP_PASS.
	// Si faltan, el botón "mándamelo por correo" responde con error pero
	// el resto del sitio sigue funcionando.
	if !mailer.Enabled() {
		log.Println("[mailer] sin RESEND_API_KEY / BREVO_API_KEY / SMTP_USER+SMTP_PASS — envío de correos deshabilitado")
	} else {
		log.Printf("[mailer] correos por %s, desde %s", mailer.Provider(), mailer.From())
		if mailer.Provider() == "smtp" {
			log.Println("[mailer] OJO: Railway bloquea el SMTP en Free/Trial/Hobby; si los correos no llegan, usa ZEPTOMAIL_TOKEN, RESEND_API_KEY o BREVO_API_KEY")
		}
	}

	// Cache de reseñas reales de Google (Places API New). Si faltan las
	// env vars, seguimos sin truenar: el sitio cae en las reseñas de
	// ejemplo (ver ToTemplateJS) y solo se loguea el aviso.
	reviewsCache, err := handlers.NewReviewsCacheFromEnv(24 * time.Hour)
	if err != nil {
		log.Println("[google_reviews]", err, "— se usarán reseñas de ejemplo")
	} else {
		reviewsCache.StartBackgroundRefresh(24 * time.Hour)
	}

	// gin.New() + Logger + ErrorRecovery en vez de gin.Default(): si una
	// página truena, muestra el error en pantalla (con sesión de admin)
	// en lugar de una página en blanco.
	router := gin.New()
	router.Use(gin.Logger(), handlers.ErrorRecovery())

	// Bitácora del staff: guarda lo que crean / cambian / eliminan los
	// roles vigilados (ver handlers/activity_log.go). Va antes de las
	// rutas para que aplique a todas.
	router.Use(handlers.ActivityTracker())
	// Dashboard del admin en tiempo real: caja, abonos y ventas avisan al guardarse.
	router.Use(handlers.NotifyDashboardChanged())
	handlers.StartActivityJanitor()

	router.SetHTMLTemplate(loadTemplates())
	router.Static("/static", "./static")
	router.Static("/css", "./static/css")
	router.Static("/js", "./static/js")

	router.GET("/", func(c *gin.Context) {
		var reviewsData *handlers.GoogleReviewsData
		if reviewsCache != nil {
			reviewsData = reviewsCache.Get(c.Request.Context())
		}

		carruselMarcas, err := models.GetCarouselLogos()
		if err != nil {
			log.Println("[carrusel_marcas]", err, "— se usará el carrusel de ejemplo")
		}

		elementorSettings, err := models.GetElementorSettings()
		if err != nil {
			log.Println("[elementor]", err, "— no se pudieron cargar los toggles de visibilidad")
		}

		c.HTML(http.StatusOK, "index.html", handlers.WithUser(c, gin.H{
			"ActivePage":             "inicio",
			"AdMainURL":              handlers.ActiveAdImage("main"),
			"AdSide1URL":             handlers.ActiveAdImage("side1"),
			"AdSide2URL":             handlers.ActiveAdImage("side2"),
			"ProductsJSON":           buildStoreProductsJSON(),
			"RecentPosts":            handlers.RecentBlogPosts(3),
			"GoogleReviewsJSON":      handlers.ToTemplateJS(reviewsData),
			"CarruselMarcas":         carruselMarcas,
			"OcultarSeccionPromos":   elementorSettings.OcultarSeccionPromos,
			"OcultarSeccionAnuncios": elementorSettings.OcultarSeccionAnuncios,
			"OcultarSeccionTienda":   elementorSettings.OcultarSeccionTienda,
		}))
	})

	// Mapa del Bazar Cultural — plantilla suelta en templates/ (junto a
	// index.html), sin layout ni datos del sitio: es una vista aparte.
	router.GET("/bazar.html", func(c *gin.Context) {
		c.HTML(http.StatusOK, "bazar.html", gin.H{})
	})

	// API del mapa del Bazar Cultural — sin auth (no hay login todavía,
	// ver aviso en bazar.html). Estado compartido en memoria (bazarState).
	bazarAPI := router.Group("/api/bazar")
	{
		bazarAPI.GET("/puestos", func(c *gin.Context) {
			bazarMu.Lock()
			defer bazarMu.Unlock()
			c.JSON(http.StatusOK, bazarSnapshot())
		})

		bazarAPI.POST("/reservar", func(c *gin.Context) {
			var body struct {
				ID         string  `json:"id"`
				Nombre     string  `json:"nombre"`
				Expediente string  `json:"expediente"`
				PreviousID *string `json:"previousId"`
			}
			if err := c.ShouldBindJSON(&body); err != nil || body.ID == "" || body.Nombre == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Faltan datos para reservar."})
				return
			}

			bazarMu.Lock()
			defer bazarMu.Unlock()

			target, ok := bazarState[body.ID]
			if !ok {
				c.JSON(http.StatusNotFound, gin.H{"error": "Ese puesto no existe."})
				return
			}
			if target.Ocupado {
				c.JSON(http.StatusConflict, gin.H{
					"error":   "Ese puesto ya está ocupado.",
					"puestos": bazarSnapshot(),
				})
				return
			}
			if body.PreviousID != nil {
				if prev, ok := bazarState[*body.PreviousID]; ok {
					*prev = bazarPuesto{}
				}
			}
			*target = bazarPuesto{Ocupado: true, Nombre: body.Nombre, Expediente: body.Expediente}
			c.JSON(http.StatusOK, gin.H{"puestos": bazarSnapshot()})
		})

		bazarAPI.POST("/liberar", func(c *gin.Context) {
			var body struct {
				ID string `json:"id"`
			}
			if err := c.ShouldBindJSON(&body); err != nil || body.ID == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Falta el id del puesto."})
				return
			}

			bazarMu.Lock()
			defer bazarMu.Unlock()

			target, ok := bazarState[body.ID]
			if !ok {
				c.JSON(http.StatusNotFound, gin.H{"error": "Ese puesto no existe."})
				return
			}
			*target = bazarPuesto{}
			c.JSON(http.StatusOK, gin.H{"puestos": bazarSnapshot()})
		})
	}

	router.GET("/iniciar-sesion", func(c *gin.Context) {
		c.HTML(http.StatusOK, "iniciar-sesion.html", gin.H{
			"ActivePage": "iniciar-sesion",
		})
	})

	router.GET("/registro", func(c *gin.Context) {
		c.HTML(http.StatusOK, "registro.html", gin.H{
			"ActivePage": "registro",
		})
	})

	// Login/registro con Google (handlers/auth_google.go) — públicas, sin
	// RequireAuth: el usuario todavía no tiene sesión cuando llega aquí.
	// La URL del callback debe coincidir EXACTO con GOOGLE_REDIRECT_URL y
	// con la "URI de redireccionamiento autorizada" en Google Cloud Console.
	router.GET("/auth/google", handlers.GoogleLogin)
	router.GET("/auth/google/callback", handlers.GoogleCallback)

	// Client panel views (templates/client/*.html) — protegidas: sin
	// sesión de cliente, RequireAuth() manda a /iniciar-sesion.
	clientGroup := router.Group("/", handlers.RequireAuth())
	{
		clientGroup.GET("/dashboard", func(c *gin.Context) {
			c.HTML(http.StatusOK, "dashboard.html", handlers.WithUser(c, gin.H{
				"ActivePage": "dashboard",
			}))
		})
		clientGroup.GET("/mis-favoritos", func(c *gin.Context) {
			c.HTML(http.StatusOK, "mis-favoritos.html", handlers.WithUser(c, gin.H{
				"ActivePage": "mis-favoritos",
			}))
		})
		clientGroup.GET("/mis-pedidos", func(c *gin.Context) {
			c.HTML(http.StatusOK, "mis-pedidos.html", handlers.WithUser(c, gin.H{
				"ActivePage": "mis-pedidos",
			}))
		})
		clientGroup.GET("/mi-perfil", handlers.MiPerfil)
		clientGroup.GET("/mis-citas", handlers.MisCitas)
		clientGroup.GET("/configuracion", func(c *gin.Context) {
			c.HTML(http.StatusOK, "ajustes.html", handlers.WithUser(c, gin.H{
				"ActivePage": "configuracion",
			}))
		})
	}

	// Admin panel views (templates/admin/*.html) — all of them
	// protected by RequireAdminAuth, except the login itself.
	router.GET("/admin/iniciar-sesion", func(c *gin.Context) {
		c.HTML(http.StatusOK, "admin-login.html", gin.H{
			"ActivePage": "admin-iniciar-sesion",
		})
	})

	// Cada ruta trae su propio RequireRole(...) después de
	// RequireAdminAuth() — así, aunque alguien con rol recepcionista o
	// optometrista intente entrar directo por URL a algo que el
	// sidebar no le muestra (p. ej. /admin/productos), el backend lo
	// bloquea con 403 igual. Ajusta las listas de roles aquí si
	// cambias qué puede ver cada quien.
	onlyAdmin := handlers.RequireRole(handlers.RoleAdmin)
	pedidosStaff := handlers.RequireRole(handlers.RoleAdmin, handlers.RoleReceptionist)
	citasStaff := handlers.RequireRole(handlers.RoleAdmin, handlers.RoleOptometrist, handlers.RoleReceptionist)
	// Blog: el admin y la cuenta del Blog (blogger@avanteoptics.mx).
	blogStaff := handlers.RequireRole(handlers.RoleAdmin, handlers.RoleBlogger)
	// Facturación: el admin y el auxiliar administrativo.
	facStaff := handlers.RequireRole(handlers.RoleAdmin, handlers.RoleAuxAdmin)

	adminGroup := router.Group("/admin", handlers.RequireAdminAuth())
	{
		adminGroup.GET("/base-de-datos", onlyAdmin, adminHandlers.Database)
		// Trabajadores: también el auxiliar administrativo (sin tocar cuentas de admin).
		adminGroup.GET("/trabajadores", facStaff, adminHandlers.Trabajadores)
		adminGroup.GET("/productos", onlyAdmin, adminHandlers.Products)
		adminGroup.GET("/anuncios", onlyAdmin, adminHandlers.Ads)
		adminGroup.GET("/elementor", onlyAdmin, func(c *gin.Context) {
			c.HTML(http.StatusOK, "elementor.html", gin.H{
				"ActivePage": "admin-elementor",
			})
		})
		adminGroup.GET("/automatizaciones", onlyAdmin, func(c *gin.Context) {
			c.HTML(http.StatusOK, "automatizaciones.html", gin.H{
				"ActivePage": "admin-automatizaciones",
			})
		})
		adminGroup.GET("/blogs", blogStaff, adminHandlers.Blogs)
		adminGroup.GET("/blogs/nuevo", blogStaff, adminHandlers.NewBlogForm)
		adminGroup.GET("/blogs/:id/editar", blogStaff, adminHandlers.EditBlogForm)
		adminGroup.GET("/vacantes", onlyAdmin, handlers.AdminVacantesPage)
		adminGroup.GET("/postulaciones/:id/cv", onlyAdmin, handlers.AdminPostulacionCV)
		// El admin usa la misma página de citas que Recepción (mismo modal:
		// asistió, ¿compró?, etiqueta, editar, reagendar…) con su sidebar y
		// el horario de citas. Los demás roles siguen con la vista anterior.
		adminGroup.GET("/citas", citasStaff, func(c *gin.Context) {
			if r, _ := c.Get("staff_role"); r == handlers.RoleAdmin {
				citasRecepcionPage(c, "admin-citas")
				return
			}
			adminHandlers.Appointments(c)
		})
		adminGroup.POST("/citas", citasStaff, handlers.NotifyCitasChanged(), adminHandlers.CreateAppointmentByStaff)
		adminGroup.PATCH("/citas/:id/estado", citasStaff, handlers.NotifyCitasChanged(), adminHandlers.UpdateAppointmentStatus)
		// Cita ↔ cliente del Punto de venta
		adminGroup.GET("/citas/clientes", citasStaff, handlers.CitasClientes)
		adminGroup.GET("/citas/:id/cliente/sugerido", citasStaff, handlers.CitaClienteSugerido)
		adminGroup.PUT("/citas/:id/cliente", citasStaff, handlers.NotifyCitasChanged(), handlers.CitaClienteLigar)
		// Editar datos de la cita y/o reagendarla (recepción → Citas).
		adminGroup.PUT("/citas/:id", citasStaff, handlers.NotifyCitasChanged(), adminHandlers.UpdateAppointmentByStaff)
		adminGroup.DELETE("/citas/:id", citasStaff, handlers.NotifyCitasChanged(), adminHandlers.DeleteAppointment)
		adminGroup.GET("/configuracion", onlyAdmin, adminHandlers.Settings)
		adminGroup.GET("/facturacion", facStaff, handlers.AdminFacturacionPage)
		adminGroup.GET("/facturacion/:id/ticket", facStaff, handlers.AdminFacturaTicket)
		// Nómina (admin y auxiliar administrativo)
		adminGroup.GET("/nomina", facStaff, handlers.AdminNominaPage)
		adminGroup.GET("/nomina/docs/:id", facStaff, handlers.AdminNominaDocFile)
		adminGroup.POST("/configuracion/horarios", onlyAdmin, adminHandlers.UpdateAgendaHours)
		// Días cerrados (día inhábil, inventario…): no se agendan y en los
		// calendarios de los clientes salen como «Cerrado».
		adminGroup.GET("/configuracion/dias-cerrados", onlyAdmin, adminHandlers.ListClosedDays)
		adminGroup.POST("/configuracion/dias-cerrados", onlyAdmin, handlers.NotifyCitasChanged(), adminHandlers.AddClosedDay)
		adminGroup.DELETE("/configuracion/dias-cerrados/:fecha", onlyAdmin, handlers.NotifyCitasChanged(), adminHandlers.DeleteClosedDay)
		// Código por SMS al agendar / crear cuenta: prender o apagar.
		adminGroup.GET("/configuracion/sms", onlyAdmin, adminHandlers.GetSMSVerification)
		adminGroup.POST("/configuracion/sms", onlyAdmin, adminHandlers.UpdateSMSVerification)
		adminGroup.GET("/ventas", onlyAdmin, handlers.AdminVentasPage)
		adminGroup.GET("/clientes", onlyAdmin, handlers.AdminClientesPage)
		adminGroup.GET("/punto-de-venta", onlyAdmin, handlers.AdminPuntoDeVentaPage)
		// Contabilidad (todavía vacía) y Guías (los PDF de cada rol).
		adminGroup.GET("/contabilidad", onlyAdmin, handlers.AdminContabilidadPage)
		adminGroup.GET("/guias", onlyAdmin, handlers.AdminGuiasPage)
		adminGroup.GET("/pedidos", pedidosStaff, func(c *gin.Context) {
			c.HTML(http.StatusOK, "pedidos.html", gin.H{
				"ActivePage": "admin-pedidos",
			})
		})
		// Avisos al staff + grupos de chat (solo admin).
		adminGroup.GET("/comunicacion", onlyAdmin, adminHandlers.Communication)
		// Bitácora: qué hace cada persona del staff (solo admin).
		// Dashboard: el auxiliar administrativo solo ve la pestaña Administración.
		adminGroup.GET("/dashboard", facStaff, adminHandlers.Dashboard)
		adminGroup.GET("/bitacora", onlyAdmin, adminHandlers.Bitacora)
		// Admin → Inventario: las mismas 4 secciones que la cuenta de
		// Inventario (artículos, departamentos, ajustes, movimientos), con
		// el sidebar del admin. Solo el admin pone el precio de compra.
		// Admin → Laboratorio: el tablero de trabajos del laboratorio.
		adminGroup.GET("/laboratorio", onlyAdmin, handlers.AdminLaboratorioPage)
		adminGroup.GET("/laboratorio/inventario", onlyAdmin, handlers.AdminLabInventarioPage)
		adminGroup.GET("/inventario", onlyAdmin, handlers.AdminInventarioArticulosPage)
		adminGroup.GET("/inventario/articulos", onlyAdmin, handlers.AdminInventarioArticulosPage)
		adminGroup.GET("/inventario/categorias", onlyAdmin, handlers.AdminInventarioCategoriasPage)
		// Ya no hay departamentos: el link viejo lleva a Categorías.
		adminGroup.GET("/inventario/departamentos", onlyAdmin, func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/admin/inventario/categorias") })
		adminGroup.GET("/inventario/ajustes", onlyAdmin, handlers.AdminInventarioAjustesPage)
		adminGroup.GET("/inventario/movimientos", onlyAdmin, handlers.AdminInventarioMovimientosPage)
		// Logs del servidor (errores incluidos) sin entrar a Railway.
		adminGroup.GET("/logs", onlyAdmin, handlers.ViewLogs)
	}

	// Chat interno + avisos — recepción, optometría y empleados. El admin
	// NO entra aquí (él manda avisos y arma grupos desde /admin/comunicacion).
	// Mismo login y misma cookie que /admin.
	commsStaff := handlers.RequireRole(handlers.CommsRoles...)

	// Página de Comunicación de cada rol (Avisos · Chats · Grupos de chat).
	employeeGroup := router.Group("/employee", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleEmployee))
	{
		employeeGroup.GET("/comunicacion", handlers.EmployeeCommunicationPage)
	}

	// Link genérico de la campanita/toasts: redirige a /<rol>/comunicacion.
	router.GET("/staff/comunicacion", handlers.RequireAdminAuth(), commsStaff, handlers.StaffCommunicationRedirect)

	apiStaff := router.Group("/api/staff", handlers.RequireAdminAuth(), commsStaff)
	{
		apiStaff.GET("/avisos", handlers.ListMyAnnouncements)
		apiStaff.GET("/preferencias", handlers.GetMyPreferences)
		apiStaff.PUT("/preferencias", handlers.SaveMyPreferences)
		apiStaff.GET("/preferencias/sonido", handlers.GetMySound)
		apiStaff.POST("/preferencias/sonido", handlers.UploadMySound)
		apiStaff.DELETE("/preferencias/sonido", handlers.DeleteMySound)
		apiStaff.POST("/avisos/leer-todos", handlers.MarkAllMyAnnouncementsRead)
		apiStaff.POST("/avisos/:id/leido", handlers.MarkMyAnnouncementRead)

		apiStaff.GET("/chat", handlers.ChatBootstrap)
		apiStaff.GET("/chat/no-leidos", handlers.ChatUnreadCount)
		apiStaff.POST("/chat/directo", handlers.OpenDirectChat)
		apiStaff.GET("/chat/conversaciones/:id/mensajes", handlers.ListChatMessages)
		apiStaff.POST("/chat/conversaciones/:id/mensajes", handlers.SendChatMessage)
		apiStaff.POST("/chat/conversaciones/:id/leido", handlers.MarkChatRead)
	}

	// Bitácora: el navegador de cada rol vigilado manda aquí (en lotes)
	// las páginas que abre, sus clics y búsquedas. El handler ignora a
	// los roles que no se vigilan.
	router.POST("/api/bitacora", handlers.RequireAdminAuth(), handlers.PostClientActivity)

	// WebSocket: mensajes, avisos y "en línea" en tiempo real.
	router.GET("/ws/staff", handlers.RequireAdminAuth(), commsStaff, handlers.StaffWebSocket)

	// Receptionist panel (templates/receptionist/*.html) — mismo login
	// y misma cookie que /admin (RequireAdminAuth), pero solo entra
	// quien tenga sesión con role "admin" o "receptionist".
	receptionistGroup := router.Group("/receptionist", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleAdmin, handlers.RoleReceptionist))
	{
		// Comunicación: solo recepción (el admin no chatea ni recibe avisos).
		receptionistGroup.GET("/comunicacion", handlers.RequireRole(handlers.RoleReceptionist), handlers.ReceptionistCommunicationPage)
		receptionistGroup.GET("/consultas", handlers.ReceptionistConsultasPage)
		receptionistGroup.GET("/configuracion", handlers.RequireRole(handlers.RoleReceptionist), handlers.ConfigPage("configuracion-recepcion.html", "receptionist-configuracion"))
		receptionistGroup.GET("/punto-de-venta", handlers.ReceptionistPuntoDeVentaPage)
		receptionistGroup.GET("/ventas", handlers.ReceptionistVentasPage)
		receptionistGroup.GET("/clientes", handlers.ReceptionistClientesPage)
		receptionistGroup.GET("/corte-de-caja", handlers.CorteCajaPage)
		receptionistGroup.GET("/clarito-plus", handlers.ClaritoPlusPage)
		receptionistGroup.GET("/plantillas", handlers.ReceptionistPlantillasPage)
		receptionistGroup.GET("/administracion", handlers.ReceptionistAdministracionPage)
		// Historial clínico (el mismo de optometría, solo consulta: sin
		// hacer exámenes). Usa la API de /api/optometrist/pacientes.
		receptionistGroup.GET("/historial-clinico", func(c *gin.Context) {
			c.HTML(http.StatusOK, "historial-clinico-recepcion.html", handlers.WithStaff(c, gin.H{
				"ActivePage": "receptionist-historial",
			}))
		})
		receptionistGroup.GET("/citas", func(c *gin.Context) { citasRecepcionPage(c, "receptionist-citas") })
	}

	// API de recepción: plantilla del ticket (Plantillas → Ticket de venta).
	// Panel de Inventario (como el inventario de SICAR): el usuario de
	// inventario (inventario@avanteoptics.mx) y el admin.
	inventarioStaff := handlers.RequireRole(handlers.RoleAdmin, handlers.RoleInventario)
	inventarioGroup := router.Group("/inventario", handlers.RequireAdminAuth(), inventarioStaff)
	{
		inventarioGroup.GET("", func(c *gin.Context) { c.Redirect(http.StatusFound, "/inventario/articulos") })
		inventarioGroup.GET("/articulos", handlers.InventarioArticulosPage)
		inventarioGroup.GET("/categorias", handlers.InventarioCategoriasPage)
		inventarioGroup.GET("/departamentos", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/inventario/categorias") })
		inventarioGroup.GET("/ajustes", handlers.InventarioAjustesPage)
		inventarioGroup.GET("/movimientos", handlers.InventarioMovimientosPage)
	}
	// Panel de Laboratorio: trabajos (los mismos pedidos de Admin →
	// Pedidos y de Rastreo) e inventario sin costos. Laboratorio y admin.
	laboratorioStaff := handlers.RequireRole(handlers.RoleAdmin, handlers.RoleLaboratorio)
	laboratorioGroup := router.Group("/laboratorio", handlers.RequireAdminAuth(), laboratorioStaff)
	{
		laboratorioGroup.GET("", func(c *gin.Context) { c.Redirect(http.StatusFound, "/laboratorio/trabajos") })
		laboratorioGroup.GET("/trabajos", handlers.LaboratorioPage("trabajos"))
		// Inventario propio del laboratorio (micas terminadas, bases y catálogo).
		laboratorioGroup.GET("/inventario", handlers.LabInventarioPage)
		// Historial clínico (el mismo de optometría y recepción, solo consulta).
		laboratorioGroup.GET("/historial-clinico", handlers.LabHistorialClinicoPage)
	}
	apiLaboratorio := router.Group("/api/laboratorio", handlers.RequireAdminAuth(), laboratorioStaff)
	{
		// Tablero en tiempo real (handlers/dashboard_realtime.go → Laboratorio)
		apiLaboratorio.GET("/eventos", handlers.LabEventos)
		apiLaboratorio.GET("/pedidos", handlers.LabListOrders)
		apiLaboratorio.POST("/pedidos", handlers.LabCreateOrder)
		apiLaboratorio.PATCH("/pedidos/:id/estado", handlers.LabSetStatus)
		apiLaboratorio.PUT("/pedidos/:id/notas", handlers.LabSetNotes)
		apiLaboratorio.GET("/pedidos/:id/historial", handlers.LabOrderHistory)
		apiLaboratorio.GET("/pedidos/:id/historia-clinica", handlers.LabPatientFile)
		apiLaboratorio.GET("/inventario", handlers.LabInventario)
		// Inventario propio del laboratorio
		apiLaboratorio.GET("/stock", handlers.LabListStock)
		apiLaboratorio.POST("/stock", handlers.LabCreateStock)
		apiLaboratorio.PUT("/stock/:id", handlers.LabUpdateStock)
		apiLaboratorio.PATCH("/stock/:id/cantidad", handlers.LabStockCantidad)
		apiLaboratorio.DELETE("/stock/:id", handlers.LabDeleteStock)
		apiLaboratorio.POST("/opciones", handlers.LabAddOpcion)
		apiLaboratorio.DELETE("/opciones/:id", handlers.LabDeleteOpcion)
		apiLaboratorio.GET("/hojas", handlers.LabSearchHojas)
		apiLaboratorio.GET("/hojas/:id", handlers.LabGetHoja)
		apiLaboratorio.PUT("/pedidos/:id/hoja", handlers.LabLinkHoja)
		apiLaboratorio.PUT("/pedidos/:id/externo", handlers.LabSetExterno)
		apiLaboratorio.PUT("/pedidos/:id/entrega", handlers.LabSetEntrega)
		apiLaboratorio.PUT("/pedidos/:id/express", handlers.LabSetExpress)
		apiLaboratorio.PUT("/pedidos/:id/convenio", handlers.LabSetConvenio)
		apiLaboratorio.POST("/limpiar", handlers.LabClearColumn)
		// Escáner: el código de barras del ticket pasa el trabajo al siguiente paso.
		apiLaboratorio.POST("/escanear", handlers.LabScan)
		// Eliminar definitivamente (pruebas): solo el admin.
		apiLaboratorio.DELETE("/pedidos/:id", handlers.RequireRole(handlers.RoleAdmin), handlers.LabDeleteOrder)
	}

	// NotifyInventarioChanged: todo lo que se guarde aquí avisa en vivo a
	// las pantallas de Inventario abiertas (ver handlers/inv_realtime.go).
	apiInventario := router.Group("/api/inventario", handlers.RequireAdminAuth(), inventarioStaff, handlers.NotifyInventarioChanged())
	{
		apiInventario.GET("/articulos", handlers.InvListArticulos)
		apiInventario.POST("/articulos", handlers.InvCreateArticulo)
		apiInventario.PUT("/articulos/:id", handlers.InvUpdateArticulo)
		apiInventario.DELETE("/articulos/:id", handlers.InvDeleteArticulo)
		apiInventario.POST("/articulos/eliminar", onlyAdmin, handlers.InvDeleteArticulosVarios)
		apiInventario.POST("/articulos/:id/ajustar", handlers.InvAjustarArticulo)
		apiInventario.GET("/articulos/:id/fotos", handlers.InvListFotos)
		apiInventario.POST("/articulos/:id/fotos", handlers.InvUploadFotos)
		apiInventario.DELETE("/fotos/:fotoId", handlers.InvDeleteFoto)
		apiInventario.POST("/fotos/:fotoId/principal", handlers.InvFotoPrincipal)
		apiInventario.GET("/departamentos", handlers.InvListDepartamentos)
		apiInventario.POST("/departamentos", handlers.InvCreateDepartamento)
		apiInventario.PUT("/departamentos/:id", handlers.InvRenameDepartamento)
		apiInventario.DELETE("/departamentos/:id", handlers.InvDeleteDepartamento)
		apiInventario.GET("/categorias", handlers.InvListCategorias)
		apiInventario.POST("/categorias", handlers.InvCreateCategoria)
		apiInventario.PUT("/categorias/:id", handlers.InvUpdateCategoria)
		apiInventario.DELETE("/categorias/:id", handlers.InvDeleteCategoria)
		apiInventario.PUT("/categorias/:id/express", handlers.InvCategoriaExpress)
		// Servicio express (precio y si está disponible).
		apiInventario.GET("/express", handlers.GetExpressServicio)
		apiInventario.PUT("/express", handlers.SetExpressServicio)
		apiInventario.GET("/ajustes", handlers.InvListAjustes)
		apiInventario.GET("/ajustes/:id", handlers.InvGetAjuste)
		apiInventario.POST("/ajustes", handlers.InvAplicarAjuste)
		apiInventario.GET("/movimientos", handlers.InvListMovimientos)
		apiInventario.GET("/version", handlers.InvVersion)
		// Límite de piezas por movimiento (aviso de cantidad irreal)
		apiInventario.GET("/limite", handlers.InvGetLimite)
		apiInventario.PUT("/limite", onlyAdmin, handlers.InvSetLimite)
		apiInventario.GET("/eventos", handlers.InvEventos)
		apiInventario.POST("/movimientos/eliminar", onlyAdmin, handlers.InvDeleteMovimientos)
		apiInventario.GET("/movimientos/borrados", onlyAdmin, handlers.InvListMovBorrados)
		apiInventario.GET("/articulos/:id/rastreo", handlers.InvListRastreo)
		apiInventario.GET("/rastreo/:numero", handlers.InvGetRastreo)
		apiInventario.GET("/tipos-armazon", handlers.InvTiposArmazon)
		apiInventario.POST("/tipos-armazon", handlers.InvCreateTipoArmazon)
		apiInventario.PUT("/tipos-armazon/:id", handlers.InvRenameTipoArmazon)
		apiInventario.DELETE("/tipos-armazon/:id", handlers.InvDeleteTipoArmazon)
		apiInventario.GET("/colores", handlers.InvListColores)
		apiInventario.POST("/colores", handlers.InvCreateColor)
		apiInventario.GET("/materiales", handlers.InvListMateriales)
		apiInventario.POST("/materiales", handlers.InvCreateMaterial)
		apiInventario.DELETE("/materiales/:id", handlers.InvDeleteMaterial)
		apiInventario.PUT("/materiales/:id", handlers.InvUpdateMaterial)
		apiInventario.DELETE("/colores/:id", handlers.InvDeleteColor)
		// Mismo precio / promoción para toda una categoría o un material.
		apiInventario.GET("/reglas", handlers.InvListReglas)
		apiInventario.POST("/grupo", handlers.InvApplyGrupo)
		apiInventario.DELETE("/reglas/:id", handlers.InvDeleteRegla)
	}

	apiReceptionist := router.Group("/api/receptionist", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleAdmin, handlers.RoleReceptionist))
	{
		// Servicio express (precio y si está disponible) para el Punto de venta.
		apiReceptionist.GET("/pos/express", handlers.GetExpressServicio)
		apiReceptionist.GET("/ticket-plantilla", handlers.GetTicketTemplate)
		apiReceptionist.PUT("/ticket-plantilla", handlers.SaveTicketTemplate)
		// Consultas: buscar en el inventario (sin precio de costo).
		apiReceptionist.GET("/inventario", handlers.SearchInventarioRecepcion)
		// Etiquetas de cita (Citas → calendario / detalle / crear cita)
		apiReceptionist.GET("/citas/etiquetas", handlers.ListCitaEtiquetas)
		apiReceptionist.PUT("/citas/:id/etiqueta", handlers.NotifyCitasChanged(), handlers.SetCitaEtiqueta)
		// Seguimiento al asistir (¿compró? → revisión en 3, 6 o 12 meses)
		apiReceptionist.GET("/citas/seguimiento", handlers.ListCitaSeguimiento)
		apiReceptionist.PUT("/citas/:id/seguimiento", handlers.NotifyCitasChanged(), handlers.SetCitaSeguimiento)
		// Punto de venta: clientes, cobrar, créditos y abonos (como en SICAR)
		apiReceptionist.GET("/pos/clientes", handlers.PosListClients)
		apiReceptionist.GET("/pos/clientes/siguiente", handlers.PosNextClientNumero)
		apiReceptionist.GET("/pos/clientes/directorio", handlers.PosClientesDirectorio)
		apiReceptionist.GET("/pos/clientes/:id/actividad", handlers.PosClienteActividad)
		apiReceptionist.POST("/pos/clientes", handlers.PosCreateClient)
		apiReceptionist.PUT("/pos/clientes/:id", handlers.PosUpdateClient)
		apiReceptionist.GET("/pos/clientes/:id/creditos", handlers.PosClientCredits)
		apiReceptionist.GET("/pos/clientes/:id/ultima-venta", handlers.PosClientLastSale)
		apiReceptionist.GET("/pos/clientes/:id/perfil", handlers.PosClientPerfil)
		apiReceptionist.GET("/pos/clientes/:id/dependientes", handlers.PosDependientes)
		apiReceptionist.POST("/pos/clientes/:id/dependientes", handlers.PosCreateDependiente)
		apiReceptionist.GET("/pos/citas-hoy", handlers.PosCitasHoy)
		apiReceptionist.GET("/pos/clarito-folios", handlers.PosClaritoFolios)
		apiReceptionist.GET("/pos/ventas", handlers.PosListSales)
		apiReceptionist.GET("/pos/ventas/por-material", handlers.PosVentasPorMaterial)
		apiReceptionist.GET("/pos/ventas/:id", handlers.PosGetSale)
		apiReceptionist.POST("/pos/ventas", handlers.NotifyInventarioChanged(), handlers.PosCreateSale)
		apiReceptionist.POST("/pos/ventas/:id/cancelar", handlers.NotifyInventarioChanged(), handlers.PosCancelSale)
		apiReceptionist.POST("/pos/ventas/:id/eliminar", onlyAdmin, handlers.NotifyInventarioChanged(), handlers.PosDeleteSalePrueba)
		// Corte de caja
		apiReceptionist.GET("/caja/estado", handlers.CajaEstadoAPI)
		// Clarito+
		apiReceptionist.GET("/clarito-plus", handlers.ClaritoPlusList)
		apiReceptionist.POST("/clarito-plus", handlers.ClaritoPlusCreate)
		apiReceptionist.POST("/clarito-plus/importar", handlers.ClaritoPlusImport)
		apiReceptionist.PUT("/clarito-plus/:id", handlers.ClaritoPlusUpdate)
		apiReceptionist.DELETE("/clarito-plus/:id", handlers.ClaritoPlusDelete)
		apiReceptionist.GET("/caja/cortes", handlers.CajaListCortes)
		apiReceptionist.POST("/caja/cortes", handlers.CajaSaveCorte)
		apiReceptionist.GET("/caja/cortes/:id", handlers.CajaGetCorte)
		apiReceptionist.DELETE("/caja/cortes/:id", onlyAdmin, handlers.CajaDeleteCorte)
		apiReceptionist.POST("/caja/cortes/:id/email", handlers.CajaEmailCorte)
		apiReceptionist.GET("/caja/propinas", handlers.CajaPropinasAPI)
		apiReceptionist.POST("/caja/propinas", handlers.CajaSavePropinas)
		apiReceptionist.GET("/caja/movimientos", handlers.CajaListMovimientos)
		apiReceptionist.POST("/caja/movimientos", handlers.CajaCreateMovimiento)
		apiReceptionist.POST("/caja/movimientos/:id/cancelar", handlers.CajaCancelMovimiento)
		apiReceptionist.GET("/caja/config", handlers.CajaConfigAPI)
		apiReceptionist.PUT("/caja/config", handlers.CajaSaveConfig)
		apiReceptionist.POST("/pos/ventas/:id/pedido", handlers.PosCreatePedido)
		apiReceptionist.PUT("/pos/ventas/:id/paciente", handlers.PosSetSalePaciente)
		apiReceptionist.PUT("/pos/ventas/:id/pedido/estado", handlers.PosSetPedidoStatus)
		apiReceptionist.POST("/pos/creditos/:id/abonos", handlers.PosAddPayment)
		apiReceptionist.DELETE("/pos/abonos/:id", handlers.PosCancelPayment)
	}

	// Administración → Clarito: plantillas PDF que se llenan aquí y se
	// guardan en el bucket de Railway (handlers/clarito.go). Recepción y admin.
	apiClarito := router.Group("/api/clarito", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleAdmin, handlers.RoleReceptionist))
	{
		apiClarito.GET("/status", handlers.ClaritoStatus)
		apiClarito.PUT("/settings", handlers.ClaritoSaveSettings)
		apiClarito.GET("/templates", handlers.ClaritoTemplates)
		apiClarito.POST("/templates", handlers.ClaritoUploadTemplate)
		apiClarito.DELETE("/templates", handlers.ClaritoDeleteTemplate)
		apiClarito.GET("/templates/preview", handlers.ClaritoTemplatePreview)
		apiClarito.PUT("/templates/preview", handlers.ClaritoSaveTemplatePreview)
		apiClarito.GET("/folders", handlers.ClaritoFolder)
		apiClarito.POST("/folders", handlers.ClaritoCreateFolder)
		apiClarito.PUT("/folders", handlers.ClaritoRenameFolder)
		apiClarito.DELETE("/folders", handlers.ClaritoDeleteFolder)
		apiClarito.GET("/file", handlers.ClaritoFile)
		apiClarito.GET("/file/preview", handlers.ClaritoFilePreview)
		apiClarito.PUT("/file", handlers.ClaritoUpdateFile)
		apiClarito.DELETE("/file", handlers.ClaritoDeleteFile)
		apiClarito.GET("/documents", handlers.ClaritoDocuments)
		apiClarito.POST("/documents", handlers.ClaritoSaveDocument)
		// Firma desde el celular del cliente (handlers/clarito_firma.go)
		apiClarito.POST("/sign-requests", handlers.ClaritoCreateSignRequest)
		apiClarito.GET("/sign-requests/:token", handlers.ClaritoGetSignRequest)
		apiClarito.DELETE("/sign-requests/:token", handlers.ClaritoCancelSignRequest)
		// Enviar un formato lleno por WhatsApp (handlers/clarito_share.go)
		apiClarito.POST("/share", handlers.ClaritoShareLink)
	}
	// Administración → Documentación (handlers/documentacion.go). Recepción y admin.
	apiDocs := router.Group("/api/documentacion", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleAdmin, handlers.RoleReceptionist))
	{
		apiDocs.GET("", handlers.DocList)
		apiDocs.POST("", handlers.DocUpload)
		apiDocs.PUT("/:id", handlers.DocUpdate)
		apiDocs.PUT("/:id/archivo", handlers.DocReplaceFile)
		apiDocs.DELETE("/:id", handlers.DocDelete)
	}
	// Link público de un documento (lo que abre el QR) — sin sesión.
	router.GET("/documento/:token", handlers.DocPublicPage)
	router.GET("/documento/:token/archivo", handlers.DocPublicFile)

	// Página pública donde el cliente firma con su celular (sin sesión).
	router.GET("/formato/:token", handlers.ClaritoSharedFile) // formato lleno que se mandó por WhatsApp
	router.GET("/firmar/:token", handlers.ClaritoSignPage)
	router.GET("/firmar/:token/documento", handlers.ClaritoSignDocument)
	router.POST("/firmar/:token", handlers.ClaritoSignSubmit)

	// Optometrist panel (templates/optometrist/*.html) — mismo login y
	// misma cookie que /admin, pero solo entra role "admin" u
	// "optometrist".
	optometristGroup := router.Group("/optometrist", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleAdmin, handlers.RoleOptometrist))
	{
		// Comunicación: solo optometría (el admin no chatea ni recibe avisos).
		optometristGroup.GET("/comunicacion", handlers.RequireRole(handlers.RoleOptometrist), handlers.OptometristCommunicationPage)
		// Orden de laboratorio y Garantía / reparación: cada una en su sección
		optometristGroup.GET("/configuracion", handlers.RequireRole(handlers.RoleOptometrist), handlers.ConfigPage("configuracion-optometrista.html", "optometrist-configuracion"))
		optometristGroup.GET("/ordenes-lab", handlers.DocListPage("laboratorio"))
		optometristGroup.GET("/ordenes-lab/nueva", handlers.DocNewPage("laboratorio"))
		optometristGroup.GET("/garantias", handlers.DocListPage("garantia"))
		optometristGroup.GET("/garantias/nueva", handlers.DocNewPage("garantia"))
		optometristGroup.GET("/historial-clinico", func(c *gin.Context) {
			c.HTML(http.StatusOK, "historial-clinico.html", handlers.WithStaff(c, gin.H{
				"ActivePage": "optometrist-historial",
			}))
		})
		optometristGroup.GET("/examen-vista", func(c *gin.Context) {
			c.HTML(http.StatusOK, "examen-vista.html", handlers.WithStaff(c, gin.H{
				"ActivePage": "optometrist-examen",
			}))
		})
		optometristGroup.GET("/plantilla-examen", func(c *gin.Context) {
			c.HTML(http.StatusOK, "plantilla-examen.html", handlers.WithStaff(c, gin.H{
				"ActivePage": "optometrist-plantilla",
			}))
		})
		optometristGroup.GET("/examen-vista/nuevo", func(c *gin.Context) {
			c.HTML(http.StatusOK, "nuevo-examen.html", handlers.WithStaff(c, gin.H{
				"ActivePage": "optometrist-examen",
			}))
		})
		optometristGroup.GET("/examen-vista/:id", func(c *gin.Context) {
			c.HTML(http.StatusOK, "ver-examen.html", handlers.WithStaff(c, gin.H{
				"ActivePage": "optometrist-examen",
				"ExamID":     c.Param("id"),
			}))
		})
	}

	// API del editor visual de plantilla de examen — mismo grupo de
	// rol que el panel de optometría (admin u optometrist).
	apiOptometrist := router.Group("/api/optometrist", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleAdmin, handlers.RoleOptometrist))
	{
		apiOptometrist.GET("/plantillas", handlers.ListExamTemplates)
		apiOptometrist.GET("/plantillas/activa", handlers.GetActiveExamTemplate)
		apiOptometrist.GET("/plantillas/laboratorio", handlers.GetLabExamTemplateHandler)
		apiOptometrist.GET("/ventas-pendientes", handlers.VentasPendientesOrden)
		apiOptometrist.POST("/ventas-pendientes/:id/sin-orden", handlers.VentaSinOrden)
		apiOptometrist.GET("/ventas-pendientes/:id/ticket", handlers.PedidoTicket)
		apiOptometrist.GET("/plantillas/garantia", handlers.GetGarantiaTemplateHandler)
		apiOptometrist.GET("/plantillas/:id", handlers.GetExamTemplate)
		apiOptometrist.POST("/plantillas", handlers.CreateExamTemplate)
		apiOptometrist.PUT("/plantillas/:id", handlers.UpdateExamTemplate)
		apiOptometrist.POST("/plantillas/:id/activar", handlers.ActivateExamTemplate)
		apiOptometrist.DELETE("/plantillas/:id", handlers.DeleteExamTemplate)

		apiOptometrist.GET("/examenes", handlers.ListEyeExams)
		apiOptometrist.GET("/examenes/:id", handlers.GetEyeExam)
		apiOptometrist.POST("/examenes", handlers.CreateEyeExam)
		apiOptometrist.PUT("/examenes/:id", handlers.UpdateEyeExam)
		apiOptometrist.DELETE("/examenes/:id", handlers.DeleteEyeExam)
		// Aviso antes de guardar: el nombre corregido también cambia en recepción.
		apiOptometrist.GET("/cambio-nombre", handlers.PreviewExamNameSync)

		// Orden de laboratorio (después de la historia clínica)
		apiOptometrist.GET("/ordenes-lab", handlers.ListLabOrderSheetsHandler)
		apiOptometrist.GET("/ordenes-lab/siguiente-folio", handlers.NextLabFolioHandler)
		apiOptometrist.GET("/ordenes-lab/:id", handlers.GetLabOrderSheetHandler)
		apiOptometrist.POST("/ordenes-lab", handlers.CreateLabOrderSheetHandler)
		apiOptometrist.PUT("/ordenes-lab/:id", handlers.UpdateLabOrderSheetHandler)
		apiOptometrist.DELETE("/ordenes-lab/:id", handlers.DeleteLabOrderSheetHandler)
		// Garantías del mes por optometrista (indicador de Examen de la vista)
		apiOptometrist.GET("/garantias/resumen", handlers.GarantiasResumenHandler)

	}

	// Pacientes: autocompletado de Nuevo examen + Historial clínico
	// (directorio, ficha y antecedentes). Aparte del grupo de arriba
	// porque recepción también consulta el Historial clínico.
	// El laboratorio también lo consulta (sin cambiar antecedentes).
	apiPacientes := router.Group("/api/optometrist/pacientes", handlers.RequireAdminAuth(), handlers.RequireRole(handlers.RoleAdmin, handlers.RoleOptometrist, handlers.RoleReceptionist, handlers.RoleLaboratorio))
	{
		apiPacientes.GET("", handlers.SearchPatients)
		apiPacientes.GET("/directorio", handlers.ListPatientDirectory)
		apiPacientes.GET("/buscar", handlers.SearchDocPatients)
		apiPacientes.GET("/ficha", handlers.GetPatientFile)
		apiPacientes.PUT("/antecedentes", handlers.RequireRole(handlers.RoleAdmin, handlers.RoleOptometrist, handlers.RoleReceptionist), handlers.SavePatientAntecedentes)
	}

	// Citas en JSON — "Citas de hoy" en Examen de la vista.
	router.GET("/api/citas", handlers.RequireAdminAuth(), citasStaff, adminHandlers.ListAppointmentsJSON)

	// Auth API — called from iniciar-sesion.js / registro.js
	api := router.Group("/api")
	{
		api.POST("/registro", handlers.Register)
		api.POST("/iniciar-sesion", handlers.Login)
		api.POST("/admin/iniciar-sesion", handlers.AdminLogin)
		api.POST("/agendar", handlers.NotifyCitasChanged(), handlers.CreateAppointment)
		api.POST("/agendar/codigo", handlers.SendVerificationCode)
		api.POST("/agendar/codigo-correo", handlers.SendVerificationCodeByEmail)
		api.POST("/agendar/verificar", handlers.NotifyCitasChanged(), handlers.VerifyCode)
		api.GET("/horarios/ocupadas", handlers.GetOccupiedHours)
		api.GET("/horarios", handlers.GetAgendaHours)
		api.POST("/pedidos", handlers.CreatePedido)
		// Pagos de la tienda con Clip (Checkout redireccionado).
		api.GET("/ecommerce/entrega", handlers.EcommerceEntrega)
		api.GET("/pagos/clip/datos", handlers.PagoClipDatos)
		api.POST("/pagos/clip/checkout", handlers.PagoClipCheckout)
		api.GET("/pagos/clip/estado/:ref", handlers.PagoClipEstado)
		api.POST("/pagos/clip/webhook", handlers.PagoClipWebhook)
		api.GET("/estados", handlers.GetOrderStatuses)
		api.GET("/rastreo", handlers.TrackOrder)
	}

	// Admin JSON API — called from pedidos.js to fill the Pedidos table
	apiAdmin := router.Group("/api/admin", handlers.RequireAdminAuth())
	{
		apiAdmin.GET("/pedidos", pedidosStaff, adminHandlers.ListOrders)
		// Etiquetas de cita (Admin → Citas: indicadores por tipo de cita)
		apiAdmin.GET("/citas/etiquetas", citasStaff, handlers.ListCitaEtiquetas)
		apiAdmin.PATCH("/pedidos/:id/estado", pedidosStaff, adminHandlers.UpdateOrderStatus)
		apiAdmin.DELETE("/pedidos/:id", pedidosStaff, adminHandlers.DeleteOrder)
		// Inventario (Admin → Inventario)
		apiAdmin.GET("/inventario", onlyAdmin, adminHandlers.ListInventario)
		apiAdmin.POST("/inventario", onlyAdmin, adminHandlers.CreateInventario)
		apiAdmin.PUT("/inventario/:id", onlyAdmin, adminHandlers.UpdateInventario)
		apiAdmin.DELETE("/inventario/:id", onlyAdmin, adminHandlers.DeleteInventario)
		apiAdmin.GET("/estados", onlyAdmin, adminHandlers.ListStatusOptions)
		apiAdmin.POST("/estados", onlyAdmin, adminHandlers.CreateStatusOption)
		apiAdmin.PUT("/estados/:id", onlyAdmin, adminHandlers.UpdateStatusOption)
		apiAdmin.DELETE("/estados/:id", onlyAdmin, adminHandlers.DeleteStatusOption)
		apiAdmin.GET("/pedidos/configuracion", onlyAdmin, adminHandlers.GetOrderSettings)
		apiAdmin.PUT("/pedidos/configuracion", onlyAdmin, adminHandlers.UpdateOrderSettingsHandler)
		apiAdmin.POST("/usuarios", facStaff, adminHandlers.CreateUser)
		apiAdmin.PUT("/usuarios/:id", facStaff, adminHandlers.UpdateUser)
		apiAdmin.DELETE("/usuarios/:id", facStaff, adminHandlers.DeleteUser)
		apiAdmin.POST("/anuncios", onlyAdmin, adminHandlers.CreateAd)
		apiAdmin.PUT("/anuncios/:id", onlyAdmin, adminHandlers.UpdateAd)
		apiAdmin.DELETE("/anuncios/:id", onlyAdmin, adminHandlers.DeleteAd)
		apiAdmin.GET("/marcas", onlyAdmin, adminHandlers.ListBrands)
		apiAdmin.GET("/carrusel-marcas", onlyAdmin, adminHandlers.GetCarouselLogos)
		apiAdmin.POST("/carrusel-marcas", onlyAdmin, adminHandlers.SaveCarouselLogos)
		apiAdmin.GET("/elementor", onlyAdmin, adminHandlers.GetElementorSettings)
		apiAdmin.GET("/probador/estilos", onlyAdmin, adminHandlers.ListTryonEstilos)
		apiAdmin.POST("/probador/estilos", onlyAdmin, adminHandlers.CreateTryonEstilo)
		apiAdmin.PUT("/probador/estilos/:id", onlyAdmin, adminHandlers.UpdateTryonEstilo)
		apiAdmin.DELETE("/probador/estilos/:id", onlyAdmin, adminHandlers.DeleteTryonEstilo)
		apiAdmin.PUT("/probador/estilos-orden", onlyAdmin, adminHandlers.ReorderTryonEstilos)
		apiAdmin.POST("/elementor", onlyAdmin, adminHandlers.SaveElementorSettings)
		// Elementor → Ecommerce: formas de entrega (envío a domicilio on/off).
		apiAdmin.GET("/ecommerce/entrega", onlyAdmin, adminHandlers.GetEntregaSettings)
		apiAdmin.PUT("/ecommerce/entrega", onlyAdmin, adminHandlers.SaveEntregaSettings)
		apiAdmin.POST("/productos", onlyAdmin, adminHandlers.CreateProduct)
		apiAdmin.PUT("/productos/:id", onlyAdmin, adminHandlers.UpdateProduct)
		apiAdmin.DELETE("/productos/:id", onlyAdmin, adminHandlers.DeleteProduct)
		apiAdmin.POST("/blogs", blogStaff, adminHandlers.CreateBlog)
		apiAdmin.PUT("/blogs/:id", blogStaff, adminHandlers.UpdateBlog)
		apiAdmin.DELETE("/blogs/:id", blogStaff, adminHandlers.DeleteBlog)
		apiAdmin.POST("/blog-categorias", blogStaff, adminHandlers.CreateBlogCategory)
		apiAdmin.DELETE("/blog-categorias/:id", blogStaff, adminHandlers.DeleteBlogCategory)
		apiAdmin.POST("/blog-etiquetas", blogStaff, adminHandlers.CreateBlogTag)
		apiAdmin.DELETE("/blog-etiquetas/:id", blogStaff, adminHandlers.DeleteBlogTag)
		apiAdmin.GET("/vacantes", onlyAdmin, handlers.AdminListVacantes)
		apiAdmin.POST("/vacantes", onlyAdmin, handlers.AdminCreateVacante)
		apiAdmin.PUT("/vacantes/:id", onlyAdmin, handlers.AdminUpdateVacante)
		apiAdmin.PATCH("/vacantes/:id/publicada", onlyAdmin, handlers.AdminPublicarVacante)
		apiAdmin.DELETE("/vacantes/:id", onlyAdmin, handlers.AdminDeleteVacante)
		apiAdmin.GET("/postulaciones", onlyAdmin, handlers.AdminListPostulaciones)
		apiAdmin.GET("/bolsa-config", onlyAdmin, handlers.AdminGetBolsaConfig)
		apiAdmin.PUT("/bolsa-config", onlyAdmin, handlers.AdminSaveBolsaConfig)
		apiAdmin.PATCH("/postulaciones/:id/estado", onlyAdmin, handlers.AdminPostulacionEstado)
		apiAdmin.DELETE("/postulaciones/:id", onlyAdmin, handlers.AdminDeletePostulacion)

		// Logo del panel (sidebar de todos los roles + inicio de sesión)
		apiAdmin.GET("/configuracion/logo", onlyAdmin, handlers.AdminGetLogo)
		apiAdmin.POST("/configuracion/logo", onlyAdmin, handlers.AdminSubirLogo)
		apiAdmin.DELETE("/configuracion/logo", onlyAdmin, handlers.AdminBorrarLogo)

		// Solicitudes de factura (/facturacion)
		apiAdmin.GET("/facturacion", facStaff, handlers.AdminListFacturas)
		apiAdmin.GET("/facturacion/eventos", facStaff, handlers.FacturacionEventos)
		apiAdmin.GET("/facturacion/correos", facStaff, handlers.AdminGetFacturaCorreos)
		apiAdmin.PUT("/facturacion/correos", facStaff, handlers.AdminSetFacturaCorreos)
		apiAdmin.POST("/facturacion/correos/prueba", facStaff, handlers.AdminPruebaFacturaCorreos)
		apiAdmin.PATCH("/facturacion/:id/estado", facStaff, handlers.AdminFacturaEstado)
		apiAdmin.GET("/facturacion/:id/venta", facStaff, handlers.AdminFacturaVenta)
		apiAdmin.GET("/nomina", facStaff, handlers.AdminNominaList)
		apiAdmin.PUT("/nomina/sueldo/:role/:id", facStaff, handlers.AdminNominaSueldo)
		apiAdmin.PUT("/nomina/ingreso/:role/:id", facStaff, handlers.AdminNominaIngreso)
		apiAdmin.GET("/nomina/aguinaldo", facStaff, handlers.AdminNominaAguinaldo)
		apiAdmin.PUT("/nomina/aguinaldo/:anio/:role/:id", facStaff, handlers.AdminNominaAguinaldoDias)
		apiAdmin.GET("/nomina/docs", facStaff, handlers.AdminNominaDocs)
		apiAdmin.POST("/nomina/docs", facStaff, handlers.AdminNominaDocUpload)
		apiAdmin.PATCH("/nomina/docs/:id", facStaff, handlers.AdminNominaDocUpdate)
		apiAdmin.DELETE("/nomina/docs/:id", facStaff, handlers.AdminNominaDocDelete)
		apiAdmin.PUT("/facturacion/:id/venta", facStaff, handlers.AdminFacturaLigarVenta)
		apiAdmin.DELETE("/facturacion/:id", facStaff, handlers.AdminDeleteFactura)

		// Comunicación interna (avisos + grupos de chat)
		apiAdmin.GET("/comunicacion/directorio", onlyAdmin, adminHandlers.CommsDirectory)
		apiAdmin.GET("/avisos", onlyAdmin, adminHandlers.ListAnnouncements)
		apiAdmin.POST("/avisos", onlyAdmin, adminHandlers.CreateAnnouncement)
		apiAdmin.GET("/avisos/:id/lecturas", onlyAdmin, adminHandlers.AnnouncementReaders)
		apiAdmin.DELETE("/avisos/:id", onlyAdmin, adminHandlers.DeleteAnnouncement)
		apiAdmin.GET("/chat/grupos", onlyAdmin, adminHandlers.ListChatGroups)
		apiAdmin.POST("/chat/grupos", onlyAdmin, adminHandlers.CreateChatGroup)
		apiAdmin.PUT("/chat/grupos/:id", onlyAdmin, adminHandlers.UpdateChatGroup)
		apiAdmin.DELETE("/chat/grupos/:id", onlyAdmin, adminHandlers.DeleteChatGroup)

		// Bitácora del staff
		apiAdmin.GET("/dashboard", onlyAdmin, adminHandlers.DashboardData)
		apiAdmin.GET("/dashboard/eventos", onlyAdmin, handlers.DashboardEventos)
		apiAdmin.GET("/dashboard/administracion", facStaff, handlers.AdminDashboardAdministracion)
		apiAdmin.GET("/dashboard/marketing", onlyAdmin, handlers.AdminDashboardMarketing)
		apiAdmin.GET("/bitacora", onlyAdmin, adminHandlers.ListBitacora)
		apiAdmin.GET("/bitacora/personas", onlyAdmin, adminHandlers.BitacoraPeople)
		apiAdmin.GET("/bitacora/eventos", onlyAdmin, handlers.BitacoraEventos) // tiempo real (SSE)

		// Guías por rol (handlers/guias.go)
		apiAdmin.GET("/guias", onlyAdmin, handlers.GuiasList)
		apiAdmin.POST("/guias", onlyAdmin, handlers.GuiasUpload)
		apiAdmin.DELETE("/guias", onlyAdmin, handlers.GuiasDelete)
		apiAdmin.GET("/guias/archivo", onlyAdmin, handlers.GuiasFile)
	}

	// Client JSON API — llamada desde index.js / ecommerce.js (el corazón
	// de favoritos) y mis-favoritos.js. Necesita sesión de cliente
	// (cookie), por eso RequireAuthAPI() y no RequireAuth(): un fetch()
	// necesita un 401 en JSON, no un redirect 302.
	apiClient := router.Group("/api", handlers.RequireAuthAPI())
	{
		apiClient.GET("/favorites", handlers.GetFavorites)
		apiClient.POST("/favorites", handlers.AddFavorite)
		apiClient.DELETE("/favorites/:productId", handlers.DeleteFavorite)
		apiClient.GET("/mis-pedidos", handlers.GetMyOrders)
		apiClient.GET("/mis-citas", handlers.GetMyAppointments)
		apiClient.POST("/mis-citas/:id/cancelar", handlers.NotifyCitasChanged(), handlers.CancelMyAppointment)
		apiClient.POST("/mis-citas/:id/reagendar", handlers.NotifyCitasChanged(), handlers.RescheduleMyAppointment)
		// Exámenes de la vista ligados a la cuenta del cliente.
		apiClient.GET("/mis-examenes", handlers.GetMyEyeExams)
		apiClient.PUT("/mi-perfil", handlers.UpdateMyProfile)
		apiClient.PATCH("/mi-perfil/password", handlers.UpdateMyPassword)
	}

	// SMS gateway — llamada por la app Android del celular que manda los
	// códigos de verificación por SMS real (ver sms_gateway.go). No usa
	// sesión de cliente/admin: se protege con la llave fija
	// SMS_GATEWAY_KEY (header X-Gateway-Key), validada dentro de cada
	// handler porque no es una persona la que llama, es el dispositivo.
	gateway := router.Group("/api/gateway")
	{
		gateway.GET("/sms/siguiente", handlers.GetPendingSMS)
		gateway.POST("/sms/:id/confirmar", handlers.ConfirmSMSSent)
		gateway.POST("/sms/:id/fallido", handlers.ReportSMSFailed)
	}

	// App "Avante Offline" (punto de venta y examen de la vista donde no
	// hay internet). No usa la cookie del panel: la tablet se vincula una
	// vez con correo y contraseña de staff y luego manda su token
	// (Authorization: Bearer …). Ver handlers/offline.go.
	router.POST("/api/offline/vincular", handlers.OfflineVincular)
	apiOffline := router.Group("/api/offline", handlers.RequireOfflineDevice())
	{
		apiOffline.GET("/datos", handlers.OfflineDatos)
		apiOffline.POST("/sync", handlers.NotifyInventarioChanged(), handlers.OfflineSync)
	}

	// Webhook de WhatsApp Cloud API (Meta) — pública, sin sesión: Meta la
	// llama directo. GET es el "handshake" de verificación que hace Meta
	// UNA VEZ al guardar la configuración en el panel de developers
	// (compara ?hub.verify_token= contra WHATSAPP_WEBHOOK_VERIFY_TOKEN);
	// POST recibe los eventos reales después de eso (por ahora solo se
	// loguean, ver handlers/webhook.go — no hace falta procesarlos para
	// los recordatorios/avisos de citas, que son puro envío saliente).
	router.GET("/webhook/whatsapp", handlers.VerifyWebhook)
	router.POST("/webhook/whatsapp", handlers.ReceiveWebhookEvent)

	router.GET("/media/blog/:key", handlers.ServeBlogImage)
	router.GET("/media/promos/:key", handlers.ServeAdImage)
	router.GET("/media/inventario/foto/:fotoId", handlers.ServeInvFoto)
	// Ticket digital (enlace firmado que se manda por WhatsApp).
	router.GET("/ticket/:folio/:sig", handlers.PublicTicketPage)
	// Reporte de un ajuste de inventario (para mandarlo por WhatsApp / correo).
	router.GET("/inventario/ajuste/:folio/:sig", handlers.PublicAjustePage)
	router.GET("/api/ticket/:folio/:sig", handlers.PublicTicketData)
	router.GET("/media/productos/*key", handlers.ServeProductImage)
	router.GET("/media/logos/*key", handlers.ServeLogoImage)
	router.GET("/marca/logo-panel", handlers.LogoPanel)
	router.GET("/media/clarito-logos/:key", handlers.ServeClaritoLogo)
	router.GET("/media/carrusel/*key", handlers.ServeCarouselImage)
	router.GET("/media/probador/*key", handlers.ServeTryonImage)
	router.GET("/api/probador/estilos", handlers.PublicTryonEstilos)
	router.GET("/media/hero/:key", handlers.ServeHeroVideo)
	router.GET("/logout", handlers.Logout)
	router.GET("/admin/logout", handlers.AdminLogout)

	// Online store (templates/ecommerce/*.html)
	router.GET("/eccomerce", func(c *gin.Context) {
		c.HTML(http.StatusOK, "ecommerce.html", handlers.WithUser(c, gin.H{
			"ActivePage":   "tienda",
			"ProductsJSON": buildStoreProductsJSON(),
		}))
	})
	router.GET("/eccomerce/:producto", func(c *gin.Context) {
		// Link viejo del botón "Pruébate estos lentes" (.html relativo).
		if p := c.Param("producto"); p == "probador-virtual.html" || p == "probador-virtual" {
			to := "/probador-virtual"
			if c.Request.URL.RawQuery != "" {
				to += "?" + c.Request.URL.RawQuery
			}
			c.Redirect(http.StatusFound, to)
			return
		}
		c.HTML(http.StatusOK, "detalle-producto.html", handlers.WithUser(c, gin.H{
			"ActivePage":   "tienda",
			"Producto":     c.Param("producto"),
			"ProductsJSON": buildStoreProductsJSON(),
		}))
	})

	// Probador virtual (templates/ecommerce/probador-virtual.html).
	router.GET("/probador-virtual", func(c *gin.Context) {
		c.HTML(http.StatusOK, "probador-virtual.html", handlers.WithUser(c, gin.H{
			"ActivePage":   "tienda",
			"ProductsJSON": buildStoreProductsJSON(),
		}))
	})

	// Standalone pages (templates/pages/*.html)
	router.GET("/blog", handlers.BlogList)
	router.GET("/blog/:id", handlers.BlogDetail)
	router.GET("/bolsa-de-trabajo", handlers.BolsaDeTrabajo)
	router.GET("/bolsa-de-trabajo/:slug", handlers.VacanteDetalle)
	router.POST("/api/bolsa-de-trabajo/:id/postular", handlers.PostularVacante)
	router.GET("/cv/:token", handlers.CVPublico)
	router.GET("/facturacion", handlers.FacturacionPage)
	router.POST("/api/facturacion", handlers.SolicitarFactura)
	router.GET("/agendar", func(c *gin.Context) {
		c.HTML(http.StatusOK, "agendar.html", handlers.WithUser(c, gin.H{
			"ActivePage": "agendar",
		}))
	})
	router.GET("/rastreo", func(c *gin.Context) {
		c.HTML(http.StatusOK, "rastreo.html", handlers.WithUser(c, gin.H{
			"ActivePage": "rastreo",
		}))
	})
	router.GET("/clarito-plus", handlers.ClaritoPlusPublicPage)
	router.GET("/aviso-privacidad", func(c *gin.Context) {
		c.HTML(http.StatusOK, "aviso-privacidad.html", handlers.WithUser(c, gin.H{
			"ActivePage": "aviso-privacidad",
		}))
	})
	router.GET("/terminos-condiciones", func(c *gin.Context) {
		c.HTML(http.StatusOK, "terminos-condiciones.html", handlers.WithUser(c, gin.H{
			"ActivePage": "terminos-condiciones",
		}))
	})
	router.GET("/carrito", func(c *gin.Context) {
		c.HTML(http.StatusOK, "carrito.html", handlers.WithUser(c, gin.H{
			"ActivePage": "carrito",
		}))
	})
	router.GET("/pasarela-de-pagos", func(c *gin.Context) {
		c.HTML(http.StatusOK, "pasarela-de-pagos.html", handlers.WithUser(c, gin.H{
			"ActivePage": "pasarela-de-pagos",
		}))
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Servidor corriendo en http://localhost:%s\n", port)
	router.Run(":" + port)
}

// citasRecepcionPage pinta la página de citas de Recepción. La usan
// /receptionist/citas y, para el admin, /admin/citas (activePage marca
// el link activo del sidebar que toque).
func citasRecepcionPage(c *gin.Context, activePage string) {
	appointments, err := models.GetAllAppointments()
	if err != nil {
		log.Printf("citas (recepción): error querying appointments: %v", err)
		c.HTML(http.StatusOK, "citas-recepcion.html", handlers.WithStaff(c, gin.H{
			"ActivePage": activePage,
			"DBError":    "No se pudieron cargar las citas en este momento.",
		}))
		return
	}
	c.HTML(http.StatusOK, "citas-recepcion.html", handlers.WithStaff(c, gin.H{
		"ActivePage": activePage,
		"Citas":      appointments,
	}))
}
