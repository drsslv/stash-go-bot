package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/drsslv/stash-go-bot/internal/domain"
	_ "github.com/go-sql-driver/mysql"
)

// testDB opens TEST_MYSQL_DSN (a throwaway database with migrations applied, DSN with
// parseTime=true) and empties all tables. Tests are skipped when it is unset.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	conn, err := db.Conn(ctx) // FOREIGN_KEY_CHECKS is per session
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stmts := []string{"SET FOREIGN_KEY_CHECKS = 0"}
	for _, tbl := range []string{"address_invites", "address_members", "items", "locations", "stashed_bot_users"} {
		stmts = append(stmts, "TRUNCATE TABLE "+tbl)
	}
	stmts = append(stmts, "SET FOREIGN_KEY_CHECKS = 1")
	for _, s := range stmts {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return db
}

// testUser inserts a bot user and returns its stashed_bot_users.id.
func testUser(t *testing.T, db *sql.DB, tgID int64, username, first string) int64 {
	t.Helper()
	var un any
	if username != "" {
		un = username
	}
	res, err := db.Exec(`INSERT INTO stashed_bot_users (tg_id, tg_username, tg_firstname) VALUES (?, ?, ?)`, tgID, un, first)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

type repoFixture struct {
	t    *testing.T
	ctx  context.Context
	db   *sql.DB
	inv  *InventoryRepository
	user int64
}

func newRepoFixture(t *testing.T) *repoFixture {
	db := testDB(t)
	inv, err := NewInventoryRepository(db)
	if err != nil {
		t.Fatal(err)
	}
	return &repoFixture{t: t, ctx: context.Background(), db: db, inv: inv, user: testUser(t, db, 100, "owner", "Olga")}
}

var codeSeq int

func (f *repoFixture) loc(parent *domain.Location, kind domain.Kind, name string) domain.Location {
	f.t.Helper()
	codeSeq++
	l := domain.Location{Kind: kind, Name: name, Code: string(rune('A'+codeSeq%26)) + "TEST" + string(rune('A'+codeSeq/26)), CreatedBy: f.user}
	if parent != nil {
		l.ParentID, l.AddressID = &parent.ID, parent.AddressID
	}
	got, err := f.inv.CreateLocation(f.ctx, l)
	if err != nil {
		f.t.Fatal(err)
	}
	return got
}

func (f *repoFixture) item(l domain.Location, name string) domain.Item {
	f.t.Helper()
	it, err := f.inv.CreateItem(f.ctx, domain.Item{LocationID: l.ID, AddressID: l.AddressID, Name: name, CreatedBy: f.user})
	if err != nil {
		f.t.Fatal(err)
	}
	return it
}

func TestRepoCreateAddressSelfRef(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	got, err := f.inv.GetLocation(f.ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.AddressID != got.ID || got.ParentID != nil || got.Kind != domain.KindAddress || got.Name != "Home" || got.CreatedBy != f.user || got.CreatedAt.IsZero() {
		t.Fatalf("address = %+v", got)
	}
	byCode, err := f.inv.GetLocationByCode(f.ctx, a.Code)
	if err != nil || byCode.ID != a.ID {
		t.Fatalf("by code = %+v, %v", byCode, err)
	}
	if _, err := f.inv.GetLocation(f.ctx, a.ID+999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestRepoDuplicateCode(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	_, err := f.inv.CreateLocation(f.ctx, domain.Location{Kind: domain.KindAddress, Name: "Other", Code: a.Code, CreatedBy: f.user})
	if !errors.Is(err, domain.ErrDuplicateCode) {
		t.Fatalf("err = %v, want ErrDuplicateCode", err)
	}
}

func TestRepoPathAndDescendant(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	b := f.loc(&a, domain.KindBasement, "Basement")
	s := f.loc(&b, domain.KindShelf, "Row B")
	box := f.loc(&s, domain.KindContainer, "Box")

	path, err := f.inv.Path(f.ctx, box.ID)
	if err != nil || len(path) != 4 {
		t.Fatalf("path = %+v, %v", path, err)
	}
	for i, want := range []int64{a.ID, b.ID, s.ID, box.ID} {
		if path[i].ID != want {
			t.Fatalf("path[%d] = %d, want %d", i, path[i].ID, want)
		}
	}
	cases := []struct {
		anc, id int64
		want    bool
	}{{s.ID, box.ID, true}, {box.ID, s.ID, false}, {s.ID, s.ID, true}, {a.ID, box.ID, true}}
	for _, c := range cases {
		if got, err := f.inv.IsDescendant(f.ctx, c.anc, c.id); err != nil || got != c.want {
			t.Errorf("IsDescendant(%d, %d) = %v, %v; want %v", c.anc, c.id, got, err, c.want)
		}
	}
}

func TestRepoEntriesAndCounts(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	b := f.loc(&a, domain.KindBasement, "Basement")
	s := f.loc(&b, domain.KindShelf, "Row B")
	f.loc(&s, domain.KindContainer, "Box")
	f.item(s, "Ladder")
	f.item(b, "Bike")

	entries, err := f.inv.Entries(f.ctx, b.ID)
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
	var shelf, bike *domain.Entry
	for i := range entries {
		if entries[i].Location != nil {
			shelf = &entries[i]
		} else {
			bike = &entries[i]
		}
	}
	if shelf == nil || shelf.Location.ID != s.ID || shelf.Locations != 1 || shelf.Items != 1 {
		t.Fatalf("shelf entry = %+v", shelf)
	}
	if bike == nil || bike.Item.Name != "Bike" {
		t.Fatalf("item entry = %+v", bike)
	}
	locs, items, err := f.inv.CountContents(f.ctx, b.ID)
	if err != nil || locs != 1 || items != 1 {
		t.Fatalf("count = %d/%d, %v", locs, items, err)
	}
}

func TestRepoItemCRUD(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	b := f.loc(&a, domain.KindBasement, "Basement")
	box := f.loc(&b, domain.KindContainer, "Box")
	it := f.item(box, "Lamp")

	desc := "for the tree"
	it.Name, it.Description, it.Wrapped = "Lights", &desc, true
	if err := f.inv.UpdateItem(f.ctx, it); err != nil {
		t.Fatal(err)
	}
	if err := f.inv.MoveItem(f.ctx, it.ID, b.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	got, err := f.inv.GetItem(f.ctx, it.ID)
	if err != nil || got.Name != "Lights" || got.Description == nil || *got.Description != desc || !got.Wrapped || got.LocationID != b.ID {
		t.Fatalf("item = %+v, %v", got, err)
	}
	if err := f.inv.RenameLocation(f.ctx, box.ID, "Crate"); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.inv.GetLocation(f.ctx, box.ID); l.Name != "Crate" {
		t.Fatalf("rename: %q", l.Name)
	}
	if err := f.inv.DeleteItem(f.ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.inv.GetItem(f.ctx, it.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted item: %v", err)
	}
}

func TestRepoMoveLocationRewritesAddress(t *testing.T) {
	f := newRepoFixture(t)
	home := f.loc(nil, domain.KindAddress, "Home")
	b := f.loc(&home, domain.KindBasement, "Basement")
	s := f.loc(&b, domain.KindShelf, "Row B")
	box := f.loc(&s, domain.KindContainer, "Box")
	i1, i2 := f.item(s, "Ladder"), f.item(box, "Lamp")
	keep := f.item(b, "Bike") // stays behind

	flat := f.loc(nil, domain.KindAddress, "Flat")
	storage := f.loc(&flat, domain.KindBasement, "Storage")
	if err := f.inv.MoveLocation(f.ctx, s.ID, storage.ID, flat.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{s.ID, box.ID} {
		l, _ := f.inv.GetLocation(f.ctx, id)
		if l.AddressID != flat.ID {
			t.Errorf("%s address = %d, want %d", l.Name, l.AddressID, flat.ID)
		}
	}
	if l, _ := f.inv.GetLocation(f.ctx, s.ID); *l.ParentID != storage.ID {
		t.Errorf("shelf parent = %d", *l.ParentID)
	}
	for _, id := range []int64{i1.ID, i2.ID} {
		if it, _ := f.inv.GetItem(f.ctx, id); it.AddressID != flat.ID {
			t.Errorf("item %d address = %d", id, it.AddressID)
		}
	}
	if it, _ := f.inv.GetItem(f.ctx, keep.ID); it.AddressID != home.ID {
		t.Errorf("unrelated item moved to %d", it.AddressID)
	}
}

func TestRepoDeleteAddressCascadesMembership(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	if _, err := f.db.Exec(`INSERT INTO address_members (address_id, user_id, role, status) VALUES (?, ?, 'owner', 'approved')`, a.ID, f.user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO address_invites (token, address_id, created_by, expires_at) VALUES ('tok0000000000000', ?, ?, NOW())`, a.ID, f.user); err != nil {
		t.Fatal(err)
	}
	b := f.loc(&a, domain.KindBasement, "Basement")
	if err := f.inv.DeleteLocation(f.ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.inv.DeleteLocation(f.ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = f.db.QueryRow(`SELECT (SELECT COUNT(*) FROM address_members) + (SELECT COUNT(*) FROM address_invites) + (SELECT COUNT(*) FROM locations)`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rows left", n)
	}
}
