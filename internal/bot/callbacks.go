package bot

import (
	"context"
	"fmt"
	"strconv"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/bot/views"
	"github.com/drsslv/stash-go-bot/internal/domain"
	"github.com/drsslv/stash-go-bot/internal/service"
)

var errBadButton = notice("This button is no longer valid.")

// handleCallback runs a button action. The query is always answered; a failure is shown as an
// alert and the current view is left as it is.
func (b *Bot) handleCallback(ctx context.Context, cq *tg.CallbackQuery) error {
	if cq.Message != nil {
		b.editMsg = cq.Message.ID
	}
	action, args := keyboards.Parse(cq.Data)
	err := b.dispatch(ctx, action, args)

	var opts *tg.CallbackQueryOptions
	var unexpected error
	if err != nil {
		msg, known := userMessage(err)
		opts = &tg.CallbackQueryOptions{Text: msg, ShowAlert: true}
		if !known {
			unexpected = fmt.Errorf("callback %q: %w", cq.Data, err)
		}
	}
	if _, aerr := b.TApi.AnswerCallbackQuery(cq.ID, opts); aerr != nil && unexpected == nil {
		b.Deps.Log.Warn("answer callback", "chat", b.ChatID, "err", aerr)
	}
	return unexpected
}

func (b *Bot) dispatch(ctx context.Context, action string, args []string) error {
	id, hasID := keyboards.ID(args, 0)
	needID := func() error {
		if !hasID {
			return errBadButton
		}
		return nil
	}
	switch action {
	case keyboards.ActAddrs:
		return b.showAddresses(ctx)
	case keyboards.ActNewAddr:
		b.flow = flow{state: stAwaitText, prompt: promptNewAddress}
		return b.send("🏠 Send a name for the new address, e.g. “Home”.", nil)
	case keyboards.ActMoveCancel:
		return b.cancelMove(ctx)
	}

	if err := needID(); err != nil {
		return err
	}
	switch action {
	case keyboards.ActNav:
		page := 0
		if len(args) > 1 {
			page, _ = strconv.Atoi(args[1])
		}
		return b.showLocation(ctx, id, page)
	case keyboards.ActItem:
		return b.showItem(ctx, id)
	case keyboards.ActAddItems:
		return b.startAddingItems(ctx, id)
	case keyboards.ActAddLoc:
		kind, ok := keyboards.ParseKind(argAt(args, 1))
		if !ok {
			return errBadButton
		}
		return b.promptLocation(ctx, id, promptNewLocation, kind)
	case keyboards.ActRename:
		return b.promptLocation(ctx, id, promptRename, "")
	case keyboards.ActEditItem:
		return b.editItem(ctx, id, argAt(args, 1))
	case keyboards.ActMoveLoc:
		return b.startMoveLocation(ctx, id)
	case keyboards.ActMoveItem:
		return b.startMoveItem(ctx, id)
	case keyboards.ActPut:
		return b.put(ctx, id)
	case keyboards.ActDelLoc:
		return b.confirmDeleteLocation(ctx, id)
	case keyboards.ActDelLocOK:
		return b.deleteLocation(ctx, id)
	case keyboards.ActDelItem:
		return b.confirmDeleteItem(ctx, id)
	case keyboards.ActDelItemOK:
		return b.deleteItem(ctx, id)
	case keyboards.ActMembers:
		return b.showMembers(ctx, id)
	case keyboards.ActInvite:
		return b.invite(ctx, id)
	case keyboards.ActLeave:
		return b.leave(ctx, id)
	}

	userID, ok := keyboards.ID(args, 1)
	if !ok {
		return errBadButton
	}
	switch action {
	case keyboards.ActApprove:
		return b.decide(ctx, id, userID, true)
	case keyboards.ActDeny:
		return b.decide(ctx, id, userID, false)
	case keyboards.ActRemoveMember:
		return b.removeMember(ctx, id, userID)
	}
	return errBadButton
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func (b *Bot) startAddingItems(ctx context.Context, locationID int64) error {
	v, err := b.Deps.Inventory.View(ctx, actor(ctx), locationID)
	if err != nil {
		return err
	}
	if !v.Location.Kind.HoldsItems() {
		return domain.ErrInvalidNesting
	}
	b.moving = nil
	b.flow = flow{state: stAddingItems, target: locationID, name: v.Location.Name}
	return b.send(fmt.Sprintf("➕ Adding items to %s.\nSend item names one per message. /done when finished.", v.Location.Name), nil)
}

// promptLocation asks for a name: of a new child of locationID (promptNewLocation), or a new name for it (promptRename).
func (b *Bot) promptLocation(ctx context.Context, locationID int64, p promptKind, kind domain.Kind) error {
	v, err := b.Deps.Inventory.View(ctx, actor(ctx), locationID)
	if err != nil {
		return err
	}
	b.flow = flow{state: stAwaitText, prompt: p, target: locationID, kind: kind, name: v.Location.Name}
	if p == promptRename {
		return b.send(fmt.Sprintf("✏️ Send a new name for “%s”.", v.Location.Name), nil)
	}
	return b.send(fmt.Sprintf("➕ Send a name for the new %s in “%s”.", views.KindLabel(kind), v.Location.Name), nil)
}

func (b *Bot) editItem(ctx context.Context, itemID int64, field string) error {
	v, err := b.Deps.Inventory.Item(ctx, actor(ctx), itemID)
	if err != nil {
		return err
	}
	switch field {
	case keyboards.FieldWrapped:
		wrapped := !v.Item.Wrapped
		if err := b.Deps.Inventory.UpdateItem(ctx, actor(ctx), itemID, service.ItemUpdate{Wrapped: &wrapped}); err != nil {
			return err
		}
		return b.showItem(ctx, itemID)
	case keyboards.FieldName:
		b.flow = flow{state: stAwaitText, prompt: promptItemName, target: itemID, name: v.Item.Name}
		return b.send(fmt.Sprintf("✏️ Send a new name for “%s”.", v.Item.Name), nil)
	case keyboards.FieldDescription:
		b.flow = flow{state: stAwaitText, prompt: promptItemDesc, target: itemID, name: v.Item.Name}
		return b.send(fmt.Sprintf("📝 Send a description for “%s”, or - to clear it.", v.Item.Name), nil)
	}
	return errBadButton
}

func (b *Bot) startMoveLocation(ctx context.Context, id int64) error {
	v, err := b.Deps.Inventory.View(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	if v.Location.ParentID == nil {
		return domain.ErrInvalidNesting
	}
	b.flow = flow{}
	b.moving = &views.Moving{LocationID: id, Name: v.Location.Name}
	return b.showLocation(ctx, *v.Location.ParentID, 0)
}

func (b *Bot) startMoveItem(ctx context.Context, id int64) error {
	v, err := b.Deps.Inventory.Item(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	b.flow = flow{}
	b.moving = &views.Moving{ItemID: id, Name: v.Item.Name}
	return b.showLocation(ctx, v.Item.LocationID, 0)
}

func (b *Bot) put(ctx context.Context, targetID int64) error {
	mv := b.moving
	if mv == nil {
		return notice("Nothing is being moved.")
	}
	var err error
	if mv.ItemID != 0 {
		err = b.Deps.Inventory.MoveItem(ctx, actor(ctx), mv.ItemID, targetID)
	} else {
		err = b.Deps.Inventory.MoveLocation(ctx, actor(ctx), mv.LocationID, targetID)
	}
	if err != nil {
		return err
	}
	b.moving = nil
	return b.showLocation(ctx, targetID, 0)
}

func (b *Bot) cancelMove(ctx context.Context) error {
	b.moving = nil
	if b.viewLoc != 0 {
		return b.showLocation(ctx, b.viewLoc, 0)
	}
	return b.showAddresses(ctx)
}

func (b *Bot) confirmDeleteLocation(ctx context.Context, id int64) error {
	v, err := b.Deps.Inventory.View(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	idStr := keyboards.Itoa(id)
	return b.show(fmt.Sprintf("🗑 Delete “%s”?", views.PathString(v.Path)), tg.InlineKeyboardMarkup{
		InlineKeyboard: [][]tg.InlineKeyboardButton{{
			keyboards.Btn("🗑 Yes, delete", keyboards.ActDelLocOK, idStr),
			keyboards.Btn("⬅️ No", keyboards.ActNav, idStr),
		}},
	})
}

func (b *Bot) deleteLocation(ctx context.Context, id int64) error {
	v, err := b.Deps.Inventory.View(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	if err := b.Deps.Inventory.DeleteLocation(ctx, actor(ctx), id); err != nil {
		return err
	}
	if v.Location.ParentID == nil {
		return b.showAddresses(ctx)
	}
	return b.showLocation(ctx, *v.Location.ParentID, 0)
}

func (b *Bot) confirmDeleteItem(ctx context.Context, id int64) error {
	v, err := b.Deps.Inventory.Item(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	idStr := keyboards.Itoa(id)
	return b.show(fmt.Sprintf("🗑 Delete “%s”?", v.Item.Name), tg.InlineKeyboardMarkup{
		InlineKeyboard: [][]tg.InlineKeyboardButton{{
			keyboards.Btn("🗑 Yes, delete", keyboards.ActDelItemOK, idStr),
			keyboards.Btn("⬅️ No", keyboards.ActItem, idStr),
		}},
	})
}

func (b *Bot) deleteItem(ctx context.Context, id int64) error {
	v, err := b.Deps.Inventory.Item(ctx, actor(ctx), id)
	if err != nil {
		return err
	}
	if err := b.Deps.Inventory.DeleteItem(ctx, actor(ctx), id); err != nil {
		return err
	}
	return b.showLocation(ctx, v.Item.LocationID, 0)
}
