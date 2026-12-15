package db

import "log"

// EnsureFacturacionTable: solicitudes de factura que llegan desde la página
// pública /facturacion (con la foto o el PDF del ticket). El admin las ve en
// /admin/facturacion. El ticket se guarda en el bucket (facturacion/…).
func EnsureFacturacionTable() {
	_, err := DB.Exec(`CREATE TABLE IF NOT EXISTS solicitudes_factura (
		id             BIGINT AUTO_INCREMENT PRIMARY KEY,
		nombre         VARCHAR(200) NOT NULL,
		rfc            VARCHAR(13)  NOT NULL,
		regimen        VARCHAR(3)   NOT NULL,
		cp             VARCHAR(5)   NOT NULL,
		uso_cfdi       VARCHAR(4)   NOT NULL DEFAULT 'G03',
		correo         VARCHAR(160) NOT NULL,
		ticket_key     VARCHAR(255) NOT NULL DEFAULT '',
		ticket_nombre  VARCHAR(200) NOT NULL DEFAULT '',
		ticket_tipo    VARCHAR(80)  NOT NULL DEFAULT '',
		ticket_size    INT NOT NULL DEFAULT 0,
		estado         VARCHAR(12)  NOT NULL DEFAULT 'pendiente',
		correo_enviado TINYINT(1)   NOT NULL DEFAULT 0,
		facturada_at   DATETIME NULL,
		created_at     DATETIME NOT NULL,
		updated_at     DATETIME NOT NULL,
		INDEX idx_fac_estado (estado, created_at),
		INDEX idx_fac_rfc (rfc)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
	if err != nil {
		log.Printf("facturación: no se pudo crear la tabla: %v", err)
		return
	}
	// Forma de pago del ticket (catálogo del SAT: 01, 03, 04, 28).
	if err := addColumnIfMissing("solicitudes_factura", "forma_pago", "VARCHAR(2) NOT NULL DEFAULT '' AFTER uso_cfdi"); err != nil {
		log.Printf("facturación: columna forma_pago: %v", err)
	}
	// Número de ticket: cuando el cliente no tiene la foto, lo escribe.
	if err := addColumnIfMissing("solicitudes_factura", "ticket_folio", "VARCHAR(40) NOT NULL DEFAULT '' AFTER ticket_size"); err != nil {
		log.Printf("facturación: columna ticket_folio: %v", err)
	}
	// Venta ligada a mano por el auxiliar (cuando subió foto o escribió mal el número).
	if err := addColumnIfMissing("solicitudes_factura", "venta_folio", "BIGINT NULL AFTER ticket_folio"); err != nil {
		log.Printf("facturación: columna venta_folio: %v", err)
	}
	log.Println("facturación: tabla lista")
}
