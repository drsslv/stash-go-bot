// Package views renders domain read models into Telegram message text and inline keyboards.
// Every function is pure so the layout can be tested without Telegram.
package views

import (
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// PageSize is the number of entry buttons per page in a location view.
const PageSize = 10

// Moving describes an in-progress move; exactly one of ItemID and LocationID is non-zero.
type Moving struct {
	ItemID     int64
	LocationID int64
	Name       string
}

var kindIcon = map[domain.Kind]string{
	domain.KindAddress:   "🏠",
	domain.KindBasement:  "🚪",
	domain.KindShelf:     "🗄",
	domain.KindContainer: "📦",
}

var kindLabel = map[domain.Kind]string{
	domain.KindAddress:   "Address",
	domain.KindBasement:  "Basement",
	domain.KindShelf:     "Shelf",
	domain.KindContainer: "Container",
}

const itemIcon = "🔹"

// KindLabel returns the human name of a kind, e.g. "Shelf".
func KindLabel(k domain.Kind) string { return kindLabel[k] }

// PathString joins location names: "Home › Basement 3 › Row B".
func PathString(path []domain.Location) string {
	names := make([]string, len(path))
	for i, l := range path {
		names[i] = l.Name
	}
	return strings.Join(names, " › ")
}

// plural returns "1 item" / "2 items".
func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func inline(rows ...[]tg.InlineKeyboardButton) tg.InlineKeyboardMarkup {
	var kept [][]tg.InlineKeyboardButton
	for _, r := range rows {
		if len(r) > 0 {
			kept = append(kept, r)
		}
	}
	return tg.InlineKeyboardMarkup{InlineKeyboard: kept}
}

// pairs lays buttons out two per row.
func pairs(bs []tg.InlineKeyboardButton) [][]tg.InlineKeyboardButton {
	var rows [][]tg.InlineKeyboardButton
	for i := 0; i < len(bs); i += 2 {
		rows = append(rows, bs[i:min(i+2, len(bs))])
	}
	return rows
}
