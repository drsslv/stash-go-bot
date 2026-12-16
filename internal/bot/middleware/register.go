package middleware

import (
	"context"
	"fmt"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/domain"
	"github.com/drsslv/stash-go-bot/internal/service"
)

// nullIfEmpty maps "" to nil so optional Telegram fields are stored as NULL;
// tg_username is UNIQUE, so storing "" would collide between users without a username.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func Register(us *service.UserService) Middleware {
	return func(next HandlerFunc) HandlerFunc {
		return func(ctx context.Context, u *tg.Update) error {
			from := sender(u)
			if from == nil {
				return next(ctx, u)
			}

			user, err := us.EnsureUser(ctx, domain.TgUser{
				ID:        from.ID,
				FirstName: nullIfEmpty(from.FirstName),
				LastName:  nullIfEmpty(from.LastName),
				UserName:  nullIfEmpty(from.Username),
			})

			if err != nil {
				return fmt.Errorf("ensure user: %w", err)
			}
			return next(WithUser(ctx, user), u)

		}
	}
}
