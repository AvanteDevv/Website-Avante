package models

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"avante-optics/db"
)

// AuxAdmin: cuenta de "Auxiliar administrativo" (tabla aux_admins, ver
// db.EnsureAuxAdminsTable). Entra por el mismo inicio de sesión del panel
// y solo ve Facturación. Identidad separada, como cada rol del equipo.
type AuxAdmin struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

var (
	ErrAuxAdminEmailTaken = errors.New("ya existe una cuenta de auxiliar administrativo con ese correo")
	ErrAuxAdminNotFound   = errors.New("cuenta de auxiliar administrativo no encontrada")
)

func CreateAuxAdmin(name, email, passwordHash string) (*AuxAdmin, error) {
	email = normalizeEmail(email)
	name = strings.TrimSpace(name)
	var n int
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM aux_admins WHERE email = ?", email).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrAuxAdminEmailTaken
	}
	res, err := db.DB.Exec("INSERT INTO aux_admins (name, email, password_hash) VALUES (?, ?, ?)", name, email, passwordHash)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &AuxAdmin{ID: id, Name: name, Email: email, PasswordHash: passwordHash, CreatedAt: time.Now()}, nil
}

func getAuxAdmin(where string, arg interface{}) (*AuxAdmin, error) {
	var a AuxAdmin
	err := db.DB.QueryRow("SELECT id, name, email, password_hash, created_at FROM aux_admins WHERE "+where+" = ?", arg).
		Scan(&a.ID, &a.Name, &a.Email, &a.PasswordHash, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAuxAdminNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func GetAuxAdminByEmail(email string) (*AuxAdmin, error) {
	return getAuxAdmin("email", normalizeEmail(email))
}

func GetAuxAdminByID(id int64) (*AuxAdmin, error) { return getAuxAdmin("id", id) }

func UpdateAuxAdmin(id int64, name, email string) error {
	res, err := db.DB.Exec("UPDATE aux_admins SET name = ?, email = ? WHERE id = ?", strings.TrimSpace(name), normalizeEmail(email), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := GetAuxAdminByID(id); err != nil {
			return err
		}
	}
	return nil
}

func UpdateAuxAdminPassword(id int64, passwordHash string) error {
	_, err := db.DB.Exec("UPDATE aux_admins SET password_hash = ? WHERE id = ?", passwordHash, id)
	return err
}

func DeleteAuxAdmin(id int64) error {
	_, err := db.DB.Exec("DELETE FROM aux_admins WHERE id = ?", id)
	return err
}
