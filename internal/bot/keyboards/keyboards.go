package keyboards

import tg "github.com/NicoNex/echotron/v3"

// Reply-keyboard (main menu) button texts. They arrive as plain text messages.
const (
	BtnSearch    = "🔍 Search"
	BtnBrowse    = "📦 Browse"
	BtnAddresses = "🏠 Addresses"
	BtnHelp      = "❓ Help"
)

// IsMenuButton reports whether text is one of the main menu buttons.
func IsMenuButton(text string) bool {
	switch text {
	case BtnSearch, BtnBrowse, BtnAddresses, BtnHelp:
		return true
	}
	return false
}

// MainReplyKeyboard is the persistent main menu.
func MainReplyKeyboard() tg.ReplyKeyboardMarkup {
	return tg.ReplyKeyboardMarkup{
		Keyboard: [][]tg.KeyboardButton{
			{{Text: BtnSearch}, {Text: BtnBrowse}},
			{{Text: BtnAddresses}, {Text: BtnHelp}},
		},
		ResizeKeyboard: true,
		IsPersistent:   true,
	}
}

// Btn builds an inline button with callback data.
func Btn(text, action string, args ...string) tg.InlineKeyboardButton {
	return tg.InlineKeyboardButton{Text: text, CallbackData: Data(action, args...)}
}
