package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/drsslv/stash-go-bot/internal/bot/views"
	"github.com/drsslv/stash-go-bot/internal/domain"
	"github.com/drsslv/stash-go-bot/internal/service"
)

// handleText handles a plain (non-command) text message.
func (b *Bot) handleText(ctx context.Context, text string) error {
	act := classify(text, b.flow.state)
	switch act {
	case actMenuSearch, actMenuBrowse, actMenuAddresses, actMenuHelp:
		b.resetFlow()
	}
	switch act {
	case actMenuSearch:
		b.flow.state = stAwaitSearch
		return b.send("🔍 Type what you're looking for.", nil)
	case actMenuBrowse:
		return b.reply(b.browse(ctx))
	case actMenuAddresses:
		return b.reply(b.showAddresses(ctx))
	case actMenuHelp:
		return b.send(helpText(), nil)
	case actAddItem:
		return b.reply(b.addItem(ctx, text))
	case actAnswer:
		return b.reply(b.answer(ctx, text))
	default:
		b.flow = flow{}
		return b.reply(b.search(ctx, text))
	}
}

func (b *Bot) search(ctx context.Context, q string) error {
	r, err := b.Deps.Inventory.Search(ctx, actor(ctx), q)
	if err != nil {
		return err
	}
	return b.show(views.Search(strings.TrimSpace(q), r))
}

// browse opens the only approved address directly, otherwise the address list.
func (b *Bot) browse(ctx context.Context) error {
	list, err := b.Deps.Inventory.ListAddresses(ctx, actor(ctx))
	if err != nil {
		return err
	}
	var approved []domain.AddressSummary
	for _, a := range list {
		if a.Status == domain.StatusApproved {
			approved = append(approved, a)
		}
	}
	if len(approved) == 1 {
		return b.showLocation(ctx, approved[0].Address.ID, 0)
	}
	return b.showAddresses(ctx)
}

func (b *Bot) showAddresses(ctx context.Context) error {
	list, err := b.Deps.Inventory.ListAddresses(ctx, actor(ctx))
	if err != nil {
		return err
	}
	b.viewLoc = 0
	return b.show(views.Addresses(list))
}

func (b *Bot) showLocation(ctx context.Context, id int64, page int) error {
	v, err := b.Deps.Inventory.View(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	b.viewLoc = id
	return b.show(views.Location(v, page, b.moving))
}

func (b *Bot) showItem(ctx context.Context, id int64) error {
	v, err := b.Deps.Inventory.Item(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	return b.show(views.Item(v))
}

func (b *Bot) addItem(ctx context.Context, name string) error {
	if _, err := b.Deps.Inventory.AddItem(ctx, actor(ctx), b.flow.target, name); err != nil {
		return err
	}
	return b.send(fmt.Sprintf("✅ Added to %s", b.flow.name), nil)
}

// answer applies the reply to a prompt. On a validation error the prompt stays open so the
// user can simply send another answer.
func (b *Bot) answer(ctx context.Context, text string) error {
	f, user := b.flow, actor(ctx)
	inv := b.Deps.Inventory
	var err error
	switch f.prompt {
	case promptNewAddress:
		var a domain.Location
		if a, err = inv.CreateAddress(ctx, user, text); err == nil {
			b.flow = flow{}
			return b.showLocation(ctx, a.ID, 0)
		}
	case promptNewLocation:
		var l domain.Location
		if l, err = inv.CreateLocation(ctx, user, f.target, f.kind, text); err == nil {
			b.flow = flow{}
			return b.showLocation(ctx, l.ID, 0)
		}
	case promptRename:
		if err = inv.RenameLocation(ctx, user, f.target, text); err == nil {
			b.flow = flow{}
			return b.showLocation(ctx, f.target, 0)
		}
	case promptItemName:
		if err = inv.UpdateItem(ctx, user, f.target, service.ItemUpdate{Name: &text}); err == nil {
			b.flow = flow{}
			return b.showItem(ctx, f.target)
		}
	case promptItemDesc:
		desc := text
		if strings.TrimSpace(text) == "-" {
			desc = ""
		}
		if err = inv.UpdateItem(ctx, user, f.target, service.ItemUpdate{Description: &desc}); err == nil {
			b.flow = flow{}
			return b.showItem(ctx, f.target)
		}
	}
	if !isRetryable(err) {
		b.flow = flow{}
	}
	return err
}

// isRetryable reports whether a prompt should stay open after err (the input was invalid).
func isRetryable(err error) bool {
	return errors.Is(err, domain.ErrInvalidName)
}
