package repository

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

type UserRepository struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewUserRepository(db *sql.DB, logger *slog.Logger) (*UserRepository, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &UserRepository{db: db, logger: logger.With("component", "user_repo")}, nil
}

func (ur *UserRepository) SetBanned(ctx context.Context, id int64, banned bool) error {
	panic("to be implemented")
}

func (ur *UserRepository) Upsert(ctx context.Context, tgu domain.TgUser) (*domain.StashedBotUser, error) {
	ur.logger.Debug("trying to upsert user", "tg_user", tgu)
	tx, err := ur.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	upsertQuery := `
		INSERT INTO stashed_bot_users (
			tg_id,
			tg_username,
			tg_firstname,
			tg_lastname
		) VALUES (
			?, ?, ?, ?
		) AS new_row
		ON DUPLICATE KEY UPDATE
			tg_username  = new_row.tg_username,
			tg_firstname = new_row.tg_firstname,
			tg_lastname  = new_row.tg_lastname;
	`
	_, err = tx.ExecContext(
		ctx,
		upsertQuery,
		tgu.ID,
		tgu.UserName,
		tgu.FirstName,
		tgu.LastName)

	if err != nil {
		return nil, err
	}

	selectQuery := `
				SELECT 
					id,
					blocked,
					blocked_date,
					tg_id,
					tg_username,
					tg_firstname,
					tg_lastname,
					created_at
				FROM stashed_bot_users
				WHERE tg_id = ?;
	`
	var user domain.StashedBotUser
	err = tx.QueryRowContext(ctx, selectQuery, tgu.ID).Scan(
		&user.Id,
		&user.Blocked,
		&user.BlockedDate,
		&user.TgUser.ID,
		&user.TgUser.UserName,
		&user.TgUser.FirstName,
		&user.TgUser.LastName,
		&user.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	ur.logger.Debug("upserted user successfully", "user", user)
	return &user, nil
}
