package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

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

func TestRepoSearchLiteralWildcards(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	b := f.loc(&a, domain.KindBasement, "Basement")
	f.item(b, "100% wool")
	f.item(b, "1000 wool")
	f.item(b, `C:\temp backup`)
	f.item(b, "tape")

	cases := map[string][]string{
		"0%": {"100% wool"},
		"_":  nil,
		`\t`: {`C:\temp backup`},
		"!":  nil,
	}
	for q, want := range cases {
		items, total, err := f.inv.SearchItems(f.ctx, []int64{a.ID}, q, 10)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		var got []string
		for _, it := range items {
			got = append(got, it.Name)
		}
		if total != len(want) || strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("search %q = %v (total %d), want %v", q, got, total, want)
		}
	}
}

func TestRepoSearchRankingAndTotal(t *testing.T) {
	f := newRepoFixture(t)
	a := f.loc(nil, domain.KindAddress, "Home")
	b := f.loc(&a, domain.KindBasement, "Basement")
	g := f.item(b, "Garland")
	desc := "LED lights"
	g.Description = &desc
	if err := f.inv.UpdateItem(f.ctx, g); err != nil {
		t.Fatal(err)
	}
	f.item(b, "Zz Christmas lights")

	other := f.loc(nil, domain.KindAddress, "Other")
	ob := f.loc(&other, domain.KindBasement, "B")
	f.item(ob, "Fairy lights") // not in the searched addresses

	items, total, err := f.inv.SearchItems(f.ctx, []int64{a.ID}, "LIGHTS", 10)
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("items = %+v, total %d, %v", items, total, err)
	}
	if items[0].Name != "Zz Christmas lights" || items[1].Name != "Garland" {
		t.Fatalf("order = %s, %s; name match must come first", items[0].Name, items[1].Name)
	}
	items, total, _ = f.inv.SearchItems(f.ctx, []int64{a.ID, other.ID}, "lights", 1)
	if len(items) != 1 || total != 3 {
		t.Fatalf("limit 1: %d items, total %d; want 1, 3", len(items), total)
	}
}

func TestRepoListAddresses(t *testing.T) {
	f := newRepoFixture(t)
	ms, _ := NewMembershipRepository(f.db)
	home := f.loc(nil, domain.KindAddress, "Home")
	dacha := f.loc(nil, domain.KindAddress, "Dacha")
	f.loc(nil, domain.KindAddress, "Not mine")
	_ = ms.AddMember(f.ctx, domain.Member{AddressID: home.ID, UserID: f.user, Role: domain.RoleOwner, Status: domain.StatusApproved})
	_ = ms.AddMember(f.ctx, domain.Member{AddressID: dacha.ID, UserID: f.user, Role: domain.RoleMember, Status: domain.StatusPending})

	list, err := f.inv.ListAddresses(f.ctx, f.user)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if list[0].Address.Name != "Dacha" || list[0].Status != domain.StatusPending || list[1].Role != domain.RoleOwner {
		t.Fatalf("list = %+v", list)
	}
}

func TestRepoMembershipRoundTrip(t *testing.T) {
	f := newRepoFixture(t)
	ms, err := NewMembershipRepository(f.db)
	if err != nil {
		t.Fatal(err)
	}
	a := f.loc(nil, domain.KindAddress, "Home")
	pend := testUser(t, f.db, 200, "", "Petr")
	appr := testUser(t, f.db, 300, "anna", "Anna")

	for _, m := range []domain.Member{
		{AddressID: a.ID, UserID: pend, Role: domain.RoleMember, Status: domain.StatusPending},
		{AddressID: a.ID, UserID: appr, Role: domain.RoleMember, Status: domain.StatusPending},
		{AddressID: a.ID, UserID: f.user, Role: domain.RoleOwner, Status: domain.StatusApproved},
	} {
		if err := ms.AddMember(f.ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := ms.SetStatus(f.ctx, a.ID, appr, domain.StatusApproved); err != nil {
		t.Fatal(err)
	}
	list, err := ms.ListMembers(f.ctx, a.ID)
	if err != nil || len(list) != 3 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	wantNames := []string{"@owner", "@anna", "Petr"}
	for i, w := range wantNames {
		if list[i].DisplayName != w {
			t.Errorf("list[%d] = %s, want %s", i, list[i].DisplayName, w)
		}
	}
	if list[0].TgID != 100 || list[2].Status != domain.StatusPending {
		t.Fatalf("list = %+v", list)
	}

	owner, err := ms.Owner(f.ctx, a.ID)
	if err != nil || owner.UserID != f.user || owner.TgID != 100 {
		t.Fatalf("owner = %+v, %v", owner, err)
	}
	info, err := ms.MemberInfo(f.ctx, a.ID, pend)
	if err != nil || info.TgID != 200 || info.DisplayName != "Petr" {
		t.Fatalf("info = %+v, %v", info, err)
	}

	if err := ms.RemoveMember(f.ctx, a.ID, pend); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.GetMember(f.ctx, a.ID, pend); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("removed member: %v", err)
	}
	if err := ms.RemoveMember(f.ctx, a.ID, pend); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("removing twice: %v", err)
	}

	exp := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := ms.CreateInvite(f.ctx, domain.Invite{Token: "abcdEFGH1234-_xy", AddressID: a.ID, CreatedBy: f.user, ExpiresAt: exp}); err != nil {
		t.Fatal(err)
	}
	inv, err := ms.GetInvite(f.ctx, "abcdEFGH1234-_xy")
	if err != nil || inv.AddressID != a.ID || !inv.ExpiresAt.Equal(exp) {
		t.Fatalf("invite = %+v, %v", inv, err)
	}
	if _, err := ms.GetInvite(f.ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing invite: %v", err)
	}
}
