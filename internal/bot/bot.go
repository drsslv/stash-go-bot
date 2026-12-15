package bot

import (
	"context"
	"fmt"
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
	ChatID   int64
	State    stateFn
	Name     string
	TApi     tg.API
	Deps     Deps
	Commands []tg.BotCommand
	handle   middleware.HandlerFunc
	draft    profileDraft
	mu       sync.Mutex
}

func (b *Bot) initCommands(chatID int64) error {
	b.Commands = []tg.BotCommand{
		{
			Command:     "/start",
			Description: "Initialize the bot",
			IsEphemeral: false,
		},
		{
			Command:     "/me",
			Description: "Get my identity information used in the bot",
			IsEphemeral: false,
		},
	}
	opts := &tg.CommandOptions{
		LanguageCode: "en",
		Scope:        tg.BotCommandScope{Type: tg.BCSTDefault, ChatID: chatID},
	}
	r, err := b.TApi.SetMyCommands(opts, b.Commands...)
	if err != nil {
		return err
	}
	fmt.Println(r)
	return nil
}

func NewFactory(t string, deps Deps) tg.NewBotFn {
	api := tg.NewAPI(t)
	return func(chatID int64) tg.Bot {
		b := &Bot{ChatID: chatID, TApi: api, Deps: deps}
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
		panic("to be implemented")
		//return b.handleCommand(ctx, u.Message)
	default:
		next, err := b.State(ctx, u)
		b.State = next
		return err
	}
}
