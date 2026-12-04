package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"avante-optics/mailer"
	"avante-optics/models"
	"avante-optics/storage"
)

// BOLSA DE TRABAJO — detalle de la vacante y postulaciones por correo.
//   - Pública: GET  /bolsa-de-trabajo/:slug               (detalle + formulario)
//              POST /api/bolsa-de-trabajo/:id/postular    (multipart con el CV)
//   - Admin:   GET    /api/admin/postulaciones
//              PATCH  /api/admin/postulaciones/:id/estado {estado}
//              DELETE /api/admin/postulaciones/:id
//              GET    /admin/postulaciones/:id/cv          (ver / descargar el CV)
//
// El CV se guarda en el bucket (postulaciones/…) y además llega adjunto al
// correo de la óptica: BOLSA_EMAIL (uno o varios separados por coma) o, si
// no está, la misma cuenta que envía (SMTP_USER).

const cvMaxBytes = 5 << 20 // 5 MB

// Tipos de CV aceptados: extensión → content-type.
var cvTipos = map[string]string{
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
}

// cvFirmaOK revisa los primeros bytes para que no suban otra cosa renombrada.
func cvFirmaOK(ext string, head []byte) bool {
	switch ext {
	case ".pdf":
		return bytes.HasPrefix(head, []byte("%PDF"))
	case ".docx":
		return bytes.HasPrefix(head, []byte("PK\x03\x04"))
	case ".doc":
		return bytes.HasPrefix(head, []byte{0xD0, 0xCF, 0x11, 0xE0})
	}
	return false
}

// vacanteDeSlug: "12-optometrista" → 12
func vacanteDeSlug(s string) int64 {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	id, _ := strconv.ParseInt(s[:end], 10, 64)
	return id
}

// VacanteDetalle — GET /bolsa-de-trabajo/:slug (pública)
func VacanteDetalle(c *gin.Context) {
	id := vacanteDeSlug(c.Param("slug"))
	v, err := models.GetVacante(id)
	if err != nil || !v.Publicada {
		if err != nil && !errors.Is(err, models.ErrVacanteNotFound) {
			log.Printf("bolsa de trabajo: vacante %d: %v", id, err)
		}
		c.Redirect(http.StatusFound, "/bolsa-de-trabajo?cerrada=1")
		return
	}
	// Si cambiaron el título, la URL vieja lleva a la nueva.
	if want := v.URL(); c.Request.URL.Path != want {
		c.Redirect(http.StatusMovedPermanently, want)
		return
	}
	c.HTML(http.StatusOK, "bolsa-vacante.html", WithUser(c, gin.H{
		"ActivePage": "bolsa-de-trabajo",
		"V":          v,
	}))
}

/* ---------------- límite de envíos por IP ---------------- */

var postLimit = struct {
	sync.Mutex
	hits map[string][]time.Time
}{hits: map[string][]time.Time{}}

// postPermitido: hasta 5 postulaciones por hora desde la misma IP.
func postPermitido(ip string) bool {
	postLimit.Lock()
	defer postLimit.Unlock()
	now := time.Now()
	keep := postLimit.hits[ip][:0]
	for _, t := range postLimit.hits[ip] {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	if len(keep) >= 5 {
		postLimit.hits[ip] = keep
		return false
	}
	postLimit.hits[ip] = append(keep, now)
	if len(postLimit.hits) > 5000 { // que no crezca sin fin
		for k, v := range postLimit.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Hour {
				delete(postLimit.hits, k)
			}
		}
	}
	return true
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// PostularVacante — POST /api/bolsa-de-trabajo/:id/postular (multipart)
// Campos: nombre, correo, telefono, mensaje, cv (archivo), website (trampa para bots).
func PostularVacante(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	v, err := models.GetVacante(id)
	if err != nil || !v.Publicada {
		c.JSON(http.StatusNotFound, gin.H{"error": "Esta vacante ya no está disponible."})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, cvMaxBytes+512<<10)
	if err := c.Request.ParseMultipartForm(cvMaxBytes + 512<<10); err != nil {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Tu CV pesa más de 5 MB. Sube uno más ligero."})
		return
	}
	// Trampa para bots: un campo oculto que una persona nunca llena.
	if strings.TrimSpace(c.PostForm("website")) != "" {
		c.JSON(http.StatusOK, gin.H{"ok": true})
		return
	}
	in := models.PostulacionInput{
		Nombre:   c.PostForm("nombre"),
		Correo:   c.PostForm("correo"),
		Telefono: c.PostForm("telefono"),
		Mensaje:  c.PostForm("mensaje"),
	}
	if msg := in.Limpiar(); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}

	file, fh, err := c.Request.FormFile("cv")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Adjunta tu CV (PDF o Word)."})
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	ctype, okExt := cvTipos[ext]
	if !okExt {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El CV debe ser PDF o Word (.pdf, .doc, .docx)."})
		return
	}
	if fh.Size > cvMaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Tu CV pesa más de 5 MB. Sube uno más ligero."})
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, cvMaxBytes+1))
	if err != nil || len(data) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo leer tu CV. Intenta de nuevo."})
		return
	}
	if len(data) > cvMaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Tu CV pesa más de 5 MB. Sube uno más ligero."})
		return
	}
	if !cvFirmaOK(ext, data) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El archivo no parece un PDF o Word válido."})
		return
	}
	if !postPermitido(c.ClientIP()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Ya recibimos varias postulaciones desde aquí. Intenta más tarde."})
		return
	}

	// Nombre del archivo que ve el admin: "CV - Nombre Apellido.pdf"
	cvNombre := "CV - " + strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < 32 {
			return -1
		}
		return r
	}, in.Nombre) + ext

	// 1) Bucket (para verlo desde el panel).
	cvKey := ""
	if storage.Ready() {
		key := fmt.Sprintf("postulaciones/%d/%s-%s%s", v.ID, time.Now().Format("20060102-150405"), randHex(6), ext)
		ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
		if err := storage.UploadObject(ctx, key, bytes.NewReader(data), int64(len(data)), ctype); err != nil {
			log.Printf("postulaciones: subir CV: %v", err)
		} else {
			cvKey = key
		}
		cancel()
	}
	canal := "correo"
	if c.PostForm("canal") == "whatsapp" {
		canal = "whatsapp"
	}
	// Por WhatsApp el CV va como enlace: sin bucket no hay enlace.
	if canal == "whatsapp" && cvKey == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Por ahora no pudimos subir tu CV. Intenta enviarlo por correo."})
		return
	}
	cvToken := ""
	if cvKey != "" {
		cvToken = randHex(16)
	}
	// Sin bucket ni correo no hay forma de que les llegue: mejor avisar.
	if cvKey == "" && !mailer.Enabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Por ahora no pudimos recibir tu postulación. Intenta por WhatsApp."})
		return
	}

	// 2) Base de datos (panel del admin).
	p, err := models.CreatePostulacion(v, in, canal, cvKey, cvNombre, ctype, cvToken, int64(len(data)))
	if err != nil {
		log.Printf("postulaciones: guardar: %v", err)
		if cvKey != "" {
			storage.DeleteObject(context.Background(), cvKey)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo enviar tu postulación. Intenta de nuevo."})
		return
	}

	// 3a) Por WhatsApp: el mensaje ya trae sus datos y el enlace a su CV.
	if canal == "whatsapp" {
		msg := "Hola, soy " + p.Nombre + ". Me quiero postular a la vacante de " + v.Titulo + " (" + v.SucursalLabel + ").\n\n" +
			"Correo: " + p.Correo + "\nTeléfono: " + p.Telefono + "\n"
		if strings.TrimSpace(p.Mensaje) != "" {
			msg += "\n" + p.Mensaje + "\n"
		}
		msg += "\nMi CV: " + baseURL(c) + "/cv/" + cvToken
		c.JSON(http.StatusCreated, gin.H{"ok": true, "wa_url": waURL(v.WhatsAppNumero(), msg)})
		return
	}

	// 3b) Por correo (en segundo plano para no hacer esperar a la persona).
	panelURL := baseURL(c) + "/admin/vacantes#postulaciones"
	vacURL := baseURL(c) + v.URL()
	go enviarPostulacion(*v, *p, cvNombre, ctype, data, panelURL, vacURL)

	c.JSON(http.StatusCreated, gin.H{"ok": true})
}

func waURL(num, msg string) string {
	return "https://wa.me/" + num + "?text=" + strings.ReplaceAll(url.QueryEscape(msg), "+", "%20")
}

// CVPublico — GET /cv/:token  (el enlace del CV que va en el WhatsApp)
func CVPublico(c *gin.Context) {
	p, err := models.GetPostulacionPorToken(c.Param("token"))
	if err != nil || p.CVKey == "" {
		c.String(http.StatusNotFound, "Este CV ya no está disponible.")
		return
	}
	servirCV(c, p)
}

func baseURL(c *gin.Context) string {
	scheme := "https"
	if c.Request.TLS == nil && c.GetHeader("X-Forwarded-Proto") != "https" && strings.HasPrefix(c.Request.Host, "localhost") {
		scheme = "http"
	}
	return scheme + "://" + c.Request.Host
}

// bolsaDestinos: a qué correos llega cada postulación: los de
// Configurar postulaciones (admin); si no hay, BOLSA_EMAIL; si no, la
// cuenta que envía (SMTP_USER).
func bolsaDestinos() []string {
	if c := models.GetBolsaConfig(); len(c.Correos) > 0 {
		return c.Correos
	}
	out := []string{}
	for _, a := range strings.Split(os.Getenv("BOLSA_EMAIL"), ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		if f := mailer.From(); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func enviarPostulacion(v models.Vacante, p models.Postulacion, cvNombre, ctype string, cv []byte, panelURL, vacURL string) {
	if !mailer.Enabled() {
		return
	}
	e := html.EscapeString
	fila := func(k, val string) string {
		return `<tr><td style="padding:6px 0;color:#6670A6;font-size:13px;width:110px;vertical-align:top;">` + k +
			`</td><td style="padding:6px 0;font-size:14px;font-weight:bold;color:#0A0E38;">` + val + `</td></tr>`
	}
	msg := ""
	if strings.TrimSpace(p.Mensaje) != "" {
		msg = `<tr><td style="padding:4px 28px 6px;font-size:13px;color:#6670A6;">Mensaje</td></tr>
<tr><td style="padding:0 28px 18px;"><div style="background:#F5F7FF;border:1px solid #DDE3FA;border-radius:12px;padding:12px 14px;font-size:14px;line-height:1.55;color:#0A0E38;white-space:pre-wrap;">` + e(p.Mensaje) + `</div></td></tr>`
	}
	body := `<!DOCTYPE html><html lang="es"><body style="margin:0;background:#F5F7FF;font-family:Arial,Helvetica,sans-serif;color:#0A0E38;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:32px 16px;"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border:1px solid #DDE3FA;border-radius:20px;">
<tr><td style="background:#041cff;border-radius:20px 20px 0 0;padding:22px 28px;color:#ffffff;font-size:18px;font-weight:bold;">Nueva postulación</td></tr>
<tr><td style="padding:24px 28px 6px;font-size:15px;line-height:1.5;">Alguien se postuló a <b>` + e(v.Titulo) + `</b> (` + e(v.SucursalLabel) + `). Su CV va adjunto.</td></tr>
<tr><td style="padding:8px 28px 14px;"><table role="presentation" width="100%" cellpadding="0" cellspacing="0">` +
		fila("Nombre", e(p.Nombre)) +
		fila("Correo", `<a href="mailto:`+e(p.Correo)+`" style="color:#041cff;">`+e(p.Correo)+`</a>`) +
		fila("Teléfono", `<a href="tel:`+e(p.Telefono)+`" style="color:#041cff;">`+e(p.Telefono)+`</a>`) +
		fila("Vacante", `<a href="`+e(vacURL)+`" style="color:#041cff;">`+e(v.Titulo)+`</a>`) +
		`</table></td></tr>` + msg + `
<tr><td style="padding:0 28px 28px;"><a href="` + e(panelURL) + `" style="display:inline-block;background:#041cff;color:#ffffff;text-decoration:none;font-size:14px;font-weight:bold;padding:12px 22px;border-radius:100px;">Ver en el panel</a></td></tr>
</table>
<p style="font-size:11px;color:#6670A6;margin-top:16px;">Responde a este correo para escribirle directo a ` + e(p.Nombre) + `.</p>
</td></tr></table></body></html>`

	to := bolsaDestinos()
	if len(to) > 0 {
		err := mailer.SendWithAttachmentsReplyTo(to, nil, p.Correo,
			"Postulación: "+v.Titulo+" — "+p.Nombre, body,
			[]mailer.Attachment{{Name: cvNombre, Type: ctype, Data: cv}})
		if err != nil {
			log.Printf("postulaciones: correo a la óptica (%d): %v", p.ID, err)
		} else {
			models.MarcarPostulacionCorreo(p.ID)
		}
	}

	// Confirmación para la persona que se postuló.
	conf := `<!DOCTYPE html><html lang="es"><body style="margin:0;background:#F5F7FF;font-family:Arial,Helvetica,sans-serif;color:#0A0E38;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:32px 16px;"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:460px;background:#ffffff;border:1px solid #DDE3FA;border-radius:20px;">
<tr><td style="background:#041cff;border-radius:20px 20px 0 0;padding:22px 28px;color:#ffffff;font-size:18px;font-weight:bold;">Avante Optics</td></tr>
<tr><td style="padding:28px 28px 30px;font-size:15px;line-height:1.6;">Hola, ` + e(p.Nombre) + `:<br><br>Recibimos tu postulación para <b>` + e(v.Titulo) + `</b> en ` + e(v.SucursalLabel) + `. Nuestro equipo revisará tu CV y, si tu perfil coincide, te contactaremos por correo o al ` + e(p.Telefono) + `.<br><br>¡Gracias por tu interés en trabajar con nosotros!</td></tr>
</table>
<p style="font-size:11px;color:#6670A6;margin-top:16px;">Avante Optics · Hermosillo, Sonora</p>
</td></tr></table></body></html>`
	if err := mailer.Send(p.Correo, "Recibimos tu postulación — "+v.Titulo, conf); err != nil {
		log.Printf("postulaciones: confirmación a %s: %v", p.Correo, err)
	}
}

/* ---------------- admin ---------------- */

// AdminListPostulaciones — GET /api/admin/postulaciones
func AdminListPostulaciones(c *gin.Context) {
	list, err := models.ListPostulaciones()
	if err != nil {
		log.Printf("postulaciones: listar: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar las postulaciones."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list, "estados": models.PostulacionEstados})
}

func postulacionID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Postulación no válida."})
		return 0, false
	}
	return id, true
}

// AdminPostulacionEstado — PATCH /api/admin/postulaciones/:id/estado {estado}
func AdminPostulacionEstado(c *gin.Context) {
	id, ok := postulacionID(c)
	if !ok {
		return
	}
	var body struct {
		Estado string `json:"estado"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos no válidos."})
		return
	}
	if err := models.SetPostulacionEstado(id, body.Estado); err != nil {
		if errors.Is(err, models.ErrPostulacionNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "La postulación ya no existe."})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo cambiar el estado."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// AdminDeletePostulacion — DELETE /api/admin/postulaciones/:id
func AdminDeletePostulacion(c *gin.Context) {
	id, ok := postulacionID(c)
	if !ok {
		return
	}
	key, err := models.DeletePostulacion(id)
	if err != nil {
		if errors.Is(err, models.ErrPostulacionNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "La postulación ya no existe."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo eliminar."})
		return
	}
	if key != "" && storage.Ready() {
		if err := storage.DeleteObject(c.Request.Context(), key); err != nil {
			log.Printf("postulaciones: borrar CV %s: %v", key, err)
		}
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// AdminPostulacionCV — GET /admin/postulaciones/:id/cv (?descargar=1)
func AdminPostulacionCV(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	p, err := models.GetPostulacion(id)
	if err != nil || p.CVKey == "" {
		c.String(http.StatusNotFound, "CV no disponible.")
		return
	}
	servirCV(c, p)
}

func servirCV(c *gin.Context, p *models.Postulacion) {
	if !storage.Ready() {
		c.String(http.StatusNotFound, "CV no disponible.")
		return
	}
	rc, ctype, err := storage.GetObject(c.Request.Context(), p.CVKey)
	if err != nil {
		log.Printf("postulaciones: leer CV %s: %v", p.CVKey, err)
		c.String(http.StatusNotFound, "CV no disponible.")
		return
	}
	defer rc.Close()
	if p.CVTipo != "" {
		ctype = p.CVTipo
	}
	disp := "inline"
	if c.Query("descargar") == "1" || ctype != "application/pdf" {
		disp = "attachment"
	}
	name := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(p.CVNombre)
	c.Header("Content-Type", ctype)
	c.Header("Content-Disposition", disp+`; filename="`+asciiName(name)+`"; filename*=UTF-8''`+urlPathEscape(name))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Robots-Tag", "noindex, nofollow")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	io.Copy(c.Writer, rc)
}

func asciiName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r < 127 {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func urlPathEscape(s string) string {
	const hexd = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexd[c>>4])
			b.WriteByte(hexd[c&15])
		}
	}
	return b.String()
}

/* ---------------- configuración (admin) ---------------- */

// AdminGetBolsaConfig — GET /api/admin/bolsa-config
func AdminGetBolsaConfig(c *gin.Context) {
	cfg := models.GetBolsaConfig()
	defCorreo := strings.TrimSpace(os.Getenv("BOLSA_EMAIL"))
	if defCorreo == "" {
		defCorreo = mailer.From()
	}
	c.JSON(http.StatusOK, gin.H{
		"config":            cfg,
		"correo_default":    defCorreo,
		"whatsapp_sucursal": models.VacanteWhatsApp,
	})
}

// AdminSaveBolsaConfig — PUT /api/admin/bolsa-config {correos[], whatsapp}
func AdminSaveBolsaConfig(c *gin.Context) {
	var cfg models.BolsaConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos no válidos."})
		return
	}
	if msg := cfg.Limpiar(); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}
	if err := models.SaveBolsaConfig(cfg); err != nil {
		log.Printf("bolsa config: guardar: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "config": cfg})
}
