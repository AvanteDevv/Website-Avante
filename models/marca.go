package models

import (
	"database/sql"
	"errors"
	"time"

	"avante-optics/db"
)

// MARCA: imágenes que el admin cambia desde Configuración
// (tabla db.EnsureMarcaTable).

type MarcaAsset struct {
	Tipo      string
	Data      []byte
	UpdatedAt time.Time
}

// GetMarcaAsset devuelve la imagen guardada; (nil, nil) si no hay.
func GetMarcaAsset(clave string) (*MarcaAsset, error) {
	a := &MarcaAsset{}
	err := db.DB.QueryRow(`SELECT tipo, data, updated_at FROM marca_assets WHERE clave = ?`, clave).
		Scan(&a.Tipo, &a.Data, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

func SaveMarcaAsset(clave, tipo string, data []byte, by string) error {
	_, err := db.DB.Exec(`INSERT INTO marca_assets (clave, tipo, data, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE tipo = VALUES(tipo), data = VALUES(data), updated_by = VALUES(updated_by), updated_at = VALUES(updated_at)`,
		clave, tipo, data, by, time.Now())
	return err
}

func DeleteMarcaAsset(clave string) error {
	_, err := db.DB.Exec(`DELETE FROM marca_assets WHERE clave = ?`, clave)
	return err
}
