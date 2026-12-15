package middleware

import (
	"context"
	"slices"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

type HandlerFunc func(ctx context.Context, u *tg.Update) error
type Middleware func(HandlerFunc) HandlerFunc

type ctxKey struct{}

func Chain(h HandlerFunc, mws ...Middleware) HandlerFunc {
	for _, mw := range slices.Backward(mws) {
		h = mw(h)
	}
	return h
}

func WithUser(ctx context.Context, su *domain.StashedBotUser) context.Context {
	return context.WithValue(ctx, ctxKey{}, su)
}

func UserFrom(ctx context.Context) *domain.StashedBotUser {
	u, _ := ctx.Value(ctxKey{}).(*domain.StashedBotUser)
	return u
}

func sender(u *tg.Update) *tg.User {
	switch {
	case u.Message != nil:
		return u.Message.From
	case u.CallbackQuery != nil:
		return u.CallbackQuery.From
	}
	return nil
}
