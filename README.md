# stash-go-bot

A **self-hosted Telegram bot for keeping an inventory of your basement, garage, attic or storage unit**, so you open one box instead of ten.

You describe where things live — address → basement/garage → shelf → box (boxes can nest) — and put items in any of those places. Later, just type what you're looking for and the bot tells you exactly which shelf and box it's in.

## Features

- **Search** — send any text (or `/find lights`) and get the full path to every match.
- **Browse** — walk the tree of places and see what's inside each one.
- **Nested containers** — boxes inside boxes inside shelves.
- **Move things around** — move items or whole branches; paths update automatically.
- **Share with family** — invite others to an address with a link; the owner approves each join request.
- **Place codes** — every place has a short 6-character code; `/c K7Q2XM` opens it directly (ready for printed QR labels).
- **Self-hosted** — your data stays in your own MySQL database.

## Dependencies

| Dependency | Version | Notes |
|---|---|---|
| [Go](https://go.dev/dl/) | 1.27+ | to build and run the bot |
| [MySQL](https://dev.mysql.com/downloads/) | 8.0+ | recursive CTEs are required |
| [goose](https://github.com/pressly/goose) | v3 | database migrations |
| Telegram bot token | — | from [@BotFather](https://t.me/BotFather) |

Go libraries (pulled automatically by `go mod`):

- [`github.com/NicoNex/echotron/v3`](https://github.com/NicoNex/echotron) — Telegram Bot API
- [`github.com/go-sql-driver/mysql`](https://github.com/go-sql-driver/mysql) — MySQL driver

## Quick start

### 1. Create a Telegram bot

Open [@BotFather](https://t.me/BotFather), send `/newbot`, follow the prompts and copy the token it gives you.

### 2. Create the database

```sql
CREATE DATABASE stash CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'stash'@'localhost' IDENTIFIED BY 'change-me';
GRANT ALL PRIVILEGES ON stash.* TO 'stash'@'localhost';
```

> The bot connects to MySQL at `127.0.0.1:3306`, so run MySQL on the same host (or forward that port).

### 3. Clone and apply migrations

```sh
git clone https://github.com/drsslv/stash-go-bot.git
cd stash-go-bot

go install github.com/pressly/goose/v3/cmd/goose@latest
goose -dir db/migrations mysql "stash:change-me@/stash?parseTime=true" up
```

### 4. Configure

The bot reads its configuration from environment variables:

| Variable | Description |
|---|---|
| `TG_TOKEN` | Telegram bot token from BotFather |
| `DB_USER` | MySQL user |
| `DB_PASS` | MySQL password |
| `DB_NAME` | MySQL database name |

```sh
export TG_TOKEN="123456:ABC..."
export DB_USER="stash"
export DB_PASS="change-me"
export DB_NAME="stash"
```

### 5. Run

```sh
go run ./cmd/bot
```

Or build a binary:

```sh
go build -o stash-bot ./cmd/bot
./stash-bot
```

The bot uses long polling, so it needs no public IP, domain or webhook — outbound internet access is enough.

### 6. Use it

Open your bot in Telegram and send `/start`. Then:

1. **🏠 Addresses** → create an address (e.g. "Home").
2. Add a basement or garage, then shelves and boxes inside it.
3. Open a box and add items — send them one per message, then `/done`.
4. Type anything (e.g. `drill`) or tap **🔍 Search** to find where it is.

| Command | Description |
|---|---|
| `/start` | Start the bot and show the main menu |
| `/find <text>` | Find an item, e.g. `/find lights` |
| `/c <code>` | Open a place by its code, e.g. `/c K7Q2XM` |
| `/done` | Finish adding items |
| `/help` | Show commands |

## Development

```sh
go build ./...   # build
go vet ./...     # lint
go test ./...    # unit tests
```

MySQL integration tests run only when `TEST_MYSQL_DSN` points to a **throwaway** database with migrations applied (the tests truncate every table):

```sh
TEST_MYSQL_DSN="user:pass@tcp(127.0.0.1:3306)/stash_test?parseTime=true" go test ./internal/repository
```

## Roadmap

- Printable QR code labels for places
- Blocking users
- Caching user registration
- LLM integration for easier inventory setup, such as by voice

## License

[MIT](LICENSE)
