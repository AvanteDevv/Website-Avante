package models

import (
	"database/sql"
	"strconv"
	"strings"

	"avante-optics/db"
)

// FindPatientKeyForLabOrder: la key del Historial clínico del cliente de
// un trabajo del laboratorio, para que el laboratorio vea sus exámenes
// además de la orden de laboratorio. Se busca, en este orden:
//  1. el examen al que está ligada la orden de laboratorio (hojaID),
//  2. la cuenta del cliente (user_id del pedido o de la hoja),
//  3. el nombre (sin acentos ni mayúsculas) del pedido o de la hoja,
//  4. el celular (últimos 10 dígitos).
//
// Regresa "" si el cliente todavía no tiene exámenes.
func FindPatientKeyForLabOrder(orderID, hojaID int64) (string, error) {
	var name, phone string
	var userID sql.NullInt64
	err := db.DB.QueryRow(`
		SELECT COALESCE(o.customer_name, ''), o.user_id, COALESCE(pc.celular, '')
		FROM orders o
		LEFT JOIN pos_sales ps ON ps.id = o.pos_sale_id
		LEFT JOIN pos_clients pc ON pc.id = ps.client_id
		WHERE o.id = ?`, orderID).Scan(&name, &userID, &phone)
	if err == sql.ErrNoRows {
		return "", ErrOrderNotFound
	}
	if err != nil {
		return "", err
	}

	var examID int64
	names := []string{name}
	phones := []string{phone}
	userIDs := []int64{}
	if userID.Valid && userID.Int64 > 0 {
		userIDs = append(userIDs, userID.Int64)
	}
	if hojaID > 0 {
		if h, err := GetLabOrderSheet(hojaID); err == nil {
			if h.ExamID != nil {
				examID = *h.ExamID
			}
			if h.UserID != nil && *h.UserID > 0 {
				userIDs = append(userIDs, *h.UserID)
			}
			names = append(names, h.PatientName)
			phones = append(phones, h.PatientPhone)
		}
	}

	exams, err := ListEyeExamsLite()
	if err != nil {
		return "", err
	}
	groups := groupPatients(exams)

	if examID > 0 {
		for _, g := range groups {
			for _, id := range g.examIDs {
				if id == examID {
					return g.Key, nil
				}
			}
		}
	}
	for _, uid := range userIDs {
		k := "u:" + strconv.FormatInt(uid, 10)
		for _, g := range groups {
			if g.Key == k {
				return k, nil
			}
		}
	}
	for _, n := range names {
		n = NormalizePatientName(n)
		if n == "" {
			continue
		}
		for _, g := range groups {
			if NormalizePatientName(g.Name) == n {
				return g.Key, nil
			}
			for _, gn := range g.names {
				if NormalizePatientName(gn) == n {
					return g.Key, nil
				}
			}
		}
	}
	last10 := func(s string) string {
		d := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, s)
		if len(d) > 10 {
			d = d[len(d)-10:]
		}
		return d
	}
	for _, p := range phones {
		p = last10(p)
		if len(p) != 10 {
			continue
		}
		for _, g := range groups {
			if last10(g.Phone) == p {
				return g.Key, nil
			}
		}
	}
	return "", nil
}
