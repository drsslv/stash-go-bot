package views

import (
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// Search renders search results: each hit with the exact place to look, and one
// "Open" button per distinct place, in order of first appearance.
func Search(q string, r domain.SearchResult) (string, tg.InlineKeyboardMarkup) {
	if len(r.Hits) == 0 {
		return fmt.Sprintf("Nothing found for “%s”.", q), tg.InlineKeyboardMarkup{}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Found %d:\n", r.Total)

	seen := map[int64]bool{}
	var open []tg.InlineKeyboardButton
	for _, h := range r.Hits {
		fmt.Fprintf(&sb, "\n%s %s\n    %s", itemIcon, h.Item.Name, whereText(h.Path))
		if seen[h.Item.LocationID] || len(h.Path) == 0 {
			continue
		}
		seen[h.Item.LocationID] = true
		place := h.Path[len(h.Path)-1]
		open = append(open, keyboards.Btn("Open "+place.Name, keyboards.ActNav, keyboards.Itoa(place.ID)))
	}
	if more := r.Total - len(r.Hits); more > 0 {
		fmt.Fprintf(&sb, "\n\n…and %d more, refine your search.", more)
	}
	return sb.String(), inline(pairs(open)...)
}
