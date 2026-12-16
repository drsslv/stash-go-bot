package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

const itemCols = `i.id, i.location_id, i.address_id, i.name, i.description, i.wrapped, i.created_by, i.created_at, i.updated_at`

func scanItem(s scanner) (domain.Item, error) {
	var (
		it   domain.Item
		desc sql.NullString
	)
	err := s.Scan(&it.ID, &it.LocationID, &it.AddressID, &it.Name, &desc, &it.Wrapped, &it.CreatedBy, &it.CreatedAt, &it.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Item{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Item{}, err
	}
	if desc.Valid {
		it.Description = &desc.String
	}
	return it, nil
}

// queryItems selects items with the given clause appended to "SELECT ... FROM items i ".
func (r *InventoryRepository) queryItems(ctx context.Context, clause string, args ...any) ([]domain.Item, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+itemCols+` FROM items i `+clause, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *InventoryRepository) CreateItem(ctx context.Context, it domain.Item) (domain.Item, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO items (location_id, address_id, name, description, wrapped, created_by) VALUES (?, ?, ?, ?, ?, ?)`,
		it.LocationID, it.AddressID, it.Name, it.Description, it.Wrapped, it.CreatedBy)
	if err != nil {
		return domain.Item{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Item{}, err
	}
	return r.GetItem(ctx, id)
}

func (r *InventoryRepository) GetItem(ctx context.Context, id int64) (domain.Item, error) {
	return scanItem(r.db.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items i WHERE i.id = ?`, id))
}

func (r *InventoryRepository) UpdateItem(ctx context.Context, it domain.Item) error {
	_, err := r.db.ExecContext(ctx, `UPDATE items SET name = ?, description = ?, wrapped = ? WHERE id = ?`,
		it.Name, it.Description, it.Wrapped, it.ID)
	return err
}

func (r *InventoryRepository) MoveItem(ctx context.Context, id, locationID, addressID int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE items SET location_id = ?, address_id = ? WHERE id = ?`, locationID, addressID, id)
	return err
}

func (r *InventoryRepository) DeleteItem(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM items WHERE id = ?`, id)
	return err
}
