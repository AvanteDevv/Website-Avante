package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"avante-optics/mailer"
	"avante-optics/models"
	"avante-optics/storage"
)

// FACTURACIÓN — el cliente pide su factura desde el sitio.
//   - Pública: GET  /facturacion             (formulario: ticket + datos fiscales)
//              POST /api/facturacion         (multipart con el ticket)
//   - Admin:   GET    /admin/facturacion
//              GET    /api/admin/facturacion
//              PATCH  /api/admin/facturacion/:id/estado {estado}
//              DELETE /api/admin/facturacion/:id
//              GET    /admin/facturacion/:id/ticket   (?descargar=1)
//
// El ticket se guarda en el bucket (facturacion/…) y además llega adjunto al
// correo de la óptica: FACTURACION_EMAIL (uno o varios separados por coma) o,
// si no está, la cuenta que envía (SMTP_USER). Al cliente le llega una
// confirmación.

const ticketMaxBytes = 10 << 20 // 10 MB

var ticketTipos = map[string]string{
	".pdf":  "application/pdf",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".heic": "image/heic",
	".heif": "image/heif",
}

// ticketFirma revisa los primeros bytes y regresa la extensión real.
func ticketFirma(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF")):
		return ".pdf"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return ".jpg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return ".png"
	case len(b) > 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return ".webp"
	case len(b) > 12 && string(b[4:8]) == "ftyp":
		switch string(b[8:12]) {
		case "heic", "heix", "hevc", "hevx", "heim", "heis":
			return ".heic"
		case "mif1", "msf1":
			return ".heif"
		}
	}
	return ""
}

/* ---------------- límite de envíos por IP ---------------- */

var facLimit = struct {
	sync.Mutex
	hits map[string][]time.Time
}{hits: map[string][]time.Time{}}

// facPermitido: hasta 6 solicitudes por hora desde la misma IP.
func facPermitido(ip string) bool {
	facLimit.Lock()
	defer facLimit.Unlock()
	now := time.Now()
	keep := facLimit.hits[ip][:0]
	for _, t := range facLimit.hits[ip] {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	if len(keep) >= 6 {
		facLimit.hits[ip] = keep
		return false
	}
	facLimit.hits[ip] = append(keep, now)
	if len(facLimit.hits) > 5000 {
		for k, v := range facLimit.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Hour {
				delete(facLimit.hits, k)
			}
		}
	}
	return true
}

// FacturacionPage — GET /facturacion
func FacturacionPage(c *gin.Context) {
	c.HTML(http.StatusOK, "facturacion.html", WithUser(c, gin.H{
		"ActivePage": "facturacion",
		"Regimenes":  models.RegimenesFiscales,
		"Usos":       models.UsosCFDI,
	}))
}

// SolicitarFactura — POST /api/facturacion (multipart)
// Campos: nombre, rfc, regimen, cp, uso_cfdi, correo, ticket (archivo), website (trampa).
func SolicitarFactura(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, ticketMaxBytes+512<<10)
	if err := c.Request.ParseMultipartForm(ticketMaxBytes + 512<<10); err != nil {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Tu ticket pesa más de 10 MB. Sube una foto más ligera."})
		return
	}
	if strings.TrimSpace(c.PostForm("website")) != "" {
		c.JSON(http.StatusOK, gin.H{"ok": true})
		return
	}
	in := models.FacturaInput{
		Nombre:  c.PostForm("nombre"),
		RFC:     c.PostForm("rfc"),
		Regimen: c.PostForm("regimen"),
		CP:      c.PostForm("cp"),
		UsoCFDI: c.PostForm("uso_cfdi"),
		Correo:  c.PostForm("correo"),
	}
	if msg := in.Limpiar(); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}

	file, fh, err := c.Request.FormFile("ticket")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Sube la foto o el PDF de tu ticket."})
		return
	}
	defer file.Close()
	if fh.Size > ticketMaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Tu ticket pesa más de 10 MB. Sube una foto más ligera."})
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, ticketMaxBytes+1))
	if err != nil || len(data) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo leer tu ticket. Intenta de nuevo."})
		return
	}
	if len(data) > ticketMaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Tu ticket pesa más de 10 MB. Sube una foto más ligera."})
		return
	}
	ext := ticketFirma(data)
	if ext == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El ticket debe ser una foto (JPG, PNG, WEBP o HEIC) o un PDF."})
		return
	}
	ctype := ticketTipos[ext]
	if !facPermitido(c.ClientIP()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Ya recibimos varias solicitudes desde aquí. Intenta más tarde."})
		return
	}
	// Nombre que ve el admin: "Ticket - RFC.jpg"
	tNombre := "Ticket - " + in.RFC + ext

	key := ""
	if storage.Ready() {
		k := fmt.Sprintf("facturacion/%s/%s-%s%s", time.Now().Format("2006-01"), time.Now().Format("20060102-150405"), randHex(6), ext)
		ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
		if err := storage.UploadObject(ctx, k, bytes.NewReader(data), int64(len(data)), ctype); err != nil {
			log.Printf("facturación: subir ticket: %v", err)
		} else {
			key = k
		}
		cancel()
	}
	if key == "" && !mailer.Enabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Por ahora no pudimos recibir tu solicitud. Intenta más tarde o pídela en sucursal."})
		return
	}
	f, err := models.CreateSolicitudFactura(in, key, tNombre, ctype, int64(len(data)))
	if err != nil {
		log.Printf("facturación: guardar: %v", err)
		if key != "" {
			storage.DeleteObject(context.Background(), key)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo enviar tu solicitud. Intenta de nuevo."})
		return
	}
	go enviarSolicitudFactura(*f, ctype, data, baseURL(c)+"/admin/facturacion")
	c.JSON(http.StatusCreated, gin.H{"ok": true, "folio": f.ID})
}

// facturacionDestinos: FACTURACION_EMAIL o, si no está, la cuenta que envía.
func facturacionDestinos() []string {
	out := []string{}
	for _, a := range strings.Split(os.Getenv("FACTURACION_EMAIL"), ",") {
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

func enviarSolicitudFactura(f models.SolicitudFactura, ctype string, ticket []byte, panelURL string) {
	if !mailer.Enabled() {
		return
	}
	e := html.EscapeString
	fila := func(k, val string) string {
		return `<tr><td style="padding:6px 0;color:#6670A6;font-size:13px;width:120px;vertical-align:top;">` + k +
			`</td><td style="padding:6px 0;font-size:14px;font-weight:bold;color:#0A0E38;">` + val + `</td></tr>`
	}
	body := `<!DOCTYPE html><html lang="es"><body style="margin:0;background:#F5F7FF;font-family:Arial,Helvetica,sans-serif;color:#0A0E38;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:32px 16px;"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border:1px solid #DDE3FA;border-radius:20px;">
<tr><td style="background:#041cff;border-radius:20px 20px 0 0;padding:22px 28px;color:#ffffff;font-size:18px;font-weight:bold;">Nueva solicitud de factura</td></tr>
<tr><td style="padding:24px 28px 6px;font-size:15px;line-height:1.5;">Un cliente pidió su factura desde el sitio. El ticket va adjunto.</td></tr>
<tr><td style="padding:8px 28px 14px;"><table role="presentation" width="100%" cellpadding="0" cellspacing="0">` +
		fila("Folio", "#"+strconv.FormatInt(f.ID, 10)) +
		fila("Nombre", e(f.Nombre)) +
		fila("RFC", e(f.RFC)) +
		fila("Régimen fiscal", e(f.Regimen+" · "+f.RegimenNombre)) +
		fila("Código postal", e(f.CP)) +
		fila("Uso del CFDI", e(f.UsoLabel)) +
		fila("Correo", `<a href="mailto:`+e(f.Correo)+`" style="color:#041cff;">`+e(f.Correo)+`</a>`) +
		`</table></td></tr>
<tr><td style="padding:0 28px 28px;"><a href="` + e(panelURL) + `" style="display:inline-block;background:#041cff;color:#ffffff;text-decoration:none;font-size:14px;font-weight:bold;padding:12px 22px;border-radius:100px;">Ver en el panel</a></td></tr>
</table>
<p style="font-size:11px;color:#6670A6;margin-top:16px;">Responde a este correo para enviarle la factura directo a ` + e(f.Nombre) + `.</p>
</td></tr></table></body></html>`

	if to := facturacionDestinos(); len(to) > 0 {
		err := mailer.SendWithAttachmentsReplyTo(to, nil, f.Correo,
			"Solicitud de factura #"+strconv.FormatInt(f.ID, 10)+" — "+f.RFC, body,
			[]mailer.Attachment{{Name: f.TicketNombre, Type: ctype, Data: ticket}})
		if err != nil {
			log.Printf("facturación: correo a la óptica (%d): %v", f.ID, err)
		} else {
			models.MarcarFacturaCorreo(f.ID)
		}
	}

	conf := `<!DOCTYPE html><html lang="es"><body style="margin:0;background:#F5F7FF;font-family:Arial,Helvetica,sans-serif;color:#0A0E38;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:32px 16px;"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:460px;background:#ffffff;border:1px solid #DDE3FA;border-radius:20px;">
<tr><td style="background:#041cff;border-radius:20px 20px 0 0;padding:22px 28px;color:#ffffff;font-size:18px;font-weight:bold;">Avante Optics</td></tr>
<tr><td style="padding:28px 28px 30px;font-size:15px;line-height:1.6;">Hola, ` + e(f.Nombre) + `:<br><br>Recibimos tu solicitud de factura (folio <b>#` + strconv.FormatInt(f.ID, 10) + `</b>) a nombre del RFC <b>` + e(f.RFC) + `</b>. En cuanto quede lista te la enviaremos a este correo.<br><br>Si algún dato está mal, solo responde a este correo.</td></tr>
</table>
<p style="font-size:11px;color:#6670A6;margin-top:16px;">Avante Optics · Hermosillo, Sonora</p>
</td></tr></table></body></html>`
	if err := mailer.Send(f.Correo, "Recibimos tu solicitud de factura — Avante Optics", conf); err != nil {
		log.Printf("facturación: confirmación a %s: %v", f.Correo, err)
	}
}

/* ---------------- admin ---------------- */

// AdminFacturacionPage — GET /admin/facturacion
func AdminFacturacionPage(c *gin.Context) {
	c.HTML(http.StatusOK, "facturacion-admin.html", gin.H{"ActivePage": "admin-facturacion"})
}

// AdminListFacturas — GET /api/admin/facturacion
func AdminListFacturas(c *gin.Context) {
	list, err := models.ListSolicitudesFactura()
	if err != nil {
		log.Printf("facturación: listar: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cargar las solicitudes."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func facturaID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Solicitud no válida."})
		return 0, false
	}
	return id, true
}

// AdminFacturaEstado — PATCH /api/admin/facturacion/:id/estado {estado}
func AdminFacturaEstado(c *gin.Context) {
	id, ok := facturaID(c)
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
	if err := models.SetFacturaEstado(id, body.Estado); err != nil {
		if errors.Is(err, models.ErrFacturaNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "La solicitud ya no existe."})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo cambiar el estado."})
		return
	}
	f, _ := models.GetSolicitudFactura(id)
	c.JSON(http.StatusOK, gin.H{"ok": true, "item": f})
}

// AdminDeleteFactura — DELETE /api/admin/facturacion/:id
func AdminDeleteFactura(c *gin.Context) {
	id, ok := facturaID(c)
	if !ok {
		return
	}
	key, err := models.DeleteSolicitudFactura(id)
	if err != nil {
		if errors.Is(err, models.ErrFacturaNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "La solicitud ya no existe."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo eliminar."})
		return
	}
	if key != "" && storage.Ready() {
		if err := storage.DeleteObject(c.Request.Context(), key); err != nil {
			log.Printf("facturación: borrar ticket %s: %v", key, err)
		}
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// AdminFacturaTicket — GET /admin/facturacion/:id/ticket (?descargar=1)
func AdminFacturaTicket(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	f, err := models.GetSolicitudFactura(id)
	if err != nil || f.TicketKey == "" || !storage.Ready() {
		c.String(http.StatusNotFound, "Ticket no disponible.")
		return
	}
	rc, ctype, err := storage.GetObject(c.Request.Context(), f.TicketKey)
	if err != nil {
		log.Printf("facturación: leer ticket %s: %v", f.TicketKey, err)
		c.String(http.StatusNotFound, "Ticket no disponible.")
		return
	}
	defer rc.Close()
	if f.TicketTipo != "" {
		ctype = f.TicketTipo
	}
	disp := "inline"
	if c.Query("descargar") == "1" || strings.HasPrefix(ctype, "image/hei") {
		disp = "attachment"
	}
	name := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(f.TicketNombre)
	c.Header("Content-Type", ctype)
	c.Header("Content-Disposition", disp+`; filename="`+asciiName(name)+`"; filename*=UTF-8''`+urlPathEscape(name))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Robots-Tag", "noindex, nofollow")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	io.Copy(c.Writer, rc)
}
