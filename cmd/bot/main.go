package main

import (
	"log"
	"os"
	"time"

	"github.com/NicoNex/echotron/v3"
	b "github.com/drsslv/stash-go-bot/internal/bot"
)

var t = os.Getenv("TG_TOKEN")

func main() {
	// entry point
	// setup dependencies: like database etc.

	// init and run bot's loop
	dsp := echotron.NewDispatcher(t, b.InitBot)
	for {
		log.Println(dsp.Poll())
		time.Sleep(5 * time.Second)
	}
}
