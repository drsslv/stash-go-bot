package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/drsslv/stash-go-bot/internal/domain"
	"github.com/drsslv/stash-go-bot/internal/service"
)

var (
	_ service.InventoryRepo  = (*InventoryRepository)(nil)
	_ service.MembershipRepo = (*MembershipRepository)(nil)
)

// MembershipRepository stores address members and invites in MySQL.
type MembershipRepository struct {
	db *sql.DB
}

func NewMembershipRepository(db *sql.DB) (*MembershipRepository, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &MembershipRepository{db: db}, nil
}

func (r *MembershipRepository) GetMember(ctx context.Context, addressID, userID int64) (domain.Member, error) {
	m := domain.Member{AddressID: addressID, UserID: userID}
	var role, status string
	err := r.db.QueryRowContext(ctx, `SELECT role, status FROM address_members WHERE address_id = ? AND user_id = ?`,
		addressID, userID).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Member{}, domain.ErrNotFound
	}
	m.Role, m.Status = domain.Role(role), domain.Status(status)
	return m, err
}

func (r *MembershipRepository) AddMember(ctx context.Context, m domain.Member) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO address_members (address_id, user_id, role, status) VALUES (?, ?, ?, ?) AS new
		ON DUPLICATE KEY UPDATE role = new.role, status = new.status`,
		m.AddressID, m.UserID, string(m.Role), string(m.Status))
	return err
}

// execOne runs a statement that must affect a row, else domain.ErrNotFound.
func (r *MembershipRepository) execOne(ctx context.Context, q string, args ...any) error {
	res, err := r.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *MembershipRepository) SetStatus(ctx context.Context, addressID, userID int64, st domain.Status) error {
	return r.execOne(ctx, `UPDATE address_members SET status = ? WHERE address_id = ? AND user_id = ?`, string(st), addressID, userID)
}

func (r *MembershipRepository) RemoveMember(ctx context.Context, addressID, userID int64) error {
	return r.execOne(ctx, `DELETE FROM address_members WHERE address_id = ? AND user_id = ?`, addressID, userID)
}

const memberInfoQuery = `
	SELECT m.address_id, m.user_id, m.role, m.status, u.tg_id,
		COALESCE(CONCAT('@', u.tg_username), u.tg_firstname, CONCAT('user ', u.id))
	FROM address_members m JOIN stashed_bot_users u ON u.id = m.user_id `

func scanMemberInfo(s scanner) (domain.MemberInfo, error) {
	var (
		mi           domain.MemberInfo
		role, status string
	)
	err := s.Scan(&mi.AddressID, &mi.UserID, &role, &status, &mi.TgID, &mi.DisplayName)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.MemberInfo{}, domain.ErrNotFound
	}
	mi.Role, mi.Status = domain.Role(role), domain.Status(status)
	return mi, err
}

func (r *MembershipRepository) ListMembers(ctx context.Context, addressID int64) ([]domain.MemberInfo, error) {
	rows, err := r.db.QueryContext(ctx, memberInfoQuery+`
		WHERE m.address_id = ?
		ORDER BY m.role = 'owner' DESC, m.status = 'approved' DESC, m.created_at, m.user_id`, addressID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MemberInfo
	for rows.Next() {
		mi, err := scanMemberInfo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, mi)
	}
	return out, rows.Err()
}

func (r *MembershipRepository) MemberInfo(ctx context.Context, addressID, userID int64) (domain.MemberInfo, error) {
	return scanMemberInfo(r.db.QueryRowContext(ctx, memberInfoQuery+`WHERE m.address_id = ? AND m.user_id = ?`, addressID, userID))
}

func (r *MembershipRepository) Owner(ctx context.Context, addressID int64) (domain.MemberInfo, error) {
	return scanMemberInfo(r.db.QueryRowContext(ctx, memberInfoQuery+`WHERE m.address_id = ? AND m.role = 'owner'`, addressID))
}

func (r *MembershipRepository) CreateInvite(ctx context.Context, inv domain.Invite) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO address_invites (token, address_id, created_by, expires_at) VALUES (?, ?, ?, ?)`,
		inv.Token, inv.AddressID, inv.CreatedBy, inv.ExpiresAt.UTC())
	return err
}

func (r *MembershipRepository) GetInvite(ctx context.Context, token string) (domain.Invite, error) {
	inv := domain.Invite{Token: token}
	err := r.db.QueryRowContext(ctx, `SELECT address_id, created_by, expires_at FROM address_invites WHERE token = ?`, token).
		Scan(&inv.AddressID, &inv.CreatedBy, &inv.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Invite{}, domain.ErrNotFound
	}
	return inv, err
}
