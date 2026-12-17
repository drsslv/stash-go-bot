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
	var level slog.LevelVar
	level.Set(slog.LevelDebug)

	base := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level:     &level,
		AddSource: true,
	})
	logger := slog.New(base).With(
		"app", "stash-go-bot",
	)
	slog.SetDefault(logger)
	logger.Debug("init dependencies", "component", "main")
	db, err := database.NewMySQL(logger)
	if err != nil {
		logger.Error("db startup failed", "error", err, "component", "main")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = db.PingContext(ctx)
	cancel()
	if err != nil {
		logger.Error("connect to mysql", "error", err, "component", "main")
		os.Exit(1)
	}

	ur, err := repository.NewUserRepository(db, logger)
	if err != nil {
		logger.Error("user repo initialization", "error", err, "component", "main")
		os.Exit(1)
	}
	ir, err := repository.NewInventoryRepository(db)
	if err != nil {
		logger.Error("inventory repo initialization", "error", err, "component", "main")
		os.Exit(1)
	}
	mr, err := repository.NewMembershipRepository(db)
	if err != nil {
		logger.Error("membership repo initialization", "error", err, "component", "main")
		os.Exit(1)
	}

	stashBot := b.NewFactory(
		t,
		b.Deps{
			UserService: service.NewUserService(ur),
			Inventory:   service.NewInventoryService(ir, mr),
			Membership:  service.NewMembershipService(mr, ir, time.Now),
			Log:         logger.With("component", "bot"),
		},
	)

	// init dispatcher and run tg loop
	dsp := tg.NewDispatcher(t, stashBot)
	for {
		log.Println(dsp.Poll())
		time.Sleep(5 * time.Second)
	}
}
