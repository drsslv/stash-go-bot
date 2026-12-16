-- +goose Up
-- Telegram users without a username/last name were stored as '' which collides on the
-- UNIQUE tg_username index; store NULL instead (the bot now sends NULL for empty values).
UPDATE stashed_bot_users SET tg_username = NULL WHERE tg_username = '';
UPDATE stashed_bot_users SET tg_firstname = NULL WHERE tg_firstname = '';
UPDATE stashed_bot_users SET tg_lastname = NULL WHERE tg_lastname = '';

-- Tree of places: address > basement > shelf > container (> container ...).
-- address_id is the root address of the row; for kind = 'address' it equals the row's own id.
CREATE TABLE locations (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    parent_id   BIGINT NULL,
    address_id  BIGINT NULL,
    kind        ENUM ('address', 'basement', 'shelf', 'container') NOT NULL,
    name        VARCHAR(255) NOT NULL,
    description TEXT NULL,
    code        CHAR(6) NOT NULL,
    created_by  INT NOT NULL,
    created_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    UNIQUE KEY uq_locations_code (code),
    KEY idx_locations_parent (parent_id),
    KEY idx_locations_address (address_id),
    CONSTRAINT fk_locations_parent FOREIGN KEY (parent_id) REFERENCES locations (id) ON DELETE RESTRICT,
    CONSTRAINT fk_locations_address FOREIGN KEY (address_id) REFERENCES locations (id) ON DELETE RESTRICT,
    CONSTRAINT fk_locations_created_by FOREIGN KEY (created_by) REFERENCES stashed_bot_users (id) ON DELETE RESTRICT
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE items (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    location_id BIGINT NOT NULL,
    address_id  BIGINT NOT NULL,
    name        VARCHAR(255) NOT NULL,
    description TEXT NULL,
    wrapped     BOOLEAN NOT NULL DEFAULT FALSE,
    created_by  INT NOT NULL,
    created_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL ON UPDATE CURRENT_TIMESTAMP,
    KEY idx_items_location (location_id),
    KEY idx_items_address (address_id),
    CONSTRAINT fk_items_location FOREIGN KEY (location_id) REFERENCES locations (id) ON DELETE RESTRICT,
    CONSTRAINT fk_items_address FOREIGN KEY (address_id) REFERENCES locations (id) ON DELETE RESTRICT,
    CONSTRAINT fk_items_created_by FOREIGN KEY (created_by) REFERENCES stashed_bot_users (id) ON DELETE RESTRICT
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE address_members (
    address_id BIGINT NOT NULL,
    user_id    INT NOT NULL,
    role       ENUM ('owner', 'member') NOT NULL,
    status     ENUM ('pending', 'approved') NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    PRIMARY KEY (address_id, user_id),
    KEY idx_address_members_user (user_id),
    CONSTRAINT fk_address_members_address FOREIGN KEY (address_id) REFERENCES locations (id) ON DELETE RESTRICT,
    CONSTRAINT fk_address_members_user FOREIGN KEY (user_id) REFERENCES stashed_bot_users (id) ON DELETE RESTRICT
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE address_invites (
    token      CHAR(16) NOT NULL PRIMARY KEY,
    address_id BIGINT NOT NULL,
    created_by INT NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    KEY idx_address_invites_address (address_id),
    CONSTRAINT fk_address_invites_address FOREIGN KEY (address_id) REFERENCES locations (id) ON DELETE RESTRICT,
    CONSTRAINT fk_address_invites_created_by FOREIGN KEY (created_by) REFERENCES stashed_bot_users (id) ON DELETE RESTRICT
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- +goose Down
-- The NULL-username fix is intentionally not reverted.
DROP TABLE IF EXISTS address_invites;
DROP TABLE IF EXISTS address_members;
DROP TABLE IF EXISTS items;
DROP TABLE IF EXISTS locations;
