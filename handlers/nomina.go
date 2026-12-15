package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"avante-optics/models"
	"avante-optics/storage"

	"github.com/gin-gonic/gin"
)

// NÓMINA — admin y auxiliar administrativo.
// Por ahora: trabajadores (de Admin → Trabajadores) con su sueldo bruto y
// neto capturados a mano, y "Conocimiento": documentos de referencia de
// donde salen las reglas (p. ej. la Ley Federal del Trabajo).

const nominaDocMax = 30 << 20 // 30 MB

// Tipos de documento que se aceptan (por su contenido, no solo el nombre).
var nominaDocTipos = map[string]string{
	".pdf":  "application/pdf",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".doc":  "application/msword",
	".xls":  "application/vnd.ms-excel",
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".txt":  "text/plain; charset=utf-8",
}

func nominaDocExt(name string, b []byte) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	switch {
	case bytes.HasPrefix(b, []byte("%PDF")):
		return ".pdf"
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		if ext == ".docx" || ext == ".xlsx" {
			return ext
		}
	case bytes.HasPrefix(b, []byte{0xD0, 0xCF, 0x11, 0xE0}):
		if ext == ".doc" || ext == ".xls" {
			return ext
		}
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return ".jpg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return ".png"
	case len(b) > 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return ".webp"
	}
	if ext == ".txt" && !bytes.Contains(b, []byte{0}) {
		return ".txt"
	}
	return ""
}

func staffNameOf(c *gin.Context) string {
	if v, ok := c.Get("staff_name"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// AdminNominaPage — GET /admin/nomina
func AdminNominaPage(c *gin.Context) {
	c.HTML(http.StatusOK, "nomina-admin.html", WithStaff(c, gin.H{"ActivePage": "admin-nomina"}))
}

// AdminNominaList — GET /api/admin/nomina
func AdminNominaList(c *gin.Context) {
	list, err := models.ListNomina()
	if err != nil {
		log.Printf("nómina: lista: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cargar la nómina."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list, "sucursales": models.Sucursales})
}

// AdminNominaSueldo — PUT /api/admin/nomina/sueldo/:role/:id {bruto, neto}
// (null o vacío = sin capturar).
func AdminNominaSueldo(c *gin.Context) {
	role := c.Param("role")
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if !models.NominaRolValido(role) || id <= 0 || !models.StaffExiste(role, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese trabajador ya no existe."})
		return
	}
	var body struct {
		Bruto *float64 `json:"bruto"`
		Neto  *float64 `json:"neto"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Revisa las cantidades."})
		return
	}
	for _, v := range []*float64{body.Bruto, body.Neto} {
		if v != nil && (*v < 0 || *v > 10000000 || math.IsNaN(*v)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Las cantidades deben ser entre $0 y $10,000,000."})
			return
		}
	}
	round := func(v *float64) *float64 {
		if v == nil {
			return nil
		}
		x := math.Round(*v*100) / 100
		return &x
	}
	body.Bruto, body.Neto = round(body.Bruto), round(body.Neto)
	if body.Bruto != nil && body.Neto != nil && *body.Neto > *body.Bruto {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El sueldo neto no puede ser mayor que el bruto."})
		return
	}
	if err := models.SetNominaSueldo(role, id, body.Bruto, body.Neto, staffNameOf(c)); err != nil {
		log.Printf("nómina: guardar sueldo %s %d: %v", role, id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar el sueldo."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "bruto": body.Bruto, "neto": body.Neto, "updated_by": staffNameOf(c)})
}

/* ---------------- Conocimiento ---------------- */

// AdminNominaDocs — GET /api/admin/nomina/docs
func AdminNominaDocs(c *gin.Context) {
	list, err := models.ListNominaDocs()
	if err != nil {
		log.Printf("nómina: documentos: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar los documentos."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list, "storage": storage.Ready()})
}

// AdminNominaDocUpload — POST /api/admin/nomina/docs (multipart: archivo, titulo, descripcion)
func AdminNominaDocUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, nominaDocMax+1<<20)
	if err := c.Request.ParseMultipartForm(nominaDocMax + 1<<20); err != nil {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "El documento pesa más de 30 MB."})
		return
	}
	if !storage.Ready() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "El almacenamiento de archivos no está disponible. Intenta más tarde."})
		return
	}
	file, fh, err := c.Request.FormFile("archivo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Elige el documento que vas a subir."})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, nominaDocMax+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo leer el documento."})
		return
	}
	if len(data) > nominaDocMax {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "El documento pesa más de 30 MB."})
		return
	}
	ext := nominaDocExt(fh.Filename, data)
	if ext == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Sube un PDF, Word, Excel, imagen (JPG, PNG, WEBP) o texto (.txt)."})
		return
	}
	nombre := strings.TrimSpace(filepath.Base(fh.Filename))
	if nombre == "" || nombre == "." {
		nombre = "documento" + ext
	}
	titulo := strings.Join(strings.Fields(c.PostForm("titulo")), " ")
	if titulo == "" {
		titulo = strings.TrimSuffix(nombre, filepath.Ext(nombre))
	}
	desc := strings.TrimSpace(c.PostForm("descripcion"))
	if len([]rune(titulo)) > 200 {
		titulo = string([]rune(titulo)[:200])
	}
	if len([]rune(desc)) > 1000 {
		desc = string([]rune(desc)[:1000])
	}

	key := fmt.Sprintf("nomina/docs/%s-%s%s", time.Now().Format("20060102-150405"), randHex(6), ext)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	if err := storage.UploadObject(ctx, key, bytes.NewReader(data), int64(len(data)), nominaDocTipos[ext]); err != nil {
		log.Printf("nómina: subir documento: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo subir el documento. Intenta de nuevo."})
		return
	}
	d, err := models.CreateNominaDoc(models.NominaDoc{
		Titulo: titulo, Descripcion: desc, FileKey: key, FileNombre: nombre,
		FileTipo: nominaDocTipos[ext], FileSize: int64(len(data)), SubidoPor: staffNameOf(c),
	})
	if err != nil {
		log.Printf("nómina: guardar documento: %v", err)
		storage.DeleteObject(context.Background(), key)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar el documento."})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"ok": true, "item": d})
}

func nominaDocID(c *gin.Context) (int64, bool) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Documento inválido."})
		return 0, false
	}
	return id, true
}

// AdminNominaDocUpdate — PATCH /api/admin/nomina/docs/:id {titulo, descripcion}
func AdminNominaDocUpdate(c *gin.Context) {
	id, ok := nominaDocID(c)
	if !ok {
		return
	}
	var body struct {
		Titulo      string `json:"titulo"`
		Descripcion string `json:"descripcion"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos."})
		return
	}
	titulo := strings.Join(strings.Fields(body.Titulo), " ")
	if titulo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el título del documento."})
		return
	}
	if len([]rune(titulo)) > 200 {
		titulo = string([]rune(titulo)[:200])
	}
	desc := strings.TrimSpace(body.Descripcion)
	if len([]rune(desc)) > 1000 {
		desc = string([]rune(desc)[:1000])
	}
	if err := models.UpdateNominaDoc(id, titulo, desc); err != nil {
		if errors.Is(err, models.ErrNominaDocNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "El documento ya no existe."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar."})
		return
	}
	d, _ := models.GetNominaDoc(id)
	c.JSON(http.StatusOK, gin.H{"ok": true, "item": d})
}

// AdminNominaDocDelete — DELETE /api/admin/nomina/docs/:id
func AdminNominaDocDelete(c *gin.Context) {
	id, ok := nominaDocID(c)
	if !ok {
		return
	}
	key, err := models.DeleteNominaDoc(id)
	if err != nil {
		if errors.Is(err, models.ErrNominaDocNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "El documento ya no existe."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo eliminar."})
		return
	}
	if key != "" && storage.Ready() {
		if err := storage.DeleteObject(c.Request.Context(), key); err != nil {
			log.Printf("nómina: borrar archivo %s: %v", key, err)
		}
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// AdminNominaDocFile — GET /admin/nomina/docs/:id (?descargar=1)
func AdminNominaDocFile(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	d, err := models.GetNominaDoc(id)
	if err != nil || !storage.Ready() {
		c.String(http.StatusNotFound, "Documento no disponible.")
		return
	}
	rc, ctype, err := storage.GetObject(c.Request.Context(), d.FileKey)
	if err != nil {
		log.Printf("nómina: leer documento %s: %v", d.FileKey, err)
		c.String(http.StatusNotFound, "Documento no disponible.")
		return
	}
	defer rc.Close()
	if d.FileTipo != "" {
		ctype = d.FileTipo
	}
	disp := "inline"
	// Word/Excel no se ven en el navegador: se descargan.
	if c.Query("descargar") == "1" || !(strings.HasPrefix(ctype, "application/pdf") || strings.HasPrefix(ctype, "image/") || strings.HasPrefix(ctype, "text/plain")) {
		disp = "attachment"
	}
	name := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(d.FileNombre)
	c.Header("Content-Type", ctype)
	c.Header("Content-Disposition", disp+`; filename="`+asciiName(name)+`"; filename*=UTF-8''`+urlPathEscape(name))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Robots-Tag", "noindex, nofollow")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	io.Copy(c.Writer, rc)
}
