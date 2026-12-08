package handlers

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"avante-optics/models"
)

// LOGO DEL PANEL — el admin lo cambia en /admin/configuracion y se ve en el
// sidebar de todos los roles del panel (admin, recepción, optometrista,
// laboratorio, inventario, empleado) y en el inicio de sesión del panel.
// El navbar del sitio público no lo usa: ese se maneja desde Elementor.
//   - GET    /marca/logo-panel                  (público; si no hay, el de siempre)
//   - GET    /api/admin/configuracion/logo      {personalizado, updated_at}
//   - POST   /api/admin/configuracion/logo      (multipart "logo": PNG/JPG/WEBP ≤ 2 MB)
//   - DELETE /api/admin/configuracion/logo      (vuelve al logo de siempre)

const (
	logoPanelClave   = "logo-panel"
	logoPanelDefault = "static/images/avante-logo.png"
	logoMaxBytes     = 2 << 20
)

// Caché en memoria: el logo se pide en cada página del panel.
var logoCache = struct {
	sync.RWMutex
	asset   *models.MarcaAsset
	etag    string
	loaded  time.Time
	missing bool
}{}

const logoCacheTTL = 60 * time.Second // por si hay varias instancias

func logoPanelActual() (*models.MarcaAsset, string) {
	logoCache.RLock()
	if !logoCache.loaded.IsZero() && time.Since(logoCache.loaded) < logoCacheTTL {
		a, e := logoCache.asset, logoCache.etag
		logoCache.RUnlock()
		return a, e
	}
	logoCache.RUnlock()

	a, err := models.GetMarcaAsset(logoPanelClave)
	if err != nil {
		log.Printf("marca: leer logo: %v", err)
	}
	etag := ""
	if a != nil {
		h := sha1.Sum(a.Data)
		etag = `"` + hex.EncodeToString(h[:8]) + `"`
	}
	logoCache.Lock()
	logoCache.asset, logoCache.etag, logoCache.loaded = a, etag, time.Now()
	logoCache.Unlock()
	return a, etag
}

func logoCacheReset() {
	logoCache.Lock()
	logoCache.loaded = time.Time{}
	logoCache.Unlock()
}

// LogoPanel — GET /marca/logo-panel
func LogoPanel(c *gin.Context) {
	a, etag := logoPanelActual()
	// no-cache: el navegador lo guarda, pero pregunta (304) para enterarse
	// en cuanto el admin lo cambia.
	c.Header("Cache-Control", "public, no-cache")
	if a == nil {
		c.File(logoPanelDefault)
		return
	}
	c.Header("ETag", etag)
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, a.Tipo, a.Data)
}

// logoTipo revisa los primeros bytes (no se confía en la extensión).
// Sin SVG a propósito: puede llevar scripts.
func logoTipo(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case len(b) > 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// AdminGetLogo — GET /api/admin/configuracion/logo
func AdminGetLogo(c *gin.Context) {
	a, _ := logoPanelActual()
	out := gin.H{"personalizado": a != nil}
	if a != nil {
		out["updated_at"] = a.UpdatedAt.Format(time.RFC3339)
	}
	c.JSON(http.StatusOK, out)
}

// AdminSubirLogo — POST /api/admin/configuracion/logo (multipart "logo")
func AdminSubirLogo(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, logoMaxBytes+256<<10)
	file, _, err := c.Request.FormFile("logo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige una imagen PNG, JPG o WEBP de máximo 2 MB."})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, logoMaxBytes+1))
	if err != nil || len(data) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo leer la imagen."})
		return
	}
	if len(data) > logoMaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "La imagen pesa más de 2 MB."})
		return
	}
	tipo := logoTipo(data)
	if tipo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "La imagen debe ser PNG, JPG o WEBP."})
		return
	}
	if err := models.SaveMarcaAsset(logoPanelClave, tipo, data, c.GetString("staff_email")); err != nil {
		log.Printf("marca: guardar logo: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar el logo."})
		return
	}
	logoCacheReset()
	c.JSON(http.StatusOK, gin.H{"ok": true, "personalizado": true})
}

// AdminBorrarLogo — DELETE /api/admin/configuracion/logo
func AdminBorrarLogo(c *gin.Context) {
	if err := models.DeleteMarcaAsset(logoPanelClave); err != nil {
		log.Printf("marca: borrar logo: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo restaurar el logo."})
		return
	}
	logoCacheReset()
	c.JSON(http.StatusOK, gin.H{"ok": true, "personalizado": false})
}
