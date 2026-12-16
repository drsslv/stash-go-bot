package views

import (
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// Location renders one level of the tree: its path, its contents as buttons (PageSize per page)
// and the actions valid here. With mv set it shows move controls instead of edit actions.
func Location(v domain.LocationView, page int, mv *Moving) (string, tg.InlineKeyboardMarkup) {
	l := v.Location
	id := keyboards.Itoa(l.ID)

	var places, items int
	for _, e := range v.Entries {
		if e.Location != nil {
			places++
		} else {
			items++
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "📍 %s\n#%s · %s, %s", PathString(v.Path), l.Code, plural(places, "place", "places"), plural(items, "item", "items"))
	if len(v.Entries) == 0 {
		sb.WriteString("\nEmpty — use the buttons below to add something.")
	}
	if mv != nil {
		fmt.Fprintf(&sb, "\n\n🔀 Moving “%s”: open the destination and tap 📥 Put here.", mv.Name)
	}

	pages := max(1, (len(v.Entries)+PageSize-1)/PageSize)
	page = min(max(page, 0), pages-1)
	var entryBtns []tg.InlineKeyboardButton
	for _, e := range v.Entries[page*PageSize : min((page+1)*PageSize, len(v.Entries))] {
		if e.Location != nil {
			text := fmt.Sprintf("%s %s (%d)", kindIcon[e.Location.Kind], e.Location.Name, e.Locations+e.Items)
			entryBtns = append(entryBtns, keyboards.Btn(text, keyboards.ActNav, keyboards.Itoa(e.Location.ID)))
		} else {
			entryBtns = append(entryBtns, keyboards.Btn(itemIcon+" "+e.Item.Name, keyboards.ActItem, keyboards.Itoa(e.Item.ID)))
		}
	}
	rows := pairs(entryBtns)

	if pages > 1 {
		var nav []tg.InlineKeyboardButton
		if page > 0 {
			nav = append(nav, keyboards.Btn("◀️", keyboards.ActNav, id, fmt.Sprint(page-1)))
		}
		nav = append(nav, tg.InlineKeyboardButton{Text: fmt.Sprintf("%d/%d", page+1, pages), CallbackData: keyboards.Data(keyboards.ActNav, id, fmt.Sprint(page))})
		if page < pages-1 {
			nav = append(nav, keyboards.Btn("▶️", keyboards.ActNav, id, fmt.Sprint(page+1)))
		}
		rows = append(rows, nav)
	}

	isAddress := l.Kind == domain.KindAddress
	if mv != nil {
		var moveRow []tg.InlineKeyboardButton
		canPut := !(mv.ItemID != 0 && !l.Kind.HoldsItems()) && mv.LocationID != l.ID
		if canPut {
			moveRow = append(moveRow, keyboards.Btn("📥 Put here", keyboards.ActPut, id))
		}
		moveRow = append(moveRow, keyboards.Btn("❌ Cancel move", keyboards.ActMoveCancel))
		rows = append(rows, moveRow)
	} else {
		var add []tg.InlineKeyboardButton
		if l.Kind.HoldsItems() {
			add = append(add, keyboards.Btn("➕ Item", keyboards.ActAddItems, id))
		}
		for _, k := range domain.ChildKinds(l.Kind) {
			add = append(add, keyboards.Btn("➕ "+KindLabel(k), keyboards.ActAddLoc, id, keyboards.KindCode(k)))
		}
		rows = append(rows, add)

		var edit []tg.InlineKeyboardButton
		canEdit := !isAddress || v.Role == domain.RoleOwner
		if canEdit {
			edit = append(edit, keyboards.Btn("✏️ Rename", keyboards.ActRename, id))
		}
		if !isAddress {
			edit = append(edit, keyboards.Btn("🔀 Move", keyboards.ActMoveLoc, id))
		}
		if canEdit {
			edit = append(edit, keyboards.Btn("🗑 Delete", keyboards.ActDelLoc, id))
		}
		rows = append(rows, edit)
		if isAddress {
			rows = append(rows, []tg.InlineKeyboardButton{keyboards.Btn("👥 Members", keyboards.ActMembers, id)})
		}
	}

	back := keyboards.Btn("⬅️ Back", keyboards.ActAddrs)
	if l.ParentID != nil {
		back = keyboards.Btn("⬅️ Back", keyboards.ActNav, keyboards.Itoa(*l.ParentID))
	}
	rows = append(rows, []tg.InlineKeyboardButton{back})
	return sb.String(), inline(rows...)
}
