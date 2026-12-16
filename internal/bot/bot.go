package bot

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/middleware"
	"github.com/drsslv/stash-go-bot/internal/service"
)

var token = os.Getenv("TG_TOKEN")

type Deps struct {
	Log         *slog.Logger
	UserService *service.UserService
}

type Bot struct {
	ChatID      int64
	BotUserName string
	State       stateFn
	Name        string
	TApi        tg.API
	Deps        Deps
	Commands    []tg.BotCommand
	handle      middleware.HandlerFunc
	draft       profileDraft
	mu          sync.Mutex
}

func NewFactory(t string, deps Deps) tg.NewBotFn {
	api := tg.NewAPI(t)
	me, err := api.GetMe()
	if err != nil {
		panic(err)
	}
	if _, err := api.SetMyCommands(nil, TgCommands()...); err != nil {
		panic(err)
	}
	return func(chatID int64) tg.Bot {
		b := &Bot{ChatID: chatID, TApi: api, Deps: deps}
		b.BotUserName = me.Result.Username
		b.State = b.idle
		b.handle = middleware.Chain(b.route,
			middleware.Register(deps.UserService))
		return b
	}
}

func (b *Bot) Update(u *tg.Update) {
	b.mu.Lock() // keep state transitions sequential per chat
	defer b.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := b.handle(ctx, u); err != nil {
		b.Deps.Log.Error("handle update", "chat", b.ChatID, "err", err)
	}
}

func (b *Bot) route(ctx context.Context, u *tg.Update) error {
	switch {
	case u.CallbackQuery != nil:
		return b.handleCallback(ctx, u.CallbackQuery)

	case u.Message != nil && strings.HasPrefix(u.Message.Text, "/"):
		if name, args, ok := parseCommand(u.Message.Text, b.BotUserName); ok {
			return b.handleCommand(ctx, name, args, u.Message)
		}
		return b.runState(ctx, u)
	default:
		next, err := b.State(ctx, u)
		b.State = next
		return err
	}
}

func (b *Bot) runState(ctx context.Context, u *tg.Update) error {
	next, err := b.State(ctx, u)
	if next != nil {
		b.State = next
	}
	return err
}
