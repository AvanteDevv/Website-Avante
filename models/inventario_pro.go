package models

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"avante-optics/db"
)

// ⚠️ Ajusta "avante-optics" en el import de arriba para que coincida con
// el nombre del módulo en tu go.mod.
//
// Panel de Inventario (como el módulo de inventario de SICAR):
// artículos con departamento/categoría y 4 precios, ajustes de
// existencia (entrada, salida, inventario físico) y el kárdex de
// movimientos. Usa la misma tabla inventory_items que Admin → Inventario,
// Consultas y el Punto de venta:
//
//	precio_costo    = precio de compra (con IVA)
//	precio_venta    = precio 1 (precio de venta neto, con IVA)
//	cantidad_actual = existencia

var (
	ErrInvTieneExistencia = errors.New("el artículo todavía tiene existencia")
	ErrInvDepNotFound     = errors.New("departamento no encontrado")
	ErrInvDepDuplicado    = errors.New("ya existe un departamento con ese nombre")
	ErrInvDepEnUso        = errors.New("el departamento tiene artículos")
	ErrInvCatNotFound     = errors.New("categoría no encontrada")
	ErrInvCatDuplicada    = errors.New("ya existe esa categoría en el departamento")
	ErrInvCatEnUso        = errors.New("la categoría tiene artículos")
	ErrInvSinExistencia   = errors.New("no hay tantas piezas en existencia")
	ErrInvAjusteNotFound  = errors.New("ajuste no encontrado")
	ErrInvServicio        = errors.New("los servicios no llevan existencia")
)

// Tipos de movimiento del kárdex.
const (
	InvMovInicial = "inicial" // existencia con la que se dio de alta
	InvMovEntrada = "entrada" // Ajustar → entrada (compra, devolución…)
	InvMovSalida  = "salida"  // Ajustar → salida (merma, dañado…)
	InvMovAjuste  = "ajuste"  // inventario físico / fijar existencia
	InvMovVenta   = "venta"   // venta del Punto de venta
)

func invNow() string { return time.Now().In(posLoc).Format("2006-01-02 15:04:05") }

/* =========================================================
   ARTÍCULOS
   ========================================================= */

type InvArticulo struct {
	ID             int64   `json:"id"`
	Clave          string  `json:"clave"`
	ClaveAlterna   string  `json:"clave_alterna"`
	Descripcion    string  `json:"descripcion"`
	Marca          string  `json:"marca"` // marca del armazón (va en la clave)
	DepartamentoID int64   `json:"departamento_id"`
	Departamento   string  `json:"departamento"`
	CategoriaID    int64   `json:"categoria_id"`
	Categoria      string  `json:"categoria"`
	UnidadCompra   string  `json:"unidad_compra"`
	UnidadVenta    string  `json:"unidad_venta"`
	Factor         float64 `json:"factor"`
	Servicio       bool    `json:"servicio"`
	// SinRastreo: al venderlo no se le crea clave de rastreo (microfibra, estuche…).
	SinRastreo   bool    `json:"sin_rastreo"`
	IVA          bool    `json:"iva"`
	PrecioCompra float64 `json:"precio_compra"`
	Precio1      float64 `json:"precio_1"`
	Precio2      float64 `json:"precio_2"`
	Precio3      float64 `json:"precio_3"`
	Precio4      float64 `json:"precio_4"`
	Mayoreo2     int     `json:"mayoreo_2"`
	Mayoreo3     int     `json:"mayoreo_3"`
	Mayoreo4     int     `json:"mayoreo_4"`
	Existencia   int     `json:"existencia"`
	Minimo       int     `json:"minimo"`
	Maximo       int     `json:"maximo"`
	Localizacion string  `json:"localizacion"`
	// PromoPct: % de descuento de promoción (el Punto de venta lo pone solo).
	PromoPct float64 `json:"promo_pct"`
	// Armazones: tipo (slug del estilo del probador virtual), color
	// principal y hasta 2 colores más si es combinado.
	TipoArmazon    string   `json:"tipo_armazon"`
	ColorPrincipal string   `json:"color_principal"`
	ColoresExtra   []string `json:"colores_extra"`
	MicaTipo       string   `json:"mica_tipo"`
	Materiales     []string `json:"materiales"` // "oftalmico" | "sol" | ""
	// Lentes de contacto (categoría "Lentes de contacto"): tipo
	// "esferico" (solo miopía/hipermetropía) o "torico" (con
	// astigmatismo), graduación y color ("" = transparente).
	LCTipo     string   `json:"lc_tipo"`
	LCEsfera   *float64 `json:"lc_esfera"`
	LCCilindro *float64 `json:"lc_cilindro"`
	LCEje      *int     `json:"lc_eje"`
	LCColor    string   `json:"lc_color"`
	// Líquidos (Líquido limpiador…): contenido en ml.
	ContenidoML *float64 `json:"contenido_ml"`
	// Micas: lo que cuesta hacerla express (solo si su categoría permite
	// express). 0 = no se puede hacer express.
	PrecioExpress float64 `json:"precio_express"`
	UpdatedAt     string  `json:"updated_at"`
	// Foto principal (URL) y, al traer uno solo, todas sus fotos.
	Foto  string    `json:"foto"`
	Fotos []InvFoto `json:"fotos,omitempty"`
	// Solo al crear: los números de rastreo que se generaron.
	NuevosRastreo []string `json:"nuevos_rastreo,omitempty"`
}

const invArticuloSelect = `
	SELECT i.id, COALESCE(i.clave, ''), i.clave_alterna, i.descripcion, i.marca,
	       COALESCE(i.departamento_id, 0), COALESCE(d.nombre, ''),
	       COALESCE(i.categoria_id, 0), COALESCE(c.nombre, ''),
	       i.unidad_compra, i.unidad_venta, i.factor, i.servicio, i.sin_rastreo, i.iva,
	       i.precio_costo, i.precio_venta, i.precio_2, i.precio_3, i.precio_4,
	       i.mayoreo_2, i.mayoreo_3, i.mayoreo_4,
	       i.cantidad_actual, i.inv_minimo, i.inv_maximo, i.localizacion, i.promo_pct,
	       i.tipo_armazon, i.color_principal, i.colores_extra, i.mica_tipo, i.materiales,
	       i.lc_tipo, i.lc_esfera, i.lc_cilindro, i.lc_eje, i.lc_color, i.contenido_ml, i.precio_express,
	       DATE_FORMAT(i.updated_at, '%Y-%m-%dT%H:%i:%s'),
	       COALESCE(` + invFotoPrincipalSQL + `, 0)
	FROM inventory_items i
	LEFT JOIN inv_departamentos d ON d.id = i.departamento_id
	LEFT JOIN inv_categorias c ON c.id = i.categoria_id`

func scanInvArticulo(sc interface{ Scan(...interface{}) error }) (InvArticulo, error) {
	var a InvArticulo
	var fotoID int64
	var extra, mats string
	var lcEsf, lcCil, ml sql.NullFloat64
	var lcEje sql.NullInt64
	err := sc.Scan(&a.ID, &a.Clave, &a.ClaveAlterna, &a.Descripcion, &a.Marca,
		&a.DepartamentoID, &a.Departamento, &a.CategoriaID, &a.Categoria,
		&a.UnidadCompra, &a.UnidadVenta, &a.Factor, &a.Servicio, &a.SinRastreo, &a.IVA,
		&a.PrecioCompra, &a.Precio1, &a.Precio2, &a.Precio3, &a.Precio4,
		&a.Mayoreo2, &a.Mayoreo3, &a.Mayoreo4,
		&a.Existencia, &a.Minimo, &a.Maximo, &a.Localizacion, &a.PromoPct,
		&a.TipoArmazon, &a.ColorPrincipal, &extra, &a.MicaTipo, &mats,
		&a.LCTipo, &lcEsf, &lcCil, &lcEje, &a.LCColor, &ml, &a.PrecioExpress, &a.UpdatedAt, &fotoID)
	if ml.Valid {
		v := ml.Float64
		a.ContenidoML = &v
	}
	if lcEsf.Valid {
		v := lcEsf.Float64
		a.LCEsfera = &v
	}
	if lcCil.Valid {
		v := lcCil.Float64
		a.LCCilindro = &v
	}
	if lcEje.Valid {
		v := int(lcEje.Int64)
		a.LCEje = &v
	}
	a.Foto = InvFotoURL(fotoID)
	a.ColoresExtra = splitColores(extra)
	a.Materiales = splitColores(mats)
	return a, err
}

// ListInvArticulos regresa todo el catálogo (la página filtra y pagina en
// el navegador: así buscar es instantáneo).
func ListInvArticulos() ([]InvArticulo, error) {
	rows, err := db.DB.Query(invArticuloSelect + " ORDER BY i.descripcion ASC, i.id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvArticulo{}
	for rows.Next() {
		a, err := scanInvArticulo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetInvArticulo trae un artículo.
func GetInvArticulo(id int64) (*InvArticulo, error) {
	a, err := scanInvArticulo(db.DB.QueryRow(invArticuloSelect+" WHERE i.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInventoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func nullID(id int64) interface{} {
	if id <= 0 {
		return nil
	}
	return id
}

// checkInvClasificacion confirma que el departamento exista y que la
// categoría sea de ese departamento. Si la categoría se manda sin
// departamento, se toma el de la categoría.
func checkInvClasificacion(a *InvArticulo) error {
	if a.CategoriaID > 0 {
		var dep int64
		err := db.DB.QueryRow("SELECT departamento_id FROM inv_categorias WHERE id = ?", a.CategoriaID).Scan(&dep)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvCatNotFound
		}
		if err != nil {
			return err
		}
		if a.DepartamentoID <= 0 {
			a.DepartamentoID = dep
		} else if a.DepartamentoID != dep {
			return fmt.Errorf("esa categoría no es del departamento elegido")
		}
	}
	if a.DepartamentoID > 0 {
		var n int
		if err := db.DB.QueryRow("SELECT COUNT(*) FROM inv_departamentos WHERE id = ?", a.DepartamentoID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrInvDepNotFound
		}
	}
	return nil
}

// CreateInvArticulo da de alta un artículo. La existencia con la que se
// crea queda en el kárdex como "inventario inicial".
func CreateInvArticulo(a InvArticulo, usuario string) (*InvArticulo, error) {
	if err := checkInvClasificacion(&a); err != nil {
		return nil, err
	}
	if err := normLenteContacto(&a); err != nil {
		return nil, err
	}
	if a.Servicio {
		a.Existencia = 0
	}
	// Sin promoción escrita: toma la de las reglas de su categoría/material.
	if a.PromoPct <= 0 {
		a.PromoPct = promoFromRules(a)
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(
		`INSERT INTO inventory_items
		   (clave, clave_alterna, descripcion, departamento_id, categoria_id, unidad_compra, unidad_venta, factor,
		    servicio, sin_rastreo, iva, precio_costo, precio_venta, precio_2, precio_3, precio_4, mayoreo_2, mayoreo_3, mayoreo_4,
		    cantidad, cantidad_actual, inv_minimo, inv_maximo, localizacion,
		    tipo_armazon, color_principal, colores_extra, mica_tipo, materiales, promo_pct, marca)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullClave(NormalizeInventoryClave(a.Clave)), a.ClaveAlterna, a.Descripcion, nullID(a.DepartamentoID), nullID(a.CategoriaID),
		a.UnidadCompra, a.UnidadVenta, a.Factor, a.Servicio, a.SinRastreo, a.IVA,
		round2(a.PrecioCompra), round2(a.Precio1), round2(a.Precio2), round2(a.Precio3), round2(a.Precio4),
		a.Mayoreo2, a.Mayoreo3, a.Mayoreo4,
		a.Existencia, a.Existencia, a.Minimo, a.Maximo, a.Localizacion,
		a.TipoArmazon, a.ColorPrincipal, strings.Join(a.ColoresExtra, ","), a.MicaTipo, strings.Join(a.Materiales, ","), round2(a.PromoPct), a.Marca,
	)
	if isDuplicateKey(err) {
		return nil, ErrInventoryClaveTaken
	}
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := saveLenteContacto(tx, id, a); err != nil {
		return nil, err
	}
	if a.Existencia != 0 {
		if _, err := tx.Exec(
			`INSERT INTO inv_movimientos (item_id, tipo, cantidad, existencia_antes, existencia_despues, comentario, usuario, created_at)
			 VALUES (?, ?, ?, 0, ?, 'Alta del artículo', ?, ?)`,
			id, InvMovInicial, a.Existencia, a.Existencia, usuario, invNow(),
		); err != nil {
			return nil, err
		}
	}
	// Ya no se numera cada pieza: la clave de rastreo se crea por compra (ver pos_pedido.go).
	nuevos, err := addPiezas(tx, id, a.Existencia, "alta", 0, invNow())
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	item, err := GetInvArticulo(id)
	if err != nil {
		return nil, err
	}
	item.NuevosRastreo = nuevos
	return item, nil
}

// UpdateInvArticulo guarda los datos del artículo. La existencia NO se
// cambia aquí (como en SICAR): eso se hace con Ajustar, para que quede
// en el kárdex.
//
// keepCost = true deja el precio de compra que ya tenía (la cuenta de
// Inventario no lo puede cambiar; solo el admin).
func UpdateInvArticulo(a InvArticulo, keepCost bool) (*InvArticulo, error) {
	if err := checkInvClasificacion(&a); err != nil {
		return nil, err
	}
	if err := normLenteContacto(&a); err != nil {
		return nil, err
	}
	cur, err := GetInvArticulo(a.ID)
	if err != nil {
		return nil, err
	}
	if keepCost {
		a.PrecioCompra = cur.PrecioCompra
	}
	// La clave alterna ya no se captura: se conserva la que tuviera.
	a.ClaveAlterna = cur.ClaveAlterna
	if a.Servicio && cur.Existencia != 0 {
		return nil, fmt.Errorf("para marcarlo como servicio primero deja su existencia en 0 (Ajustar)")
	}
	_, err = db.DB.Exec(
		`UPDATE inventory_items SET
		   clave = ?, clave_alterna = ?, descripcion = ?, departamento_id = ?, categoria_id = ?,
		   unidad_compra = ?, unidad_venta = ?, factor = ?, servicio = ?, sin_rastreo = ?, iva = ?,
		   precio_costo = ?, precio_venta = ?, precio_2 = ?, precio_3 = ?, precio_4 = ?,
		   mayoreo_2 = ?, mayoreo_3 = ?, mayoreo_4 = ?, inv_minimo = ?, inv_maximo = ?, localizacion = ?,
		   tipo_armazon = ?, color_principal = ?, colores_extra = ?, mica_tipo = ?, materiales = ?, promo_pct = ?, marca = ?
		 WHERE id = ?`,
		nullClave(NormalizeInventoryClave(a.Clave)), a.ClaveAlterna, a.Descripcion, nullID(a.DepartamentoID), nullID(a.CategoriaID),
		a.UnidadCompra, a.UnidadVenta, a.Factor, a.Servicio, a.SinRastreo, a.IVA,
		round2(a.PrecioCompra), round2(a.Precio1), round2(a.Precio2), round2(a.Precio3), round2(a.Precio4),
		a.Mayoreo2, a.Mayoreo3, a.Mayoreo4, a.Minimo, a.Maximo, a.Localizacion,
		a.TipoArmazon, a.ColorPrincipal, strings.Join(a.ColoresExtra, ","), a.MicaTipo, strings.Join(a.Materiales, ","), round2(a.PromoPct), a.Marca,
		a.ID,
	)
	if isDuplicateKey(err) {
		return nil, ErrInventoryClaveTaken
	}
	if err != nil {
		return nil, err
	}
	if err := saveLenteContacto(db.DB, a.ID, a); err != nil {
		return nil, err
	}
	return GetInvArticulo(a.ID)
}

// DeleteInvArticulo elimina un artículo. Como en SICAR, solo si su
// existencia está en 0. Sus movimientos del kárdex se conservan.
func DeleteInvArticulo(id int64) error {
	a, err := GetInvArticulo(id)
	if err != nil {
		return err
	}
	if a.Existencia != 0 {
		return ErrInvTieneExistencia
	}
	_, err = db.DB.Exec("DELETE FROM inventory_items WHERE id = ?", id)
	if err == nil {
		db.DB.Exec("DELETE FROM inv_fotos WHERE item_id = ?", id)
	}
	return err
}

// DeleteInvArticulosAdmin borra definitivamente varios artículos de un
// jalón (Inventario → seleccionar → Eliminar, solo admin). A diferencia de
// DeleteInvArticulo, NO pide existencia en 0: el artículo desaparece con
// todo y su existencia. Se borran sus fotos y sus piezas sin vender; los
// movimientos del kárdex y las piezas ya vendidas se conservan (historial
// de ventas). Regresa cuántos se borraron y las fotos a quitar del bucket.
func DeleteInvArticulosAdmin(ids []int64) (int, []string, error) {
	if len(ids) == 0 {
		return 0, nil, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	var keys []string
	for _, id := range ids {
		keys = append(keys, InvFotoKeysOfItem(id)...)
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`DELETE FROM inv_fotos WHERE item_id IN (` + ph + `)`,
		`DELETE FROM inv_piezas WHERE item_id IN (` + ph + `) AND estado = 'disponible'`,
		`UPDATE products SET inv_item_id = NULL WHERE inv_item_id IN (` + ph + `)`,
	} {
		if _, err := tx.Exec(stmt, args...); err != nil {
			return 0, nil, err
		}
	}
	res, err := tx.Exec(`DELETE FROM inventory_items WHERE id IN (`+ph+`)`, args...)
	if err != nil {
		return 0, nil, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return int(n), keys, nil
}

/* =========================================================
   AJUSTES DE EXISTENCIA
   ========================================================= */

// InvAjusteResult — lo que regresa un ajuste aplicado.
type InvAjusteResult struct {
	Folio     int64        `json:"folio"`
	Articulo  *InvArticulo `json:"articulo,omitempty"`
	Cambiados int          `json:"cambiados"`
	Articulos int          `json:"articulos"`
	// Números de rastreo que se generaron (si entró mercancía) y cuántas
	// piezas se dieron de baja (si salió).
	NuevosRastreo []string `json:"nuevos_rastreo,omitempty"`
	Bajas         int      `json:"bajas,omitempty"`
}

// AjustarInvArticulo hace un ajuste a un solo artículo (botón Ajustar):
//
//	modo "entrada": suma la cantidad (compra, devolución…)
//	modo "salida":  resta la cantidad (merma, dañado…)
//	modo "fijar":   la existencia queda en la cantidad escrita
func AjustarInvArticulo(itemID int64, modo string, cantidad int, comentario, usuario string) (*InvAjusteResult, error) {
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var antes int
	var servicio bool
	err = tx.QueryRow("SELECT cantidad_actual, servicio FROM inventory_items WHERE id = ? FOR UPDATE", itemID).Scan(&antes, &servicio)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInventoryNotFound
	}
	if err != nil {
		return nil, err
	}
	if servicio {
		return nil, ErrInvServicio
	}

	var despues int
	tipoMov, tipoAjuste := InvMovAjuste, "fijar"
	switch modo {
	case "entrada":
		despues, tipoMov, tipoAjuste = antes+cantidad, InvMovEntrada, "entrada"
	case "salida":
		despues, tipoMov, tipoAjuste = antes-cantidad, InvMovSalida, "salida"
		if despues < 0 {
			return nil, fmt.Errorf("%w: hay %d", ErrInvSinExistencia, antes)
		}
	default:
		despues = cantidad
	}
	diff := despues - antes

	now := invNow()
	res, err := tx.Exec("INSERT INTO inv_ajustes (tipo, comentario, usuario, articulos, created_at) VALUES (?, ?, ?, 1, ?)",
		tipoAjuste, comentario, usuario, now)
	if err != nil {
		return nil, err
	}
	folio, _ := res.LastInsertId()
	if _, err := tx.Exec("UPDATE inventory_items SET cantidad_actual = ? WHERE id = ?", despues, itemID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(
		`INSERT INTO inv_movimientos (item_id, tipo, cantidad, existencia_antes, existencia_despues, ajuste_id, comentario, usuario, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		itemID, tipoMov, diff, antes, despues, folio, comentario, usuario, now,
	); err != nil {
		return nil, err
	}
	nuevos, err := ajustarPiezas(tx, itemID, diff, tipoAjuste, folio, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	a, err := GetInvArticulo(itemID)
	if err != nil {
		return nil, err
	}
	cambiados := 0
	if diff != 0 {
		cambiados = 1
	}
	bajas := 0
	if diff < 0 {
		bajas = -diff
	}
	return &InvAjusteResult{Folio: folio, Articulo: a, Cambiados: cambiados, Articulos: 1, NuevosRastreo: nuevos, Bajas: bajas}, nil
}

// InvConteo — una línea del inventario físico: lo que se contó.
type InvConteo struct {
	ItemID  int64 `json:"item_id"`
	Contado int   `json:"contado"`
}

// AplicarInventarioFisico aplica un conteo físico (Ajustes de inventario):
// la existencia de cada artículo queda en lo que se contó. Todas las
// líneas quedan en el folio (también las que no cambiaron, con
// diferencia 0) para poder consultar el conteo completo.
func AplicarInventarioFisico(lines []InvConteo, comentario, usuario string) (*InvAjusteResult, error) {
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	now := invNow()
	res, err := tx.Exec("INSERT INTO inv_ajustes (tipo, comentario, usuario, articulos, created_at) VALUES ('fisico', ?, ?, ?, ?)",
		comentario, usuario, len(lines), now)
	if err != nil {
		return nil, err
	}
	folio, _ := res.LastInsertId()
	cambiados := 0
	seen := map[int64]bool{}
	out := &InvAjusteResult{}
	for _, l := range lines {
		if seen[l.ItemID] {
			continue
		}
		seen[l.ItemID] = true
		var antes int
		var desc string
		var servicio bool
		err := tx.QueryRow("SELECT cantidad_actual, descripcion, servicio FROM inventory_items WHERE id = ? FOR UPDATE", l.ItemID).Scan(&antes, &desc, &servicio)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("un artículo del conteo ya no existe; quítalo y vuelve a intentar")
		}
		if err != nil {
			return nil, err
		}
		if servicio {
			return nil, fmt.Errorf("«%s» es servicio y no lleva existencia; quítalo del conteo", desc)
		}
		diff := l.Contado - antes
		if diff != 0 {
			cambiados++
			if _, err := tx.Exec("UPDATE inventory_items SET cantidad_actual = ? WHERE id = ?", l.Contado, l.ItemID); err != nil {
				return nil, err
			}
		}
		if _, err := tx.Exec(
			`INSERT INTO inv_movimientos (item_id, tipo, cantidad, existencia_antes, existencia_despues, ajuste_id, comentario, usuario, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			l.ItemID, InvMovAjuste, diff, antes, l.Contado, folio, comentario, usuario, now,
		); err != nil {
			return nil, err
		}
		nuevos, err := ajustarPiezas(tx, l.ItemID, diff, "fisico", folio, now)
		if err != nil {
			return nil, err
		}
		out.NuevosRastreo = append(out.NuevosRastreo, nuevos...)
		if diff < 0 {
			out.Bajas -= diff
		}
	}
	if _, err := tx.Exec("UPDATE inv_ajustes SET articulos = ? WHERE id = ?", len(seen), folio); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	out.Folio, out.Cambiados, out.Articulos = folio, cambiados, len(seen)
	return out, nil
}

// InvAjusteRow — un folio de ajuste en la lista.
type InvAjusteRow struct {
	Folio      int64  `json:"folio"`
	Tipo       string `json:"tipo"`
	Fecha      string `json:"fecha"`
	Comentario string `json:"comentario"`
	Usuario    string `json:"usuario"`
	Articulos  int    `json:"articulos"`
	Cambiados  int    `json:"cambiados"`
	Sobrantes  int    `json:"sobrantes"` // piezas que se sumaron
	Faltantes  int    `json:"faltantes"` // piezas que se restaron (positivo)
}

const invAjusteSelect = `
	SELECT a.id, a.tipo, DATE_FORMAT(a.created_at, '%Y-%m-%dT%H:%i:%s'), a.comentario, a.usuario, a.articulos,
	       COALESCE(SUM(m.cantidad <> 0), 0),
	       COALESCE(SUM(CASE WHEN m.cantidad > 0 THEN m.cantidad ELSE 0 END), 0),
	       COALESCE(SUM(CASE WHEN m.cantidad < 0 THEN -m.cantidad ELSE 0 END), 0)
	FROM inv_ajustes a
	LEFT JOIN inv_movimientos m ON m.ajuste_id = a.id`

func scanInvAjuste(sc interface{ Scan(...interface{}) error }) (InvAjusteRow, error) {
	var r InvAjusteRow
	err := sc.Scan(&r.Folio, &r.Tipo, &r.Fecha, &r.Comentario, &r.Usuario, &r.Articulos, &r.Cambiados, &r.Sobrantes, &r.Faltantes)
	return r, err
}

// ListInvAjustes — ajustes entre dos fechas (YYYY-MM-DD, incluidas).
func ListInvAjustes(desde, hasta string) ([]InvAjusteRow, error) {
	rows, err := db.DB.Query(invAjusteSelect+`
		WHERE a.created_at >= ? AND a.created_at < DATE_ADD(?, INTERVAL 1 DAY)
		GROUP BY a.id ORDER BY a.id DESC LIMIT 500`, desde, hasta)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvAjusteRow{}
	for rows.Next() {
		r, err := scanInvAjuste(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// InvAjusteLinea — un artículo dentro de un ajuste.
type InvAjusteLinea struct {
	ItemID      int64  `json:"item_id"`
	Clave       string `json:"clave"`
	Descripcion string `json:"descripcion"`
	Antes       int    `json:"antes"`
	Despues     int    `json:"despues"`
	Diferencia  int    `json:"diferencia"`
}

// InvAjusteDetalle — un folio con sus artículos.
type InvAjusteDetalle struct {
	InvAjusteRow
	Lineas []InvAjusteLinea `json:"lineas"`
}

// GetInvAjuste trae un ajuste con sus artículos.
func GetInvAjuste(folio int64) (*InvAjusteDetalle, error) {
	r, err := scanInvAjuste(db.DB.QueryRow(invAjusteSelect+" WHERE a.id = ? GROUP BY a.id", folio))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvAjusteNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &InvAjusteDetalle{InvAjusteRow: r, Lineas: []InvAjusteLinea{}}
	rows, err := db.DB.Query(`
		SELECT m.item_id, COALESCE(i.clave, ''), COALESCE(i.descripcion, '(artículo eliminado)'),
		       m.existencia_antes, m.existencia_despues, m.cantidad
		FROM inv_movimientos m
		LEFT JOIN inventory_items i ON i.id = m.item_id
		WHERE m.ajuste_id = ?
		ORDER BY (m.cantidad = 0), i.descripcion`, folio)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l InvAjusteLinea
		if err := rows.Scan(&l.ItemID, &l.Clave, &l.Descripcion, &l.Antes, &l.Despues, &l.Diferencia); err != nil {
			return nil, err
		}
		d.Lineas = append(d.Lineas, l)
	}
	return d, rows.Err()
}

/* =========================================================
   KÁRDEX (movimientos)
   ========================================================= */

type InvMovimiento struct {
	ID          int64  `json:"id"`
	Fecha       string `json:"fecha"`
	ItemID      int64  `json:"item_id"`
	Clave       string `json:"clave"`
	Descripcion string `json:"descripcion"`
	Tipo        string `json:"tipo"`
	Cantidad    int    `json:"cantidad"`
	Antes       int    `json:"antes"`
	Despues     int    `json:"despues"`
	AjusteID    int64  `json:"ajuste_id,omitempty"`
	VentaID     int64  `json:"venta_id,omitempty"`
	Comentario  string `json:"comentario"`
	Usuario     string `json:"usuario"`
}

type InvMovFilter struct {
	ItemID int64
	Desde  string // YYYY-MM-DD
	Hasta  string
	Tipo   string
	Q      string
}

type InvMovTotales struct {
	Movimientos int `json:"movimientos"`
	Entradas    int `json:"entradas"` // piezas que entraron
	Salidas     int `json:"salidas"`  // piezas que salieron (positivo)
}

// ListInvMovimientos — el kárdex con filtros. Las líneas con cantidad 0
// (artículos contados sin diferencia) no se muestran aquí.
func ListInvMovimientos(f InvMovFilter, limit int) ([]InvMovimiento, InvMovTotales, error) {
	if limit <= 0 || limit > 10000 {
		limit = 1000
	}
	where := []string{"m.cantidad <> 0"}
	args := []interface{}{}
	if f.ItemID > 0 {
		where = append(where, "m.item_id = ?")
		args = append(args, f.ItemID)
	}
	if f.Desde != "" {
		where = append(where, "m.created_at >= ?")
		args = append(args, f.Desde)
	}
	if f.Hasta != "" {
		where = append(where, "m.created_at < DATE_ADD(?, INTERVAL 1 DAY)")
		args = append(args, f.Hasta)
	}
	if f.Tipo != "" {
		where = append(where, "m.tipo = ?")
		args = append(args, f.Tipo)
	}
	for _, w := range strings.Fields(strings.ToLower(f.Q)) {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w) + "%"
		where = append(where, "(LOWER(COALESCE(i.descripcion,'')) LIKE ? OR LOWER(COALESCE(i.clave,'')) LIKE ? OR LOWER(m.comentario) LIKE ? OR LOWER(m.usuario) LIKE ?)")
		args = append(args, like, like, like, like)
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	from := " FROM inv_movimientos m LEFT JOIN inventory_items i ON i.id = m.item_id"

	var t InvMovTotales
	if err := db.DB.QueryRow(`SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN m.cantidad > 0 THEN m.cantidad ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN m.cantidad < 0 THEN -m.cantidad ELSE 0 END), 0)`+from+cond, args...).
		Scan(&t.Movimientos, &t.Entradas, &t.Salidas); err != nil {
		return nil, t, err
	}

	rows, err := db.DB.Query(`
		SELECT m.id, DATE_FORMAT(m.created_at, '%Y-%m-%dT%H:%i:%s'), m.item_id,
		       COALESCE(i.clave, ''), COALESCE(i.descripcion, '(artículo eliminado)'),
		       m.tipo, m.cantidad, m.existencia_antes, m.existencia_despues,
		       COALESCE(m.ajuste_id, 0), COALESCE(m.venta_id, 0), m.comentario, m.usuario`+from+cond+`
		ORDER BY m.created_at DESC, m.id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, t, err
	}
	defer rows.Close()
	out := []InvMovimiento{}
	for rows.Next() {
		var m InvMovimiento
		if err := rows.Scan(&m.ID, &m.Fecha, &m.ItemID, &m.Clave, &m.Descripcion, &m.Tipo, &m.Cantidad,
			&m.Antes, &m.Despues, &m.AjusteID, &m.VentaID, &m.Comentario, &m.Usuario); err != nil {
			return nil, t, err
		}
		out = append(out, m)
	}
	return out, t, rows.Err()
}

// InvMovBorrado — resultado de borrar movimientos del kárdex.
type InvMovBorrado struct {
	Eliminados int  `json:"eliminados"`
	Articulos  int  `json:"articulos"` // artículos a los que se les corrigió la existencia
	Revertido  bool `json:"revertido"`
	Tickets    int  `json:"tickets"` // tickets de prueba borrados con todo lo suyo
}

// DeleteInvMovimientos borra definitivamente movimientos del kárdex (solo
// admin; para quitar pruebas). Con revertir=true también deshace lo que
// hizo cada movimiento en la existencia (una entrada de +5 resta 5, una
// salida de −3 suma 3). Los folios de ajuste que se quedan sin
// movimientos también se borran.
//
// Si un movimiento es de una venta del Punto de venta, se borra el ticket
// completo (son pruebas): la venta y sus renglones, su crédito y abonos,
// su pedido (el que ve la optometrista en "Ventas por hacer orden de
// laboratorio" y el laboratorio en su tablero) con su historial, y todos
// los movimientos de ese ticket (también los de sus otros artículos y su
// cancelación, si la tenía).
//
// Todo va en una sola transacción: si un artículo quedaría en negativo,
// no se borra nada.
func DeleteInvMovimientos(ids []int64, revertir bool, quien string) (*InvMovBorrado, error) {
	return deleteInvMovs(ids, nil, revertir, quien, "movimientos")
}

// DeletePosVentaPrueba borra definitivamente un ticket de prueba desde
// Ventas (solo admin), con lo mismo que DeleteInvMovimientos: la venta,
// su crédito y abonos, su pedido y sus movimientos de inventario. Sirve
// también para tickets sin movimientos (solo servicios).
func DeletePosVentaPrueba(saleID int64, revertir bool, quien string) (*InvMovBorrado, error) {
	var n int
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM pos_sales WHERE id = ?", saleID).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrPosSaleNotFound
	}
	return deleteInvMovs(nil, []int64{saleID}, revertir, quien, "ventas")
}

func deleteInvMovs(ids []int64, extraVentas []int64, revertir bool, quien, desde string) (*InvMovBorrado, error) {
	out := &InvMovBorrado{Revertido: revertir}
	if len(ids) == 0 && len(extraVentas) == 0 {
		return out, nil
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	// Tickets de los movimientos elegidos: se borran completos.
	ventas := []interface{}{}
	seenV := map[int64]bool{}
	for _, v := range extraVentas {
		if v > 0 && !seenV[v] {
			seenV[v] = true
			ventas = append(ventas, v)
		}
	}
	if len(ids) > 0 {
		vrows, err := tx.Query(`SELECT DISTINCT venta_id FROM inv_movimientos WHERE id IN (`+ph+`) AND venta_id IS NOT NULL AND venta_id > 0`, args...)
		if err != nil {
			return nil, err
		}
		for vrows.Next() {
			var v int64
			if err := vrows.Scan(&v); err != nil {
				vrows.Close()
				return nil, err
			}
			if !seenV[v] {
				seenV[v] = true
				ventas = append(ventas, v)
			}
		}
		vrows.Close()
		if err := vrows.Err(); err != nil {
			return nil, err
		}
	}
	conds := []string{}
	if len(ids) > 0 {
		conds = append(conds, `id IN (`+ph+`)`)
	}
	if len(ventas) > 0 {
		conds = append(conds, `venta_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ventas)), ",")+`)`)
		args = append(args, ventas...)
	}
	q := `SELECT id, item_id, cantidad, COALESCE(ajuste_id, 0) FROM inv_movimientos WHERE ` + strings.Join(conds, " OR ")
	rows, err := tx.Query(q+` FOR UPDATE`, args...)
	if err != nil {
		return nil, err
	}
	porArticulo := map[int64]int{} // item_id → suma de cantidades a deshacer
	ajustes := map[int64]bool{}
	found := []interface{}{}
	for rows.Next() {
		var id, item, aj int64
		var cant int
		if err := rows.Scan(&id, &item, &cant, &aj); err != nil {
			rows.Close()
			return nil, err
		}
		found = append(found, id)
		porArticulo[item] += cant
		if aj > 0 {
			ajustes[aj] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(found) == 0 && len(ventas) == 0 {
		return out, nil
	}
	// Antes de borrar: copia de lo que se va a quitar, con quién y cuándo
	// (Movimientos → «Borrados»).
	lote := logInvMovBorrados(tx, found, ventas, revertir, quien, desde)

	if revertir {
		for item, cant := range porArticulo {
			if cant == 0 {
				continue
			}
			var actual int
			var desc string
			var servicio bool
			err := tx.QueryRow("SELECT cantidad_actual, descripcion, servicio FROM inventory_items WHERE id = ? FOR UPDATE", item).Scan(&actual, &desc, &servicio)
			if errors.Is(err, sql.ErrNoRows) || servicio {
				continue // artículo eliminado o servicio: no hay existencia que corregir
			}
			if err != nil {
				return nil, err
			}
			nueva := actual - cant
			if nueva < 0 {
				return nil, fmt.Errorf("«%s» quedaría con existencia %d (hoy tiene %d). Quita ese movimiento de la selección o bórralo sin regresar la existencia", desc, nueva, actual)
			}
			if _, err := tx.Exec("UPDATE inventory_items SET cantidad_actual = ? WHERE id = ?", nueva, item); err != nil {
				return nil, err
			}
			out.Articulos++
		}
	}

	// Con qué existencia quedó cada artículo.
	if lote != "" {
		_, _ = tx.Exec(`UPDATE inv_mov_borrados b JOIN inventory_items i ON i.id = b.item_id
			SET b.exist_queda = i.cantidad_actual WHERE b.lote = ?`, lote)
	}

	if len(found) > 0 {
		ph = strings.TrimSuffix(strings.Repeat("?,", len(found)), ",")
		res, err := tx.Exec("DELETE FROM inv_movimientos WHERE id IN ("+ph+")", found...)
		if err != nil {
			return nil, err
		}
		n, _ := res.RowsAffected()
		out.Eliminados = int(n)
	}

	// Tickets de prueba: la venta y todo lo que cuelga de ella.
	if len(ventas) > 0 {
		vp := strings.TrimSuffix(strings.Repeat("?,", len(ventas)), ",")
		if revertir {
			// Las piezas numeradas que salieron con esa venta vuelven a estar disponibles.
			if _, err := tx.Exec(`UPDATE inv_piezas SET estado = 'disponible', venta_id = NULL, salida_at = NULL
				WHERE venta_id IN (`+vp+`) AND estado = 'vendida'`, ventas...); err != nil {
				return nil, err
			}
		} else if _, err := tx.Exec(`UPDATE inv_piezas SET venta_id = NULL WHERE venta_id IN (`+vp+`)`, ventas...); err != nil {
			return nil, err
		}
		for _, stmt := range []string{
			`DELETE FROM order_status_history WHERE order_id IN (SELECT id FROM orders WHERE pos_sale_id IN (` + vp + `))`,
			`DELETE FROM orders WHERE pos_sale_id IN (` + vp + `)`,
			`DELETE FROM pos_credit_payments WHERE credit_id IN (SELECT id FROM pos_credits WHERE sale_id IN (` + vp + `))`,
			`DELETE FROM pos_credits WHERE sale_id IN (` + vp + `)`,
			`DELETE FROM pos_sale_items WHERE sale_id IN (` + vp + `)`,
		} {
			if _, err := tx.Exec(stmt, ventas...); err != nil {
				return nil, err
			}
		}
		res, err := tx.Exec(`DELETE FROM pos_sales WHERE id IN (`+vp+`)`, ventas...)
		if err != nil {
			return nil, err
		}
		k, _ := res.RowsAffected()
		out.Tickets = int(k)
	}

	// Folios de ajuste que se quedaron vacíos.
	for aj := range ajustes {
		var quedan int
		if err := tx.QueryRow("SELECT COUNT(*) FROM inv_movimientos WHERE ajuste_id = ?", aj).Scan(&quedan); err != nil {
			return nil, err
		}
		if quedan == 0 {
			if _, err := tx.Exec("DELETE FROM inv_ajustes WHERE id = ?", aj); err != nil {
				return nil, err
			}
		} else if _, err := tx.Exec(
			"UPDATE inv_ajustes SET articulos = (SELECT COUNT(DISTINCT item_id) FROM inv_movimientos WHERE ajuste_id = ?) WHERE id = ?", aj, aj); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// logInvVenta deja en el kárdex lo que salió por una venta del Punto de
// venta. Va dentro de la misma transacción de la venta; si la tabla del
// kárdex no existiera, la venta igual se guarda (solo no queda el
// movimiento).
func logInvVenta(tx *sql.Tx, itemID int64, cantidad, antes int, ventaID int64, cajero string) {
	if _, err := tx.Exec(
		`INSERT INTO inv_movimientos (item_id, tipo, cantidad, existencia_antes, existencia_despues, venta_id, comentario, usuario, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		itemID, InvMovVenta, -cantidad, antes, antes-cantidad, ventaID, fmt.Sprintf("Ticket %d", ventaID), cajero, invNow(),
	); err != nil {
		log.Printf("inventario: no se pudo registrar la venta %d en el kárdex: %v", ventaID, err)
	}
	// Las piezas que salen (las más viejas primero) quedan como vendidas.
	if err := removePiezas(tx, itemID, cantidad, PiezaVendida, ventaID, 0, invNow()); err != nil {
		log.Printf("inventario: no se pudieron marcar como vendidas las piezas de la venta %d: %v", ventaID, err)
	}
}

/* =========================================================
   DEPARTAMENTOS Y CATEGORÍAS
   ========================================================= */

type InvCategoria struct {
	ID             int64   `json:"id"`
	DepartamentoID int64   `json:"departamento_id"`
	Nombre         string  `json:"nombre"`
	Comision       float64 `json:"comision"`
	Articulos      int     `json:"articulos"`
	// PermiteExpress: sus artículos (micas) pueden llevar precio express.
	PermiteExpress bool `json:"permite_express"`
}

type InvDepartamento struct {
	ID         int64          `json:"id"`
	Nombre     string         `json:"nombre"`
	Articulos  int            `json:"articulos"`
	Categorias []InvCategoria `json:"categorias"`
}

// ListInvDepartamentos — departamentos con sus categorías y cuántos
// artículos tiene cada uno.
func ListInvDepartamentos() ([]InvDepartamento, error) {
	rows, err := db.DB.Query(`
		SELECT d.id, d.nombre, (SELECT COUNT(*) FROM inventory_items i WHERE i.departamento_id = d.id)
		FROM inv_departamentos d ORDER BY d.nombre`)
	if err != nil {
		return nil, err
	}
	out := []InvDepartamento{}
	idx := map[int64]int{}
	for rows.Next() {
		var d InvDepartamento
		if err := rows.Scan(&d.ID, &d.Nombre, &d.Articulos); err != nil {
			rows.Close()
			return nil, err
		}
		d.Categorias = []InvCategoria{}
		idx[d.ID] = len(out)
		out = append(out, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	crows, err := db.DB.Query(`
		SELECT c.id, c.departamento_id, c.nombre, c.comision,
		       (SELECT COUNT(*) FROM inventory_items i WHERE i.categoria_id = c.id), c.permite_express
		FROM inv_categorias c ORDER BY c.nombre`)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var c InvCategoria
		if err := crows.Scan(&c.ID, &c.DepartamentoID, &c.Nombre, &c.Comision, &c.Articulos, &c.PermiteExpress); err != nil {
			return nil, err
		}
		if i, ok := idx[c.DepartamentoID]; ok {
			out[i].Categorias = append(out[i].Categorias, c)
		}
	}
	return out, crows.Err()
}

// NormalizeInvNombre deja nombres de departamento/categoría en
// mayúsculas y sin espacios de más (como en SICAR).
func NormalizeInvNombre(s string) string {
	return strings.ToUpper(strings.Join(strings.Fields(s), " "))
}

func CreateInvDepartamento(nombre string) (int64, error) {
	res, err := db.DB.Exec("INSERT INTO inv_departamentos (nombre) VALUES (?)", nombre)
	if isDuplicateKey(err) {
		return 0, ErrInvDepDuplicado
	}
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func RenameInvDepartamento(id int64, nombre string) error {
	res, err := db.DB.Exec("UPDATE inv_departamentos SET nombre = ? WHERE id = ?", nombre, id)
	if isDuplicateKey(err) {
		return ErrInvDepDuplicado
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var c int
		if err := db.DB.QueryRow("SELECT COUNT(*) FROM inv_departamentos WHERE id = ?", id).Scan(&c); err != nil {
			return err
		}
		if c == 0 {
			return ErrInvDepNotFound
		}
	}
	return nil
}

// DeleteInvDepartamento borra el departamento y sus categorías, solo si
// ningún artículo lo usa.
func DeleteInvDepartamento(id int64) error {
	var n int
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM inventory_items WHERE departamento_id = ?", id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w (%d)", ErrInvDepEnUso, n)
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM inv_categorias WHERE departamento_id = ?", id); err != nil {
		return err
	}
	res, err := tx.Exec("DELETE FROM inv_departamentos WHERE id = ?", id)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return ErrInvDepNotFound
	}
	return tx.Commit()
}

func CreateInvCategoria(c InvCategoria) (int64, error) {
	// Ya no se usan departamentos: si no viene uno, la categoría queda en
	// el departamento interno "SIN DEFINIR" (la columna sigue en la BD).
	if c.DepartamentoID <= 0 {
		dep, err := invDepInterno()
		if err != nil {
			return 0, err
		}
		c.DepartamentoID = dep
	} else {
		var n int
		if err := db.DB.QueryRow("SELECT COUNT(*) FROM inv_departamentos WHERE id = ?", c.DepartamentoID).Scan(&n); err != nil {
			return 0, err
		}
		if n == 0 {
			return 0, ErrInvDepNotFound
		}
	}
	if dup, err := invCatNombreUsado(c.Nombre, 0); err != nil {
		return 0, err
	} else if dup {
		return 0, ErrInvCatDuplicada
	}
	res, err := db.DB.Exec("INSERT INTO inv_categorias (departamento_id, nombre, comision) VALUES (?, ?, ?)",
		c.DepartamentoID, c.Nombre, round2(c.Comision))
	if isDuplicateKey(err) {
		return 0, ErrInvCatDuplicada
	}
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// invDepInterno: id del departamento "SIN DEFINIR" (lo crea si no está).
// Las categorías nuevas quedan ahí porque la tabla pide un departamento.
func invDepInterno() (int64, error) {
	if _, err := db.DB.Exec("INSERT IGNORE INTO inv_departamentos (nombre) VALUES ('SIN DEFINIR')"); err != nil {
		return 0, err
	}
	var id int64
	err := db.DB.QueryRow("SELECT id FROM inv_departamentos WHERE nombre = 'SIN DEFINIR'").Scan(&id)
	return id, err
}

// invCatNombreUsado: ya hay otra categoría con ese nombre (en cualquier
// departamento). Ahora las categorías son una sola lista.
func invCatNombreUsado(nombre string, exceptID int64) (bool, error) {
	var n int
	err := db.DB.QueryRow("SELECT COUNT(*) FROM inv_categorias WHERE nombre = ? AND id <> ?", nombre, exceptID).Scan(&n)
	return n > 0, err
}

// ListInvCategorias — todas las categorías (una sola lista, sin
// departamentos) con cuántos artículos tiene cada una.
func ListInvCategorias() ([]InvCategoria, error) {
	rows, err := db.DB.Query(`
		SELECT c.id, c.departamento_id, c.nombre, c.comision,
		       (SELECT COUNT(*) FROM inventory_items i WHERE i.categoria_id = c.id), c.permite_express
		FROM inv_categorias c ORDER BY c.nombre, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvCategoria{}
	for rows.Next() {
		var c InvCategoria
		if err := rows.Scan(&c.ID, &c.DepartamentoID, &c.Nombre, &c.Comision, &c.Articulos, &c.PermiteExpress); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpdateInvCategoria cambia nombre, comisión o departamento. Si cambia de
// departamento, sus artículos se mueven con ella.
func UpdateInvCategoria(c InvCategoria) error {
	if c.DepartamentoID <= 0 {
		// Sin departamento: se queda en el que ya tenía.
		err := db.DB.QueryRow("SELECT departamento_id FROM inv_categorias WHERE id = ?", c.ID).Scan(&c.DepartamentoID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvCatNotFound
		}
		if err != nil {
			return err
		}
	} else {
		var n int
		if err := db.DB.QueryRow("SELECT COUNT(*) FROM inv_departamentos WHERE id = ?", c.DepartamentoID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrInvDepNotFound
		}
	}
	if dup, err := invCatNombreUsado(c.Nombre, c.ID); err != nil {
		return err
	} else if dup {
		return ErrInvCatDuplicada
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE inv_categorias SET departamento_id = ?, nombre = ?, comision = ? WHERE id = ?",
		c.DepartamentoID, c.Nombre, round2(c.Comision), c.ID)
	if isDuplicateKey(err) {
		return ErrInvCatDuplicada
	}
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		var e int
		if err := tx.QueryRow("SELECT COUNT(*) FROM inv_categorias WHERE id = ?", c.ID).Scan(&e); err != nil {
			return err
		}
		if e == 0 {
			return ErrInvCatNotFound
		}
	}
	if _, err := tx.Exec("UPDATE inventory_items SET departamento_id = ? WHERE categoria_id = ?", c.DepartamentoID, c.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteInvCategoria borra la categoría si ningún artículo la usa.
func DeleteInvCategoria(id int64) error {
	var n int
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM inventory_items WHERE categoria_id = ?", id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w (%d)", ErrInvCatEnUso, n)
	}
	res, err := db.DB.Exec("DELETE FROM inv_categorias WHERE id = ?", id)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return ErrInvCatNotFound
	}
	return nil
}

/* ---------- tipos de armazón desde Inventario ---------- */

// InvTipoArmazon — un tipo de armazón (estilo del probador) con cuántos
// artículos del inventario lo usan.
type InvTipoArmazon struct {
	TryonEstilo
	Articulos int `json:"articulos"`
}

var (
	ErrTipoArmDuplicado = errors.New("ya existe ese tipo de armazón")
	ErrTipoArmEnUso     = errors.New("hay artículos con ese tipo de armazón")
	ErrTipoArmConImagen = errors.New("ese tipo tiene su imagen en el probador")
	ErrTipoArmUltimo    = errors.New("debe quedar al menos un tipo de armazón")
)

// ListInvTiposArmazon — los estilos del probador con su conteo de artículos.
func ListInvTiposArmazon() ([]InvTipoArmazon, error) {
	estilos, err := ListTryonEstilos()
	if err != nil {
		return nil, err
	}
	cnt := map[string]int{}
	rows, err := db.DB.Query(`SELECT tipo_armazon, COUNT(*) FROM inventory_items WHERE tipo_armazon <> '' GROUP BY tipo_armazon`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		var n int
		if err := rows.Scan(&slug, &n); err != nil {
			return nil, err
		}
		cnt[slug] = n
	}
	out := make([]InvTipoArmazon, 0, len(estilos))
	for _, e := range estilos {
		out = append(out, InvTipoArmazon{TryonEstilo: e, Articulos: cnt[e.Slug]})
	}
	return out, rows.Err()
}

func tipoArmNombreUsado(nombre string, exceptID int64) (bool, error) {
	var n int
	err := db.DB.QueryRow(`SELECT COUNT(*) FROM tryon_estilos WHERE LOWER(nombre) = LOWER(?) AND id <> ?`, nombre, exceptID).Scan(&n)
	return n > 0, err
}

// CreateInvTipoArmazon agrega un tipo sin imagen. Sale en el probador
// hasta que le suban su imagen en Elementor → Ecommerce.
func CreateInvTipoArmazon(nombre string) (*TryonEstilo, error) {
	if dup, err := tipoArmNombreUsado(nombre, 0); err != nil {
		return nil, err
	} else if dup {
		return nil, ErrTipoArmDuplicado
	}
	return CreateTryonEstilo(nombre, "")
}

// RenameInvTipoArmazon cambia el nombre (el slug, que es lo que guardan
// los artículos, no cambia).
func RenameInvTipoArmazon(id int64, nombre string) (*TryonEstilo, error) {
	if _, err := GetTryonEstilo(id); err != nil {
		return nil, err
	}
	if dup, err := tipoArmNombreUsado(nombre, id); err != nil {
		return nil, err
	} else if dup {
		return nil, ErrTipoArmDuplicado
	}
	if _, err := UpdateTryonEstilo(id, nombre, "", false); err != nil {
		return nil, err
	}
	return GetTryonEstilo(id)
}

// DeleteInvTipoArmazon borra un tipo que no usa ningún artículo y que no
// tiene imagen (los que tienen imagen se quitan en Elementor).
func DeleteInvTipoArmazon(id int64) error {
	e, err := GetTryonEstilo(id)
	if err != nil {
		return err
	}
	if e.ImageKey != "" || e.Base {
		return ErrTipoArmConImagen // se quita desde Elementor (es del probador)
	}
	var n int
	if err := db.DB.QueryRow(`SELECT COUNT(*) FROM inventory_items WHERE tipo_armazon = ?`, e.Slug).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w (%d)", ErrTipoArmEnUso, n)
	}
	if err := db.DB.QueryRow(`SELECT COUNT(*) FROM tryon_estilos`).Scan(&n); err != nil {
		return err
	}
	if n <= 1 {
		return ErrTipoArmUltimo
	}
	_, err = DeleteTryonEstilo(id)
	return err
}

// InvVersion: una "firma" barata del inventario. Cambia cada vez que se
// agrega, edita, vende, ajusta o borra algo (artículos o movimientos), así
// las pantallas de Inventario se actualizan solas sin recargar.
func InvVersion() (string, error) {
	var n, maxID, piezas, movN, movMax int64
	var upd sql.NullString
	if err := db.DB.QueryRow(`SELECT COUNT(*), COALESCE(MAX(id), 0), COALESCE(SUM(cantidad_actual), 0),
			DATE_FORMAT(MAX(updated_at), '%Y%m%d%H%i%s') FROM inventory_items`).Scan(&n, &maxID, &piezas, &upd); err != nil {
		return "", err
	}
	_ = db.DB.QueryRow(`SELECT COUNT(*), COALESCE(MAX(id), 0) FROM inv_movimientos`).Scan(&movN, &movMax)
	return fmt.Sprintf("%d.%d.%d.%s.%d.%d", n, maxID, piezas, upd.String, movN, movMax), nil
}
