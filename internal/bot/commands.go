package bot

import (
	"context"
	"fmt"
	"strings"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/bot/middleware"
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
		{name: "help", description: "Show commands", handler: (*Bot).cmdHelp},
		{name: "stash", description: "Open stash menu", handler: (*Bot).cmdStashOpen},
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
	b.resetFlow()
	return cmd.handler(b, ctx, m, args)
}

func (b *Bot) cmdStart(ctx context.Context, m *tg.Message, args string) error {
	user := middleware.UserFrom(ctx)
	return b.send(fmt.Sprintf("Hello, %s! Stash-go-bot is up and running, below you can see menu attached", *user.TgUser.FirstName), keyboards.MainReplyKeyboard())
}

func (b *Bot) cmdHelp(ctx context.Context, m *tg.Message, args string) error {
	var sb strings.Builder
	for _, c := range commandList {
		_, err := fmt.Fprintf(&sb, "/%s - %s\n", c.name, c.description)
		if err != nil {
			return err
		}
	}
	return b.send(sb.String(), nil)
}

func (b *Bot) cmdStashOpen(ctx context.Context, m *tg.Message, args string) error {
	user := middleware.UserFrom(ctx)
	return b.send(fmt.Sprintf("%s Here you can see Stash menu!", *user.TgUser.FirstName), keyboards.MainStashMenu())

}

func (b *Bot) resetFlow() {
	b.State = b.idle
	b.draft = profileDraft{}
}
