package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/drsslv/stash-go-bot/internal/domain"
	"github.com/go-sql-driver/mysql"
)

const mysqlDuplicateEntry = 1062

// InventoryRepository stores locations and items in MySQL.
type InventoryRepository struct {
	db *sql.DB
}

func NewInventoryRepository(db *sql.DB) (*InventoryRepository, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &InventoryRepository{db: db}, nil
}

// querier is satisfied by *sql.DB and *sql.Tx.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type scanner interface {
	Scan(dest ...any) error
}

const locationCols = `l.id, l.parent_id, l.address_id, l.kind, l.name, l.description, l.code, l.created_by, l.created_at`

func scanLocation(s scanner, extra ...any) (domain.Location, error) {
	var (
		l         domain.Location
		parent    sql.NullInt64
		addressID sql.NullInt64
		desc      sql.NullString
		kind      string
	)
	dest := append([]any{&l.ID, &parent, &addressID, &kind, &l.Name, &desc, &l.Code, &l.CreatedBy, &l.CreatedAt}, extra...)
	if err := s.Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Location{}, domain.ErrNotFound
		}
		return domain.Location{}, err
	}
	l.Kind = domain.Kind(kind)
	if parent.Valid {
		l.ParentID = &parent.Int64
	}
	l.AddressID = addressID.Int64
	if desc.Valid {
		l.Description = &desc.String
	}
	return l, nil
}

func getLocation(ctx context.Context, q querier, id int64) (domain.Location, error) {
	return scanLocation(q.QueryRowContext(ctx, `SELECT `+locationCols+` FROM locations l WHERE l.id = ?`, id))
}

func withTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *InventoryRepository) CreateLocation(ctx context.Context, l domain.Location) (domain.Location, error) {
	var out domain.Location
	err := withTx(ctx, r.db, func(tx *sql.Tx) error {
		var addressID any
		if l.Kind != domain.KindAddress {
			addressID = l.AddressID
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO locations (parent_id, address_id, kind, name, description, code, created_by) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			l.ParentID, addressID, string(l.Kind), l.Name, l.Description, l.Code, l.CreatedBy)
		if err != nil {
			var me *mysql.MySQLError
			if errors.As(err, &me) && me.Number == mysqlDuplicateEntry {
				return domain.ErrDuplicateCode
			}
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if l.Kind == domain.KindAddress {
			if _, err := tx.ExecContext(ctx, `UPDATE locations SET address_id = id WHERE id = ?`, id); err != nil {
				return err
			}
		}
		out, err = getLocation(ctx, tx, id)
		return err
	})
	return out, err
}

func (r *InventoryRepository) GetLocation(ctx context.Context, id int64) (domain.Location, error) {
	return getLocation(ctx, r.db, id)
}

func (r *InventoryRepository) GetLocationByCode(ctx context.Context, code string) (domain.Location, error) {
	return scanLocation(r.db.QueryRowContext(ctx, `SELECT `+locationCols+` FROM locations l WHERE l.code = ?`, code))
}

func (r *InventoryRepository) Path(ctx context.Context, id int64) ([]domain.Location, error) {
	rows, err := r.db.QueryContext(ctx, `
		WITH RECURSIVE up (id, parent_id, depth) AS (
			SELECT id, parent_id, 0 FROM locations WHERE id = ?
			UNION ALL
			SELECT p.id, p.parent_id, up.depth + 1 FROM locations p JOIN up ON p.id = up.parent_id
		)
		SELECT `+locationCols+` FROM up JOIN locations l ON l.id = up.id ORDER BY up.depth DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var path []domain.Location
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, err
		}
		path = append(path, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(path) == 0 {
		return nil, domain.ErrNotFound
	}
	return path, nil
}

func (r *InventoryRepository) Entries(ctx context.Context, locationID int64) ([]domain.Entry, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+locationCols+`,
			(SELECT COUNT(*) FROM locations c WHERE c.parent_id = l.id),
			(SELECT COUNT(*) FROM items i WHERE i.location_id = l.id)
		FROM locations l WHERE l.parent_id = ? ORDER BY l.name`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Entry
	for rows.Next() {
		var e domain.Entry
		l, err := scanLocation(rows, &e.Locations, &e.Items)
		if err != nil {
			return nil, err
		}
		e.Location = &l
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	items, err := r.queryItems(ctx, `WHERE i.location_id = ? ORDER BY i.name`, locationID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		out = append(out, domain.Entry{Item: &items[i]})
	}
	return out, nil
}

func (r *InventoryRepository) CountContents(ctx context.Context, locationID int64) (int, int, error) {
	var locs, items int
	err := r.db.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM locations WHERE parent_id = ?), (SELECT COUNT(*) FROM items WHERE location_id = ?)`,
		locationID, locationID).Scan(&locs, &items)
	return locs, items, err
}

func (r *InventoryRepository) RenameLocation(ctx context.Context, id int64, name string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE locations SET name = ? WHERE id = ?`, name, id)
	return err
}

func (r *InventoryRepository) DeleteLocation(ctx context.Context, id int64) error {
	return withTx(ctx, r.db, func(tx *sql.Tx) error {
		l, err := getLocation(ctx, tx, id)
		if err != nil {
			return err
		}
		if l.Kind == domain.KindAddress {
			for _, q := range []string{
				`DELETE FROM address_invites WHERE address_id = ?`,
				`DELETE FROM address_members WHERE address_id = ?`,
				`UPDATE locations SET address_id = NULL WHERE id = ?`, // drop the self-reference before deleting
			} {
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					return err
				}
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM locations WHERE id = ?`, id)
		return err
	})
}

const subtreeQuery = `
	WITH RECURSIVE sub (id) AS (
		SELECT id FROM locations WHERE id = ?
		UNION ALL
		SELECT c.id FROM locations c JOIN sub ON c.parent_id = sub.id
	)`

func (r *InventoryRepository) IsDescendant(ctx context.Context, ancestorID, id int64) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, subtreeQuery+` SELECT COUNT(*) FROM sub WHERE id = ?`, ancestorID, id).Scan(&n)
	return n > 0, err
}

func (r *InventoryRepository) MoveLocation(ctx context.Context, id, newParentID, newAddressID int64) error {
	return withTx(ctx, r.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, subtreeQuery+` SELECT id FROM sub`, id)
		if err != nil {
			return err
		}
		var ids []any
		for rows.Next() {
			var x int64
			if err := rows.Scan(&x); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return domain.ErrNotFound
		}
		in := placeholders(len(ids))
		if _, err := tx.ExecContext(ctx, `UPDATE locations SET parent_id = ? WHERE id = ?`, newParentID, id); err != nil {
			return err
		}
		args := append([]any{newAddressID}, ids...)
		if _, err := tx.ExecContext(ctx, `UPDATE locations SET address_id = ? WHERE id IN `+in, args...); err != nil {
			return fmt.Errorf("rewrite locations: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE items SET address_id = ? WHERE location_id IN `+in, args...); err != nil {
			return fmt.Errorf("rewrite items: %w", err)
		}
		return nil
	})
}

// ListAddresses returns every address the user belongs to (pending included), by name.
func (r *InventoryRepository) ListAddresses(ctx context.Context, userID int64) ([]domain.AddressSummary, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+locationCols+`, m.role, m.status
		FROM address_members m JOIN locations l ON l.id = m.address_id
		WHERE m.user_id = ? ORDER BY l.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AddressSummary
	for rows.Next() {
		var role, status string
		l, err := scanLocation(rows, &role, &status)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.AddressSummary{Address: l, Role: domain.Role(role), Status: domain.Status(status)})
	}
	return out, rows.Err()
}
