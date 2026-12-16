package views

import (
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// Addresses lists the user's addresses; pending ones are shown in text only, since they
// cannot be opened until the owner approves.
func Addresses(list []domain.AddressSummary) (string, tg.InlineKeyboardMarkup) {
	newBtn := []tg.InlineKeyboardButton{keyboards.Btn("➕ New address", keyboards.ActNewAddr)}
	if len(list) == 0 {
		return "You have no addresses yet. Create one to start, or open an invite link from its owner.", inline(newBtn)
	}
	var sb strings.Builder
	sb.WriteString("🏠 Your addresses:")
	var open []tg.InlineKeyboardButton
	for _, a := range list {
		switch {
		case a.Status == domain.StatusPending:
			fmt.Fprintf(&sb, "\n⏳ %s (waiting for approval)", a.Address.Name)
		case a.Role == domain.RoleOwner:
			fmt.Fprintf(&sb, "\n👑 %s", a.Address.Name)
		default:
			fmt.Fprintf(&sb, "\n👤 %s", a.Address.Name)
		}
		if a.Status == domain.StatusApproved {
			open = append(open, keyboards.Btn("🏠 "+a.Address.Name, keyboards.ActNav, keyboards.Itoa(a.Address.ID)))
		}
	}
	return sb.String(), inline(append(pairs(open), newBtn)...)
}
