package service

import (
	"context"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

type MembershipRepo interface {
	GetMember(ctx context.Context, addressID, userID int64) (domain.Member, error) // domain.ErrNotFound
	AddMember(ctx context.Context, m domain.Member) error
}
