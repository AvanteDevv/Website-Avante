package mailer

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// Envío de correos. Cuatro formas, en este orden de preferencia:
//
//  1. Zoho ZeptoMail (API por HTTPS) — ZEPTOMAIL_TOKEN + MAIL_FROM
//     (Zoho, el mismo proveedor de Attomos; Attomos usa Zoho Mail por SMTP,
//     que aquí no sirve porque Railway Hobby bloquea el SMTP)
//  2. Resend (API por HTTPS) — RESEND_API_KEY + MAIL_FROM
//  3. Brevo  (API por HTTPS) — BREVO_API_KEY  + MAIL_FROM
//  4. SMTP (Gmail)           — SMTP_USER + SMTP_PASS
//
// IMPORTANTE: Railway bloquea el SMTP (puertos 25/465/587/2525) en los
// planes Free, Trial y Hobby; solo lo deja en Pro. Ahí el correo por Gmail
// nunca sale (la conexión se queda esperando). Con una API por HTTPS
// (Resend o Brevo) sí sale en cualquier plan.
//
// Variables:
//
//	ZEPTOMAIL_TOKEN — "Send Mail Token" del Mail Agent de ZeptoMail (con o sin
//	                  el "Zoho-enczapikey " al inicio)
//	ZEPTOMAIL_URL   — opcional, default https://api.zeptomail.com/v1.1/email
//	RESEND_API_KEY  — clave de https://resend.com (re_...)
//	BREVO_API_KEY   — clave de https://brevo.com (xkeysib-...)
//	MAIL_FROM       — correo que envía con Resend/Brevo, ej. avisos@avanteopticsmx.com
//	                  (Resend: de un dominio verificado; Brevo: remitente verificado).
//	                  Si falta, usa SMTP_USER.
//	SMTP_USER       — la cuenta de Gmail que envía, ej. avanteoptics@gmail.com
//	SMTP_PASS       — contraseña de aplicación de 16 letras (NO la contraseña normal)
//	SMTP_FROM_NAME  — opcional, nombre que ve el cliente (default "Avante Optics")
//	SMTP_HOST       — opcional, default smtp.gmail.com
//	SMTP_PORT       — opcional, default 587
//
// Si no hay ninguna, Enabled() regresa false y los envíos fallan con
// ErrNotConfigured en vez de tumbar el servidor.

var ErrNotConfigured = errors.New("mailer: no hay forma de enviar correo configurada (RESEND_API_KEY, BREVO_API_KEY o SMTP_USER/SMTP_PASS)")

type config struct {
	provider                         string // "resend", "brevo" o "smtp"
	apiKey                           string
	user, pass, fromName, host, port string
	from                             string // correo que envía
}

func load() (config, error) {
	c := config{
		user:     strings.TrimSpace(os.Getenv("SMTP_USER")),
		pass:     strings.ReplaceAll(strings.TrimSpace(os.Getenv("SMTP_PASS")), " ", ""),
		fromName: strings.TrimSpace(os.Getenv("SMTP_FROM_NAME")),
		host:     strings.TrimSpace(os.Getenv("SMTP_HOST")),
		port:     strings.TrimSpace(os.Getenv("SMTP_PORT")),
	}
	if c.fromName == "" {
		c.fromName = "Avante Optics"
	}
	c.from = strings.TrimSpace(os.Getenv("MAIL_FROM"))
	if c.from == "" {
		c.from = c.user
	}
	if k := strings.TrimSpace(os.Getenv("ZEPTOMAIL_TOKEN")); k != "" && c.from != "" {
		k = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(k, "Zoho-enczapikey"), "zoho-enczapikey"))
		c.provider, c.apiKey = "zeptomail", k
		return c, nil
	}
	if k := strings.TrimSpace(os.Getenv("RESEND_API_KEY")); k != "" && c.from != "" {
		c.provider, c.apiKey = "resend", k
		return c, nil
	}
	if k := strings.TrimSpace(os.Getenv("BREVO_API_KEY")); k != "" && c.from != "" {
		c.provider, c.apiKey = "brevo", k
		return c, nil
	}
	if c.user == "" || c.pass == "" {
		return c, ErrNotConfigured
	}
	c.provider, c.from = "smtp", c.user
	if c.host == "" {
		c.host = "smtp.gmail.com"
	}
	if c.port == "" {
		c.port = "587"
	}
	return c, nil
}

// Enabled indica si hay alguna forma de enviar correo configurada.
func Enabled() bool {
	_, err := load()
	return err == nil
}

// Provider: "resend", "brevo", "smtp" o "" si no hay.
func Provider() string {
	c, err := load()
	if err != nil {
		return ""
	}
	return c.provider
}

// Send manda un correo HTML a una persona.
func Send(to, subject, htmlBody string) error {
	to = strings.TrimSpace(to)
	if to == "" || strings.ContainsAny(to, "\r\n") {
		return errors.New("mailer: destinatario inválido")
	}
	return SendWithAttachmentsReplyTo([]string{to}, nil, "", subject, htmlBody, nil)
}

// SendVerificationCode manda el código de 4 dígitos con el mismo estilo
// del sitio (azul Avante).
func SendVerificationCode(to, nombre, code string) error {
	nombre = html.EscapeString(strings.TrimSpace(nombre))
	saludo := "Hola"
	if nombre != "" {
		saludo = "Hola, " + nombre
	}

	body := `<!DOCTYPE html><html lang="es"><body style="margin:0;background:#F5F7FF;font-family:Arial,Helvetica,sans-serif;color:#0A0E38;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:32px 16px;">
<tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:440px;background:#ffffff;border:1px solid #DDE3FA;border-radius:20px;">
<tr><td style="background:#041cff;border-radius:20px 20px 0 0;padding:22px 28px;color:#ffffff;font-size:18px;font-weight:bold;letter-spacing:.5px;">Avante Optics</td></tr>
<tr><td style="padding:30px 28px 10px;font-size:15px;line-height:1.6;">` + saludo + `:<br>Este es tu código de verificación:</td></tr>
<tr><td align="center" style="padding:14px 28px 18px;">
<div style="display:inline-block;background:#F5F7FF;border:1px solid #DDE3FA;border-radius:14px;padding:16px 28px;font-size:34px;font-weight:bold;letter-spacing:12px;color:#041cff;">` + html.EscapeString(code) + `</div>
</td></tr>
<tr><td style="padding:0 28px 30px;font-size:13px;line-height:1.6;color:#6670A6;">Escríbelo en la ventana de verificación del sitio. Vence en unos minutos. Si tú no lo pediste, puedes ignorar este correo.</td></tr>
</table>
<p style="font-size:11px;color:#6670A6;margin-top:16px;">Avante Optics · Hermosillo, Sonora</p>
</td></tr></table></body></html>`

	return Send(to, "Tu código de verificación: "+code, body)
}

// Attachment — archivo adjunto de un correo.
type Attachment struct {
	Name string
	Type string
	Data []byte
}

// From — la cuenta que envía (para mostrarla en pantalla), "" si no hay.
func From() string {
	c, err := load()
	if err != nil {
		return ""
	}
	return c.from
}

// SendWithAttachments manda un correo HTML a varios destinatarios (Para y
// CCO) con archivos adjuntos (multipart/mixed, base64).
func SendWithAttachments(to, bcc []string, subject, htmlBody string, atts []Attachment) error {
	return SendWithAttachmentsReplyTo(to, bcc, "", subject, htmlBody, atts)
}

// SendWithAttachmentsReplyTo igual que SendWithAttachments, pero al darle
// "Responder" el correo va a replyTo (p. ej. la persona que se postuló).
func SendWithAttachmentsReplyTo(to, bcc []string, replyTo, subject, htmlBody string, atts []Attachment) error {
	c, err := load()
	if err != nil {
		return err
	}
	clean := func(list []string) []string {
		out := []string{}
		for _, a := range list {
			a = strings.TrimSpace(a)
			if a != "" && !strings.ContainsAny(a, "\r\n,;<>") && strings.Contains(a, "@") {
				out = append(out, a)
			}
		}
		return out
	}
	to, bcc = clean(to), clean(bcc)
	if len(to) == 0 {
		return errors.New("mailer: destinatario inválido")
	}
	replyTo = strings.TrimSpace(replyTo)
	if strings.ContainsAny(replyTo, "\r\n,;<>") || !strings.Contains(replyTo, "@") {
		replyTo = ""
	}
	switch c.provider {
	case "zeptomail":
		return sendZepto(c, to, bcc, replyTo, subject, htmlBody, atts)
	case "resend":
		return sendResend(c, to, bcc, replyTo, subject, htmlBody, atts)
	case "brevo":
		return sendBrevo(c, to, bcc, replyTo, subject, htmlBody, atts)
	}
	return sendSMTP(c, to, bcc, replyTo, subject, htmlBody, atts)
}

/* ---------------- SMTP ---------------- */

const smtpTimeout = 15 * time.Second

func sendSMTP(c config, to, bcc []string, replyTo, subject, htmlBody string, atts []Attachment) error {
	boundary := fmt.Sprintf("avante-%x", time.Now().UnixNano())
	from := fmt.Sprintf("%s <%s>", mime.QEncoding.Encode("utf-8", c.fromName), c.user)
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
	if replyTo != "" {
		b.WriteString("Reply-To: " + replyTo + "\r\n")
	}
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n\r\n")
	b.WriteString("--" + boundary + "\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(wrap76(base64.StdEncoding.EncodeToString([]byte(htmlBody))))
	for _, a := range atts {
		name := cleanName(a.Name)
		ct := a.Type
		if ct == "" || strings.ContainsAny(ct, "\r\n") {
			ct = "application/octet-stream"
		}
		b.WriteString("\r\n--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + ct + "; name=\"" + mime.QEncoding.Encode("utf-8", name) + "\"\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n")
		b.WriteString("Content-Disposition: attachment; filename=\"" + mime.QEncoding.Encode("utf-8", name) + "\"\r\n\r\n")
		b.WriteString(wrap76(base64.StdEncoding.EncodeToString(a.Data)))
	}
	b.WriteString("\r\n--" + boundary + "--\r\n")
	return smtpSend(c, append(append([]string{}, to...), bcc...), []byte(b.String()))
}

// smtpSend es smtp.SendMail con tiempo límite: si el puerto está bloqueado
// (Railway Hobby), falla en segundos en vez de quedarse colgado minutos.
func smtpSend(c config, rcpts []string, msg []byte) error {
	addr := net.JoinHostPort(c.host, c.port)
	conn, err := net.DialTimeout("tcp", addr, smtpTimeout)
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(2 * time.Minute))
	var cl *smtp.Client
	if c.port == "465" { // TLS directo
		tc := tls.Client(conn, &tls.Config{ServerName: c.host})
		if cl, err = smtp.NewClient(tc, c.host); err != nil {
			conn.Close()
			return err
		}
	} else {
		if cl, err = smtp.NewClient(conn, c.host); err != nil {
			conn.Close()
			return err
		}
		if ok, _ := cl.Extension("STARTTLS"); ok {
			if err = cl.StartTLS(&tls.Config{ServerName: c.host}); err != nil {
				cl.Close()
				return err
			}
		}
	}
	defer cl.Close()
	if ok, _ := cl.Extension("AUTH"); ok {
		if err = cl.Auth(smtp.PlainAuth("", c.user, c.pass, c.host)); err != nil {
			return err
		}
	}
	if err = cl.Mail(c.user); err != nil {
		return err
	}
	for _, r := range rcpts {
		if err = cl.Rcpt(r); err != nil {
			return err
		}
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write(msg); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

/* ---------------- APIs por HTTPS ---------------- */

var (
	httpClient = &http.Client{Timeout: 30 * time.Second}
	resendURL  = "https://api.resend.com/emails"
	zeptoURL   = "https://api.zeptomail.com/v1.1/email"
	brevoURL   = "https://api.brevo.com/v3/smtp/email"
)

func postJSON(url string, headers map[string]string, body interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	var e struct {
		Message string   `json:"message"`
		Code    string   `json:"code"`
		Name    string   `json:"name"`
		Error   struct { // ZeptoMail: {"error":{"code","message","details":[{"message"}]}}
			Code    string `json:"code"`
			Message string `json:"message"`
			Details []struct {
				Message string `json:"message"`
				Target  string `json:"target"`
			} `json:"details"`
		} `json:"error"`
	}
	json.Unmarshal(raw, &e)
	msg := strings.TrimSpace(e.Message)
	if msg == "" && e.Error.Message != "" {
		msg = e.Error.Message
		if len(e.Error.Details) > 0 && e.Error.Details[0].Message != "" {
			msg += ": " + e.Error.Details[0].Message
		}
		if e.Error.Code != "" {
			msg += " (" + e.Error.Code + ")"
		}
	}
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
	}
	return &APIError{Status: res.StatusCode, Message: msg}
}

// APIError: la API del proveedor rechazó el envío.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("mailer: API %d: %s", e.Status, e.Message) }

func sendZepto(c config, to, bcc []string, replyTo, subject, htmlBody string, atts []Attachment) error {
	addrs := func(l []string) []map[string]interface{} {
		out := []map[string]interface{}{}
		for _, a := range l {
			out = append(out, map[string]interface{}{"email_address": map[string]string{"address": a}})
		}
		return out
	}
	body := map[string]interface{}{
		"from":     map[string]string{"address": c.from, "name": c.fromName},
		"to":       addrs(to),
		"subject":  subject,
		"htmlbody": htmlBody,
	}
	if len(bcc) > 0 {
		body["bcc"] = addrs(bcc)
	}
	if replyTo != "" {
		body["reply_to"] = []map[string]string{{"address": replyTo}}
	}
	if len(atts) > 0 {
		list := []map[string]string{}
		for _, a := range atts {
			ct := a.Type
			if ct == "" {
				ct = "application/octet-stream"
			}
			list = append(list, map[string]string{"name": cleanName(a.Name), "mime_type": ct, "content": base64.StdEncoding.EncodeToString(a.Data)})
		}
		body["attachments"] = list
	}
	u := strings.TrimSpace(os.Getenv("ZEPTOMAIL_URL"))
	if u == "" {
		u = zeptoURL
	}
	return postJSON(u, map[string]string{"Authorization": "Zoho-enczapikey " + c.apiKey}, body)
}

func sendResend(c config, to, bcc []string, replyTo, subject, htmlBody string, atts []Attachment) error {
	body := map[string]interface{}{
		"from":    fmt.Sprintf("%s <%s>", c.fromName, c.from),
		"to":      to,
		"subject": subject,
		"html":    htmlBody,
	}
	if len(bcc) > 0 {
		body["bcc"] = bcc
	}
	if replyTo != "" {
		body["reply_to"] = replyTo
	}
	if len(atts) > 0 {
		list := []map[string]string{}
		for _, a := range atts {
			list = append(list, map[string]string{"filename": cleanName(a.Name), "content": base64.StdEncoding.EncodeToString(a.Data)})
		}
		body["attachments"] = list
	}
	return postJSON(resendURL, map[string]string{"Authorization": "Bearer " + c.apiKey}, body)
}

func sendBrevo(c config, to, bcc []string, replyTo, subject, htmlBody string, atts []Attachment) error {
	emails := func(l []string) []map[string]string {
		out := []map[string]string{}
		for _, a := range l {
			out = append(out, map[string]string{"email": a})
		}
		return out
	}
	body := map[string]interface{}{
		"sender":      map[string]string{"name": c.fromName, "email": c.from},
		"to":          emails(to),
		"subject":     subject,
		"htmlContent": htmlBody,
	}
	if len(bcc) > 0 {
		body["bcc"] = emails(bcc)
	}
	if replyTo != "" {
		body["replyTo"] = map[string]string{"email": replyTo}
	}
	if len(atts) > 0 {
		list := []map[string]string{}
		for _, a := range atts {
			list = append(list, map[string]string{"name": cleanName(a.Name), "content": base64.StdEncoding.EncodeToString(a.Data)})
		}
		body["attachment"] = list
	}
	return postJSON(brevoURL, map[string]string{"api-key": c.apiKey}, body)
}

func cleanName(n string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == '\r' || r == '\n' {
			return '_'
		}
		return r
	}, n)
}

/* ---------------- explicar errores ---------------- */

// Explain traduce un error de envío a algo que se pueda mostrar en el panel.
func Explain(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrNotConfigured) {
		return "No hay forma de enviar correos configurada en el servidor."
	}
	var api *APIError
	if errors.As(err, &api) {
		switch {
		case api.Status == 401 || api.Status == 403:
			return "El servicio de correo rechazó la clave o el remitente (" + api.Message + "). Revisa la clave y que el correo que envía (MAIL_FROM) esté verificado."
		case api.Status == 422 || api.Status == 400:
			return "El servicio de correo no aceptó el envío: " + api.Message
		case api.Status == 429:
			return "Se alcanzó el límite de envíos del servicio de correo. Intenta más tarde."
		}
		return "El servicio de correo respondió con un error: " + api.Message
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "El servidor no pudo conectarse al correo (SMTP): se quedó esperando. Railway bloquea el SMTP en los planes Free/Trial/Hobby; usa ZeptoMail de Zoho (ZEPTOMAIL_TOKEN), Resend o Brevo, o cambia a Railway Pro."
	}
	m := err.Error()
	switch {
	case strings.Contains(m, "connection refused"), strings.Contains(m, "network is unreachable"), strings.Contains(m, "no route to host"):
		return "El servidor no puede conectarse al correo (SMTP). Railway bloquea el SMTP en los planes Free/Trial/Hobby; usa ZeptoMail de Zoho (ZEPTOMAIL_TOKEN), Resend o Brevo, o cambia a Railway Pro."
	case strings.Contains(m, "535"), strings.Contains(m, "Username and Password not accepted"), strings.Contains(m, "BadCredentials"):
		return "Gmail rechazó el usuario o la contraseña de aplicación (SMTP_USER / SMTP_PASS)."
	}
	return "No se pudo enviar el correo: " + m
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s + "\r\n")
	return b.String()
}
