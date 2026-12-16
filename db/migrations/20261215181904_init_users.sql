-- +goose Up
CREATE TABLE stashed_bot_users (
    id INT AUTO_INCREMENT PRIMARY KEY,
    blocked BOOLEAN NOT NULL DEFAULT FALSE,
    blocked_date TIMESTAMP NULL,
    tg_id VARCHAR(255) NOT NULL UNIQUE,
    tg_username VARCHAR(255) NULL UNIQUE,
    tg_firstname VARCHAR(255) NULL,
    tg_lastname VARCHAR(255) NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS stashed_bot_users;