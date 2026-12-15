package bot

import (
	"context"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/bot/middleware"
)

func (b *Bot) handleCallback(ctx context.Context, cq *tg.CallbackQuery) error {
	defer b.TApi.AnswerCallbackQuery(cq.ID, nil)

	action, args := keyboards.Parse(cq.Data)
	switch action {
	case keyboards.ActConfirmName:
		if len(args) == 1 && args[0] == "yes" {
			user := middleware.UserFrom(ctx)
			if err := b.Deps.UserService.SetName(ctx, user.TgUser.ID, b.draft.name); err != nil {
				return err
			}
			b.State = b.idle
			return b.send("Saved ✅", nil)
		}
		b.State = b.awaitName
		return b.send("OK, send the name again.", nil)
	}
	return nil
}

func (b *Bot) send(t string, kb tg.ReplyMarkup) error {
	_, err := b.TApi.SendMessage(t, b.ChatID, &tg.MessageOptions{
		ReplyMarkup: kb,
	})
	return err
}
