# Core Functionality Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Inventory of addresses → basements → shelves → containers → items, browsable with inline buttons, searchable by substring, shared per address via owner-approved invite links.

**Architecture:** New MySQL tables (`locations` tree, `items`, `address_members`, `address_invites`) behind repositories with raw SQL; two services (`InventoryService`, `MembershipService`) own every rule (permissions, nesting, delete-if-empty, moves) and are unit-tested against in-memory fakes; the bot layer is thin: pure view functions render `domain` structs into text + keyboards, handlers map callbacks/states to service calls.

**Tech Stack:** Go 1.27, echotron v3.47, MySQL 8 (`database/sql` + go-sql-driver/mysql), goose CLI migrations.

**Spec:** `docs/superpowers/specs/2026-12-16-core-functionality-design.md`

## Global Constraints

- Layering stays `repository → service → bot`; services declare the repository interfaces they consume.
- Callback data ≤ 64 bytes: format `<action>:<id>[:<arg>]`, IDs decimal.
- Every service method that touches a location/item takes the acting user's `stashed_bot_users.id` (`actor int64`) and checks approved membership of the row's `address_id`. Never trust IDs from callback data.
- Nesting: address→basement; basement→shelf,container; shelf→container; container→container. Items live in any non-address location.
- Location codes: 6 chars from `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, `crypto/rand`, retry on collision (max 5 attempts).
- Invite token: 16 chars, `base64.RawURLEncoding` of 12 random bytes; deep link `https://t.me/<botusername>?start=inv_<token>`; expires 7 days after creation; reusable until expiry.
- Search: case-insensitive substring on item `name` and `description`, `%`/`_`/`\` in input matched literally, name matches first then by name, limit 10, report total.
- Names: trimmed, 1–255 characters (runes), otherwise `domain.ErrInvalidName`.
- Browse pages: 10 entry buttons per page.
- Integration tests run only when `TEST_MYSQL_DSN` is set (a throwaway DB with migrations applied); they truncate tables.

## Review Focus

1. **Stale buttons:** tapping an old button for a location/item that was deleted, or for an address the user was removed from → a short "no longer available"/"no access" answer, never a crash or a log-only failure. (Task 3 test, Task 9 error mapping test.)
2. **Forged callback IDs:** an ID belonging to someone else's address → `ErrForbidden` for every read and write path. (Task 3, Task 4, Task 5 tests.)
3. **Search input with `%`, `_` or `\`** → literal match, not wildcard. (Task 7 test.)
4. **Menu button pressed mid-flow** (e.g. "🔍 Search" while adding items) → treated as the menu action and ends the flow, never stored as an item named "🔍 Search". (Task 9 test.)
5. **Moving a location into itself or its own descendant** → `ErrCycle`, nothing changes. (Task 4 test.)

---

## File Structure

| File | Responsibility |
|---|---|
| `db/migrations/20261216120000_inventory.sql` | New tables + empty-username→NULL data fix |
| `internal/domain/inventory.go` | `Kind`, `Location`, `Item`, nesting/name rules |
| `internal/domain/membership.go` | `Role`, `Status`, `Member`, `MemberInfo`, `Invite` |
| `internal/domain/views.go` | Read models: `LocationView`, `ItemView`, `SearchResult`, `AddressSummary` |
| `internal/domain/errors.go` | Sentinel errors + `NotEmptyError` |
| `internal/service/inventory.go` | `InventoryService`, `InventoryRepo` interface |
| `internal/service/membership.go` | `MembershipService`, `MembershipRepo` interface |
| `internal/service/random.go` | `newCode()`, `newToken()` |
| `internal/service/fakes_test.go` | In-memory `fakeStore` implementing both repo interfaces |
| `internal/repository/location.go`, `item.go`, `membership.go` | MySQL implementations |
| `internal/repository/mysql_test.go` | Integration tests (gated) |
| `internal/bot/keyboards/callback.go` | Action constants, `Data`, `Parse`, `ParseID` |
| `internal/bot/keyboards/keyboards.go` | Reply menu, confirm keyboards |
| `internal/bot/views/*.go` | Pure renderers → `(string, tg.InlineKeyboardMarkup)` |
| `internal/bot/errors.go` | `userMessage(err) string` |
| `internal/bot/bot.go`, `states.go`, `callbacks.go`, `commands.go`, `menu.go`, `sharing.go` | Routing, flows, handlers |
| `cmd/bot/main.go` | Wiring |

---

### Task 1: Schema migration and username NULL fix

**Files:**
- Create: `db/migrations/20261216120000_inventory.sql`
- Modify: `internal/bot/middleware/register.go`
- Test: `internal/bot/middleware/register_test.go`

**Interfaces:**
- Produces: tables exactly as in the spec's *Data model* section, with these decisions: `address_id` on `locations` is `BIGINT NULL` and set to the row's own id for `kind='address'` (so `WHERE address_id = ?` includes the address itself); all FKs `ON DELETE RESTRICT`; `address_members.user_id` and `created_by` columns are `INT` to match `stashed_bot_users.id`; tables `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci` (case-insensitive `LIKE`).
- Produces: `func nullIfEmpty(s string) *string` in package `middleware`.

- [ ] **Step 1: Write the failing test** `TestNullIfEmpty`: `nullIfEmpty("") == nil`; `*nullIfEmpty("bob") == "bob"`.
- [ ] **Step 2: Run** `go test ./internal/bot/middleware -run TestNullIfEmpty` — expect FAIL (undefined).
- [ ] **Step 3: Implement** `nullIfEmpty` and use it for `FirstName`, `LastName`, `UserName` in `Register`.
- [ ] **Step 4: Write the migration.** `-- +goose Up`: `UPDATE stashed_bot_users SET tg_username = NULL WHERE tg_username = ''` (same for first/last name), then create `locations`, `items`, `address_members`, `address_invites`. `-- +goose Down`: drop in reverse dependency order (invites, members, items, locations); do not revert the NULL fix.
- [ ] **Step 5: Verify** against a scratch DB: `goose -dir db/migrations mysql "$TEST_MYSQL_DSN" up`, then `down`, then `up` — all succeed; `go test ./internal/bot/middleware` PASS.
- [ ] **Step 6: Commit** `feat: inventory schema and NULL usernames`.

### Task 2: Domain types and rules

**Files:**
- Create: `internal/domain/inventory.go`, `membership.go`, `views.go`, `errors.go`
- Test: `internal/domain/inventory_test.go`

**Interfaces (Produces):**
```go
type Kind string
const (KindAddress Kind = "address"; KindBasement = "basement"; KindShelf = "shelf"; KindContainer = "container")
func CanContain(parent, child Kind) bool
func (k Kind) HoldsItems() bool            // false only for KindAddress
func ChildKinds(parent Kind) []Kind         // in the order basement, shelf, container
func NormalizeName(s string) (string, error) // trims; ErrInvalidName if 0 or >255 runes

type Location struct { ID int64; ParentID *int64; AddressID int64; Kind Kind; Name string; Description *string; Code string; CreatedBy int64; CreatedAt time.Time }
type Item struct { ID, LocationID, AddressID int64; Name string; Description *string; Wrapped bool; CreatedBy int64; CreatedAt, UpdatedAt time.Time }

type Role string   // RoleOwner "owner", RoleMember "member"
type Status string // StatusPending "pending", StatusApproved "approved"
type Member struct { AddressID, UserID int64; Role Role; Status Status }
type MemberInfo struct { Member; TgID int64; DisplayName string } // DisplayName: @username, else first name
type Invite struct { Token string; AddressID, CreatedBy int64; ExpiresAt time.Time }

type Entry struct { Location *Location; Item *Item; Locations, Items int } // exactly one of Location/Item set; counts only for locations
type LocationView struct { Location Location; Path []Location /* root first, includes Location */; Entries []Entry /* locations by name, then items by name */; Role Role }
type ItemView struct { Item Item; Path []Location /* root → item's location */; Role Role }
type SearchHit struct { Item Item; Path []Location }
type SearchResult struct { Hits []SearchHit; Total int }
type AddressSummary struct { Address Location; Role Role; Status Status }
type JoinRequest struct { AddressID int64; AddressName string; Owner MemberInfo; Requester MemberInfo }

var ErrNotFound, ErrForbidden, ErrInvalidName, ErrInvalidNesting, ErrCycle, ErrDuplicateCode,
    ErrInviteExpired, ErrAlreadyMember, ErrOwnerCannotLeave, ErrEmptyQuery error
type NotEmptyError struct { Locations, Items int } // Error(): "not empty: %d locations, %d items"
```

- [ ] **Step 1: Write failing tests:** `TestCanContain` table covering every (parent, child) pair of the 4 kinds — true exactly for the 5 allowed pairs from Global Constraints; `TestChildKinds` (`basement` → `[shelf container]`, `container` → `[container]`); `TestNormalizeName` (`"  Box 12 "`→`"Box 12"`; `""`, `"   "`, 256×`"я"` → `ErrInvalidName`; 255×`"я"` OK).
- [ ] **Step 2: Run** `go test ./internal/domain` — FAIL.
- [ ] **Step 3: Implement** the four files.
- [ ] **Step 4: Run** `go test ./internal/domain` — PASS.
- [ ] **Step 5: Commit** `feat: inventory domain types`.

### Task 3: InventoryService — locations, views, permissions

**Files:**
- Create: `internal/service/inventory.go`, `internal/service/random.go`, `internal/service/fakes_test.go`
- Test: `internal/service/inventory_test.go`

**Interfaces:**
- Consumes: Task 2 domain.
- Produces (repository contract; repositories in Tasks 6–7 implement it):
```go
type InventoryRepo interface {
    CreateLocation(ctx context.Context, l domain.Location) (domain.Location, error) // ErrDuplicateCode on code clash; for KindAddress sets AddressID = new ID
    GetLocation(ctx context.Context, id int64) (domain.Location, error)              // ErrNotFound
    GetLocationByCode(ctx context.Context, code string) (domain.Location, error)
    Path(ctx context.Context, id int64) ([]domain.Location, error)                   // root first
    Entries(ctx context.Context, locationID int64) ([]domain.Entry, error)
    CountContents(ctx context.Context, locationID int64) (locations, items int, err error)
    RenameLocation(ctx context.Context, id int64, name string) error
    DeleteLocation(ctx context.Context, id int64) error   // for an address also deletes its members and invites
    IsDescendant(ctx context.Context, ancestorID, id int64) (bool, error) // true if id == ancestorID too
    MoveLocation(ctx context.Context, id, newParentID, newAddressID int64) error // rewrites address_id on subtree + its items, one tx
    CreateItem(ctx context.Context, it domain.Item) (domain.Item, error)
    GetItem(ctx context.Context, id int64) (domain.Item, error)
    UpdateItem(ctx context.Context, it domain.Item) error   // name, description, wrapped
    MoveItem(ctx context.Context, id, locationID, addressID int64) error
    DeleteItem(ctx context.Context, id int64) error
    SearchItems(ctx context.Context, addressIDs []int64, q string, limit int) ([]domain.Item, int, error)
    ListAddresses(ctx context.Context, userID int64) ([]domain.AddressSummary, error) // pending ones included
}
```
- Produces (service; this task implements the location half, Task 4 the rest):
```go
func NewInventoryService(r InventoryRepo, m MembershipRepo) *InventoryService
func (s *InventoryService) CreateAddress(ctx, actor int64, name string) (domain.Location, error) // + owner/approved member row
func (s *InventoryService) CreateLocation(ctx, actor, parentID int64, kind domain.Kind, name string) (domain.Location, error)
func (s *InventoryService) View(ctx, actor, locationID int64) (domain.LocationView, error)
func (s *InventoryService) ByCode(ctx, actor int64, code string) (domain.LocationView, error) // code upper-cased first
func (s *InventoryService) RenameLocation(ctx, actor, id int64, name string) error
func (s *InventoryService) DeleteLocation(ctx, actor, id int64) error
func (s *InventoryService) ListAddresses(ctx, actor int64) ([]domain.AddressSummary, error)
// unexported: func (s *InventoryService) role(ctx, actor, addressID int64) (domain.Role, error) — ErrForbidden unless approved member
```
`MembershipRepo` is defined in Task 5; in this task declare only the methods used here (`GetMember`, `AddMember`) in `membership.go` and let Task 5 extend the interface.
- `random.go`: `func newCode() string`, `func newToken() string` per Global Constraints; `var codeGen = newCode` so tests can force collisions.
- `fakes_test.go`: `type fakeStore struct` with maps, implementing `InventoryRepo` and `MembershipRepo`; `newFakeStore()`. Its `CreateLocation` returns `ErrDuplicateCode` when the code exists.

- [ ] **Step 1: Write failing tests** (all with users `owner=1`, `member=2` approved, `stranger=3`):
  - `TestCreateAddressMakesOwner`: role of 1 is owner; `AddressID == ID`; code is 6 chars of the alphabet.
  - `TestCreateLocationNesting`: basement under address OK; container under address → `ErrInvalidNesting`; shelf under container → `ErrInvalidNesting`.
  - `TestCreateLocationRetriesCode`: `codeGen` returns an existing code twice then a fresh one → success; always existing → `ErrDuplicateCode` after 5 tries.
  - `TestViewPermissions`: member can `View`; stranger gets `ErrForbidden`; pending member gets `ErrForbidden`.
  - `TestViewDeletedLocation`: `View` of a deleted id → `ErrNotFound` (Review Focus 1).
  - `TestViewEntriesOrder`: locations sorted by name before items sorted by name; counts filled.
  - `TestDeleteLocationNotEmpty`: shelf with 1 container and 2 items → `NotEmptyError{1,2}` (check via `errors.As`); empty → deleted.
  - `TestAddressOwnerOnly`: member renaming or deleting the address → `ErrForbidden`; member renaming a basement → OK.
  - `TestByCode`: lowercase code finds it; stranger → `ErrForbidden`.
- [ ] **Step 2: Run** `go test ./internal/service` — FAIL.
- [ ] **Step 3: Implement** the methods above. Every method loads the row first, then calls `role` with its `AddressID`.
- [ ] **Step 4: Run** `go test ./internal/service` — PASS.
- [ ] **Step 5: Commit** `feat: inventory service locations`.

### Task 4: InventoryService — items, moves, search

**Files:**
- Modify: `internal/service/inventory.go`
- Test: `internal/service/inventory_items_test.go`

**Interfaces (Produces):**
```go
type ItemUpdate struct { Name *string; Description *string; Wrapped *bool } // Description "" clears it (stored NULL)
func (s *InventoryService) AddItem(ctx, actor, locationID int64, name string) (domain.Item, error)
func (s *InventoryService) Item(ctx, actor, id int64) (domain.ItemView, error)
func (s *InventoryService) UpdateItem(ctx, actor, id int64, u ItemUpdate) error
func (s *InventoryService) MoveItem(ctx, actor, id, targetLocationID int64) error
func (s *InventoryService) DeleteItem(ctx, actor, id int64) error
func (s *InventoryService) MoveLocation(ctx, actor, id, targetParentID int64) error
func (s *InventoryService) Search(ctx, actor int64, q string) (domain.SearchResult, error) // limit 10; ErrEmptyQuery on blank
```

- [ ] **Step 1: Write failing tests:**
  - `TestAddItemAtAddressRejected` → `ErrInvalidNesting`; in shelf/basement/container OK.
  - `TestItemForgedID`: stranger `Item`/`UpdateItem`/`DeleteItem`/`MoveItem` → `ErrForbidden` (Review Focus 2).
  - `TestUpdateItem`: set description, toggle wrapped; `Description: ptr("")` stores nil; name validated.
  - `TestMoveItemAcrossAddresses`: user member of both → item's `AddressID` changes; member of source only → `ErrForbidden`.
  - `TestMoveLocationCycle`: shelf into its own container and into itself → `ErrCycle`; tree unchanged (Review Focus 5).
  - `TestMoveLocationNesting`: basement under shelf → `ErrInvalidNesting`; address can never be moved → `ErrInvalidNesting`.
  - `TestMoveLocationSameAddress`: member allowed.
  - `TestMoveLocationAcrossAddresses`: owner of both → moved, every descendant location and item has the new `AddressID`, codes unchanged; owner of source + member of target → `ErrForbidden`.
  - `TestSearchScope`: hits only from approved addresses (pending excluded); blank query → `ErrEmptyQuery`; each hit has its `Path` ending at the item's location; `Total` reflects all matches when >10.
- [ ] **Step 2: Run** `go test ./internal/service` — FAIL.
- [ ] **Step 3: Implement.** `Search`: approved address ids from `ListAddresses` (status approved), early-return empty result if none; repository does matching and ordering (fake: case-insensitive `strings.Contains`, name matches first).
- [ ] **Step 4: Run** `go test ./internal/service` — PASS.
- [ ] **Step 5: Commit** `feat: items, moves and search`.

### Task 5: MembershipService

**Files:**
- Modify: `internal/service/membership.go`, `internal/service/fakes_test.go`
- Test: `internal/service/membership_test.go`

**Interfaces:**
- Produces:
```go
type MembershipRepo interface {
    GetMember(ctx context.Context, addressID, userID int64) (domain.Member, error) // ErrNotFound
    AddMember(ctx context.Context, m domain.Member) error
    SetStatus(ctx context.Context, addressID, userID int64, st domain.Status) error
    RemoveMember(ctx context.Context, addressID, userID int64) error
    ListMembers(ctx context.Context, addressID int64) ([]domain.MemberInfo, error) // owner first, then approved, then pending
    MemberInfo(ctx context.Context, addressID, userID int64) (domain.MemberInfo, error)
    Owner(ctx context.Context, addressID int64) (domain.MemberInfo, error)
    CreateInvite(ctx context.Context, inv domain.Invite) error
    GetInvite(ctx context.Context, token string) (domain.Invite, error) // ErrNotFound
}
func NewMembershipService(m MembershipRepo, inv InventoryRepo, now func() time.Time) *MembershipService
func (s *MembershipService) CreateInvite(ctx, actor, addressID int64) (token string, err error) // owner only
func (s *MembershipService) RequestJoin(ctx, actor int64, token string) (domain.JoinRequest, error)
func (s *MembershipService) Approve(ctx, actor, addressID, userID int64) (domain.MemberInfo, error) // returns requester
func (s *MembershipService) Deny(ctx, actor, addressID, userID int64) (domain.MemberInfo, error)
func (s *MembershipService) Remove(ctx, actor, addressID, userID int64) error
func (s *MembershipService) Leave(ctx, actor, addressID int64) error
func (s *MembershipService) Members(ctx, actor, addressID int64) ([]domain.MemberInfo, error) // any approved member
```

- [ ] **Step 1: Write failing tests** (fixed `now`):
  - `TestCreateInviteOwnerOnly`: owner gets a 16-char token expiring now+7d; member → `ErrForbidden`.
  - `TestRequestJoin`: valid token → pending member, `JoinRequest` carries owner and requester; unknown token → `ErrNotFound`; `now` past expiry → `ErrInviteExpired`; owner or existing member (pending or approved) using it → `ErrAlreadyMember`; token reusable by a second user.
  - `TestApproveDeny`: owner approves → status approved; deny → row gone; member approving → `ErrForbidden`; approving a non-pending user → `ErrNotFound`.
  - `TestRemoveAndLeave`: owner removes member OK; owner removing self → `ErrOwnerCannotLeave`; owner `Leave` → `ErrOwnerCannotLeave`; member `Leave` OK and then `InventoryService.View` → `ErrForbidden`.
- [ ] **Step 2: Run** `go test ./internal/service` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/service` — PASS.
- [ ] **Step 5: Commit** `feat: membership service`.

### Task 6: MySQL repository — locations and items

**Files:**
- Create: `internal/repository/location.go`, `internal/repository/item.go`, `internal/repository/mysql_test.go`

**Interfaces:**
- Consumes: `service.InventoryRepo` (Task 3) minus `SearchItems` / `ListAddresses` (Task 7).
- Produces: `type InventoryRepository struct{ db *sql.DB }`, `func NewInventoryRepository(db *sql.DB) (*InventoryRepository, error)` (error on nil db, like `NewUserRepository`). Add `var _ service.InventoryRepo = (*InventoryRepository)(nil)` once Task 7 completes the interface.
- `mysql_test.go`: `func testDB(t *testing.T) *sql.DB` — `t.Skip` unless `TEST_MYSQL_DSN` set; opens it, truncates the five tables (FK checks off), returns db; helper to insert users.

Approach notes:
- `Path`: `WITH RECURSIVE up AS (SELECT …, 0 AS depth FROM locations WHERE id = ? UNION ALL SELECT l.…, up.depth+1 FROM locations l JOIN up ON l.id = up.parent_id) SELECT … ORDER BY depth DESC`.
- `IsDescendant` / subtree: recursive CTE downward from the moved id.
- `CreateLocation` for an address: insert then `UPDATE … SET address_id = id` in one tx. Map MySQL error 1062 on the `code` key to `domain.ErrDuplicateCode` (`errors.As(err, &*mysql.MySQLError)`).
- `Entries`: children with counts via correlated subqueries; then items; both ordered by name.
- `sql.ErrNoRows` → `domain.ErrNotFound`.

- [ ] **Step 1: Write failing integration tests:** `TestRepoCreateAddressSelfRef`, `TestRepoPathAndDescendant` (address › basement › shelf › box: `Path(box)` returns 4 in that order; `IsDescendant(shelf, box)` true, reverse false), `TestRepoMoveLocationRewritesAddress` (move shelf with box + 2 items to another address: all 4 rows carry new `address_id`), `TestRepoDeleteAddressCascadesMembership`, `TestRepoDuplicateCode`.
- [ ] **Step 2: Run** `TEST_MYSQL_DSN=... go test ./internal/repository` — FAIL; without the env var tests SKIP.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** with env — PASS; `go vet ./...` clean.
- [ ] **Step 5: Commit** `feat: mysql inventory repository`.

### Task 7: MySQL repository — search, addresses, membership

**Files:**
- Modify: `internal/repository/item.go`, `internal/repository/location.go`
- Create: `internal/repository/membership.go`
- Test: `internal/repository/mysql_test.go`

**Interfaces:**
- Produces: `SearchItems`, `ListAddresses` on `*InventoryRepository`; `type MembershipRepository struct{ db *sql.DB }`, `NewMembershipRepository(db *sql.DB) (*MembershipRepository, error)` implementing `service.MembershipRepo`; compile-time assertions for both interfaces.
- `SearchItems`: escape `\`, `%`, `_` with `\`; `WHERE address_id IN (…) AND (name LIKE ? OR description LIKE ?) ORDER BY (name LIKE ?) DESC, name LIMIT ?` + `COUNT(*)` with same filter.
- `MemberInfo.TgID` scanned from `stashed_bot_users.tg_id`; `DisplayName` = `@username` if non-NULL else first name else `"user <id>"`.

- [ ] **Step 1: Write failing tests:** `TestRepoSearchLiteralWildcards` (items "100% wool" and "1000 wool": query `0%` → only the first; query `_` matches nothing unless a name contains `_`) (Review Focus 3); `TestRepoSearchRankingAndTotal` (name match before description-only match, case-insensitive, `Total` with limit 1); `TestRepoMembershipRoundTrip` (add pending, set approved, list order, owner lookup, invite create/get).
- [ ] **Step 2: Run** with env — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `TEST_MYSQL_DSN=... go test ./...` — PASS.
- [ ] **Step 5: Commit** `feat: search and membership repository`.

### Task 8: Callback data and views

**Files:**
- Modify: `internal/bot/keyboards/callback.go`, `internal/bot/keyboards/keyboards.go`
- Create: `internal/bot/views/location.go`, `item.go`, `search.go`, `members.go`, `addresses.go`
- Test: `internal/bot/keyboards/callback_test.go`, `internal/bot/views/views_test.go`

**Interfaces:**
- Produces in `keyboards` (replace `ActConfirmName`, `ActLang`, `ActMenu`, `ActStashMenu`, `Menu*`, `ConfirmName`, `MainStashMenu`):
```go
const (
  ActNav = "nav"     // nav:<locID>[:<page>]
  ActAddrs = "adr"   // adr
  ActNewAddr = "na"  // na
  ActItem = "itm"    // itm:<itemID>
  ActAddItems = "ai" // ai:<locID>
  ActAddLoc = "al"   // al:<locID>:<kind initial b|s|c>
  ActRename = "rn"   // rn:<locID>
  ActEditItem = "ie" // ie:<itemID>:<n|d|w>
  ActMoveLoc = "ml"; ActMoveItem = "mi"; ActPut = "put"; ActMoveCancel = "mx"
  ActDelLoc = "dl"; ActDelLocOK = "dly"; ActDelItem = "di"; ActDelItemOK = "diy"
  ActMembers = "mb"; ActInvite = "iv"; ActApprove = "ap"; ActDeny = "dn"; ActRemoveMember = "rm"; ActLeave = "lv"
)
func Data(action string, args ...string) string        // existing
func Parse(data string) (action string, args []string) // existing
func ID(args []string, i int) (int64, bool)            // parse args[i] as int64
const BtnSearch, BtnBrowse, BtnAddresses, BtnHelp = "🔍 Search", "📦 Browse", "🏠 Addresses", "❓ Help"
func MainReplyKeyboard() tg.ReplyKeyboardMarkup // 2×2: Search Browse / Addresses Help
func IsMenuButton(text string) bool
```
- Produces in `views` (all pure; `Moving` describes an in-progress move):
```go
type Moving struct { ItemID, LocationID int64; Name string } // exactly one ID non-zero
const PageSize = 10
func PathString(path []domain.Location) string // "Home › Basement 3 › Row B"
func Location(v domain.LocationView, page int, mv *Moving) (string, tg.InlineKeyboardMarkup)
func Item(v domain.ItemView) (string, tg.InlineKeyboardMarkup)
func Search(q string, r domain.SearchResult) (string, tg.InlineKeyboardMarkup)
func Addresses(list []domain.AddressSummary) (string, tg.InlineKeyboardMarkup)
func Members(addressID int64, actor int64, ms []domain.MemberInfo, isOwner bool) (string, tg.InlineKeyboardMarkup)
func JoinRequest(r domain.JoinRequest) (string, tg.InlineKeyboardMarkup) // sent to the owner
```
Location view rules: text = `📍 <path> [#CODE]` + counts line; entry buttons (📦 `Name (n)` → `nav`, 🔹 `Name` → `itm`), 10 per page with ◀️/▶️ row when needed; action rows: ➕ Item (only if `HoldsItems`), ➕ <Kind> for each `ChildKinds`, ✏️ Rename, 🔀 Move (not for addresses), 🗑 Delete, 👥 Members (address level only), ⬅️ Back (`nav:<parent>` or `adr` at an address). When `mv != nil`: replace action rows with 📥 Put here and ❌ Cancel move. Hide 📥 only when moving an item and the view is an address, or when the view is the location being moved; every other invalid target (wrong kind, descendant) is rejected by the service and shown as an alert.

- [ ] **Step 1: Write failing tests:** `TestDataRoundTrip`; `TestAllCallbacksFit64Bytes` (build the longest form of every action with `math.MaxInt64` ids, assert `len ≤ 64`); `TestIsMenuButton`; `TestLocationViewPagination` (23 entries → page 0 has 10 entry buttons + ▶️ only, page 2 has 3 + ◀️ only); `TestLocationViewActionsByKind` (address: no ➕ Item, has 👥 and ➕ Basement, Back→`adr`; container: ➕ Item, ➕ Container, no 👥); `TestLocationViewMoving` (has `put:<id>` and `mx`, no 🗑); `TestSearchView` (hits show `PathString` and code, one "Open" button per distinct container, "…and 5 more" when `Total` 15 with 10 hits; zero hits → "Nothing found for “x”").
- [ ] **Step 2: Run** `go test ./internal/bot/...` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/bot/...` — PASS.
- [ ] **Step 5: Commit** `feat: callback data and views`.

### Task 9: Bot flows — browse, add, edit, move, delete, search

**Files:**
- Modify: `internal/bot/bot.go`, `states.go`, `callbacks.go`, `commands.go`, `cmd/bot/main.go`
- Create: `internal/bot/menu.go`, `internal/bot/errors.go`
- Test: `internal/bot/errors_test.go`, `internal/bot/route_test.go`

**Interfaces:**
- Consumes: Task 3–5 services, Task 8 views/keyboards, `middleware.UserFrom(ctx).Id` as `actor`.
- Produces:
  - `Deps` gains `Inventory *service.InventoryService`, `Membership *service.MembershipService`; drop `UserService.SetName`, `UserRepository.SetName`, `profileDraft`, `awaitName`, `awaitConfirm`, `/stash`, `cmdStashOpen`.
  - `Bot` gains `moving *views.Moving` and `viewMsg int` (message id of the last browse view, for `EditMessageText`; 0 → send new).
  - `func userMessage(err error) (msg string, known bool)` mapping each domain error to copy: `ErrForbidden` "🚫 No access.", `ErrNotFound` "This no longer exists.", `NotEmptyError` "Not empty: N places, M items. Empty it first.", `ErrInvalidNesting` "That can't go there.", `ErrCycle` "Can't move a place inside itself.", `ErrInvalidName` "Name must be 1–255 characters.", `ErrEmptyQuery` "Type what you're looking for.", `ErrInviteExpired` "This invite has expired.", `ErrAlreadyMember` "You're already in this address.", `ErrOwnerCannotLeave` "The owner can't leave."; unknown → ("Something went wrong.", false) and the caller logs.
  - `func classify(text string, st stateKind) action` — pure routing decision used by `route` for plain messages: menu button → menu action (always wins, resets flow — Review Focus 4); else per state. `stateKind` enumerates `idle, awaitSearch, addingItems, awaitName (location/address/rename/item field)`.
- Flow behaviour:
  - Callbacks: answer the query always; on known error answer with `ShowAlert` text and keep the view; on success edit `cq.Message` in place.
  - Browse / 🏠 Addresses: address list; if exactly one approved address, Browse opens it directly. ➕ New address prompts for a name.
  - `ai:<loc>` → `addingItems(loc)` state: each text → `AddItem`, reply "✅ Added to <name>"; `/done` → re-render location as a new message.
  - `al`, `na`, `rn`, `ie:…:n|d` → one-shot name/description prompt state, then re-render; `ie:…:w` toggles immediately.
  - `ml`/`mi` set `b.moving`, re-render current view with move controls; `put:<target>` calls `MoveLocation`/`MoveItem`, clears `moving`, shows target; `mx` cancels. Any command or menu button clears `moving` (`resetFlow`).
  - `dl`/`di` → confirm keyboard (`dly`/`diy` + ⬅️), then delete and show parent.
  - Search: `/find <q>`, 🔍 Search → `awaitSearch`, or plain text while idle.
  - `/c <code>` and `/start c_<code>` → `ByCode` view.
  - Commands list: `start`, `find`, `c`, `done`, `help`.
- `main.go`: construct `InventoryRepository`, `MembershipRepository`, both services (`time.Now`), pass in `Deps`; call `db.PingContext` at startup and fail fast.

- [ ] **Step 1: Write failing tests:** `TestUserMessage` (each domain error incl. wrapped with `%w` and `NotEmptyError` → expected copy; `io.EOF` → known=false); `TestClassifyMenuWinsMidFlow` (`"🔍 Search"` in `addingItems` → menu search, not add item); `TestClassifyIdleTextIsSearch`; `TestClassifyAddingItemsText` → add item.
- [ ] **Step 2: Run** `go test ./internal/bot/...` — FAIL.
- [ ] **Step 3: Implement** errors.go and `classify`, then the handlers and wiring.
- [ ] **Step 4: Run** `go build ./... && go vet ./... && go test ./...` — PASS.
- [ ] **Step 5: Manual check** against a dev bot + local DB: create address → basement → shelf → container; add 3 items; search a fragment; move an item to another container; move the shelf (with contents) to a second owned address; delete a non-empty shelf (refused) then emptied (OK); tap a button of a deleted container (alert, no crash).
- [ ] **Step 6: Commit** `feat: browse, edit, move, search flows`.

### Task 10: Bot flows — sharing

**Files:**
- Create: `internal/bot/sharing.go`
- Modify: `internal/bot/commands.go`, `internal/bot/callbacks.go`
- Test: `internal/bot/sharing_test.go`

**Interfaces:**
- Consumes: `MembershipService` (Task 5), `views.Members`, `views.JoinRequest`.
- Produces: `func inviteLink(botUsername, token string) string` → `https://t.me/<botUsername>?start=inv_<token>`; `func parseStartPayload(args string) (kind, value string)` → `("inv", token)`, `("c", code)`, or `("", "")`.
- Behaviour: 👥 Members (`mb`) shows members/pending with ✅/❌ for pending and ➖ Remove for approved (owner only), 🔗 Invite (owner), 🚪 Leave (non-owner). `iv` sends the link as a new message. `/start inv_<t>` → `RequestJoin`; tells requester "Request sent to <owner>"; sends `views.JoinRequest` to `Owner.TgID` via `b.TApi.SendMessage`. `ap`/`dn` → service call, edit the owner's message to the outcome, notify requester's `TgID` ("✅ You've joined <address>" / "❌ Your request to join <address> was declined").

- [ ] **Step 1: Write failing tests:** `TestInviteLink`; `TestParseStartPayload` (`"inv_abc"`, `"c_K7Q2"`, `""`, `"other"`); `TestInviteLinkPayloadLimit` (payload `inv_`+16 chars ≤ 64 and only `[A-Za-z0-9_-]`).
- [ ] **Step 2: Run** `go test ./internal/bot` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go build ./... && go vet ./... && go test ./...` — PASS.
- [ ] **Step 5: Manual check** with two Telegram accounts: owner invites; second account opens link; owner approves; second account searches and finds owner's items; owner removes them; their old buttons now alert "🚫 No access."
- [ ] **Step 6: Commit** `feat: address sharing via invite links`.

### Task 11: Docs

**Files:**
- Modify: `CLAUDE.md`

- [ ] **Step 1:** Update architecture (inventory/membership services, views package, callback actions table location, `TEST_MYSQL_DSN` integration tests command) and remove the resolved items under "Current gaps".
- [ ] **Step 2: Commit** `docs: update CLAUDE.md for inventory`.
