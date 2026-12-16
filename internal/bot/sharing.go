package bot

import (
	"context"
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/views"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// Deep-link payload prefixes for /start.
const (
	payloadInvite = "inv"
	payloadCode   = "c"
)

func inviteLink(botUsername, token string) string {
	return fmt.Sprintf("https://t.me/%s?start=%s_%s", botUsername, payloadInvite, token)
}

// parseStartPayload splits a /start argument like "inv_<token>" or "c_<code>".
// Unknown or empty payloads return ("", "").
func parseStartPayload(args string) (kind, value string) {
	kind, value, ok := strings.Cut(strings.TrimSpace(args), "_")
	if !ok || value == "" || (kind != payloadInvite && kind != payloadCode) {
		return "", ""
	}
	return kind, value
}

func (b *Bot) showMembers(ctx context.Context, addressID int64) error {
	me := actor(ctx)
	ms, err := b.Deps.Membership.Members(ctx, me, addressID)
	if err != nil {
		return err
	}
	isOwner := false
	for _, m := range ms {
		if m.UserID == me && m.Role == domain.RoleOwner {
			isOwner = true
		}
	}
	return b.show(views.Members(addressID, me, ms, isOwner))
}

func (b *Bot) invite(ctx context.Context, addressID int64) error {
	token, err := b.Deps.Membership.CreateInvite(ctx, actor(ctx), addressID)
	if err != nil {
		return err
	}
	return b.send("🔗 Send this link to the person you want to invite. "+
		"When they open it you'll get a message to approve them. The link works for 7 days.\n\n"+
		inviteLink(b.BotUserName, token), nil)
}

// joinByInvite handles /start inv_<token>: records the request and asks the owner to approve it.
func (b *Bot) joinByInvite(ctx context.Context, token string) error {
	req, err := b.Deps.Membership.RequestJoin(ctx, actor(ctx), token)
	if err != nil {
		return err
	}
	text, kb := views.JoinRequest(req)
	if _, err := b.TApi.SendMessage(text, req.Owner.TgID, &tg.MessageOptions{ReplyMarkup: kb}); err != nil {
		b.Deps.Log.Warn("notify owner of join request", "owner", req.Owner.TgID, "err", err)
	}
	return b.send(fmt.Sprintf("📨 Request to join “%s” sent to %s. You'll get a message once they approve it.",
		req.AddressName, req.Owner.DisplayName), nil)
}

// notify sends a message to another user's private chat; failures are logged, not returned,
// because the action itself already succeeded.
func (b *Bot) notify(tgID int64, text string) {
	if _, err := b.TApi.SendMessage(text, tgID, nil); err != nil {
		b.Deps.Log.Warn("notify user", "tg_id", tgID, "err", err)
	}
}

func (b *Bot) addressName(ctx context.Context, addressID int64) (string, error) {
	v, err := b.Deps.Inventory.View(ctx, actor(ctx), addressID)
	if err != nil {
		return "", err
	}
	return v.Location.Name, nil
}

func (b *Bot) decide(ctx context.Context, addressID, userID int64, approve bool) error {
	name, err := b.addressName(ctx, addressID)
	if err != nil {
		return err
	}
	if approve {
		info, err := b.Deps.Membership.Approve(ctx, actor(ctx), addressID, userID)
		if err != nil {
			return err
		}
		b.notify(info.TgID, fmt.Sprintf("✅ You've joined “%s”. Tap 📦 Browse to see it.", name))
		return b.show(fmt.Sprintf("✅ %s joined “%s”.", info.DisplayName, name), tg.InlineKeyboardMarkup{})
	}
	info, err := b.Deps.Membership.Deny(ctx, actor(ctx), addressID, userID)
	if err != nil {
		return err
	}
	b.notify(info.TgID, fmt.Sprintf("❌ Your request to join “%s” was declined.", name))
	return b.show(fmt.Sprintf("❌ Declined %s's request to join “%s”.", info.DisplayName, name), tg.InlineKeyboardMarkup{})
}

func (b *Bot) removeMember(ctx context.Context, addressID, userID int64) error {
	if err := b.Deps.Membership.Remove(ctx, actor(ctx), addressID, userID); err != nil {
		return err
	}
	return b.showMembers(ctx, addressID)
}

func (b *Bot) leave(ctx context.Context, addressID int64) error {
	if err := b.Deps.Membership.Leave(ctx, actor(ctx), addressID); err != nil {
		return err
	}
	b.viewLoc = 0
	return b.showAddresses(ctx)
}
