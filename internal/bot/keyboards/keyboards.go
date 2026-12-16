package keyboards

import tg "github.com/NicoNex/echotron/v3"

func btn(text, action string, args ...string) tg.InlineKeyboardButton {
	return tg.InlineKeyboardButton{Text: text, CallbackData: Data(action, args...)}
}

func inline(rows ...[]tg.InlineKeyboardButton) tg.InlineKeyboardMarkup {
	return tg.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func row(buttons ...tg.InlineKeyboardButton) []tg.InlineKeyboardButton {
	return buttons
}

func ConfirmName() tg.InlineKeyboardMarkup {
	return tg.InlineKeyboardMarkup{
		InlineKeyboard: [][]tg.InlineKeyboardButton{{
			{Text: "✅ Yes", CallbackData: Data(ActConfirmName, "yes")},
			{Text: "❌ No", CallbackData: Data(ActConfirmName, "no")},
		}},
	}
}

// Decided to use ReplyKeyboardMarkup MainReplyKeyboard() for the main menu
// InlineKeyboardMarkup will be used for main logic buttons tide with the state machine
func MainStashMenu() tg.InlineKeyboardMarkup {
	return inline(
		row(btn("Manage address, basement or article", ActStashMenu, MenuProfile), btn("Find address, basement or article", ActStashMenu, "help")),
	)
}

func MainReplyKeyboard() tg.ReplyKeyboardMarkup {
	return tg.ReplyKeyboardMarkup{
		Keyboard: [][]tg.KeyboardButton{
			{{Text: "👤 Profile"}, {Text: "⚙️ Settings"}},
			{{Text: "❓ Help"}},
		},
		ResizeKeyboard: true,
		IsPersistent:   true,
	}
}
