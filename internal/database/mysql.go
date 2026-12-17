package database

import (
	"database/sql"
	"log/slog"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
)

func NewMySQL(log *slog.Logger) (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User = os.Getenv("DB_USER")
	cfg.Passwd = os.Getenv("DB_PASS")
	cfg.DBName = os.Getenv("DB_NAME")
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:3306"
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	log.DebugContext(nil, "trying to open myssql connection",
		"component", "mysql",
		"database", cfg.DBName,
		"user", cfg.User,
	)
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}

	return db, nil

}
