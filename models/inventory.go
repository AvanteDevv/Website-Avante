package models

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"avante-optics/db"
)

// ⚠️ Ajusta "avante-optics" en el import de arriba para que coincida con
// el nombre del módulo en tu go.mod.

// InventoryItem es un producto del inventario (Admin → Inventario).
type InventoryItem struct {
	ID             int64     `json:"id"`
	Clave          string    `json:"clave"`
	Descripcion    string    `json:"descripcion"`
	PrecioCosto    float64   `json:"precio_costo"`
	PrecioVenta    float64   `json:"precio_venta"`
	Cantidad       int       `json:"cantidad"`
	CantidadActual int       `json:"cantidad_actual"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// InventoryPublicItem es lo que ve recepción al buscar (Consultas y
// Punto de venta): sin el precio de costo. El id no se muestra, pero el
// Punto de venta lo usa para saber qué producto se vende.
type InventoryPublicItem struct {
	ID             int64   `json:"id"`
	Clave          string  `json:"clave"`
	Descripcion    string  `json:"descripcion"`
	PrecioVenta    float64 `json:"precio_venta"`
	CantidadActual int     `json:"cantidad_actual"`
	Servicio       bool    `json:"servicio"`
	Foto           string  `json:"foto"`
	// PromoPct: % de promoción; el Punto de venta lo pone como descuento.
	PromoPct float64 `json:"promo_pct"`
	// PrecioExpress: lo que cuesta hacerla express (micas de una categoría
	// con express activado). 0 = no se puede hacer express.
	PrecioExpress float64 `json:"precio_express"`
}

// PrecioExpressSQL — expresión SQL: el precio express del artículo si su
// categoría permite express y no es servicio; si no, 0.
func PrecioExpressSQL(t string) string {
	return "IF(" + t + ".servicio = 0 AND " + t + ".precio_express > 0 AND COALESCE((SELECT ce.permite_express FROM inv_categorias ce WHERE ce.id = " + t + ".categoria_id), 0) = 1, " + t + ".precio_express, 0)"
}

// ErrInventoryNotFound — no existe ese producto.
var ErrInventoryNotFound = errors.New("producto no encontrado")

// ErrInventoryClaveTaken — ya hay otro producto con esa clave.
var ErrInventoryClaveTaken = errors.New("ya existe un producto con esa clave")

// ErrInventoryNotEnough — no hay suficientes piezas para descontar.
var ErrInventoryNotEnough = errors.New("no hay suficientes piezas en existencia")

const inventoryCols = "id, COALESCE(clave, ''), descripcion, precio_costo, precio_venta, cantidad, cantidad_actual, created_at, updated_at"

func scanInventory(sc interface{ Scan(...interface{}) error }) (InventoryItem, error) {
	var it InventoryItem
	err := sc.Scan(&it.ID, &it.Clave, &it.Descripcion, &it.PrecioCosto, &it.PrecioVenta, &it.Cantidad, &it.CantidadActual, &it.CreatedAt, &it.UpdatedAt)
	return it, err
}

// ListInventory regresa todo el inventario (admin), más nuevo primero.
func ListInventory() ([]InventoryItem, error) {
	rows, err := db.DB.Query("SELECT " + inventoryCols + " FROM inventory_items ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InventoryItem{}
	for rows.Next() {
		it, err := scanInventory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetInventoryItem busca un producto por id.
func GetInventoryItem(id int64) (*InventoryItem, error) {
	it, err := scanInventory(db.DB.QueryRow("SELECT "+inventoryCols+" FROM inventory_items WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return nil, ErrInventoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// NormalizeInventoryClave deja la clave en mayúsculas, sin espacios a
// los lados y con guiones en vez de espacios ("lnt gss flow" → "LNT-GSS-FLOW").
func NormalizeInventoryClave(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	return strings.Join(strings.Fields(c), "-")
}

func nullClave(c string) interface{} {
	if c == "" {
		return nil
	}
	return c
}

func isDuplicateKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "1062")
}

// CreateInventoryItem agrega un producto.
func CreateInventoryItem(it InventoryItem) (*InventoryItem, error) {
	res, err := db.DB.Exec(
		"INSERT INTO inventory_items (clave, descripcion, precio_costo, precio_venta, cantidad, cantidad_actual) VALUES (?, ?, ?, ?, ?, ?)",
		nullClave(NormalizeInventoryClave(it.Clave)), strings.TrimSpace(it.Descripcion), it.PrecioCosto, it.PrecioVenta, it.Cantidad, it.CantidadActual,
	)
	if isDuplicateKey(err) {
		return nil, ErrInventoryClaveTaken
	}
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return GetInventoryItem(id)
}

// UpdateInventoryItem guarda los cambios de un producto.
func UpdateInventoryItem(it InventoryItem) (*InventoryItem, error) {
	res, err := db.DB.Exec(
		"UPDATE inventory_items SET clave = ?, descripcion = ?, precio_costo = ?, precio_venta = ?, cantidad = ?, cantidad_actual = ? WHERE id = ?",
		nullClave(NormalizeInventoryClave(it.Clave)), strings.TrimSpace(it.Descripcion), it.PrecioCosto, it.PrecioVenta, it.Cantidad, it.CantidadActual, it.ID,
	)
	if isDuplicateKey(err) {
		return nil, ErrInventoryClaveTaken
	}
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// 0 filas también pasa si no cambió nada: se confirma que exista.
		if _, err := GetInventoryItem(it.ID); err != nil {
			return nil, err
		}
	}
	return GetInventoryItem(it.ID)
}

// DeleteInventoryItem elimina un producto.
func DeleteInventoryItem(id int64) error {
	_, err := db.DB.Exec("DELETE FROM inventory_items WHERE id = ?", id)
	return err
}

// SearchInventoryPublic busca por descripción o clave (recepción → Consultas).
// Cada palabra tiene que aparecer en la descripción ("fibra cr" encuentra
// "Lente fibra de vidrio CR-39"). Sin texto regresa todo.
func SearchInventoryPublic(q string, limit int) ([]InventoryPublicItem, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	where := []string{}
	args := []interface{}{}
	for _, w := range strings.Fields(strings.TrimSpace(q)) {
		if len([]rune(w)) > 60 {
			w = string([]rune(w)[:60])
		}
		w = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w)
		where = append(where, "(descripcion LIKE ? OR clave LIKE ?)")
		args = append(args, "%"+w+"%", "%"+w+"%")
		if len(where) == 8 {
			break
		}
	}
	query := "SELECT i.id, COALESCE(i.clave, ''), i.descripcion, i.precio_venta, i.cantidad_actual, i.servicio, COALESCE(" + invFotoPrincipalSQL + ", 0), i.promo_pct, " + PrecioExpressSQL("i") + " FROM inventory_items i"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY descripcion ASC LIMIT ?"
	args = append(args, limit)

	rows, err := db.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InventoryPublicItem{}
	for rows.Next() {
		var it InventoryPublicItem
		var fotoID int64
		if err := rows.Scan(&it.ID, &it.Clave, &it.Descripcion, &it.PrecioVenta, &it.CantidadActual, &it.Servicio, &fotoID, &it.PromoPct, &it.PrecioExpress); err != nil {
			return nil, err
		}
		it.Foto = InvFotoURL(fotoID)
		out = append(out, it)
	}
	return out, rows.Err()
}

// DecreaseInventoryStock descuenta piezas de "cantidad actual". Lo usará
// el Punto de venta al cobrar; si no alcanza, no descuenta nada.
func DecreaseInventoryStock(id int64, qty int) error {
	if qty <= 0 {
		return nil
	}
	res, err := db.DB.Exec(
		"UPDATE inventory_items SET cantidad_actual = cantidad_actual - ? WHERE id = ? AND cantidad_actual >= ?",
		qty, id, qty,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetInventoryItem(id); err != nil {
			return err
		}
		return ErrInventoryNotEnough
	}
	return nil
}
