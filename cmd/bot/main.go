package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"time"

	tg "github.com/NicoNex/echotron/v3"
	b "github.com/drsslv/stash-go-bot/internal/bot"
	"github.com/drsslv/stash-go-bot/internal/database"
	"github.com/drsslv/stash-go-bot/internal/repository"
	"github.com/drsslv/stash-go-bot/internal/service"
)

var t = os.Getenv("TG_TOKEN")

func main() {
	// entry point
	// setup dependencies: like database, services, repositories and the bot.
	db, err := database.NewMySQL()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = db.PingContext(ctx) // sql.Open is lazy; fail fast if MySQL is unreachable
	cancel()
	if err != nil {
		log.Fatalf("connect to MySQL: %v", err)
	}

	ur, err := repository.NewUserRepository(db)
	if err != nil {
		log.Fatal(err)
	}
	ir, err := repository.NewInventoryRepository(db)
	if err != nil {
		log.Fatal(err)
	}
	mr, err := repository.NewMembershipRepository(db)
	if err != nil {
		log.Fatal(err)
	}

	stashBot := b.NewFactory(
		t,
		b.Deps{
			UserService: service.NewUserService(ur),
			Inventory:   service.NewInventoryService(ir, mr),
			Membership:  service.NewMembershipService(mr, ir, time.Now),
			Log:         slog.New(slog.NewTextHandler(os.Stdout, nil)),
		},
	)

	// init dispatcher and run tg loop
	dsp := tg.NewDispatcher(t, stashBot)
	for {
		log.Println(dsp.Poll())
		time.Sleep(5 * time.Second)
	}
}
