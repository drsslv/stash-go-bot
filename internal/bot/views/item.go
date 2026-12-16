package views

import (
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// whereText renders "Home › … › Box 12 [#K7Q2]" for the place at the end of path.
func whereText(path []domain.Location) string {
	if len(path) == 0 {
		return ""
	}
	return fmt.Sprintf("%s [#%s]", PathString(path), path[len(path)-1].Code)
}

// Item renders a single item with its location and edit actions.
func Item(v domain.ItemView) (string, tg.InlineKeyboardMarkup) {
	it := v.Item
	id := keyboards.Itoa(it.ID)

	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s\n📍 %s", itemIcon, it.Name, whereText(v.Path))
	if it.Description != nil {
		fmt.Fprintf(&sb, "\n📝 %s", *it.Description)
	}
	wrapped := "no"
	if it.Wrapped {
		wrapped = "yes"
	}
	fmt.Fprintf(&sb, "\n🎁 Wrapped: %s", wrapped)

	toggle := "🎁 Mark wrapped"
	if it.Wrapped {
		toggle = "🎁 Mark unwrapped"
	}
	return sb.String(), inline(
		[]tg.InlineKeyboardButton{
			keyboards.Btn("✏️ Name", keyboards.ActEditItem, id, keyboards.FieldName),
			keyboards.Btn("📝 Description", keyboards.ActEditItem, id, keyboards.FieldDescription),
		},
		[]tg.InlineKeyboardButton{
			keyboards.Btn(toggle, keyboards.ActEditItem, id, keyboards.FieldWrapped),
		},
		[]tg.InlineKeyboardButton{
			keyboards.Btn("🔀 Move", keyboards.ActMoveItem, id),
			keyboards.Btn("🗑 Delete", keyboards.ActDelItem, id),
		},
		[]tg.InlineKeyboardButton{keyboards.Btn("⬅️ Back", keyboards.ActNav, keyboards.Itoa(it.LocationID))},
	)
}
