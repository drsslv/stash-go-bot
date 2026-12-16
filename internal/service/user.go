package service

import (
	"context"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

type UserRepository interface {
	Upsert(ctx context.Context, tgu domain.TgUser) (*domain.StashedBotUser, error)
	SetBanned(ctx context.Context, id int64, banned bool) error
}

type UserService struct {
	userRepo UserRepository
}

func NewUserService(userRepo UserRepository) *UserService {
	return &UserService{userRepo: userRepo}
}

func (us *UserService) EnsureUser(ctx context.Context, tgu domain.TgUser) (*domain.StashedBotUser, error) {
	return us.userRepo.Upsert(ctx, tgu)
}
