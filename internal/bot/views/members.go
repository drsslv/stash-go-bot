package views

import (
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// Members lists an address's members. The owner gets approve/deny for pending requests,
// remove for members and an invite button; everyone else gets a leave button.
func Members(addressID, actor int64, ms []domain.MemberInfo, isOwner bool) (string, tg.InlineKeyboardMarkup) {
	addr := keyboards.Itoa(addressID)
	var sb strings.Builder
	sb.WriteString("👥 Members:")
	var rows [][]tg.InlineKeyboardButton
	for _, m := range ms {
		you := ""
		if m.UserID == actor {
			you = " (you)"
		}
		user := keyboards.Itoa(m.UserID)
		switch {
		case m.Role == domain.RoleOwner:
			fmt.Fprintf(&sb, "\n👑 %s%s", m.DisplayName, you)
		case m.Status == domain.StatusPending:
			fmt.Fprintf(&sb, "\n⏳ %s (wants to join)%s", m.DisplayName, you)
			if isOwner {
				rows = append(rows, []tg.InlineKeyboardButton{
					keyboards.Btn("✅ "+m.DisplayName, keyboards.ActApprove, addr, user),
					keyboards.Btn("❌ "+m.DisplayName, keyboards.ActDeny, addr, user),
				})
			}
		default:
			fmt.Fprintf(&sb, "\n👤 %s%s", m.DisplayName, you)
			if isOwner {
				rows = append(rows, []tg.InlineKeyboardButton{keyboards.Btn("➖ Remove "+m.DisplayName, keyboards.ActRemoveMember, addr, user)})
			}
		}
	}
	if isOwner {
		rows = append(rows, []tg.InlineKeyboardButton{keyboards.Btn("🔗 Invite", keyboards.ActInvite, addr)})
	} else {
		rows = append(rows, []tg.InlineKeyboardButton{keyboards.Btn("🚪 Leave", keyboards.ActLeave, addr)})
	}
	rows = append(rows, []tg.InlineKeyboardButton{keyboards.Btn("⬅️ Back", keyboards.ActNav, addr)})
	return sb.String(), inline(rows...)
}

// JoinRequest is the message sent to an address owner when someone opens their invite link.
func JoinRequest(r domain.JoinRequest) (string, tg.InlineKeyboardMarkup) {
	addr, user := keyboards.Itoa(r.AddressID), keyboards.Itoa(r.Requester.UserID)
	text := fmt.Sprintf("👤 %s wants to join “%s”.", r.Requester.DisplayName, r.AddressName)
	return text, inline([]tg.InlineKeyboardButton{
		keyboards.Btn("✅ Approve", keyboards.ActApprove, addr, user),
		keyboards.Btn("❌ Deny", keyboards.ActDeny, addr, user),
	})
}
