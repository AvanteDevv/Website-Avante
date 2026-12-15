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
//   - Admin y auxiliar administrativo:
//              GET    /admin/facturacion
//              GET    /api/admin/facturacion
//              GET    /api/admin/facturacion/eventos   (tiempo real, SSE)
//              PATCH  /api/admin/facturacion/:id/estado {estado}
//              DELETE /api/admin/facturacion/:id
//              GET    /admin/facturacion/:id/ticket   (?descargar=1)
//              GET    /api/admin/facturacion/correos   {correos, respaldo, smtp}
//              PUT    /api/admin/facturacion/correos   {correos: [...]}
//              POST   /api/admin/facturacion/correos/prueba
//
// El ticket se guarda en el bucket (facturacion/…) y además llega adjunto a
// los correos que pusieron en el panel. Si no hay ninguno: FACTURACION_EMAIL
// (uno o varios separados por coma) o, si no está, la cuenta que envía
// (SMTP_USER). Al cliente le llega una confirmación.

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

// facTicketPermitido: hasta 15 números de ticket por hora desde la misma
// IP (buenos o malos), para que no se puedan adivinar folios.
var facTicketLimit = struct {
	sync.Mutex
	hits map[string][]time.Time
}{hits: map[string][]time.Time{}}

func facTicketPermitido(ip string) bool {
	facTicketLimit.Lock()
	defer facTicketLimit.Unlock()
	now := time.Now()
	keep := facTicketLimit.hits[ip][:0]
	for _, t := range facTicketLimit.hits[ip] {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	if len(keep) >= 15 {
		facTicketLimit.hits[ip] = keep
		return false
	}
	facTicketLimit.hits[ip] = append(keep, now)
	if len(facTicketLimit.hits) > 5000 {
		for k, v := range facTicketLimit.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Hour {
				delete(facTicketLimit.hits, k)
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
		"Formas":     models.FormasPagoFactura,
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
		Nombre:    c.PostForm("nombre"),
		RFC:       c.PostForm("rfc"),
		Regimen:   c.PostForm("regimen"),
		CP:        c.PostForm("cp"),
		UsoCFDI:   c.PostForm("uso_cfdi"),
		FormaPago: c.PostForm("forma_pago"),
		Correo:    c.PostForm("correo"),
	}
	if msg := in.Limpiar(); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}

	// Ticket: la foto o el PDF, o —si no lo tiene a la mano— el número.
	in.TicketFolio = c.PostForm("ticket_folio")
	in.LimpiarFolio()
	file, fh, err := c.Request.FormFile("ticket")
	if err != nil {
		if in.TicketFolio == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Sube la foto o el PDF de tu ticket, o escribe el número de ticket."})
			return
		}
		// El número debe ser de una venta real (que no esté cancelada ni
		// pedida ya). Al cliente solo se le dice si existe; los datos de la
		// venta los ve el equipo en el panel. Intentos limitados por IP para
		// que no se puedan probar números al azar.
		if !facTicketPermitido(c.ClientIP()) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Hiciste muchos intentos con números de ticket. Intenta más tarde o sube la foto de tu ticket.", "field": "ticket_folio"})
			return
		}
		folio, msg := models.ValidarTicketFactura(in.TicketFolio)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg, "field": "ticket_folio"})
			return
		}
		in.TicketFolio = strconv.FormatInt(folio, 10)
		if !facPermitido(c.ClientIP()) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Ya recibimos varias solicitudes desde aquí. Intenta más tarde."})
			return
		}
		f, err := models.CreateSolicitudFactura(in, "", "", "", 0)
		if err != nil {
			log.Printf("facturación: guardar (solo número): %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo enviar tu solicitud. Intenta de nuevo."})
			return
		}
		facEvents.broadcast(400 * time.Millisecond)
		go enviarSolicitudFactura(*f, "", nil, baseURL(c)+"/admin/facturacion")
		c.JSON(http.StatusCreated, gin.H{"ok": true, "folio": f.ID})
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
	facEvents.broadcast(400 * time.Millisecond) // el panel se actualiza solo
	go enviarSolicitudFactura(*f, ctype, data, baseURL(c)+"/admin/facturacion")
	c.JSON(http.StatusCreated, gin.H{"ok": true, "folio": f.ID})
}

// facturacionDestinos: los correos del panel; si no hay, FACTURACION_EMAIL o,
// si no está, la cuenta que envía.
func facturacionDestinos() []string {
	if l := models.FacturacionCorreos(); len(l) > 0 {
		return l
	}
	return facturacionRespaldo()
}

// facturacionRespaldo: a dónde llegan si en el panel no pusieron ninguno.
func facturacionRespaldo() []string {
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
<tr><td style="padding:24px 28px 6px;font-size:15px;line-height:1.5;">Un cliente pidió su factura desde el sitio. ` + func() string {
		if len(ticket) == 0 {
			return "No subió foto del ticket: escribió el número de ticket (abajo)."
		}
		return "El ticket va adjunto."
	}() + `</td></tr>
<tr><td style="padding:8px 28px 14px;"><table role="presentation" width="100%" cellpadding="0" cellspacing="0">` +
		fila("Folio", "#"+strconv.FormatInt(f.ID, 10)) +
		func() string {
			if f.TicketFolio == "" {
				return ""
			}
			return fila("Número de ticket", e(f.TicketFolio))
		}() +
		fila("Nombre", e(f.Nombre)) +
		fila("RFC", e(f.RFC)) +
		fila("Régimen fiscal", e(f.Regimen+" · "+f.RegimenNombre)) +
		fila("Código postal", e(f.CP)) +
		fila("Uso del CFDI", e(f.UsoLabel)) +
		fila("Forma de pago", e(f.FormaLabel)) +
		fila("Correo", `<a href="mailto:`+e(f.Correo)+`" style="color:#041cff;">`+e(f.Correo)+`</a>`) +
		`</table></td></tr>
<tr><td style="padding:0 28px 28px;"><a href="` + e(panelURL) + `" style="display:inline-block;background:#041cff;color:#ffffff;text-decoration:none;font-size:14px;font-weight:bold;padding:12px 22px;border-radius:100px;">Ver en el panel</a></td></tr>
</table>
<p style="font-size:11px;color:#6670A6;margin-top:16px;">Responde a este correo para enviarle la factura directo a ` + e(f.Nombre) + `.</p>
</td></tr></table></body></html>`

	if to := facturacionDestinos(); len(to) > 0 {
		var adj []mailer.Attachment
		if len(ticket) > 0 {
			adj = []mailer.Attachment{{Name: f.TicketNombre, Type: ctype, Data: ticket}}
		}
		err := mailer.SendWithAttachmentsReplyTo(to, nil, f.Correo,
			"Solicitud de factura #"+strconv.FormatInt(f.ID, 10)+" — "+f.RFC, body, adj)
		if err != nil {
			log.Printf("facturación: correo a la óptica (%d): %v", f.ID, err)
			facMailEstado(err)
		} else {
			models.MarcarFacturaCorreo(f.ID)
			facMailEstado(nil)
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

// AdminFacturacionPage — GET /admin/facturacion (admin y auxiliar administrativo)
func AdminFacturacionPage(c *gin.Context) {
	c.HTML(http.StatusOK, "facturacion-admin.html", WithStaff(c, gin.H{"ActivePage": "admin-facturacion"}))
}

// Tiempo real: el panel se actualiza en cuanto llega una solicitud o
// alguien cambia una (otra pestaña, el admin y el auxiliar a la vez).
var facEvents = &pushBroker{subs: map[chan struct{}]bool{}, event: "facturacion"}

// FacturacionEventos — GET /api/admin/facturacion/eventos (text/event-stream)
func FacturacionEventos(c *gin.Context) { facEvents.serve(c) }

// Último resultado de un envío a la óptica (para avisar en el panel si
// los correos no están saliendo).
var facMail = struct {
	sync.Mutex
	err string
	at  time.Time
	ok  time.Time
}{}

func facMailEstado(err error) {
	facMail.Lock()
	defer facMail.Unlock()
	if err != nil {
		facMail.err, facMail.at = mailer.Explain(err), time.Now()
	} else {
		facMail.err, facMail.ok = "", time.Now()
	}
}

// AdminGetFacturaCorreos — GET /api/admin/facturacion/correos
func AdminGetFacturaCorreos(c *gin.Context) {
	out := gin.H{
		"correos":   models.FacturacionCorreos(),
		"respaldo":  facturacionRespaldo(),
		"max":       models.FacturacionCorreosMax,
		"smtp":      mailer.Enabled(),
		"proveedor": mailer.Provider(),
	}
	facMail.Lock()
	if facMail.err != "" {
		out["ultimo_error"] = facMail.err
		out["ultimo_error_at"] = facMail.at.Format(time.RFC3339)
	}
	facMail.Unlock()
	c.JSON(http.StatusOK, out)
}

// AdminSetFacturaCorreos — PUT /api/admin/facturacion/correos {correos: [...]}
func AdminSetFacturaCorreos(c *gin.Context) {
	var in struct {
		Correos []string `json:"correos"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos no válidos."})
		return
	}
	if len(in.Correos) > models.FacturacionCorreosMax {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Puedes poner hasta " + strconv.Itoa(models.FacturacionCorreosMax) + " correos."})
		return
	}
	list, err := models.SetFacturacionCorreos(in.Correos)
	if errors.Is(err, models.ErrFacturacionCorreo) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Revisa los correos: alguno no es válido."})
		return
	}
	if err != nil {
		log.Printf("facturación: guardar correos: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron guardar los correos."})
		return
	}
	facEvents.broadcast(300 * time.Millisecond)
	c.JSON(http.StatusOK, gin.H{"ok": true, "correos": list, "respaldo": facturacionRespaldo()})
}

// AdminPruebaFacturaCorreos — POST /api/admin/facturacion/correos/prueba
// Manda un correo de prueba a los destinos para confirmar que sí llegan.
func AdminPruebaFacturaCorreos(c *gin.Context) {
	if !mailer.Enabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "El envío de correos no está configurado en el servidor."})
		return
	}
	to := facturacionDestinos()
	if len(to) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Agrega al menos un correo."})
		return
	}
	quien := c.GetString("staff_name")
	body := `<!DOCTYPE html><html lang="es"><body style="margin:0;background:#F5F7FF;font-family:Arial,Helvetica,sans-serif;color:#0A0E38;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:32px 16px;"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:460px;background:#ffffff;border:1px solid #DDE3FA;border-radius:20px;">
<tr><td style="background:#041cff;border-radius:20px 20px 0 0;padding:22px 28px;color:#ffffff;font-size:18px;font-weight:bold;">Correo de prueba · Facturación</td></tr>
<tr><td style="padding:26px 28px 30px;font-size:15px;line-height:1.6;">¡Listo! Este correo sí recibe las solicitudes de factura que los clientes mandan desde la página de Facturación de Avante Optics (con su ticket adjunto).<br><br><span style="color:#6670A6;font-size:13px;">Prueba enviada desde el panel` + func() string {
		if quien != "" {
			return " por " + html.EscapeString(quien)
		}
		return ""
	}() + `.</span></td></tr>
</table></td></tr></table></body></html>`
	if err := mailer.SendWithAttachmentsReplyTo(to, nil, "", "Prueba · Solicitudes de factura — Avante Optics", body, nil); err != nil {
		log.Printf("facturación: correo de prueba (%s): %v", mailer.Provider(), err)
		facMailEstado(err)
		c.JSON(http.StatusBadGateway, gin.H{"error": mailer.Explain(err)})
		return
	}
	facMailEstado(nil)
	c.JSON(http.StatusOK, gin.H{"ok": true, "enviado_a": to})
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
	facEvents.broadcast(300 * time.Millisecond)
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
	facEvents.broadcast(300 * time.Millisecond)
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

// AdminFacturaVenta — GET /api/admin/facturacion/:id/venta
// La venta del punto de venta del número de ticket (o la ligada a mano):
// cliente, productos, importes con IVA, cómo pagó, avisos y la liga a su
// ticket digital. Solo panel (admin / auxiliar administrativo).
func AdminFacturaVenta(c *gin.Context) {
	id, ok := facturaID(c)
	if !ok {
		return
	}
	f, err := models.GetSolicitudFactura(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "La solicitud ya no existe."})
		return
	}
	v, err := models.GetFacturaVenta(f)
	if err != nil {
		log.Printf("facturación: venta de la solicitud %d: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cargar la venta."})
		return
	}
	if v.Existe {
		v.TicketURL = TicketPublicPath(v.Folio)
	}
	c.JSON(http.StatusOK, gin.H{"venta": v})
}

// AdminFacturaLigarVenta — PUT /api/admin/facturacion/:id/venta {folio}
// El auxiliar liga la solicitud a una venta (folio 0 = quitar y volver al
// número que escribió el cliente).
func AdminFacturaLigarVenta(c *gin.Context) {
	id, ok := facturaID(c)
	if !ok {
		return
	}
	var body struct {
		Folio int64 `json:"folio"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Folio < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Escribe el número de la venta."})
		return
	}
	if body.Folio > 0 {
		if _, err := models.GetPosSale(body.Folio); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No existe una venta con el número " + strconv.FormatInt(body.Folio, 10) + "."})
			return
		}
	}
	if err := models.SetFacturaVenta(id, body.Folio); err != nil {
		if errors.Is(err, models.ErrFacturaNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "La solicitud ya no existe."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo ligar la venta."})
		return
	}
	f, _ := models.GetSolicitudFactura(id)
	facEvents.broadcast(300 * time.Millisecond)
	c.JSON(http.StatusOK, gin.H{"ok": true, "item": f})
}
