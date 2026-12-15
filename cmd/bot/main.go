package main

import (
	"log"
	"log/slog"
	"os"
	"time"

	"github.com/NicoNex/echotron/v3"
	b "github.com/drsslv/stash-go-bot/internal/bot"
	"github.com/drsslv/stash-go-bot/internal/service"
)

var t = os.Getenv("TG_TOKEN")

func main() {
	// entry point
	// setup dependencies: like database, services etc.

	// init and run bot's loop
	newBot := b.NewFactory(t, b.Deps{UserService: service.NewUserService(), Log: slog.New(slog.NewTextHandler(os.Stdout, nil))})
	dsp := echotron.NewDispatcher(t, newBot)
	for {
		log.Println(dsp.Poll())
		time.Sleep(5 * time.Second)
	}
}
