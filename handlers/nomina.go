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
	"sort"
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

// AdminNominaIngreso — PUT /api/admin/nomina/ingreso/:role/:id {ingreso: "YYYY-MM-DD" | ""}
func AdminNominaIngreso(c *gin.Context) {
	role := c.Param("role")
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if !models.NominaRolValido(role) || id <= 0 || !models.StaffExiste(role, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese trabajador ya no existe."})
		return
	}
	var body struct {
		Ingreso string `json:"ingreso"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Revisa la fecha de ingreso."})
		return
	}
	body.Ingreso = strings.TrimSpace(body.Ingreso)
	if body.Ingreso != "" {
		t, err := time.Parse("2006-01-02", body.Ingreso)
		if err != nil || t.Year() < 1950 || t.After(time.Now().AddDate(1, 0, 0)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Revisa la fecha de ingreso."})
			return
		}
	}
	if err := models.SetNominaIngreso(role, id, body.Ingreso, staffNameOf(c)); err != nil {
		log.Printf("nómina: guardar ingreso %s %d: %v", role, id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar la fecha de ingreso."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "ingreso": body.Ingreso, "updated_by": staffNameOf(c)})
}

func anioParam(s string) int {
	y, _ := strconv.Atoi(s)
	if y < 2000 || y > 2100 {
		y, _ = strconv.Atoi(models.PosToday()[:4])
	}
	return y
}

// AdminNominaAguinaldo — GET /api/admin/nomina/aguinaldo?anio=2026
func AdminNominaAguinaldo(c *gin.Context) {
	r, err := models.ListAguinaldo(anioParam(c.Query("anio")))
	if err != nil {
		log.Printf("nómina: aguinaldo: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo calcular el aguinaldo."})
		return
	}
	c.JSON(http.StatusOK, r)
}

// AdminNominaAguinaldoDias — PUT /api/admin/nomina/aguinaldo/:anio/:role/:id {dias: n | null}
func AdminNominaAguinaldoDias(c *gin.Context) {
	anio := anioParam(c.Param("anio"))
	role := c.Param("role")
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if !models.NominaRolValido(role) || id <= 0 || !models.StaffExiste(role, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ese trabajador ya no existe."})
		return
	}
	var body struct {
		Dias *int `json:"dias"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || (body.Dias != nil && (*body.Dias < 0 || *body.Dias > 366)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Los días trabajados van de 0 a 365."})
		return
	}
	if err := models.SetAguinaldoDias(anio, role, id, body.Dias, staffNameOf(c)); err != nil {
		log.Printf("nómina: días de aguinaldo %s %d: %v", role, id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron guardar los días."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

/* ---------------- Dashboard · Administración ---------------- */

type dashGrupo struct {
	Label     string  `json:"label"`
	N         int     `json:"n"`
	Bruto     float64 `json:"bruto"`
	Neto      float64 `json:"neto"`
	Aguinaldo float64 `json:"aguinaldo"`
}

// AdminDashboardAdministracion — GET /api/admin/dashboard/administracion?anio=
// Nómina (hoy) y aguinaldo del año, para la pestaña Administración del
// Dashboard (admin) y el Dashboard del auxiliar administrativo.
func AdminDashboardAdministracion(c *gin.Context) {
	anio := anioParam(c.Query("anio"))
	staff, err := models.ListNomina()
	if err != nil {
		log.Printf("dashboard administración: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cargar."})
		return
	}
	ag, err := models.ListAguinaldo(anio)
	if err != nil {
		log.Printf("dashboard administración: aguinaldo: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cargar."})
		return
	}
	var bruto, neto, reten float64
	conSueldo, sinSueldo, sinIngreso := 0, 0, 0
	porSuc, porRol := map[string]*dashGrupo{}, map[string]*dashGrupo{}
	sucOrden, rolOrden := []string{}, []string{}
	grupo := func(m map[string]*dashGrupo, orden *[]string, k, label string) *dashGrupo {
		if m[k] == nil {
			m[k] = &dashGrupo{Label: label}
			*orden = append(*orden, k)
		}
		return m[k]
	}
	for _, s := range staff {
		gs := grupo(porSuc, &sucOrden, s.Sucursal, s.SucursalLabel)
		gr := grupo(porRol, &rolOrden, s.Role, s.RoleLabel)
		gs.N++
		gr.N++
		if s.Bruto != nil {
			conSueldo++
			bruto += *s.Bruto
			gs.Bruto += *s.Bruto
			gr.Bruto += *s.Bruto
		} else {
			sinSueldo++
		}
		if s.Neto != nil {
			neto += *s.Neto
			gs.Neto += *s.Neto
			gr.Neto += *s.Neto
		}
		// Retenciones: solo de quien tiene bruto y neto capturados.
		if s.Bruto != nil && s.Neto != nil {
			reten += *s.Bruto - *s.Neto
		}
		if s.Ingreso == "" {
			sinIngreso++
		}
	}
	proporcional := 0
	type agTop struct {
		Name      string  `json:"name"`
		Sucursal  string  `json:"sucursal"`
		Dias      int     `json:"dias"`
		Aguinaldo float64 `json:"aguinaldo"`
	}
	top := []agTop{}
	for _, a := range ag.Items {
		if a.Aguinaldo == nil {
			continue
		}
		grupo(porSuc, &sucOrden, a.Sucursal, a.SucursalLabel).Aguinaldo += *a.Aguinaldo
		grupo(porRol, &rolOrden, a.Role, a.RoleLabel).Aguinaldo += *a.Aguinaldo
		if a.Dias < 365 {
			proporcional++
		}
		top = append(top, agTop{a.Name, a.SucursalLabel, a.Dias, *a.Aguinaldo})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Aguinaldo > top[j].Aguinaldo })
	lista := func(m map[string]*dashGrupo, orden []string) []dashGrupo {
		out := make([]dashGrupo, 0, len(orden))
		for _, k := range orden {
			out = append(out, *m[k])
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Bruto > out[j].Bruto })
		return out
	}
	prom := 0.0
	if ag.ConMonto > 0 {
		prom = math.Round(ag.Total/float64(ag.ConMonto)*100) / 100
	}
	c.JSON(http.StatusOK, gin.H{
		"anio":            anio,
		"trabajadores":    len(staff),
		"con_sueldo":      conSueldo,
		"sin_sueldo":      sinSueldo,
		"sin_ingreso":     sinIngreso,
		"bruto":           math.Round(bruto*100) / 100,
		"neto":            math.Round(neto*100) / 100,
		"retenciones":     math.Round(reten*100) / 100,
		"aguinaldo":       ag.Total,
		"aguinaldo_prom":  prom,
		"aguinaldo_n":     ag.ConMonto,
		"proporcional":    proporcional,
		"por_sucursal":    lista(porSuc, sucOrden),
		"por_puesto":      lista(porRol, rolOrden),
		"aguinaldo_lista": top,
	})
}
