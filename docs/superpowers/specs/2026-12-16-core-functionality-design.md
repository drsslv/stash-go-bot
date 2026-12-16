# Core functionality: inventory, browsing, search, sharing

Source task: `docs/01_core_functionality.md`.

## Intent

The user stores things in basements, on shelves, in many containers. Today, finding one item means opening box after box. The bot must answer "where is X?" precisely enough that you open **one** container. Search is the core; create/update/delete/move exist to keep that answer correct.

Logging happens item by item while packing a container (a one-time effort per box), then small updates as things move. A household shares the stash: an owner creates an address, family members join it after the owner approves.

**Success:** type "lights" → get every matching item with its full path (`Home › Basement 3 › Row B › Box 12 [#K7Q2]`) and a button to open that container.

## Goals

1. Hierarchical inventory: address → basement → shelf → container (containers may nest) with items placed at any level below an address.
2. Browse the hierarchy with inline buttons; add / rename / edit / move / delete from wherever you are.
3. Fast item-by-item entry into a container.
4. Case-insensitive substring search over items of every address the user is an approved member of.
5. Sharing per address: owner invites via link, owner approves/denies join requests.
6. Move a whole branch (e.g. a basement with everything in it) to another address.
7. Every location gets a short unique code now, so QR codes can be added later without schema changes.

## Non-goals (this iteration)

- Generating/printing QR code images, or scanning flow. Only the stored code and a `/c <code>` lookup (see below) — leaves room for QR deep links later.
- Fuzzy / full-text search, photos, quantities, tags.
- Redis/caching of user registration (planned separately; keep the current per-update upsert).
- Blocked-user handling (separate task).
- The existing half-built `/setname` flow (`awaitName`, `awaitConfirm`, `ActConfirmName`, `UserRepository.SetName`). *Builder's call:* remove it, since the new flows replace the state machine's contents and nothing reaches it.

## Anti-goals

- Search that returns an item without telling you exactly which container to open.
- Packing flow that needs more than one message per item.
- Any user seeing or changing data of an address they're not an approved member of.
- Deleting a location silently destroys its contents.

## Constraints

- Existing stack: Go, echotron v3 (per-chat `Bot` instance via `Dispatcher`), MySQL 8 via `database/sql` + go-sql-driver, goose migrations in `db/migrations/`.
- Existing layering: `repository` (raw SQL) → `service` (business rules; declares the repository interfaces it consumes) → `bot` (Telegram). Keep it.
- Telegram callback data ≤ 64 bytes → callback payloads carry numeric IDs / short codes, not names.
- Per-chat `Bot` state is in memory and lost on restart; that's acceptable (user just taps Browse again).

## Decisions (made with the user)

### Data model

One self-referencing **`locations`** table for the tree, a separate **`items`** table, and an **`address_members`** table.

```
locations
  id            BIGINT PK AUTO_INCREMENT
  parent_id     BIGINT NULL  FK locations(id)      -- NULL only for kind='address'
  address_id    BIGINT NULL  FK locations(id)      -- root of the tree; NULL for the address row itself (or = its own id, builder's call)
  kind          ENUM('address','basement','shelf','container') NOT NULL
  name          VARCHAR(255) NOT NULL
  description   TEXT NULL
  code          CHAR(6) NOT NULL UNIQUE            -- for QR later
  created_by    INT NOT NULL FK stashed_bot_users(id)
  created_at    TIMESTAMP DEFAULT CURRENT_TIMESTAMP
  INDEX (parent_id), INDEX (address_id)

items
  id            BIGINT PK AUTO_INCREMENT
  location_id   BIGINT NOT NULL FK locations(id)   -- any non-address location
  address_id    BIGINT NOT NULL FK locations(id)   -- denormalized root
  name          VARCHAR(255) NOT NULL
  description   TEXT NULL
  wrapped       BOOLEAN NOT NULL DEFAULT FALSE
  created_by    INT NOT NULL FK stashed_bot_users(id)
  created_at, updated_at TIMESTAMP
  INDEX (address_id), INDEX (location_id)

address_members
  address_id    BIGINT FK locations(id)
  user_id       INT    FK stashed_bot_users(id)
  role          ENUM('owner','member') NOT NULL
  status        ENUM('pending','approved') NOT NULL
  created_at    TIMESTAMP
  PRIMARY KEY (address_id, user_id)

address_invites
  token         CHAR(16) PK                         -- random, URL-safe
  address_id    BIGINT FK locations(id)
  created_by    INT FK stashed_bot_users(id)
  expires_at    TIMESTAMP NOT NULL
```

- `address_id` is denormalized onto every location and item so permission checks and search scoping are a single indexed lookup with no tree walk. It changes only on a cross-address move (below).
- Path display ("Home › Basement 3 › Row B › Box 12") uses a MySQL 8 recursive CTE walking `parent_id` up.
- Nesting rules live in the service, not the schema:
  - address → basement
  - basement → shelf, container
  - shelf → container
  - container → container
  - Items may sit in any non-address location (loose on a shelf, in a basement, in a container).
- `code`: 6 chars from an unambiguous alphabet (no 0/O/1/I), random, retry on unique-collision. Every location gets one (cheap, and lets QR be added to shelves too).
- FKs `ON DELETE RESTRICT` throughout; deletion rules are enforced in the service anyway.

### Permissions

- Creating an address makes the creator its `owner` (approved).
- Approved `member`s can browse, search, add, edit, move (within the address) and delete items and locations.
- Only the owner can: invite, approve/deny, remove members, rename/delete the address itself.
- Every service method that touches a location/item takes the acting user and verifies approved membership of that row's `address_id`. Violations return a typed error (`ErrForbidden`) the bot renders as "No access".

### Delete

Refused while the location has any child location or item ("Not empty: 3 containers, 2 items"). Deleting an address also requires it to be empty and is owner-only (its membership/invite rows go with it).

### Move

- **Item move:** set `location_id`. Same address → any member. Different address → user must be an approved member of both.
- **Location (branch) move:** change `parent_id` to the target, respecting nesting rules. Target cannot be inside the moved branch (cycle check via CTE). If the target is in a different address, the user must be **owner of both addresses**, and the branch's `address_id` is rewritten on all descendant locations and items in one transaction (recursive CTE to collect ids, then `UPDATE … WHERE id IN (…)`). Names, structure, codes stay unchanged.
- UX: tap 🔀 Move → bot enters "moving X" mode → user browses to the target → taps **📥 Put here** (or ❌ Cancel).

### Search

Case-insensitive substring (`LIKE CONCAT('%', ?, '%')`, escape `%`/`_` in input) on item `name` and `description`, scoped to the user's approved addresses. Name matches ranked before description-only matches; limit 10, then "…and N more, refine your search". Each result: name, full path, container code, and an inline button "Open <container>".

### Sharing

1. Owner, browsing an address, taps 👥 Members → sees members + pending, and an **Invite** button.
2. Invite produces a deep link `https://t.me/<botusername>?start=inv_<token>` (valid 7 days, reusable until expiry — *builder's call on reuse; adjust if needed*).
3. Recipient opens it → `/start inv_<token>` → `address_members` row `pending` → recipient told "Request sent".
4. Bot sends the **owner** (private chat id = owner's `tg_id`) a message with ✅ Approve / ❌ Deny inline buttons. Approve → `approved`, requester notified. Deny → row deleted, requester notified.
5. Owner can remove a member from 👥 Members. Members can leave the address themselves.

### Bot UX (user picked "browse with buttons")

Persistent reply keyboard (replaces the current one): **🔍 Search · 📦 Browse · 🏠 Addresses · ❓ Help**. Reply-keyboard button texts arrive as plain messages and must be matched in routing.

- **Browse**: starts at the address list (skip straight in if exactly one). Each level is a single message edited in place (`editMessageText`) showing:
  - path + code
  - child locations as buttons with counts, loose items listed
  - actions valid for this level: ➕ Item, ➕ Location (kind chosen by nesting rules), ✏️ Edit, 🔀 Move, 🗑 Delete, 👥 Members (owner, address level), ⬅️ Back
- **Add items**: ➕ Add items inside a location → state `addingItems(locationID)`; every text message creates one item and replies "✅ Added to Box 12"; `/done` (or any command / menu button) ends it and re-renders the location.
- **Add location**: ask for a name (one message), create, open it.
- **Edit**: rename; for items also description and wrapped toggle.
- **Search**: 🔍 Search button or `/find <text>`; in idle state, any plain text is treated as a search.
- **Addresses**: list addresses with role, ➕ New address.
- **`/c <code>`**: open a location by its code (the hook QR will use later via `?start=c_<code>`).
- Items open as their own view: name, description, wrapped, path, ✏️ Edit, 🔀 Move, 🗑 Delete, ⬅️ Back.

Callback data: `<action>:<id>[:<arg>]`, e.g. `nav:123`, `itm:456`, `mv:123`, `put:789`, `del:123`, `delok:123`, `mbr:12`, `apv:12:34`. Every callback re-checks permissions server-side (never trust callback data).

## Calls made during review (not discussed with the user)

- A user can own and be a member of any number of addresses.
- The owner cannot leave their own address; ownership transfer is out of scope.
- Browse views paginate child buttons (10 per page, ◀️ ▶️) so large shelves stay within Telegram message limits.
- Existing bug to fix as part of this work: `stashed_bot_users.tg_username` is `UNIQUE NULL`, but `middleware.Register` stores `""` for users without a username, so the second username-less user (likely a family member) fails to register. Store `NULL` for empty first/last/user names.
- `stashed_bot_users.tg_id` is `VARCHAR` while Go uses `int64`; new FKs reference `stashed_bot_users.id`, so leave `tg_id` as is unless convenient to migrate to `BIGINT`.
- Owner notification for join requests is sent to the owner's private chat (`tg_id`); the owner's `Bot` instance handles the Approve/Deny callback like any other callback.

## Left to the builder

- Package split for new code (e.g. `service/location.go`, `service/item.go`, `service/membership.go`; matching repositories; bot views in `internal/bot/views/` or similar).
- Exact message texts and emoji.
- How the state machine carries context (e.g. `stateFn` closures capturing the location id).
- Whether the address row's `address_id` is NULL or self-referential.
- Test approach: service-level unit tests against fake repositories for permission, nesting, delete and move rules; repository tests against a real MySQL (skipped when `DB_*` env is absent).
- Migration file names (goose timestamp format, as in the existing one).
