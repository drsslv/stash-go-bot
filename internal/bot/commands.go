package bot

import (
	"context"
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/bot/middleware"
	"github.com/drsslv/stash-go-bot/internal/bot/views"
)

type commandHandler func(b *Bot, ctx context.Context, m *tg.Message, args string) error

type command struct {
	name        string
	description string
	handler     commandHandler
}

var (
	commandList []command
	commandMap  map[string]command
)

func init() {
	commandList = []command{
		{name: "start", description: "Start the stash bot", handler: (*Bot).cmdStart},
		{name: "find", description: "Find an item: /find lights", handler: (*Bot).cmdFind},
		{name: "c", description: "Open a place by its code: /c K7Q2XM", handler: (*Bot).cmdCode},
		{name: "done", description: "Finish adding items", handler: (*Bot).cmdDone},
		{name: "help", description: "Show commands", handler: (*Bot).cmdHelp},
	}
	commandMap = make(map[string]command, len(commandList))
	for _, c := range commandList {
		commandMap[c.name] = c
	}
}

func TgCommands() []tg.BotCommand {
	var out []tg.BotCommand
	for _, c := range commandList {
		out = append(out, tg.BotCommand{Command: c.name, Description: c.description})
	}
	return out
}

func parseCommand(text, botUsername string) (name, args string, ok bool) {
	if !strings.HasPrefix(text, "/") {
		return "", "", false
	}
	first, rest, _ := strings.Cut(text, " ")
	name, mention, hasMention := strings.Cut(first[1:], "@")

	if hasMention && !strings.EqualFold(mention, botUsername) {
		return "", "", false // meant for another bot
	}

	return strings.ToLower(name), strings.TrimSpace(rest), name != ""
}

func (b *Bot) handleCommand(ctx context.Context, name, args string, m *tg.Message) error {
	cmd, ok := commandMap[name]
	if !ok {
		return b.send("Unknown command. See /help", nil)
	}
	if name != "done" { // /done needs the item-entry flow it finishes
		b.resetFlow()
	}
	return cmd.handler(b, ctx, m, args)
}

func helpText() string {
	var sb strings.Builder
	sb.WriteString("Type any word to search your stash, or use the menu below.\n\n")
	for _, c := range commandList {
		fmt.Fprintf(&sb, "/%s - %s\n", c.name, c.description)
	}
	return sb.String()
}

func (b *Bot) cmdStart(ctx context.Context, m *tg.Message, args string) error {
	switch kind, value := parseStartPayload(args); kind {
	case payloadInvite:
		if err := b.send("👋 Welcome!", keyboards.MainReplyKeyboard()); err != nil {
			return err
		}
		return b.reply(b.joinByInvite(ctx, value))
	case payloadCode:
		return b.reply(b.openCode(ctx, value))
	}
	name := "there"
	if u := middleware.UserFrom(ctx); u != nil && u.TgUser.FirstName != nil {
		name = *u.TgUser.FirstName
	}
	text := fmt.Sprintf("Hello, %s! I keep track of where your things are stored.\n\n"+
		"📦 Browse your places, 🔍 search for an item, or just type its name.", name)
	return b.send(text, keyboards.MainReplyKeyboard())
}

func (b *Bot) cmdHelp(ctx context.Context, m *tg.Message, args string) error {
	return b.send(helpText(), keyboards.MainReplyKeyboard())
}

func (b *Bot) cmdFind(ctx context.Context, m *tg.Message, args string) error {
	if strings.TrimSpace(args) == "" {
		b.flow.state = stAwaitSearch
		return b.send("🔍 Type what you're looking for.", nil)
	}
	return b.reply(b.search(ctx, args))
}

func (b *Bot) cmdCode(ctx context.Context, m *tg.Message, args string) error {
	if strings.TrimSpace(args) == "" {
		return b.send("Send the code with the command, e.g. /c K7Q2XM", nil)
	}
	return b.reply(b.openCode(ctx, args))
}

func (b *Bot) openCode(ctx context.Context, code string) error {
	v, err := b.Deps.Inventory.ByCode(ctx, actor(ctx), code)
	if err != nil {
		return err
	}
	b.viewLoc = v.Location.ID
	return b.show(views.Location(v, 0, b.moving))
}

func (b *Bot) cmdDone(ctx context.Context, m *tg.Message, args string) error {
	f := b.flow
	b.resetFlow()
	if f.state != stAddingItems {
		return b.send("Nothing to finish.", nil)
	}
	return b.reply(b.showLocation(ctx, f.target, 0))
}
