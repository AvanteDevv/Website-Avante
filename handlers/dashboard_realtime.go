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

type dashBroker struct {
	mu      sync.Mutex
	subs    map[chan struct{}]bool
	pending bool
}

var dashEvents = &dashBroker{subs: map[chan struct{}]bool{}}

func (b *dashBroker) subscribe() chan struct{} {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	b.subs[ch] = true
	b.mu.Unlock()
	return ch
}

func (b *dashBroker) unsubscribe(ch chan struct{}) {
	b.mu.Lock()
	delete(b.subs, ch)
	b.mu.Unlock()
}

// BroadcastDashboardChanged avisa (agrupado) a los Dashboards abiertos.
func BroadcastDashboardChanged() {
	dashEvents.mu.Lock()
	if dashEvents.pending || len(dashEvents.subs) == 0 {
		dashEvents.mu.Unlock()
		return
	}
	dashEvents.pending = true
	dashEvents.mu.Unlock()
	time.AfterFunc(1500*time.Millisecond, func() {
		dashEvents.mu.Lock()
		defer dashEvents.mu.Unlock()
		dashEvents.pending = false
		for ch := range dashEvents.subs {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	})
}

// Rutas que cambian números del Dashboard y no pasan por los avisos de
// citas ni de inventario (caja, abonos y créditos del punto de venta).
var dashPaths = []string{"/caja/", "/abonos", "/creditos/", "/pos/"}

// NotifyDashboardChanged — middleware global: si una petición que cambia
// algo (no GET) en esas rutas salió bien, avisa al Dashboard.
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
				return
			}
		}
	}
}

// DashboardEventos — GET /api/admin/dashboard/eventos (text/event-stream)
func DashboardEventos(c *gin.Context) {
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
	ch := dashEvents.subscribe()
	defer dashEvents.unsubscribe(ch)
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
			fmt.Fprintf(w, "event: dashboard\ndata: %d\n\n", time.Now().Unix())
			flusher.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
