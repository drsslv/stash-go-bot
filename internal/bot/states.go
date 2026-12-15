package bot

import (
	"context"
	"fmt"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
)

type stateFn func(ctx context.Context, u *tg.Update) (stateFn, error)

type profileDraft struct{ name string }

func (b *Bot) idle(ctx context.Context, u *tg.Update) (stateFn, error) {
	return b.idle, b.send("Use /setname or the menu.", nil)
}

func (b *Bot) awaitName(ctx context.Context, u *tg.Update) (stateFn, error) {
	if u.Message == nil || u.Message.Text == "" {
		return b.awaitName, b.send("Please send your name as text.", nil)
	}
	b.draft.name = u.Message.Text
	return b.awaitConfirm, b.send(
		fmt.Sprintf("Save name %q?", b.draft.name),
		keyboards.ConfirmName(),
	)
}

// Confirmation happens via an inline button, so typed text here just re-prompts.
func (b *Bot) awaitConfirm(ctx context.Context, u *tg.Update) (stateFn, error) {
	return b.awaitConfirm, b.send("Tap Yes or No above.", nil)
}
