package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"avante-optics/auth"
	"avante-optics/models"
)

// ⚠️ Ajusta "avante-optics" en los imports de arriba para que coincida con
// el nombre del módulo en tu go.mod (primera línea: "module xxxxx").
//
// Separado de auth.go a propósito: la autenticación de staff (admin /
// recepción / optometría / empleado) no es "login de cliente + un
// permiso extra", es un flujo distinto (sin registro público, tablas
// propias, cookie de sesión propia). Mantenerlo en su propio archivo
// evita que un bug en el login de cliente arrastre al de staff, o
// viceversa.
//
// Las cuatro cuentas (admin, recepción, optometría, empleado) comparten
// el MISMO formulario de login y la MISMA cookie de sesión
// (AdminSessionName) — es un solo panel de entrada. Lo que cambia es la
// tabla en la que vive cada cuenta: son identidades separadas (Admin /
// Receptionist / Optometrist / Employee, cada una en su propio archivo
// de modelo), no una sola tabla con una columna de rol.

// Roles válidos para la sesión de staff — usa estas constantes en
// RequireRole(...) en vez de escribir el string a mano.
const (
	RoleAdmin        = "admin"
	RoleReceptionist = "receptionist"
	RoleOptometrist  = "optometrist"
	RoleEmployee     = "employee"
	RoleInventario   = "inventario"
	// RoleBlogger: cuenta que solo administra el Blog (blogger@avanteoptics.mx).
	RoleBlogger = "blogger"
	// RoleLaboratorio: el laboratorio (eleazar@avanteoptics.mx) — ve los
	// trabajos (pedidos), les cambia el estado y ve el inventario.
	RoleLaboratorio = "laboratorio"
	// RoleAuxAdmin: auxiliar administrativo — solo ve Facturación (las
	// solicitudes de factura que llegan de la página pública).
	RoleAuxAdmin = "auxadmin"
)

type adminLoginInput struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// AdminLogin valida credenciales contra las tablas de staff, en este
// orden: admins -> receptionists -> optometrists -> employees ->
// inventory_users -> blog_users -> lab_users. La
// primera que tenga ese correo (y cuya contraseña haga match) es la que
// arranca sesión. Un correo solo debería existir en una de las
// tablas a la vez — tú controlas eso al crear las cuentas, aquí no se
// valida.
//
// A propósito NO existe un registro público para ninguna: el primer
// admin se crea con cmd/seedadmin; las cuentas de recepción, optometría
// y empleado se crean desde una pantalla del propio panel ya
// autenticado como admin.
func AdminLogin(c *gin.Context) {
	var input adminLoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Ingresa un correo y contraseña válidos."})
		return
	}

	// 1) Admin
	if admin, err := models.GetAdminByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleAdmin, admin.ID, admin.Name, admin.Email, "/admin/base-de-datos")
			return
		}
		LogStaffLoginFailed(c, RoleAdmin, admin.ID, admin.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrAdminNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// 2) Recepción
	if r, err := models.GetReceptionistByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(r.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleReceptionist, r.ID, r.Name, r.Email, "/receptionist/citas")
			return
		}
		LogStaffLoginFailed(c, RoleReceptionist, r.ID, r.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrReceptionistNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// 3) Optometría
	if o, err := models.GetOptometristByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(o.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleOptometrist, o.ID, o.Name, o.Email, "/optometrist/examen-vista")
			return
		}
		LogStaffLoginFailed(c, RoleOptometrist, o.ID, o.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrOptometristNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// 4) Empleado
	if e, err := models.GetEmployeeByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(e.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleEmployee, e.ID, e.Name, e.Email, "/employee/comunicacion")
			return
		}
		LogStaffLoginFailed(c, RoleEmployee, e.ID, e.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrEmployeeNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// 5) Inventario
	if u, err := models.GetInventoryUserByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleInventario, u.ID, u.Name, u.Email, "/inventario/articulos")
			return
		}
		LogStaffLoginFailed(c, RoleInventario, u.ID, u.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrInventoryUserNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// 6) Blog
	if u, err := models.GetBlogUserByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleBlogger, u.ID, u.Name, u.Email, "/admin/blogs")
			return
		}
		LogStaffLoginFailed(c, RoleBlogger, u.ID, u.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrBlogUserNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// 7) Laboratorio
	if u, err := models.GetLabUserByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleLaboratorio, u.ID, u.Name, u.Email, "/laboratorio/trabajos")
			return
		}
		LogStaffLoginFailed(c, RoleLaboratorio, u.ID, u.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrLabUserNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// 8) Auxiliar administrativo
	if u, err := models.GetAuxAdminByEmail(input.Email); err == nil {
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(input.Password)) == nil {
			finishStaffLogin(c, RoleAuxAdmin, u.ID, u.Name, u.Email, "/admin/facturacion")
			return
		}
		LogStaffLoginFailed(c, RoleAuxAdmin, u.ID, u.Name)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
		return
	} else if !errors.Is(err, models.ErrAuxAdminNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error del servidor. Intenta de nuevo."})
		return
	}

	// No apareció en ninguna de las tablas.
	c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos."})
}

// finishStaffLogin arranca la sesión y responde el JSON de éxito —
// compartido por las ramas de AdminLogin para no repetir la misma
// respuesta en cada una.
func finishStaffLogin(c *gin.Context, role string, id int64, name string, email string, redirect string) {
	if err := startStaffSession(c, role, id, name, email); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo iniciar sesión. Intenta de nuevo."})
		return
	}
	LogStaffLogin(c, role, id, name)
	c.JSON(http.StatusOK, gin.H{
		"message":  "Bienvenido al panel de administración.",
		"redirect": redirect,
		"account":  role + ":" + strconv.FormatInt(id, 10),
	})
}

// AdminLogout cierra la sesión de staff (cookie AdminSessionName,
// no toca la sesión de cliente si hubiera una activa en el mismo navegador).
// Sirve para todas las cuentas de staff por igual — es la misma cookie.
func AdminLogout(c *gin.Context) {
	LogStaffLogout(c) // bitácora: antes de borrar la cookie
	// Cierra solo la sesión de esta pestaña (la de su rol); si en otra
	// pestaña hay otra cuenta de otro rol, esa sigue abierta.
	session := auth.TabStaffSession(c.Request)
	key := auth.StaffAccountKey(session)
	session.Options.MaxAge = -1
	session.Save(c.Request, c.Writer)
	auth.ExpireStaffAccount(c.Writer, c.Request, key)
	c.Redirect(http.StatusFound, "/admin/iniciar-sesion")
}

// RequireAdminAuth protege las rutas del panel de staff — cualquiera
// de los roles de staff pasa esta capa, siempre y cuando tenga sesión
// activa. Úsalo así en main.go:
//
//	admin := router.Group("/admin", handlers.RequireAdminAuth())
//	admin.GET("/base-de-datos", ...)
//
// Además de validar la sesión, deja el rol disponible en el contexto
// (c.Set("staff_role", ...)) para que RequireRole (abajo) y los propios
// handlers puedan leerlo sin volver a tocar la cookie.
func RequireAdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		session := auth.StaffSession(c.Request)
		if session.Values["staff_id"] == nil {
			c.Redirect(http.StatusFound, "/admin/iniciar-sesion")
			c.Abort()
			return
		}
		if role, ok := session.Values["staff_role"].(string); ok {
			c.Set("staff_role", role)
		}
		if id, ok := session.Values["staff_id"].(int64); ok {
			c.Set("staff_id", id)
		}
		if name, ok := session.Values["staff_name"].(string); ok {
			c.Set("staff_name", name)
		}
		if email, ok := session.Values["staff_email"].(string); ok {
			c.Set("staff_email", email)
		}
		c.Next()
	}
}

// RequireRole restringe una ruta a uno o más roles específicos — debe ir
// SIEMPRE después de RequireAdminAuth() en la cadena, nunca solo:
//
//	adminGroup := router.Group("/admin", handlers.RequireAdminAuth())
//	adminGroup.GET("/productos", handlers.RequireRole(handlers.RoleAdmin), adminHandlers.Products)
//
//	apiAdmin := router.Group("/api/admin", handlers.RequireAdminAuth())
//	apiAdmin.GET("/pedidos", handlers.RequireRole(handlers.RoleAdmin, handlers.RoleReceptionist), adminHandlers.ListOrders)
//
// Si alguien con un rol no autorizado intenta entrar directo por URL
// (sin que el sidebar le muestre el link), esto lo corta con 403 —
// nunca confíes solo en que el frontend oculte el botón.
func RequireRole(allowed ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, _ := c.Get("staff_role")
		role, _ := raw.(string)

		for _, r := range allowed {
			if role == r {
				c.Next()
				return
			}
		}

		if c.GetHeader("Accept") == "application/json" || len(c.Request.Header.Get("X-Requested-With")) > 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "No tienes permiso para esto."})
		} else if c.Request.Method == http.MethodGet && (c.GetHeader("Sec-Fetch-Mode") == "navigate" || strings.Contains(c.GetHeader("Accept"), "text/html")) {
			// Abrió un panel de otro rol (p. ej. en esta pestaña cerró la
			// sesión de recepción pero sigue abierta la de optometría):
			// al inicio de sesión, para entrar con la cuenta de ese panel.
			c.Redirect(http.StatusFound, "/admin/iniciar-sesion")
		} else {
			c.String(http.StatusForbidden, "No tienes permiso para acceder a esta sección.")
		}
		c.Abort()
	}
}

func startStaffSession(c *gin.Context, role string, id int64, name string, email string) error {
	// Una cookie por cuenta (ver auth/staff_session.go): así otra pestaña
	// con otra cuenta (aunque sea del mismo rol) no se cierra al iniciar esta.
	session, _ := auth.Store.Get(c.Request, auth.StaffAccountCookieName(role, id))
	// Sesión de staff más corta que la de cliente (8h vs. 7 días) —
	// tiene más privilegios, así que conviene que expire más rápido.
	session.Options.MaxAge = 8 * 60 * 60
	session.Values["staff_id"] = id
	session.Values["staff_name"] = name
	session.Values["staff_email"] = email
	session.Values["staff_role"] = role
	if err := session.Save(c.Request, c.Writer); err != nil {
		return err
	}
	// La cookie de antes (una por rol) si era de esta misma cuenta, ya no
	// se usa (si es de otra cuenta del mismo rol, se deja: es otra pestaña).
	if _, err := c.Request.Cookie(auth.StaffCookieName(role)); err == nil {
		if old, _ := auth.Store.Get(c.Request, auth.StaffCookieName(role)); auth.StaffAccountKey(old) == role+":"+strconv.FormatInt(id, 10) {
			old.Options.MaxAge = -1
			old.Save(c.Request, c.Writer)
		}
	}
	// La cookie vieja (una sola para todos) ya no se usa.
	if _, err := c.Request.Cookie(auth.AdminSessionName); err == nil {
		old, _ := auth.Store.Get(c.Request, auth.AdminSessionName)
		old.Options.MaxAge = -1
		old.Save(c.Request, c.Writer)
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: auth.LastStaffRoleCookie, Value: role, Path: "/", MaxAge: 8 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	acct := url.QueryEscape(role + ":" + strconv.FormatInt(id, 10))
	http.SetCookie(c.Writer, &http.Cookie{Name: auth.LastStaffAccountCookie, Value: acct, Path: "/", MaxAge: 8 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	// La pestaña que inicia sesión ya queda con esta cuenta (staff-tab.js
	// la lee y la guarda en su sessionStorage).
	http.SetCookie(c.Writer, &http.Cookie{Name: auth.StaffTabCookie, Value: acct, Path: "/", MaxAge: 8 * 60 * 60, SameSite: http.SameSiteLaxMode})
	return nil
}

// roleLabel traduce el rol interno (en inglés, usado en el código y
// las rutas) a la etiqueta en español que se muestra en el userbar.
func roleLabel(role string) string {
	switch role {
	case RoleAdmin:
		return "Administrador"
	case RoleReceptionist:
		return "Recepción"
	case RoleOptometrist:
		return "Optometrista"
	case RoleEmployee:
		return "Empleado"
	case RoleInventario:
		return "Inventario"
	case RoleBlogger:
		return "Blog"
	case RoleLaboratorio:
		return "Laboratorio"
	case RoleAuxAdmin:
		return "Auxiliar administrativo"
	default:
		return role
	}
}

// staffInitialsOf saca las iniciales (hasta 2 letras) de un nombre para
// el avatar circular del userbar de staff — "Dra. Barbara López" -> "BL".
// Nombre propio (no "initialsOf" a secas) para no chocar con la función
// homónima que ya tienes en user_context.go para el lado de cliente.
func staffInitialsOf(name string) string {
	words := strings.Fields(name)
	out := ""
	for _, w := range words {
		// Salta partículas cortas tipo "de", "la" o títulos con punto
		// como "Dr."/"Dra." para que las iniciales sean de nombre real.
		clean := strings.TrimRight(w, ".")
		if len(clean) <= 3 && (strings.EqualFold(clean, "dr") || strings.EqualFold(clean, "dra") || strings.EqualFold(clean, "de") || strings.EqualFold(clean, "la") || strings.EqualFold(clean, "el")) {
			continue
		}
		r := []rune(clean)
		if len(r) > 0 {
			out += strings.ToUpper(string(r[0]))
		}
		if len(out) >= 2 {
			break
		}
	}
	if out == "" && len(words) > 0 {
		r := []rune(words[0])
		if len(r) > 0 {
			out = strings.ToUpper(string(r[0]))
		}
	}
	return out
}

// WithStaff agrega el nombre, rol, correo e iniciales de la cuenta de
// staff logueada (admin/recepción/optometría/empleado) a los datos que
// le pasas a una plantilla — así el userbar puede mostrar quién es de
// verdad en vez de un texto fijo. Úsalo en vez de armar el gin.H a
// mano en cada ruta:
//
//	c.HTML(http.StatusOK, "historial-clinico.html", handlers.WithStaff(c, gin.H{
//	    "ActivePage": "optometrist-historial",
//	}))
func WithStaff(c *gin.Context, data gin.H) gin.H {
	if data == nil {
		data = gin.H{}
	}
	nameVal, _ := c.Get("staff_name")
	name, _ := nameVal.(string)
	roleVal, _ := c.Get("staff_role")
	role, _ := roleVal.(string)
	emailVal, _ := c.Get("staff_email")
	email, _ := emailVal.(string)

	data["StaffName"] = name
	data["StaffRole"] = roleLabel(role)
	// Rol interno ("admin", "employee", …) para que sidebar/userbar
	// decidan qué links mostrar sin comparar contra la etiqueta en español.
	data["StaffRoleKey"] = role
	// Llave única "rol:id" (los ids se repiten entre tablas de staff) —
	// el chat la usa para saber cuáles mensajes son tuyos.
	if idVal, ok := c.Get("staff_id"); ok {
		if id, ok := idVal.(int64); ok {
			data["StaffKey"] = role + ":" + strconv.FormatInt(id, 10)
			// Sucursal de la cuenta (el userbar la muestra). Solo las
			// cuentas del equipo la tienen.
			if models.RolTieneSucursal(role) {
				data["StaffSucursal"] = models.SucursalLabel(models.StaffSucursal(role, id))
			}
		}
	}
	data["StaffEmail"] = email
	data["StaffInitials"] = staffInitialsOf(name)
	return data
}
