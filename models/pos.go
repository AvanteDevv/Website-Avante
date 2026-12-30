package models

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
	_ "time/tzdata" // zona horaria de Hermosillo aunque el servidor no la traiga

	"avante-optics/db"
)

// ⚠️ Ajusta "avante-optics" en el import de arriba para que coincida con
// el nombre del módulo en tu go.mod.
//
// Punto de venta (Recepción): clientes, ventas, créditos y abonos.
//
// Crédito = lo que el cliente queda a deber de una venta. En la óptica
// normalmente deja un anticipo (efectivo, tarjeta…) y paga el resto al
// recoger sus lentes: ese resto es el crédito, y cada pago posterior es
// un abono. No tiene nada que ver con meses sin intereses.

var (
	ErrPosClientDuplicate  = errors.New("ya existe un cliente con ese número")
	ErrPosClientNotFound   = errors.New("cliente no encontrado")
	ErrPosCreditNotFound   = errors.New("crédito no encontrado")
	ErrPosPaymentNotFound  = errors.New("abono no encontrado")
	ErrPosCreditLimit      = errors.New("el crédito pasa del límite del cliente")
	ErrPosPaymentTooBig    = errors.New("el abono es mayor que el saldo")
	ErrPosPaymentNotToday  = errors.New("solo se pueden cancelar abonos del mismo día")
	ErrPosPaymentCancelled = errors.New("ese abono ya estaba cancelado")
)

// posLoc: las fechas (vencimientos, "hoy") van en hora de Hermosillo,
// aunque el servidor (Railway) esté en UTC.
var posLoc = func() *time.Location {
	if l, err := time.LoadLocation("America/Hermosillo"); err == nil {
		return l
	}
	return time.FixedZone("MST", -7*3600)
}()

// PosToday regresa la fecha de hoy en Hermosillo ("YYYY-MM-DD").
func PosToday() string { return time.Now().In(posLoc).Format("2006-01-02") }

// posNow: fecha y hora de Hermosillo para guardar en created_at (así
// "hoy", los filtros por fecha y la hora del ticket no se recorren 7 h).
func posNow() string { return time.Now().In(posLoc).Format("2006-01-02 15:04:05") }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

/* =========================================================
   CLIENTES
   ========================================================= */

type PosClient struct {
	ID            int64   `json:"id"`
	Numero        string  `json:"numero"`
	Clave         string  `json:"clave"`
	Nombre        string  `json:"nombre"`
	Celular       string  `json:"celular"`
	Representante string  `json:"representante"`
	DiasCredito   int     `json:"dias"`
	LimiteCredito float64 `json:"limite"`
	// Perfil (los mismos datos de Clarito+). Clave = folio de miembro
	// Clarito+ (vacía = no es miembro).
	Correo     string `json:"correo"`
	Nacimiento string `json:"nacimiento"` // "YYYY-MM-DD" o ""
	Direccion  string `json:"direccion"`
	Tipo       string `json:"tipo"`    // "Particular" | "Empresa"
	Empresa    string `json:"empresa"` // nombre de la empresa (si es Empresa)
	Pasatiempo string `json:"pasatiempo"`
	Profesion  string `json:"profesion"`
	// Calculados a partir de sus créditos abiertos:
	Saldo        float64 `json:"saldo"`         // lo que debe en total
	SaldoVencido float64 `json:"saldo_vencido"` // de eso, lo que ya pasó su fecha
	ProximoVence string  `json:"proximo_vence"` // vencimiento más cercano con saldo ("" = ninguno)
	Creditos     int     `json:"creditos"`      // créditos con saldo
	// Dependiente: a quién pertenece (su titular) y qué es de él.
	TitularID     int64  `json:"titular_id,omitempty"`
	Parentesco    string `json:"parentesco,omitempty"`
	TitularNombre string `json:"titular_nombre,omitempty"`
}

const posClientSelect = `
	SELECT c.id, c.numero, c.clave, c.nombre, c.celular, c.representante, c.dias_credito, c.limite_credito,
	       c.correo, c.nacimiento, c.direccion, c.tipo, c.empresa, c.pasatiempo, c.profesion,
	       COALESCE(SUM(cr.saldo), 0),
	       COALESCE(SUM(CASE WHEN cr.vence IS NOT NULL AND cr.vence < ? THEN cr.saldo ELSE 0 END), 0),
	       COALESCE(DATE_FORMAT(MIN(cr.vence), '%Y-%m-%d'), ''),
	       COUNT(cr.id),
	       COALESCE(c.titular_id, 0), c.parentesco, COALESCE(MAX(t.nombre), '')
	FROM pos_clients c
	LEFT JOIN pos_clients t ON t.id = c.titular_id
	LEFT JOIN pos_credits cr ON cr.client_id = c.id AND cr.saldo > 0`

func scanPosClient(sc interface{ Scan(...interface{}) error }) (PosClient, error) {
	var c PosClient
	err := sc.Scan(&c.ID, &c.Numero, &c.Clave, &c.Nombre, &c.Celular, &c.Representante, &c.DiasCredito, &c.LimiteCredito,
		&c.Correo, &c.Nacimiento, &c.Direccion, &c.Tipo, &c.Empresa, &c.Pasatiempo, &c.Profesion,
		&c.Saldo, &c.SaldoVencido, &c.ProximoVence, &c.Creditos,
		&c.TitularID, &c.Parentesco, &c.TitularNombre)
	c.Saldo, c.SaldoVencido = round2(c.Saldo), round2(c.SaldoVencido)
	return c, err
}

// ListPosClients busca clientes por número, clave, nombre o celular
// (todas las palabras deben aparecer). Sin búsqueda regresa primero a los
// que deben algo y luego los más recientes.
func ListPosClients(q string, limit int) ([]PosClient, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	args := []interface{}{PosToday()}
	where := []string{}
	for _, w := range strings.Fields(strings.ToLower(q)) {
		like := "%" + w + "%"
		where = append(where, "(LOWER(c.nombre) LIKE ? OR c.numero LIKE ? OR LOWER(c.clave) LIKE ? OR c.celular LIKE ? OR LOWER(c.correo) LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	query := posClientSelect
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " GROUP BY c.id ORDER BY (COALESCE(SUM(cr.saldo),0) > 0) DESC, c.clave <> '' DESC, c.id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := db.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PosClient{}
	for rows.Next() {
		c, err := scanPosClient(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetPosClient trae un cliente con su saldo.
func GetPosClient(id int64) (*PosClient, error) {
	c, err := scanPosClient(db.DB.QueryRow(posClientSelect+" WHERE c.id = ? GROUP BY c.id", PosToday(), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPosClientNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// NextPosClientNumero sugiere el siguiente No. de cliente (el mayor
// número + 1). Si el número es personalizado (p. ej. "VIP-1") se ignora.
func NextPosClientNumero() (string, error) {
	var max sql.NullInt64
	err := db.DB.QueryRow("SELECT MAX(CAST(numero AS UNSIGNED)) FROM pos_clients WHERE numero REGEXP '^[0-9]+$'").Scan(&max)
	if err != nil {
		return "1", err
	}
	return fmt.Sprint(max.Int64 + 1), nil
}

// CreatePosClient guarda un cliente nuevo.
func CreatePosClient(c PosClient, createdBy string) (*PosClient, error) {
	res, err := db.DB.Exec(
		`INSERT INTO pos_clients (numero, clave, nombre, celular, representante, dias_credito, limite_credito,
		        correo, nacimiento, direccion, tipo, empresa, pasatiempo, profesion, created_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Numero, c.Clave, c.Nombre, c.Celular, c.Representante, c.DiasCredito, round2(c.LimiteCredito),
		c.Correo, c.Nacimiento, c.Direccion, c.Tipo, c.Empresa, c.Pasatiempo, c.Profesion, createdBy,
	)
	if err != nil {
		if strings.Contains(err.Error(), "1062") {
			return nil, ErrPosClientDuplicate
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return GetPosClient(id)
}

// UpdatePosClient cambia los datos de un cliente (No., clave, nombre,
// celular, representante, días y límite de crédito). Sus ventas y
// créditos se quedan igual; las ventas guardan el nombre que tenía el
// cliente al momento de venderle.
func UpdatePosClient(id int64, c PosClient) (*PosClient, error) {
	_, err := db.DB.Exec(
		`UPDATE pos_clients SET numero = ?, clave = ?, nombre = ?, celular = ?, representante = ?,
		        dias_credito = ?, limite_credito = ?, correo = ?, nacimiento = ?, direccion = ?,
		        tipo = ?, empresa = ?, pasatiempo = ?, profesion = ?
		 WHERE id = ?`,
		c.Numero, c.Clave, c.Nombre, c.Celular, c.Representante, c.DiasCredito, round2(c.LimiteCredito),
		c.Correo, c.Nacimiento, c.Direccion, c.Tipo, c.Empresa, c.Pasatiempo, c.Profesion, id,
	)
	if err != nil {
		if strings.Contains(err.Error(), "1062") {
			return nil, ErrPosClientDuplicate
		}
		return nil, err
	}
	// Si el id no existe, GetPosClient regresa ErrPosClientNotFound.
	return GetPosClient(id)
}

/* =========================================================
   VENTAS
   ========================================================= */

type PosSaleItem struct {
	InventoryID int64   `json:"inventory_id"`
	Clave       string  `json:"clave"`
	Descripcion string  `json:"descripcion"`
	Cantidad    int     `json:"cantidad"`
	Precio      float64 `json:"precio"`
	Descuento   float64 `json:"descuento"` // %
	Importe     float64 `json:"importe"`
	// Números de rastreo de las piezas que salieron en este renglón
	// (vacío en servicios y en ventas viejas sin piezas).
	Rastreo []string `json:"rastreo,omitempty"`
	// Express: en esta mica se pidió el servicio express (solo micas, ver
	// EsMicaSQL). Se cobra aparte el renglón "SERVICIO EXPRESS" y el pedido
	// sale urgente al optometrista y con «Express» en el laboratorio.
	Express bool `json:"express,omitempty"`
	// CargoExpress: este renglón es el cobro del servicio express (sin
	// artículo de inventario), justo debajo de su mica.
	CargoExpress bool `json:"cargo_express,omitempty"`
}

// ErrExpressNoDisponible: pidieron express pero el servicio está apagado.
var ErrExpressNoDisponible = errors.New("el servicio express no está disponible ahora")

type PosPayments struct {
	Efectivo      float64 `json:"efectivo"`
	Tarjeta       float64 `json:"tarjeta"`
	Transferencia float64 `json:"transferencia"`
	Vales         float64 `json:"vales"`
	Cheque        float64 `json:"cheque"`
	Credito       float64 `json:"credito"`
}

type PosSale struct {
	ID       int64  `json:"folio"`
	ClientID int64  `json:"client_id,omitempty"`
	Cliente  string `json:"cliente"`
	// Paciente: quien usa los lentes cuando no es el cliente que paga (un
	// dependiente suyo). 0 / "" = el mismo cliente.
	PacienteID int64         `json:"paciente_id,omitempty"`
	Paciente   string        `json:"paciente,omitempty"`
	Parentesco string        `json:"parentesco,omitempty"`
	Cajero     string        `json:"cajero"`
	Subtotal   float64       `json:"subtotal"`
	Descuento  float64       `json:"descuento"`
	Total      float64       `json:"total"`
	Pagos      PosPayments   `json:"pagos"`
	Cambio     float64       `json:"cambio"`
	Referencia string        `json:"referencia"`
	Items      []PosSaleItem `json:"productos"`
	CreatedAt  time.Time     `json:"fecha"`
	// Propina (opcional, aparte del total). En efectivo no entra al corte.
	Propina      float64 `json:"propina"`
	PropinaForma string  `json:"propina_forma"`
	// Si quedó algo a crédito:
	// Pedido con clave de rastreo (si la venta lleva productos).
	Pedido   *PosPedido `json:"pedido,omitempty"`
	CreditID int64      `json:"credit_id,omitempty"`
	Vence    string     `json:"vence,omitempty"` // "YYYY-MM-DD" o "" si el cliente no tiene días de crédito
}

// PosStockError: no alcanzó la existencia de un producto.
type PosStockError struct {
	Descripcion string
	Disponible  int
}

func (e *PosStockError) Error() string {
	return fmt.Sprintf("solo hay %d en existencia de %s", e.Disponible, e.Descripcion)
}

// CreatePosSale guarda la venta en una sola transacción: descuenta el
// inventario, guarda el ticket con sus productos y, si quedó algo a
// crédito, abre el crédito del cliente (revisando su límite).
// Los importes los recalcula aquí; no se confía en los del navegador.
func CreatePosSale(s PosSale) (*PosSale, error) {
	fin := cajaEscribe() // candado de la caja (ver cajaGate): hasta el commit
	defer fin()
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Productos: precio y existencia salen del inventario.
	var subtotal, total float64
	stocks := make([]int, len(s.Items))          // existencia antes de vender (kárdex)
	cargos := make([]*PosSaleItem, len(s.Items)) // servicio express de cada mica
	var exp *ExpressServicio
	for i := range s.Items {
		it := &s.Items[i]
		var desc, clave string
		var precio float64
		var stock int
		var servicio, mica bool
		err := tx.QueryRow("SELECT descripcion, COALESCE(clave,''), precio_venta, cantidad_actual, servicio, "+EsMicaSQL("inventory_items")+" FROM inventory_items WHERE id = ? FOR UPDATE", it.InventoryID).
			Scan(&desc, &clave, &precio, &stock, &servicio, &mica)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("un producto de la venta ya no existe en el inventario")
		}
		if err != nil {
			return nil, err
		}
		if it.Cantidad <= 0 {
			it.Cantidad = 1
		}
		if !servicio && stock < it.Cantidad {
			return nil, &PosStockError{Descripcion: desc, Disponible: stock}
		}
		if it.Descuento < 0 {
			it.Descuento = 0
		}
		if it.Descuento > 100 {
			it.Descuento = 100
		}
		it.Descripcion, it.Clave, it.Precio = desc, clave, round2(precio)
		it.CargoExpress = false
		it.Express = it.Express && mica
		it.Importe = round2(it.Precio * float64(it.Cantidad) * (1 - it.Descuento/100))
		subtotal += it.Precio * float64(it.Cantidad)
		total += it.Importe
		// Servicio express: renglón aparte con el precio del servicio (por
		// mica vendida; por ahora sin descuento), justo debajo de ella.
		if it.Express {
			if exp == nil {
				e := GetExpressServicio()
				exp = &e
			}
			if !exp.Activo {
				return nil, ErrExpressNoDisponible
			}
			c := &PosSaleItem{Clave: "EXPRESS", Descripcion: "SERVICIO EXPRESS", Cantidad: it.Cantidad,
				Precio: exp.Precio, Importe: round2(exp.Precio * float64(it.Cantidad)), CargoExpress: true}
			cargos[i] = c
			subtotal += c.Importe
			total += c.Importe
		}
		// Los servicios no llevan existencia: no se descuentan ni van al kárdex.
		if servicio {
			stocks[i] = -1
			continue
		}
		if _, err := tx.Exec("UPDATE inventory_items SET cantidad_actual = cantidad_actual - ? WHERE id = ?", it.Cantidad, it.InventoryID); err != nil {
			return nil, err
		}
		stocks[i] = stock
	}
	// El cobro express va en la lista justo después de su mica (sin
	// existencia: como un servicio).
	if exp != nil {
		items, st := make([]PosSaleItem, 0, len(s.Items)+1), make([]int, 0, len(s.Items)+1)
		for i := range s.Items {
			items, st = append(items, s.Items[i]), append(st, stocks[i])
			if cargos[i] != nil {
				items, st = append(items, *cargos[i]), append(st, -1)
			}
		}
		s.Items, stocks = items, st
	}
	s.Subtotal, s.Total = round2(subtotal), round2(total)
	s.Descuento = round2(s.Subtotal - s.Total)

	p := &s.Pagos
	for _, v := range []*float64{&p.Efectivo, &p.Tarjeta, &p.Transferencia, &p.Vales, &p.Cheque, &p.Credito} {
		if *v < 0 {
			*v = 0
		}
		*v = round2(*v)
	}
	noCash := round2(p.Tarjeta + p.Transferencia + p.Vales + p.Cheque + p.Credito)
	if noCash > s.Total {
		return nil, fmt.Errorf("tarjeta, transferencia, vales, cheque y crédito no pueden pasar del total (solo el efectivo da cambio)")
	}
	paid := round2(noCash + p.Efectivo)
	if paid < s.Total {
		return nil, fmt.Errorf("falta cobrar %.2f", round2(s.Total-paid))
	}
	s.Cambio = round2(paid - s.Total)
	s.Propina = round2(s.Propina)
	if s.Propina < 0 || s.Propina > 100000 {
		return nil, fmt.Errorf("la propina no es válida")
	}
	switch s.PropinaForma {
	case "efectivo", "tarjeta", "transferencia", "vales", "cheque":
	default:
		s.PropinaForma = "efectivo"
	}
	if s.Propina == 0 {
		s.PropinaForma = ""
	}

	// Cliente y crédito
	var client *PosClient
	if s.ClientID > 0 {
		var c PosClient
		err := tx.QueryRow("SELECT id, nombre, dias_credito, limite_credito FROM pos_clients WHERE id = ? FOR UPDATE", s.ClientID).
			Scan(&c.ID, &c.Nombre, &c.DiasCredito, &c.LimiteCredito)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPosClientNotFound
		}
		if err != nil {
			return nil, err
		}
		client = &c
		s.Cliente = c.Nombre
	}
	// Paciente (dependiente del cliente).
	var pacArg interface{}
	if s.PacienteID > 0 && client != nil && s.PacienteID != client.ID {
		nom, par, err := posPaciente(tx, client.ID, s.PacienteID)
		if err != nil {
			return nil, err
		}
		s.Paciente, s.Parentesco, pacArg = nom, par, s.PacienteID
	} else {
		s.PacienteID, s.Paciente, s.Parentesco = 0, "", ""
	}
	if p.Credito > 0 {
		if client == nil {
			return nil, fmt.Errorf("para dejar algo a crédito elige un cliente")
		}
		if client.LimiteCredito > 0 {
			var saldo float64
			if err := tx.QueryRow("SELECT COALESCE(SUM(saldo),0) FROM pos_credits WHERE client_id = ? AND saldo > 0", client.ID).Scan(&saldo); err != nil {
				return nil, err
			}
			if round2(saldo+p.Credito) > round2(client.LimiteCredito) {
				return nil, fmt.Errorf("%w: le quedan %.2f disponibles", ErrPosCreditLimit, round2(client.LimiteCredito-saldo))
			}
		}
	}
	if s.Cliente == "" {
		s.Cliente = "PÚBLICO EN GENERAL"
	}

	var clientArg interface{}
	if client != nil {
		clientArg = client.ID
	}
	res, err := tx.Exec(
		`INSERT INTO pos_sales (client_id, cliente, paciente_id, paciente, paciente_parentesco, cajero, subtotal, descuento, total, efectivo, tarjeta, transferencia, vales, cheque, credito, cambio, referencia, propina, propina_forma, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		clientArg, s.Cliente, pacArg, s.Paciente, s.Parentesco, s.Cajero, s.Subtotal, s.Descuento, s.Total,
		p.Efectivo, p.Tarjeta, p.Transferencia, p.Vales, p.Cheque, p.Credito, s.Cambio, s.Referencia, s.Propina, s.PropinaForma, posNow(),
	)
	if err != nil {
		return nil, err
	}
	s.ID, _ = res.LastInsertId()
	for i, it := range s.Items {
		var invArg interface{}
		if it.InventoryID > 0 {
			invArg = it.InventoryID
		}
		if _, err := tx.Exec(
			`INSERT INTO pos_sale_items (sale_id, inventory_id, clave, descripcion, cantidad, precio, descuento, importe, express, cargo_express) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			s.ID, invArg, it.Clave, it.Descripcion, it.Cantidad, it.Precio, it.Descuento, it.Importe, it.Express, it.CargoExpress,
		); err != nil {
			return nil, err
		}
		// Kárdex (Inventario → Movimientos): salida por venta.
		if stocks[i] < 0 {
			continue // servicio
		}
		logInvVenta(tx, it.InventoryID, it.Cantidad, stocks[i], s.ID, s.Cajero)
	}
	// Números de rastreo que quedaron vendidos (van en el ticket).
	if err := fillPosRastreo(tx, s.ID, s.Items); err != nil {
		log.Printf("pos: rastreo de la venta %d: %v", s.ID, err)
	}

	if p.Credito > 0 {
		hoy := time.Now().In(posLoc)
		var venceArg interface{}
		if client.DiasCredito > 0 {
			s.Vence = hoy.AddDate(0, 0, client.DiasCredito).Format("2006-01-02")
			venceArg = s.Vence
		}
		res, err := tx.Exec(
			"INSERT INTO pos_credits (sale_id, client_id, monto, saldo, fecha, vence) VALUES (?, ?, ?, ?, ?, ?)",
			s.ID, client.ID, p.Credito, p.Credito, hoy.Format("2006-01-02"), venceArg,
		)
		if err != nil {
			return nil, err
		}
		s.CreditID, _ = res.LastInsertId()
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	fin()
	s.CreatedAt = time.Now().In(posLoc)
	// Pedido con clave de rastreo: si falla, la venta ya quedó; se puede
	// crear después desde Ventas.
	if ped, err := CreatePosPedido(s.ID, s.Cajero); err == nil {
		s.Pedido = ped
	} else if !errors.Is(err, ErrPosPedidoSinProductos) {
		log.Printf("pos: no se pudo abrir el pedido de la venta %d: %v", s.ID, err)
	}
	return &s, nil
}

/* =========================================================
   CRÉDITOS Y ABONOS
   ========================================================= */

type PosCreditPayment struct {
	ID         int64   `json:"id"`
	CreditID   int64   `json:"credit_id"`
	Monto      float64 `json:"monto"`
	FormaPago  string  `json:"forma_pago"`
	Referencia string  `json:"referencia"`
	Cajero     string  `json:"cajero"`
	Fecha      string  `json:"fecha"`
	CreatedAt  string  `json:"created_at"` // "YYYY-MM-DDTHH:MM:SS" hora de Hermosillo
	Cancelado  bool    `json:"cancelado"`
	CancelPor  string  `json:"cancelado_por,omitempty"`
	Cancelable bool    `json:"cancelable"` // del mismo día y no cancelado
}

type PosCredit struct {
	ID        int64              `json:"id"`
	Folio     int64              `json:"folio"` // ticket de la venta
	Fecha     string             `json:"fecha"`
	Vence     string             `json:"vence"`
	Monto     float64            `json:"monto"`
	Abonado   float64            `json:"abonado"`
	Saldo     float64            `json:"saldo"`
	Vencido   bool               `json:"vencido"`
	Productos string             `json:"productos"` // resumen de lo que se vendió
	Abonos    []PosCreditPayment `json:"abonos"`
}

// ListPosClientCredits: los créditos del cliente (con saldo primero) y
// los abonos de cada uno.
func ListPosClientCredits(clientID int64) ([]PosCredit, error) {
	today := PosToday()
	rows, err := db.DB.Query(`
		SELECT cr.id, cr.sale_id, DATE_FORMAT(cr.fecha, '%Y-%m-%d'), COALESCE(DATE_FORMAT(cr.vence, '%Y-%m-%d'), ''), cr.monto, cr.saldo,
		       COALESCE((SELECT GROUP_CONCAT(CONCAT(i.cantidad, ' × ', i.descripcion) SEPARATOR ' · ') FROM pos_sale_items i WHERE i.sale_id = cr.sale_id), '')
		FROM pos_credits cr WHERE cr.client_id = ?
		ORDER BY (cr.saldo > 0) DESC, cr.fecha DESC, cr.id DESC`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PosCredit{}
	idx := map[int64]int{}
	for rows.Next() {
		var c PosCredit
		if err := rows.Scan(&c.ID, &c.Folio, &c.Fecha, &c.Vence, &c.Monto, &c.Saldo, &c.Productos); err != nil {
			return nil, err
		}
		c.Saldo = round2(c.Saldo)
		c.Abonado = round2(c.Monto - c.Saldo)
		c.Vencido = c.Saldo > 0 && c.Vence != "" && c.Vence < today
		c.Abonos = []PosCreditPayment{}
		idx[c.ID] = len(out)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	prow, err := db.DB.Query(`
		SELECT id, credit_id, monto, forma_pago, referencia, cajero, DATE_FORMAT(fecha, '%Y-%m-%d'), DATE_FORMAT(created_at, '%Y-%m-%dT%H:%i:%s'), cancelado, cancelado_por
		FROM pos_credit_payments WHERE client_id = ? ORDER BY id DESC`, clientID)
	if err != nil {
		return nil, err
	}
	defer prow.Close()
	for prow.Next() {
		var p PosCreditPayment
		if err := prow.Scan(&p.ID, &p.CreditID, &p.Monto, &p.FormaPago, &p.Referencia, &p.Cajero, &p.Fecha, &p.CreatedAt, &p.Cancelado, &p.CancelPor); err != nil {
			return nil, err
		}
		p.Cancelable = !p.Cancelado && p.Fecha == today
		if i, ok := idx[p.CreditID]; ok {
			out[i].Abonos = append(out[i].Abonos, p)
		}
	}
	return out, prow.Err()
}

var posFormasPago = map[string]bool{"efectivo": true, "tarjeta": true, "transferencia": true, "vales": true, "cheque": true}

// IsPosFormaPago indica si la forma de pago de un abono es válida.
func IsPosFormaPago(f string) bool { return posFormasPago[f] }

// PosPaymentResult: lo que regresa un abono (para el recibo).
type PosPaymentResult struct {
	Payment       PosCreditPayment `json:"abono"`
	Folio         int64            `json:"folio"`
	ClientID      int64            `json:"client_id"`
	Cliente       string           `json:"cliente"`
	SaldoAnterior float64          `json:"saldo_anterior"`
	SaldoNuevo    float64          `json:"saldo_nuevo"`
}

// AddPosCreditPayment registra un abono a un crédito y baja su saldo.
func AddPosCreditPayment(creditID int64, monto float64, forma, referencia, cajero string) (*PosPaymentResult, error) {
	fin := cajaEscribe() // candado de la caja (ver cajaGate)
	defer fin()
	monto = round2(monto)
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var r PosPaymentResult
	err = tx.QueryRow(`SELECT cr.sale_id, cr.client_id, cr.saldo, c.nombre FROM pos_credits cr
		JOIN pos_clients c ON c.id = cr.client_id WHERE cr.id = ? FOR UPDATE`, creditID).
		Scan(&r.Folio, &r.ClientID, &r.SaldoAnterior, &r.Cliente)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPosCreditNotFound
	}
	if err != nil {
		return nil, err
	}
	r.SaldoAnterior = round2(r.SaldoAnterior)
	if monto > r.SaldoAnterior {
		return nil, ErrPosPaymentTooBig
	}
	r.SaldoNuevo = round2(r.SaldoAnterior - monto)
	today := PosToday()
	res, err := tx.Exec(
		"INSERT INTO pos_credit_payments (credit_id, client_id, monto, forma_pago, referencia, cajero, fecha, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		creditID, r.ClientID, monto, forma, referencia, cajero, today, posNow(),
	)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE pos_credits SET saldo = ? WHERE id = ?", r.SaldoNuevo, creditID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	r.Payment = PosCreditPayment{ID: id, CreditID: creditID, Monto: monto, FormaPago: forma, Referencia: referencia, Cajero: cajero,
		Fecha: today, CreatedAt: time.Now().In(posLoc).Format("2006-01-02T15:04:05"), Cancelable: true}
	return &r, nil
}

// CancelPosCreditPayment cancela un abono del mismo día y regresa el
// monto al saldo del crédito (como en SICAR, que solo deja cancelar
// antes del corte de caja).
func CancelPosCreditPayment(paymentID int64, by string) (*PosPaymentResult, error) {
	fin := cajaEscribe() // candado de la caja (ver cajaGate)
	defer fin()
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var r PosPaymentResult
	var p PosCreditPayment
	err = tx.QueryRow(`SELECT id, credit_id, client_id, monto, forma_pago, DATE_FORMAT(fecha, '%Y-%m-%d'), cancelado
		FROM pos_credit_payments WHERE id = ? FOR UPDATE`, paymentID).
		Scan(&p.ID, &p.CreditID, &r.ClientID, &p.Monto, &p.FormaPago, &p.Fecha, &p.Cancelado)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPosPaymentNotFound
	}
	if err != nil {
		return nil, err
	}
	if p.Cancelado {
		return nil, ErrPosPaymentCancelled
	}
	if p.Fecha != PosToday() {
		return nil, ErrPosPaymentNotToday
	}
	if err := tx.QueryRow(`SELECT cr.sale_id, cr.saldo, c.nombre FROM pos_credits cr JOIN pos_clients c ON c.id = cr.client_id
		WHERE cr.id = ? FOR UPDATE`, p.CreditID).Scan(&r.Folio, &r.SaldoAnterior, &r.Cliente); err != nil {
		return nil, err
	}
	r.SaldoNuevo = round2(r.SaldoAnterior + p.Monto)
	if _, err := tx.Exec("UPDATE pos_credit_payments SET cancelado = 1, cancelado_por = ?, cancelado_at = ? WHERE id = ?", by, posNow(), paymentID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE pos_credits SET saldo = ? WHERE id = ?", r.SaldoNuevo, p.CreditID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p.Cancelado, p.CancelPor = true, by
	r.Payment = p
	return &r, nil
}

/* =========================================================
   VENTAS (Recepción → Ventas): listado y detalle
   ========================================================= */

// PosSaleRow: una venta en la tabla de Ventas.
type PosSaleRow struct {
	Folio         int64   `json:"folio"`
	Fecha         string  `json:"fecha"` // "YYYY-MM-DDTHH:MM:SS" hora de Hermosillo
	ClientID      int64   `json:"client_id,omitempty"`
	Cliente       string  `json:"cliente"`
	Cajero        string  `json:"cajero"`
	Articulos     int     `json:"articulos"`
	Total         float64 `json:"total"`
	Efectivo      float64 `json:"efectivo"` // lo que se quedó en caja (ya sin el cambio)
	Tarjeta       float64 `json:"tarjeta"`
	Transferencia float64 `json:"transferencia"`
	Vales         float64 `json:"vales"`
	Cheque        float64 `json:"cheque"`
	Pagado        float64 `json:"pagado"`  // lo que pagó al momento de la venta (total − crédito)
	Credito       float64 `json:"credito"` // lo que quedó a deber al vender
	Abonado       float64 `json:"abonado"` // lo que ya abonó de ese crédito
	Saldo         float64 `json:"saldo"`   // lo que todavía debe de esa venta
	Vence         string  `json:"vence"`
	Estado        string  `json:"estado"` // pagada | debe | vencida
	// Pedido (clave de rastreo) y su estatus; vacío si no tiene.
	PedidoCode   string `json:"pedido_code"`
	PedidoStatus string `json:"pedido_status"`
	// Cancelación de la venta.
	Cancelada    bool    `json:"cancelada"`
	CanceladaAt  string  `json:"cancelada_at,omitempty"`
	CanceladaPor string  `json:"cancelada_por,omitempty"`
	CancelMotivo string  `json:"cancel_motivo,omitempty"`
	Propina      float64 `json:"propina"`
	PropinaForma string  `json:"propina_forma,omitempty"`
	// Paciente (si los lentes son para un dependiente del cliente).
	PacienteID int64  `json:"paciente_id,omitempty"`
	Paciente   string `json:"paciente,omitempty"`
	Parentesco string `json:"parentesco,omitempty"`
}

// PosSalesFilter: filtros del listado (fechas "YYYY-MM-DD", ambas incluidas).
type PosSalesFilter struct {
	Desde, Hasta string
	Q            string
	Estado       string // "" | pagada | debe | vencida
}

// PosSalesTotals: sumas de lo filtrado.
type PosSalesTotals struct {
	Ventas        int     `json:"ventas"`
	Total         float64 `json:"total"`
	Efectivo      float64 `json:"efectivo"`
	Tarjeta       float64 `json:"tarjeta"`
	Transferencia float64 `json:"transferencia"`
	Otros         float64 `json:"otros"`
	Pagado        float64 `json:"pagado"`
	Credito       float64 `json:"credito"`
	Saldo         float64 `json:"saldo"`
	Canceladas    int     `json:"canceladas"`
}

// ListPosSales regresa las ventas del periodo (más nuevas primero) con lo
// que se pagó en cada forma, lo que quedó a crédito y lo que todavía deben.
func ListPosSales(f PosSalesFilter, limit int) ([]PosSaleRow, PosSalesTotals, error) {
	if limit <= 0 || limit > 20000 {
		limit = 500
	}
	today := PosToday()
	estadoExpr := `CASE WHEN s.cancelada = 1 THEN 'cancelada' WHEN COALESCE(cr.saldo,0) <= 0 THEN 'pagada'
		WHEN cr.vence IS NOT NULL AND cr.vence < ? THEN 'vencida' ELSE 'debe' END`
	query := `SELECT s.id, DATE_FORMAT(s.created_at, '%Y-%m-%dT%H:%i:%s'), COALESCE(s.client_id, 0), s.cliente, s.cajero,
			COALESCE((SELECT SUM(i.cantidad) FROM pos_sale_items i WHERE i.sale_id = s.id AND i.cargo_express = 0), 0),
			s.total, s.efectivo - s.cambio, s.tarjeta, s.transferencia, s.vales, s.cheque, s.credito,
			COALESCE(cr.saldo, 0), COALESCE(DATE_FORMAT(cr.vence, '%Y-%m-%d'), ''), ` + estadoExpr + `,
			COALESCE((SELECT o.order_code FROM orders o WHERE o.pos_sale_id = s.id ORDER BY o.id LIMIT 1), ''),
			COALESCE((SELECT o.status FROM orders o WHERE o.pos_sale_id = s.id ORDER BY o.id LIMIT 1), ''),
			s.cancelada, COALESCE(DATE_FORMAT(s.cancelada_at, '%Y-%m-%dT%H:%i:%s'), ''), s.cancelada_por, s.cancel_motivo, s.propina, s.propina_forma,
			COALESCE(s.paciente_id, 0), s.paciente, s.paciente_parentesco
		FROM pos_sales s LEFT JOIN pos_credits cr ON cr.sale_id = s.id
		WHERE 1 = 1`
	args := []interface{}{today}
	if f.Desde != "" {
		query += " AND s.created_at >= ?"
		args = append(args, f.Desde+" 00:00:00")
	}
	if f.Hasta != "" {
		query += " AND s.created_at <= ?"
		args = append(args, f.Hasta+" 23:59:59")
	}
	for _, w := range strings.Fields(strings.ToLower(f.Q)) {
		like := "%" + w + "%"
		query += " AND (LOWER(s.cliente) LIKE ? OR LOWER(s.paciente) LIKE ? OR CAST(s.id AS CHAR) LIKE ? OR LOWER(s.cajero) LIKE ? OR EXISTS (SELECT 1 FROM orders o WHERE o.pos_sale_id = s.id AND LOWER(o.order_code) LIKE ?))"
		args = append(args, like, like, like, like, like)
	}
	if f.Estado == "pagada" || f.Estado == "debe" || f.Estado == "vencida" || f.Estado == "cancelada" {
		query += " AND (" + estadoExpr + ") = ?"
		args = append(args, today, f.Estado)
	}
	query += " ORDER BY s.id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := db.DB.Query(query, args...)
	if err != nil {
		return nil, PosSalesTotals{}, err
	}
	defer rows.Close()
	out := []PosSaleRow{}
	var t PosSalesTotals
	for rows.Next() {
		var r PosSaleRow
		if err := rows.Scan(&r.Folio, &r.Fecha, &r.ClientID, &r.Cliente, &r.Cajero, &r.Articulos,
			&r.Total, &r.Efectivo, &r.Tarjeta, &r.Transferencia, &r.Vales, &r.Cheque, &r.Credito,
			&r.Saldo, &r.Vence, &r.Estado, &r.PedidoCode, &r.PedidoStatus,
			&r.Cancelada, &r.CanceladaAt, &r.CanceladaPor, &r.CancelMotivo, &r.Propina, &r.PropinaForma,
			&r.PacienteID, &r.Paciente, &r.Parentesco); err != nil {
			return nil, t, err
		}
		r.Efectivo = round2(r.Efectivo)
		r.Pagado = round2(r.Total - r.Credito)
		r.Saldo = round2(r.Saldo)
		r.Abonado = round2(r.Credito - r.Saldo)
		out = append(out, r)
		if r.Cancelada { // las canceladas no suman
			t.Canceladas++
			continue
		}
		t.Ventas++
		t.Total += r.Total
		t.Efectivo += r.Efectivo
		t.Tarjeta += r.Tarjeta
		t.Transferencia += r.Transferencia
		t.Otros += r.Vales + r.Cheque
		t.Pagado += r.Pagado
		t.Credito += r.Credito
		t.Saldo += r.Saldo
	}
	for _, v := range []*float64{&t.Total, &t.Efectivo, &t.Tarjeta, &t.Transferencia, &t.Otros, &t.Pagado, &t.Credito, &t.Saldo} {
		*v = round2(*v)
	}
	return out, t, rows.Err()
}

// PosSaleDetail: una venta con sus productos, pagos y (si quedó a deber)
// su crédito con los abonos.
type PosSaleDetail struct {
	PosSaleRow
	Subtotal         float64            `json:"subtotal"`
	Descuento        float64            `json:"descuento"`
	Cambio           float64            `json:"cambio"`
	EfectivoRecibido float64            `json:"efectivo_recibido"`
	Referencia       string             `json:"referencia"`
	Productos        []PosSaleItem      `json:"productos"`
	CreditID         int64              `json:"credit_id,omitempty"`
	Abonos           []PosCreditPayment `json:"abonos"`
}

var ErrPosSaleNotFound = errors.New("venta no encontrada")

// LastPosSaleOfClient trae la venta más reciente del cliente (para
// reimprimir su último ticket desde el punto de venta).
func LastPosSaleOfClient(clientID int64) (*PosSaleDetail, error) {
	var folio int64
	err := db.DB.QueryRow(
		"SELECT id FROM pos_sales WHERE client_id = ? ORDER BY created_at DESC, id DESC LIMIT 1", clientID,
	).Scan(&folio)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPosSaleNotFound
	}
	if err != nil {
		return nil, err
	}
	return GetPosSale(folio)
}

// GetPosSale trae el detalle de una venta.
func GetPosSale(folio int64) (*PosSaleDetail, error) {
	rows, _, err := ListPosSalesByID(folio)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrPosSaleNotFound
	}
	d := &PosSaleDetail{PosSaleRow: rows[0], Productos: []PosSaleItem{}, Abonos: []PosCreditPayment{}}
	if err := db.DB.QueryRow("SELECT subtotal, descuento, cambio, efectivo, referencia FROM pos_sales WHERE id = ?", folio).
		Scan(&d.Subtotal, &d.Descuento, &d.Cambio, &d.EfectivoRecibido, &d.Referencia); err != nil {
		return nil, err
	}
	irows, err := db.DB.Query("SELECT COALESCE(inventory_id,0), clave, descripcion, cantidad, precio, descuento, importe, express, cargo_express FROM pos_sale_items WHERE sale_id = ? ORDER BY id", folio)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var it PosSaleItem
		if err := irows.Scan(&it.InventoryID, &it.Clave, &it.Descripcion, &it.Cantidad, &it.Precio, &it.Descuento, &it.Importe, &it.Express, &it.CargoExpress); err != nil {
			return nil, err
		}
		d.Productos = append(d.Productos, it)
	}
	irows.Close()
	if err := fillPosRastreo(db.DB, folio, d.Productos); err != nil {
		log.Printf("pos: rastreo de la venta %d: %v", folio, err)
	}
	var creditID sql.NullInt64
	_ = db.DB.QueryRow("SELECT id FROM pos_credits WHERE sale_id = ?", folio).Scan(&creditID)
	if creditID.Valid {
		d.CreditID = creditID.Int64
		today := PosToday()
		prows, err := db.DB.Query(`SELECT id, credit_id, monto, forma_pago, referencia, cajero, DATE_FORMAT(fecha, '%Y-%m-%d'),
			DATE_FORMAT(created_at, '%Y-%m-%dT%H:%i:%s'), cancelado, cancelado_por
			FROM pos_credit_payments WHERE credit_id = ? ORDER BY id DESC`, d.CreditID)
		if err != nil {
			return nil, err
		}
		defer prows.Close()
		for prows.Next() {
			var p PosCreditPayment
			if err := prows.Scan(&p.ID, &p.CreditID, &p.Monto, &p.FormaPago, &p.Referencia, &p.Cajero, &p.Fecha, &p.CreatedAt, &p.Cancelado, &p.CancelPor); err != nil {
				return nil, err
			}
			p.Cancelable = !p.Cancelado && p.Fecha == today
			d.Abonos = append(d.Abonos, p)
		}
	}
	return d, nil
}

// ListPosSalesByID: la fila de una sola venta (mismo formato que el listado).
func ListPosSalesByID(folio int64) ([]PosSaleRow, PosSalesTotals, error) {
	return listPosSalesWhere("s.id = ?", folio)
}

func listPosSalesWhere(cond string, arg interface{}) ([]PosSaleRow, PosSalesTotals, error) {
	today := PosToday()
	rows, err := db.DB.Query(`SELECT s.id, DATE_FORMAT(s.created_at, '%Y-%m-%dT%H:%i:%s'), COALESCE(s.client_id, 0), s.cliente, s.cajero,
			COALESCE((SELECT SUM(i.cantidad) FROM pos_sale_items i WHERE i.sale_id = s.id AND i.cargo_express = 0), 0),
			s.total, s.efectivo - s.cambio, s.tarjeta, s.transferencia, s.vales, s.cheque, s.credito,
			COALESCE(cr.saldo, 0), COALESCE(DATE_FORMAT(cr.vence, '%Y-%m-%d'), ''),
			CASE WHEN s.cancelada = 1 THEN 'cancelada' WHEN COALESCE(cr.saldo,0) <= 0 THEN 'pagada' WHEN cr.vence IS NOT NULL AND cr.vence < ? THEN 'vencida' ELSE 'debe' END,
			COALESCE((SELECT o.order_code FROM orders o WHERE o.pos_sale_id = s.id ORDER BY o.id LIMIT 1), ''),
			COALESCE((SELECT o.status FROM orders o WHERE o.pos_sale_id = s.id ORDER BY o.id LIMIT 1), ''),
			s.cancelada, COALESCE(DATE_FORMAT(s.cancelada_at, '%Y-%m-%dT%H:%i:%s'), ''), s.cancelada_por, s.cancel_motivo, s.propina, s.propina_forma,
			COALESCE(s.paciente_id, 0), s.paciente, s.paciente_parentesco
		FROM pos_sales s LEFT JOIN pos_credits cr ON cr.sale_id = s.id WHERE `+cond, today, arg)
	if err != nil {
		return nil, PosSalesTotals{}, err
	}
	defer rows.Close()
	out := []PosSaleRow{}
	for rows.Next() {
		var r PosSaleRow
		if err := rows.Scan(&r.Folio, &r.Fecha, &r.ClientID, &r.Cliente, &r.Cajero, &r.Articulos,
			&r.Total, &r.Efectivo, &r.Tarjeta, &r.Transferencia, &r.Vales, &r.Cheque, &r.Credito,
			&r.Saldo, &r.Vence, &r.Estado, &r.PedidoCode, &r.PedidoStatus,
			&r.Cancelada, &r.CanceladaAt, &r.CanceladaPor, &r.CancelMotivo, &r.Propina, &r.PropinaForma,
			&r.PacienteID, &r.Paciente, &r.Parentesco); err != nil {
			return nil, PosSalesTotals{}, err
		}
		r.Efectivo, r.Saldo = round2(r.Efectivo), round2(r.Saldo)
		r.Pagado = round2(r.Total - r.Credito)
		r.Abonado = round2(r.Credito - r.Saldo)
		out = append(out, r)
	}
	return out, PosSalesTotals{}, rows.Err()
}

// fillPosRastreo reparte entre los renglones de la venta los números de
// rastreo de las piezas vendidas en ella (por artículo, en orden, según la
// cantidad de cada renglón).
func fillPosRastreo(q interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}, saleID int64, items []PosSaleItem) error {
	rows, err := q.Query("SELECT item_id, numero FROM inv_piezas WHERE venta_id = ? AND estado = 'vendida' AND numero IS NOT NULL ORDER BY id", saleID)
	if err != nil {
		return err
	}
	defer rows.Close()
	byItem := map[int64][]string{}
	for rows.Next() {
		var id int64
		var num string
		if err := rows.Scan(&id, &num); err != nil {
			return err
		}
		byItem[id] = append(byItem[id], num)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range items {
		nums := byItem[items[i].InventoryID]
		if len(nums) == 0 {
			continue
		}
		k := items[i].Cantidad
		if k > len(nums) || k <= 0 {
			k = len(nums)
		}
		items[i].Rastreo = append([]string(nil), nums[:k]...)
		byItem[items[i].InventoryID] = nums[k:]
	}
	return nil
}
