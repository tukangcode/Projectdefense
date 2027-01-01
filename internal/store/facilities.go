package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"civil-defense/internal/models"
)

const facilitySelectCols = `
	id, name, type, region, latitude, longitude, COALESCE(phone,''), COALESCE(address,''),
	COALESCE(description,''), COALESCE(icon,'geo-alt'), COALESCE(photo_path,''), is_active, sort_order`

func (s *Store) MapFacilities(ctx context.Context, facilityType, region string) ([]models.Facility, error) {
	q := `SELECT ` + facilitySelectCols + ` FROM facilities WHERE is_active = 1`
	args := []any{}
	if facilityType != "" && models.ValidFacilityType(facilityType) {
		q += ` AND type = ?`
		args = append(args, facilityType)
	}
	if region != "" {
		q += ` AND region = ?`
		args = append(args, region)
	}
	q += ` ORDER BY sort_order, name`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFacilities(rows)
}

func (s *Store) ListFacilities(ctx context.Context) ([]models.Facility, error) {
	list, _, err := s.ListFacilitiesPaged(ctx, "", "", "", 1000, 0)
	return list, err
}

func (s *Store) ListFacilitiesPaged(ctx context.Context, ftype, region, search string, limit, offset int) ([]models.Facility, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if ftype != "" && models.ValidFacilityType(ftype) {
		where = append(where, "type = ?")
		args = append(args, ftype)
	}
	if region != "" {
		where = append(where, "region = ?")
		args = append(args, region)
	}
	if search != "" {
		where = append(where, "(name LIKE ? OR address LIKE ? OR description LIKE ?)")
		like := "%" + search + "%"
		args = append(args, like, like, like)
	}
	wsql := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM facilities WHERE `+wsql, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s FROM facilities WHERE %s
		ORDER BY region, sort_order, name LIMIT ? OFFSET ?`, facilitySelectCols, wsql), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, err := scanFacilities(rows)
	return list, total, err
}

func (s *Store) GetFacility(ctx context.Context, id int64) (*models.Facility, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+facilitySelectCols+` FROM facilities WHERE id = ?`, id)
	var f models.Facility
	var active int
	err := row.Scan(&f.ID, &f.Name, &f.Type, &f.Region, &f.Latitude, &f.Longitude,
		&f.Phone, &f.Address, &f.Description, &f.Icon, &f.PhotoPath, &active, &f.SortOrder)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.IsActive = active == 1
	return &f, nil
}

func scanFacilities(rows *sql.Rows) ([]models.Facility, error) {
	var out []models.Facility
	for rows.Next() {
		var f models.Facility
		var active int
		if err := rows.Scan(&f.ID, &f.Name, &f.Type, &f.Region, &f.Latitude, &f.Longitude,
			&f.Phone, &f.Address, &f.Description, &f.Icon, &f.PhotoPath, &active, &f.SortOrder); err != nil {
			return nil, err
		}
		f.IsActive = active == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) CreateFacility(ctx context.Context, f *models.Facility) (int64, error) {
	a := 0
	if f.IsActive {
		a = 1
	}
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO facilities (name, type, region, latitude, longitude, phone, address, description, icon, photo_path, is_active, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.Name, f.Type, f.Region, f.Latitude, f.Longitude, f.Phone, f.Address, f.Description, f.Icon, nullEmpty(f.PhotoPath), a, f.SortOrder)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateFacility(ctx context.Context, f *models.Facility) error {
	a := 0
	if f.IsActive {
		a = 1
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE facilities SET name=?, type=?, region=?, latitude=?, longitude=?, phone=?, address=?,
			description=?, icon=?, photo_path=?, is_active=?, sort_order=? WHERE id=?`,
		f.Name, f.Type, f.Region, f.Latitude, f.Longitude, f.Phone, f.Address,
		f.Description, f.Icon, nullEmpty(f.PhotoPath), a, f.SortOrder, f.ID)
	return err
}

func (s *Store) DeleteFacility(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM facilities WHERE id = ?`, id)
	return err
}
