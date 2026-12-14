package bot

import (
	"fmt"
	"os"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
)

// TODO
// 1. factory
// 2. bot struct

var token = os.Getenv("TG_TOKEN")

type stateFn func(*tg.Update) stateFn

type Bot struct {
	ChatID   int64
	State    stateFn
	Name     string
	TApi     tg.API
	Commands []tg.BotCommand
}

func (b *Bot) initCommands(chatID int64) error {
	b.Commands = []tg.BotCommand{
		{
			Command:     "/start",
			Description: "Initialize the bot",
			IsEphemeral: false,
		},
		{
			Command:     "/me",
			Description: "Get my identity information used in the bot",
			IsEphemeral: false,
		},
	}
	opts := &tg.CommandOptions{
		LanguageCode: "en",
		Scope:        tg.BotCommandScope{Type: tg.BCSTDefault, ChatID: chatID},
	}
	r, err := b.TApi.SetMyCommands(opts, b.Commands...)
	if err != nil {
		return err
	}
	fmt.Println(r)
	return nil
}

func (b *Bot) Update(update *tg.Update) {
	b.State = b.State(update)
}

func (b *Bot) handleMessage(u *tg.Update) stateFn {
	if u.Message != nil && u.Message.Text == "/start" {
		res, err := b.TApi.SendMessage("What should I call you?", b.ChatID, nil)
		if err != nil {
			panic(err)
		}
		fmt.Println(res)

		return b.handleName
	}

	if u.Message != nil && u.Message.Text == "/menu" {
		opts := &tg.CommandOptions{
			LanguageCode: "en",
			Scope:        tg.BotCommandScope{Type: tg.BCSTDefault, ChatID: b.ChatID},
		}
		r, err := b.TApi.GetMyCommands(opts)
		if err != nil {
			panic(err)
		}
		fmt.Println(r)
		b.TApi.SendMessage("Here is the list of commands supported:", b.ChatID, nil)
		var res strings.Builder
		for _, c := range b.Commands {
			res.WriteString(c.Command + " - " + c.Description + "\n")
		}
		b.TApi.SendMessage(res.String(), b.ChatID, nil)
	}

	return b.handleMessage
}

//func (b *bot) handleMenu(u *tg.Update) stateFn {
//	opts := tg.CommandOptions{
//		LanguageCode:
//	}
//	b.tapi.GetMyCommands()
//	return b.handleMessage // assume we can go next state in the FSM
//}

func (b *Bot) handleName(u *tg.Update) stateFn {
	if u.Message == nil {
		b.TApi.SendMessage("Please send me your name as normal message", b.ChatID, nil)
		return b.handleName
	}
	b.Name = u.Message.Text
	b.TApi.SendMessage("Got it, "+b.Name+"!", b.ChatID, nil)
	return b.handleMessage // assume we can go next state in the FSM
}

func InitBot(chatID int64) tg.Bot {
	b := &Bot{ChatID: chatID, TApi: tg.NewAPI(token)}
	err := b.initCommands(chatID)
	if err != nil {
		panic(err)
	}
	b.State = b.handleMessage
	return b
}
