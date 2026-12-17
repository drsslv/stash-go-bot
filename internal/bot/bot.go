package bot

import (
	"context"
	"log"
	"log/slog"
	"strings"
	"sync"
	"time"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/middleware"
	"github.com/drsslv/stash-go-bot/internal/bot/views"
	"github.com/drsslv/stash-go-bot/internal/service"
)

type Deps struct {
	Log         *slog.Logger
	UserService *service.UserService
	Inventory   *service.InventoryService
	Membership  *service.MembershipService
}

// Bot is created per chat by the echotron dispatcher; its fields are that chat's state.
type Bot struct {
	ChatID      int64
	BotUserName string
	TApi        tg.API
	Deps        Deps
	handle      middleware.HandlerFunc
	mu          sync.Mutex

	flow    flow
	moving  *views.Moving // in-progress move, kept while browsing
	viewLoc int64         // location shown by the last browse view, 0 if none
	editMsg int           // message to edit in place for this update (from a callback), 0 = send new
}

func NewFactory(t string, deps Deps) tg.NewBotFn {
	api := tg.NewAPI(t)

	var me tg.APIResponseUser
	var err error
	for attempt := 1; attempt <= 5; attempt++ {
		me, err = api.GetMe()
		if err == nil {
			break
		}
		log.Printf("GetMe failed (attempt %d): %v", attempt, err)
		time.Sleep(time.Duration(attempt) * 2 * time.Second)
	}

	if err != nil {
		panic(err)
	}
	if _, err := api.SetMyCommands(nil, TgCommands()...); err != nil {
		panic(err)
	}
	return func(chatID int64) tg.Bot {
		b := &Bot{ChatID: chatID, TApi: api, Deps: deps, BotUserName: me.Result.Username}
		b.handle = middleware.Chain(b.route, middleware.Register(deps.UserService))
		return b
	}
}

func (b *Bot) Update(u *tg.Update) {
	b.mu.Lock() // keep state transitions sequential per chat
	defer b.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	b.editMsg = 0
	if err := b.handle(ctx, u); err != nil {
		b.Deps.Log.Error("handle update", "chat", b.ChatID, "err", err)
	}
}

func (b *Bot) route(ctx context.Context, u *tg.Update) error {
	switch {
	case u.CallbackQuery != nil:
		return b.handleCallback(ctx, u.CallbackQuery)
	case u.Message == nil || middleware.UserFrom(ctx) == nil:
		return nil // not a user message (e.g. channel post); nothing to act on
	case strings.HasPrefix(u.Message.Text, "/"):
		if name, args, ok := parseCommand(u.Message.Text, b.BotUserName); ok {
			return b.handleCommand(ctx, name, args, u.Message)
		}
		return nil // command addressed to another bot
	case u.Message.Text == "":
		return b.send("Please send text.", nil)
	default:
		return b.handleText(ctx, u.Message.Text)
	}
}

// actor returns the current user's stashed_bot_users.id.
func actor(ctx context.Context) int64 {
	return middleware.UserFrom(ctx).Id
}

// resetFlow ends any prompt, item entry or move in progress.
func (b *Bot) resetFlow() {
	b.flow = flow{}
	b.moving = nil
}

// send posts a new message; kb may be nil.
func (b *Bot) send(text string, kb tg.ReplyMarkup) error {
	_, err := b.TApi.SendMessage(text, b.ChatID, &tg.MessageOptions{ReplyMarkup: kb})
	return err
}

// show edits the message the user tapped (if any) to the given view, or sends it as a new message.
func (b *Bot) show(text string, kb tg.InlineKeyboardMarkup) error {
	if b.editMsg != 0 {
		_, err := b.TApi.EditMessageText(text, tg.NewMessageID(b.ChatID, b.editMsg), &tg.MessageTextOptions{ReplyMarkup: kb})
		if err == nil || strings.Contains(err.Error(), "message is not modified") {
			return nil
		}
		b.Deps.Log.Warn("edit failed, sending new message", "chat", b.ChatID, "err", err)
	}
	var markup tg.ReplyMarkup // an empty inline keyboard must be omitted, not sent as null
	if len(kb.InlineKeyboard) > 0 {
		markup = kb
	}
	return b.send(text, markup)
}

// reply reports a failed text-message action to the user; unexpected errors are returned for logging.
func (b *Bot) reply(err error) error {
	if err == nil {
		return nil
	}
	msg, known := userMessage(err)
	if sendErr := b.send(msg, nil); sendErr != nil {
		return sendErr
	}
	if known {
		return nil
	}
	return err
}
