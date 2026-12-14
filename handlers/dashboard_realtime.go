package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// DASHBOARD EN TIEMPO REAL (push).
// El Dashboard del admin se queda escuchando GET /api/admin/dashboard/eventos
// (Server-Sent Events). Cuando cambia algo que mueve sus números — citas,
// ventas y abonos del punto de venta, caja e inventario — el servidor avisa
// y el Dashboard vuelve a pedir sus datos.
//
// Los avisos se juntan: si en 1.5 s llegan varios (hora pico), sale uno
// solo, así la consulta del Dashboard no se repite de más.

// pushBroker: pantallas abiertas escuchando por SSE; los avisos se agrupan.
// Lo usan el Dashboard del admin y el tablero de Laboratorio.
type pushBroker struct {
	mu      sync.Mutex
	subs    map[chan struct{}]bool
	pending bool
	event   string
}

var dashEvents = &pushBroker{subs: map[chan struct{}]bool{}, event: "dashboard"}

func (b *pushBroker) subscribe() chan struct{} {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	b.subs[ch] = true
	b.mu.Unlock()
	return ch
}

func (b *pushBroker) unsubscribe(ch chan struct{}) {
	b.mu.Lock()
	delete(b.subs, ch)
	b.mu.Unlock()
}

// broadcast avisa (agrupado en `wait`) a todas las pantallas abiertas.
func (b *pushBroker) broadcast(wait time.Duration) {
	b.mu.Lock()
	if b.pending || len(b.subs) == 0 {
		b.mu.Unlock()
		return
	}
	b.pending = true
	b.mu.Unlock()
	time.AfterFunc(wait, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.pending = false
		for ch := range b.subs {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	})
}

// serve mantiene abierta la conexión SSE y manda un evento por aviso.
func (b *pushBroker) serve(c *gin.Context) {
	w := c.Writer
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no") // que el proxy no lo retenga
	w.WriteHeader(http.StatusOK)
	flusher, ok := w.(http.Flusher)
	if !ok {
		return
	}
	ch := b.subscribe()
	defer b.unsubscribe(ch)
	fmt.Fprint(w, "retry: 3000\nevent: hola\ndata: 1\n\n")
	flusher.Flush()

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
			fmt.Fprintf(w, "event: %s\ndata: %d\n\n", b.event, time.Now().Unix())
			flusher.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// BroadcastDashboardChanged avisa (agrupado) a los Dashboards abiertos.
func BroadcastDashboardChanged() { dashEvents.broadcast(1500 * time.Millisecond) }

// Rutas que cambian números del Dashboard y no pasan por los avisos de
// citas ni de inventario (caja, abonos y créditos del punto de venta).
// También exámenes de la vista y órdenes de laboratorio (pestaña Optometría).
var dashPaths = []string{"/caja/", "/abonos", "/creditos/", "/pos/", "/api/optometrist/examenes", "/api/optometrist/ordenes-lab", "/sin-orden"}

// NotifyDashboardChanged — middleware global: si una petición que cambia
// algo (no GET) en esas rutas salió bien, avisa al Dashboard y/o al
// tablero de Laboratorio.
func NotifyDashboardChanged() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			return
		}
		if s := c.Writer.Status(); s < 200 || s >= 400 {
			return
		}
		p := c.Request.URL.Path
		for _, k := range dashPaths {
			if strings.Contains(p, k) {
				BroadcastDashboardChanged()
				break
			}
		}
		for _, k := range labPaths {
			if strings.Contains(p, k) {
				BroadcastLabChanged()
				break
			}
		}
	}
}

// DashboardEventos — GET /api/admin/dashboard/eventos (text/event-stream)
func DashboardEventos(c *gin.Context) { dashEvents.serve(c) }

/* ---------- Laboratorio ---------- */

// LABORATORIO EN TIEMPO REAL: el tablero (rol laboratorio y admin) escucha
// GET /api/laboratorio/eventos y vuelve a pedir los trabajos en cuanto
// alguien mueve uno, el optometrista hace una orden o se vende algo que
// va a laboratorio.
var labEvents = &pushBroker{subs: map[chan struct{}]bool{}, event: "laboratorio"}

// Rutas que cambian trabajos de laboratorio.
var labPaths = []string{"/laboratorio/", "/pedidos", "/orden", "/pos/ventas"}

// BroadcastLabChanged avisa (agrupado) a los tableros abiertos.
func BroadcastLabChanged() { labEvents.broadcast(600 * time.Millisecond) }

// LabEventos — GET /api/laboratorio/eventos (text/event-stream)
func LabEventos(c *gin.Context) { labEvents.serve(c) }

/* ---------- Bitácora ---------- */

// BITÁCORA EN TIEMPO REAL: /admin/bitacora escucha
// GET /api/admin/bitacora/eventos y trae lo nuevo en cuanto se guarda
// un registro (clics, páginas, acciones…). Los avisos se juntan cada
// 1.2 s para que una ráfaga de clics no dispare muchas consultas.
var bitEvents = &pushBroker{subs: map[chan struct{}]bool{}, event: "bitacora"}

// BroadcastBitacoraChanged avisa (agrupado) a las Bitácoras abiertas.
func BroadcastBitacoraChanged() { bitEvents.broadcast(1200 * time.Millisecond) }

// BitacoraEventos — GET /api/admin/bitacora/eventos (text/event-stream)
func BitacoraEventos(c *gin.Context) { bitEvents.serve(c) }
