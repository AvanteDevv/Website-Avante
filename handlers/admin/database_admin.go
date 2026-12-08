package admin

import (
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"avante-optics/db"
	"avante-optics/handlers"
	"avante-optics/models"
)

// ⚠️ Adjust "avante-optics" in the import above to match the module name
// declared in your go.mod (first line: "module xxxxx").

// userRow es una fila de "Base de datos" (clientes, tabla `users`) o de
// "Trabajadores" (cuentas del equipo: admins, optometrists,
// receptionists, employees).
//
// ID es el id DENTRO DE SU TABLA — un cliente con ID 3 y un admin con
// ID 3 son dos personas distintas. La plantilla manda Role junto con el
// ID (data-role + data-user-id) para que el menú de la fila llame a la
// tabla correcta.
type userRow struct {
	ID        int64
	Name      string
	Email     string
	Phone     string
	CreatedAt time.Time
	Role      string // "cliente" | "admin" | "optometrist" | "receptionist" | "employee"
	Initials  string
	// Sucursal (solo trabajadores): clave y etiqueta.
	Sucursal      string
	SucursalLabel string
	// DividerLabel viene vacío casi siempre. Se llena en la primera fila
	// de cada sección (en Trabajadores, cada sucursal) — la plantilla
	// pinta ahí una fila separadora.
	DividerLabel string
}

// Database — GET /admin/base-de-datos: los CLIENTES registrados (tabla
// `users`), leídos directo de MySQL en cada carga. Las cuentas del
// equipo viven en Trabajadores (/admin/trabajadores).
func Database(c *gin.Context) {
	rows, err := db.DB.Query(`
		SELECT id, name, email, COALESCE(phone, ''), created_at
		FROM users
		ORDER BY created_at DESC
	`)
	if err != nil {
		log.Printf("admin.Database: error querying users: %v", err)
		c.HTML(http.StatusOK, "base-de-datos.html", handlers.WithStaff(c, gin.H{
			"ActivePage": "admin-base-de-datos",
			"DBError":    "No se pudieron cargar los clientes en este momento.",
		}))
		return
	}
	defer rows.Close()

	usuarios := []userRow{}
	var nuevosEsteMes, conTelefono int
	now := time.Now()
	for rows.Next() {
		u := userRow{Role: "cliente"}
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Phone, &u.CreatedAt); err != nil {
			log.Printf("admin.Database: error scanning row: %v", err)
			continue
		}
		u.Initials = initials(u.Name)
		if u.CreatedAt.Year() == now.Year() && u.CreatedAt.Month() == now.Month() {
			nuevosEsteMes++
		}
		if strings.TrimSpace(u.Phone) != "" {
			conTelefono++
		}
		usuarios = append(usuarios, u)
	}

	c.HTML(http.StatusOK, "base-de-datos.html", handlers.WithStaff(c, gin.H{
		"ActivePage":    "admin-base-de-datos",
		"Usuarios":      usuarios,
		"TotalUsuarios": len(usuarios),
		"NuevosEsteMes": nuevosEsteMes,
		"ConTelefono":   conTelefono,
	}))
}

// Trabajadores — GET /admin/trabajadores: las cuentas del equipo
// (administradores, optometría, recepción y empleados) con su sucursal.
func Trabajadores(c *gin.Context) {
	rows, err := db.DB.Query(`
		SELECT id, name, email, created_at, COALESCE(sucursal, 'hermosillo'), 'admin' AS role FROM admins
		UNION ALL
		SELECT id, name, email, created_at, COALESCE(sucursal, 'hermosillo'), 'optometrist' AS role FROM optometrists
		UNION ALL
		SELECT id, name, email, created_at, COALESCE(sucursal, 'hermosillo'), 'receptionist' AS role FROM receptionists
		UNION ALL
		SELECT id, name, email, created_at, COALESCE(sucursal, 'hermosillo'), 'employee' AS role FROM employees
		UNION ALL
		SELECT id, CONVERT(name USING utf8mb4) COLLATE utf8mb4_unicode_ci, CONVERT(email USING utf8mb4) COLLATE utf8mb4_unicode_ci,
			created_at, CONVERT(COALESCE(sucursal, 'hermosillo') USING utf8mb4) COLLATE utf8mb4_unicode_ci, 'auxadmin' AS role FROM aux_admins
	`)
	if err != nil {
		log.Printf("admin.Trabajadores: error querying staff: %v", err)
		c.HTML(http.StatusOK, "trabajadores.html", handlers.WithStaff(c, gin.H{
			"ActivePage": "admin-trabajadores",
			"Sucursales": models.Sucursales,
			"DBError":    "No se pudieron cargar los trabajadores en este momento.",
		}))
		return
	}
	defer rows.Close()

	usuarios := []userRow{}
	porSucursal := map[string]int{}
	for rows.Next() {
		var u userRow
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt, &u.Sucursal, &u.Role); err != nil {
			log.Printf("admin.Trabajadores: error scanning row: %v", err)
			continue
		}
		if !models.SucursalValida(u.Sucursal) {
			u.Sucursal = models.SucursalDefault
		}
		u.SucursalLabel = models.SucursalLabel(u.Sucursal)
		u.Initials = initials(u.Name)
		porSucursal[u.Sucursal]++
		usuarios = append(usuarios, u)
	}

	// Orden: por sucursal (Hermosillo, Nogales, Empalme), luego admins
	// primero y el resto por fecha (más nuevos primero).
	sucOrder := map[string]int{}
	for i, s := range models.Sucursales {
		sucOrder[s.Key] = i
	}
	roleOrder := map[string]int{"admin": 0, "auxadmin": 1, "receptionist": 2, "optometrist": 3, "employee": 4}
	sort.SliceStable(usuarios, func(i, j int) bool {
		a, b := usuarios[i], usuarios[j]
		if sucOrder[a.Sucursal] != sucOrder[b.Sucursal] {
			return sucOrder[a.Sucursal] < sucOrder[b.Sucursal]
		}
		if roleOrder[a.Role] != roleOrder[b.Role] {
			return roleOrder[a.Role] < roleOrder[b.Role]
		}
		return a.CreatedAt.After(b.CreatedAt)
	})
	prev := ""
	for i := range usuarios {
		if usuarios[i].Sucursal != prev {
			usuarios[i].DividerLabel = usuarios[i].SucursalLabel
		}
		prev = usuarios[i].Sucursal
	}

	type sucStat struct {
		Key, Label string
		N          int
	}
	stats := []sucStat{}
	for _, s := range models.Sucursales {
		stats = append(stats, sucStat{s.Key, s.Label, porSucursal[s.Key]})
	}

	c.HTML(http.StatusOK, "trabajadores.html", handlers.WithStaff(c, gin.H{
		"ActivePage":    "admin-trabajadores",
		"Usuarios":      usuarios,
		"TotalUsuarios": len(usuarios),
		"Sucursales":    models.Sucursales,
		"SucStats":      stats,
	}))
}

// initials extracts 1-2 letters from a full name for the row's circular
// avatar — e.g. "MG" for "María González".
func initials(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	parts := strings.Fields(name)
	first := []rune(parts[0])
	if len(parts) == 1 {
		if len(first) >= 2 {
			return strings.ToUpper(string(first[:2]))
		}
		return strings.ToUpper(string(first))
	}
	last := []rune(parts[len(parts)-1])
	return strings.ToUpper(string(first[0]) + string(last[0]))
}
