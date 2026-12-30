package models

import (
	"avante-optics/db"
)

/* =========================================================
   CLIENTES (sección del sidebar de recepción y admin)
   Todos los clientes registrados del Punto de venta (pos_clients) con
   lo que han comprado y lo que deben, para la lista; y sus citas y
   pedidos para la ficha. Los datos, compras y exámenes de la ficha
   salen del perfil que ya usa el POS (GetPosPerfil).
   ========================================================= */

// PosClienteDir — un renglón de la lista de Clientes.
type PosClienteDir struct {
	ID        int64   `json:"id"`
	Numero    string  `json:"numero"`
	Clave     string  `json:"clave"`
	Nombre    string  `json:"nombre"`
	Celular   string  `json:"celular"`
	Correo    string  `json:"correo"`
	Tipo      string  `json:"tipo"`
	Empresa   string  `json:"empresa"`
	CreadoPor string  `json:"creado_por"`
	Creado    string  `json:"creado"` // "YYYY-MM-DDTHH:MM:SS"
	Compras   int     `json:"compras"`
	Total     float64 `json:"total"`
	Ultima    string  `json:"ultima"` // última compra ("" = nunca)
	Saldo     float64 `json:"saldo"`
	Vencido   float64 `json:"vencido"`
	// Dependiente (persona de otro cliente) y cuántas personas tiene él.
	TitularID     int64  `json:"titular_id,omitempty"`
	Parentesco    string `json:"parentesco,omitempty"`
	TitularNombre string `json:"titular_nombre,omitempty"`
	Personas      int    `json:"personas"`
}

// ListPosClientesDirectorio — todos los clientes, el más nuevo primero,
// con sus compras (no canceladas) y su saldo.
func ListPosClientesDirectorio() ([]PosClienteDir, error) {
	rows, err := db.DB.Query(`
		SELECT c.id, c.numero, c.clave, c.nombre, c.celular, COALESCE(c.correo, ''), COALESCE(c.tipo, ''), COALESCE(c.empresa, ''),
		       COALESCE(c.created_by, ''), DATE_FORMAT(c.created_at, '%Y-%m-%dT%H:%i:%s'),
		       COALESCE(v.n, 0), COALESCE(v.total, 0), COALESCE(v.ultima, ''),
		       COALESCE(cr.saldo, 0), COALESCE(cr.vencido, 0),
		       COALESCE(c.titular_id, 0), c.parentesco, COALESCE(t.nombre, ''),
		       (SELECT COUNT(*) FROM pos_clients d WHERE d.titular_id = c.id)
		FROM pos_clients c
		LEFT JOIN pos_clients t ON t.id = c.titular_id
		LEFT JOIN (
			SELECT client_id, COUNT(*) AS n, SUM(total) AS total,
			       DATE_FORMAT(MAX(created_at), '%Y-%m-%dT%H:%i:%s') AS ultima
			FROM pos_sales WHERE cancelada = 0 AND client_id IS NOT NULL GROUP BY client_id
		) v ON v.client_id = c.id
		LEFT JOIN (
			SELECT client_id, SUM(saldo) AS saldo,
			       SUM(CASE WHEN vence IS NOT NULL AND vence < ? THEN saldo ELSE 0 END) AS vencido
			FROM pos_credits WHERE saldo > 0 GROUP BY client_id
		) cr ON cr.client_id = c.id
		ORDER BY c.id DESC
		LIMIT 20000`, PosToday())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PosClienteDir{}
	for rows.Next() {
		var x PosClienteDir
		if err := rows.Scan(&x.ID, &x.Numero, &x.Clave, &x.Nombre, &x.Celular, &x.Correo, &x.Tipo, &x.Empresa,
			&x.CreadoPor, &x.Creado, &x.Compras, &x.Total, &x.Ultima, &x.Saldo, &x.Vencido,
			&x.TitularID, &x.Parentesco, &x.TitularNombre, &x.Personas); err != nil {
			return nil, err
		}
		x.Total, x.Saldo, x.Vencido = round2(x.Total), round2(x.Saldo), round2(x.Vencido)
		out = append(out, x)
	}
	return out, rows.Err()
}

// PosClienteCita — una cita del cliente (ligada a él o con su celular).
type PosClienteCita struct {
	ID     int64  `json:"id"`
	Fecha  string `json:"fecha"` // "YYYY-MM-DD"
	Hora   string `json:"hora"`  // "HH:MM"
	Status string `json:"status"`
}

// PosClientePedido — un pedido (clave de rastreo) de sus compras.
type PosClientePedido struct {
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Status  string `json:"status"`
	Label   string `json:"label"`
	Color   string `json:"color"`
	Fecha   string `json:"fecha"` // "YYYY-MM-DDTHH:MM:SS"
	Folio   int64  `json:"folio"` // ticket de la venta
	Express bool   `json:"express"`
}

// PosClienteActividad — citas y pedidos del cliente (para su ficha).
type PosClienteActividad struct {
	Citas   []PosClienteCita   `json:"citas"`
	Pedidos []PosClientePedido `json:"pedidos"`
}

func GetPosClienteActividad(clientID int64) (*PosClienteActividad, error) {
	cl, err := GetPosClient(clientID)
	if err != nil {
		return nil, err
	}
	out := &PosClienteActividad{Citas: []PosClienteCita{}, Pedidos: []PosClientePedido{}}

	// Citas: las ligadas a este cliente y, si tiene celular, las de ese
	// celular (antes de que existiera la liga).
	q := `SELECT a.id, LEFT(CAST(a.appt_date AS CHAR), 10), LEFT(COALESCE(CAST(a.appt_time AS CHAR), ''), 5), COALESCE(a.status, '')
		FROM appointments a WHERE a.client_id = ?`
	args := []interface{}{clientID}
	if cel := last10(cl.Celular); len(cel) == 10 {
		q += ` OR (a.client_id IS NULL AND a.celular LIKE ?)`
		args = append(args, "%"+cel)
	}
	q += ` ORDER BY a.appt_date DESC, a.appt_time DESC LIMIT 200`
	rows, err := db.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x PosClienteCita
		if err := rows.Scan(&x.ID, &x.Fecha, &x.Hora, &x.Status); err != nil {
			rows.Close()
			return nil, err
		}
		out.Citas = append(out.Citas, x)
	}
	rows.Close()

	// Pedidos de sus compras, con el nombre y color de su estatus.
	rows, err = db.DB.Query(`
		SELECT o.id, COALESCE(o.order_code, ''), COALESCE(o.status, ''), COALESCE(st.label, o.status, ''), COALESCE(st.color, ''),
		       DATE_FORMAT(o.created_at, '%Y-%m-%dT%H:%i:%s'), s.id, COALESCE(o.lab_express, 0)
		FROM orders o
		JOIN pos_sales s ON s.id = o.pos_sale_id
		LEFT JOIN order_statuses st ON st.status_key = o.status
		WHERE s.client_id = ? AND s.cancelada = 0
		ORDER BY o.created_at DESC, o.id DESC LIMIT 200`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x PosClientePedido
		if err := rows.Scan(&x.ID, &x.Code, &x.Status, &x.Label, &x.Color, &x.Fecha, &x.Folio, &x.Express); err != nil {
			return nil, err
		}
		out.Pedidos = append(out.Pedidos, x)
	}
	return out, rows.Err()
}
