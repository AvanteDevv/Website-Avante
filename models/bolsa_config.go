package models

import (
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"time"

	"avante-optics/db"
)

// CONFIGURACIÓN DE LA BOLSA DE TRABAJO (/admin/vacantes → Configurar
// postulaciones): a qué correos llegan las postulaciones con CV y a qué
// WhatsApp se postulan. Tabla bolsa_config (una fila, id=1).

type BolsaConfig struct {
	Correos  []string `json:"correos"`  // vacío = BOLSA_EMAIL o la cuenta que envía
	WhatsApp string   `json:"whatsapp"` // 52 + 10 dígitos; vacío = el de la sucursal
}

var bolsaCache = struct {
	sync.Mutex
	c  *BolsaConfig
	at time.Time
}{}

// GetBolsaConfig (con caché de 1 minuto; se renueva al guardar).
func GetBolsaConfig() BolsaConfig {
	bolsaCache.Lock()
	defer bolsaCache.Unlock()
	if bolsaCache.c != nil && time.Since(bolsaCache.at) < time.Minute {
		return *bolsaCache.c
	}
	c := BolsaConfig{Correos: []string{}}
	var correos string
	if err := db.DB.QueryRow("SELECT correos, whatsapp FROM bolsa_config WHERE id = 1").Scan(&correos, &c.WhatsApp); err == nil {
		for _, a := range strings.Split(correos, ",") {
			if a = strings.TrimSpace(a); a != "" {
				c.Correos = append(c.Correos, a)
			}
		}
	}
	bolsaCache.c, bolsaCache.at = &c, time.Now()
	return c
}

var bolsaDig = regexp.MustCompile(`\D`)

// Limpiar valida los correos y el WhatsApp. Regresa un mensaje si algo está mal.
func (c *BolsaConfig) Limpiar() string {
	seen := map[string]bool{}
	out := []string{}
	for _, a := range c.Correos {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || seen[a] {
			continue
		}
		if p, err := mail.ParseAddress(a); err != nil || p.Address != a || !strings.Contains(a[strings.LastIndex(a, "@"):], ".") {
			return "Revisa el correo «" + a + "»."
		}
		seen[a] = true
		out = append(out, a)
	}
	if len(out) > 5 {
		return "Puedes poner hasta 5 correos."
	}
	c.Correos = out
	w := bolsaDig.ReplaceAllString(c.WhatsApp, "")
	switch {
	case w == "":
	case len(w) == 10:
		w = "52" + w
	case len(w) == 12 && strings.HasPrefix(w, "52"), len(w) == 11 && strings.HasPrefix(w, "1"):
	default:
		return "El WhatsApp debe tener 10 dígitos."
	}
	c.WhatsApp = w
	return ""
}

func SaveBolsaConfig(c BolsaConfig) error {
	_, err := db.DB.Exec(`INSERT INTO bolsa_config (id, correos, whatsapp, updated_at) VALUES (1, ?, ?, ?)
		ON DUPLICATE KEY UPDATE correos = VALUES(correos), whatsapp = VALUES(whatsapp), updated_at = VALUES(updated_at)`,
		strings.Join(c.Correos, ","), c.WhatsApp, vacNow())
	if err == nil {
		bolsaCache.Lock()
		bolsaCache.c = nil
		bolsaCache.Unlock()
	}
	return err
}
