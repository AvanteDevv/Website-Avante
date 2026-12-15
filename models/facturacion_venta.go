package models

import (
	"math"
	"strconv"
	"strings"

	"avante-optics/db"
)

// VENTA DEL TICKET (solo panel de Facturación: admin y auxiliar
// administrativo). Si el cliente escribió el número de su ticket, o el
// auxiliar liga la solicitud a mano con el folio de la venta, se trae la
// venta del punto de venta: cliente, productos, importes con el IVA
// desglosado, cómo pagó y avisos (no existe, cancelada, ya pedida en otra
// solicitud, el nombre o la forma de pago no coinciden). El cliente no ve
// nada de esto: en la página pública solo escribe su número.

type FacturaVentaProducto struct {
	Clave       string  `json:"clave"`
	Descripcion string  `json:"descripcion"`
	Cantidad    int     `json:"cantidad"`
	Precio      float64 `json:"precio"`
	Descuento   float64 `json:"descuento"` // %
	Importe     float64 `json:"importe"`
}

type FacturaVentaPago struct {
	Forma string  `json:"forma"`
	Monto float64 `json:"monto"`
}

type FacturaVenta struct {
	Folio      int64                  `json:"folio"`
	Manual     bool                   `json:"manual"` // la ligó el auxiliar (no el número que escribió el cliente)
	Existe     bool                   `json:"existe"`
	Fecha      string                 `json:"fecha,omitempty"`
	Cajero     string                 `json:"cajero,omitempty"`
	Cliente    string                 `json:"cliente,omitempty"`
	Celular    string                 `json:"celular,omitempty"`
	Correo     string                 `json:"correo,omitempty"`
	Empresa    string                 `json:"empresa,omitempty"`
	Productos  []FacturaVentaProducto `json:"productos,omitempty"`
	Subtotal   float64                `json:"subtotal"`
	Descuento  float64                `json:"descuento"`
	Total      float64                `json:"total"`
	Base       float64                `json:"base"` // total sin IVA
	IVA        float64                `json:"iva"`
	Pagos      []FacturaVentaPago     `json:"pagos,omitempty"`
	Cancelada  bool                   `json:"cancelada"`
	TicketURL  string                 `json:"ticket_url,omitempty"` // lo llena el handler
	Avisos     []string               `json:"avisos"`
	OtrasSolic []int64                `json:"otras_solicitudes,omitempty"`
}

// folioDeTicket: el número de venta que escribió el cliente ("14857",
// "No. 14857", "#14857" → 14857).
func folioDeTicket(s string) int64 {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if d == "" || len(d) > 12 {
		return 0
	}
	n, _ := strconv.ParseInt(d, 10, 64)
	return n
}

// ValidarTicketFactura: el número que escribe el cliente en /facturacion
// tiene que ser de una venta que exista, no esté cancelada y no se haya
// pedido facturar ya. Regresa el folio, o el mensaje para el cliente (sin
// mostrarle nada de la venta).
func ValidarTicketFactura(texto string) (int64, string) {
	folio := folioDeTicket(texto)
	if folio == 0 {
		return 0, "Escribe el número de tu ticket: viene en tu ticket junto a “No. TICKET”."
	}
	n := strconv.FormatInt(folio, 10)
	var cancelada bool
	if err := db.DB.QueryRow("SELECT cancelada FROM pos_sales WHERE id = ?", folio).Scan(&cancelada); err != nil {
		return 0, "No encontramos el ticket " + n + ". Revisa el número (viene junto a “No. TICKET”) o sube la foto de tu ticket."
	}
	if cancelada {
		return 0, "El ticket " + n + " está cancelado, así que no se puede facturar. Si crees que es un error, pregunta en sucursal."
	}
	if otras, err := solicitudesDeVenta(folio, 0); err == nil && len(otras) > 0 {
		return 0, "Ya recibimos una solicitud de factura del ticket " + n + ". Si necesitas corregir algún dato, responde al correo que te enviamos."
	}
	return folio, ""
}

// VentaDeSolicitud: el folio de venta de la solicitud (el ligado a mano
// gana sobre el número que escribió el cliente) y si es manual.
func VentaDeSolicitud(f *SolicitudFactura) (int64, bool) {
	if f.VentaFolio > 0 {
		return f.VentaFolio, true
	}
	return folioDeTicket(f.TicketFolio), false
}

func r2(x float64) float64 { return math.Round(x*100) / 100 }

func GetFacturaVenta(f *SolicitudFactura) (*FacturaVenta, error) {
	folio, manual := VentaDeSolicitud(f)
	v := &FacturaVenta{Folio: folio, Manual: manual, Avisos: []string{}}
	if folio == 0 {
		return v, nil
	}
	d, err := GetPosSale(folio)
	if err == ErrPosSaleNotFound {
		v.Avisos = append(v.Avisos, "No existe una venta con el número "+strconv.FormatInt(folio, 10)+".")
		return v, nil
	}
	if err != nil {
		return nil, err
	}
	v.Existe = true
	v.Fecha, v.Cajero, v.Cliente = d.Fecha, d.Cajero, d.Cliente
	v.Subtotal, v.Descuento, v.Total, v.Cancelada = d.Subtotal, d.Descuento, d.Total, d.Cancelada
	if d.ClientID > 0 {
		var nombre string
		_ = db.DB.QueryRow(`SELECT COALESCE(nombre, ''), COALESCE(celular, ''), COALESCE(correo, ''), COALESCE(empresa, '')
			FROM pos_clients WHERE id = ?`, d.ClientID).Scan(&nombre, &v.Celular, &v.Correo, &v.Empresa)
		if v.Cliente == "" {
			v.Cliente = nombre
		}
	}

	// Productos e IVA: los precios ya traen IVA (16%) en los artículos que
	// lo llevan; el descuento de la venta se reparte entre los renglones.
	ivaDe := map[int64]bool{}
	ids := []string{}
	for _, p := range d.Productos {
		if p.InventoryID > 0 {
			ids = append(ids, strconv.FormatInt(p.InventoryID, 10))
		}
	}
	if len(ids) > 0 {
		if rows, err := db.DB.Query("SELECT id, iva FROM inventory_items WHERE id IN (" + strings.Join(ids, ",") + ")"); err == nil {
			for rows.Next() {
				var id int64
				var iva bool
				if rows.Scan(&id, &iva) == nil {
					ivaDe[id] = iva
				}
			}
			rows.Close()
		}
	}
	suma := 0.0
	for _, p := range d.Productos {
		suma += p.Importe
	}
	factor := 1.0
	if suma > 0 {
		factor = d.Total / suma
	}
	base := 0.0
	for _, p := range d.Productos {
		v.Productos = append(v.Productos, FacturaVentaProducto{p.Clave, p.Descripcion, p.Cantidad, p.Precio, p.Descuento, p.Importe})
		imp := p.Importe * factor
		if iva, ok := ivaDe[p.InventoryID]; !ok || iva {
			// sin dato del artículo (borrado o venta vieja): se toma con IVA
			base += imp / 1.16
		} else {
			base += imp
		}
	}
	v.Base = r2(base)
	v.IVA = r2(d.Total - v.Base)

	for _, x := range []FacturaVentaPago{{"Efectivo", d.Efectivo}, {"Tarjeta", d.Tarjeta}, {"Transferencia", d.Transferencia},
		{"Vales", d.Vales}, {"Cheque", d.Cheque}, {"Crédito (a deber)", d.Credito}} {
		if x.Monto > 0.004 {
			v.Pagos = append(v.Pagos, x)
		}
	}

	// Avisos
	if v.Cancelada {
		v.Avisos = append(v.Avisos, "La venta está cancelada.")
	}
	if otras, err := solicitudesDeVenta(folio, f.ID); err == nil && len(otras) > 0 {
		v.OtrasSolic = otras
		lst := make([]string, len(otras))
		for i, id := range otras {
			lst[i] = "#" + strconv.FormatInt(id, 10)
		}
		v.Avisos = append(v.Avisos, "Este ticket ya se pidió facturar en la solicitud "+strings.Join(lst, ", ")+".")
	}
	if n1, n2 := NormalizePatientName(f.Nombre), NormalizePatientName(v.Cliente); n2 != "" && n1 != "" &&
		!strings.Contains(n1, n2) && !strings.Contains(n2, n1) && !mismasPalabras(n1, n2) {
		v.Avisos = append(v.Avisos, "El nombre de la venta ("+v.Cliente+") no coincide con el de la solicitud.")
	}
	if !pagoCoincide(f.FormaPago, d) {
		v.Avisos = append(v.Avisos, "La forma de pago de la solicitud ("+f.FormaLabel+") no aparece en la venta.")
	}
	return v, nil
}

// Dos nombres "coinciden" si comparten al menos dos palabras
// (p. ej. "KAREN FLORES" y "KAREN LIZETH FLORES GASTELUM").
func mismasPalabras(a, b string) bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(a) {
		if len(w) > 2 {
			set[w] = true
		}
	}
	n := 0
	for _, w := range strings.Fields(b) {
		if set[w] {
			n++
		}
	}
	return n >= 2
}

func pagoCoincide(forma string, d *PosSaleDetail) bool {
	switch forma {
	case "01":
		return d.Efectivo > 0.004
	case "28", "04":
		return d.Tarjeta > 0.004
	case "03":
		return d.Transferencia > 0.004
	}
	return true
}

// solicitudesDeVenta: otras solicitudes ligadas a la misma venta.
func solicitudesDeVenta(folio, sinID int64) ([]int64, error) {
	rows, err := db.DB.Query(`SELECT id, ticket_folio, COALESCE(venta_folio, 0) FROM solicitudes_factura
		WHERE id <> ? AND (venta_folio = ? OR ticket_folio <> '')`, sinID, folio)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id, vf int64
		var tf string
		if rows.Scan(&id, &tf, &vf) != nil {
			continue
		}
		s := &SolicitudFactura{TicketFolio: tf, VentaFolio: vf}
		if f, _ := VentaDeSolicitud(s); f == folio {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}

// SetFacturaVenta: el auxiliar liga la solicitud a una venta (0 = quitar).
func SetFacturaVenta(id, folio int64) error {
	var arg any
	if folio > 0 {
		arg = folio
	}
	res, err := db.DB.Exec("UPDATE solicitudes_factura SET venta_folio = ?, updated_at = ? WHERE id = ?", arg, vacNow(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetSolicitudFactura(id); err != nil {
			return err
		}
	}
	return nil
}
