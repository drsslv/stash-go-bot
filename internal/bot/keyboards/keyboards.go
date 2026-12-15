package keyboards

import tg "github.com/NicoNex/echotron/v3"

func ConfirmName() tg.InlineKeyboardMarkup {
	return tg.InlineKeyboardMarkup{
		InlineKeyboard: [][]tg.InlineKeyboardButton{{
			{Text: "✅ Yes", CallbackData: Data(ActConfirmName, "yes")},
			{Text: "❌ No", CallbackData: Data(ActConfirmName, "no")},
		}},
	}
}
