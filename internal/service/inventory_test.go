package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

const (
	owner    int64 = 1
	member   int64 = 2
	stranger int64 = 3
)

type fixture struct {
	t     *testing.T
	ctx   context.Context
	store *fakeStore
	inv   *InventoryService
	home  domain.Location
}

// newFixture creates an address "Home" owned by owner, with member approved.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, ctx: context.Background(), store: newFakeStore()}
	f.inv = NewInventoryService(f.store, f.store)
	f.home = f.must(f.inv.CreateAddress(f.ctx, owner, "Home"))
	f.join(f.home.ID, member, domain.StatusApproved)
	return f
}

func (f *fixture) join(addressID, user int64, st domain.Status) {
	f.t.Helper()
	if err := f.store.AddMember(f.ctx, domain.Member{AddressID: addressID, UserID: user, Role: domain.RoleMember, Status: st}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) must(l domain.Location, err error) domain.Location {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

func (f *fixture) loc(parent domain.Location, kind domain.Kind, name string) domain.Location {
	f.t.Helper()
	return f.must(f.inv.CreateLocation(f.ctx, owner, parent.ID, kind, name))
}

func (f *fixture) item(loc domain.Location, name string) domain.Item {
	f.t.Helper()
	it, err := f.store.CreateItem(f.ctx, domain.Item{LocationID: loc.ID, AddressID: loc.AddressID, Name: name, CreatedBy: owner})
	if err != nil {
		f.t.Fatal(err)
	}
	return it
}

func TestCreateAddressMakesOwner(t *testing.T) {
	f := newFixture(t)
	if f.home.AddressID != f.home.ID || f.home.Kind != domain.KindAddress || f.home.ParentID != nil {
		t.Fatalf("address not self-rooted: %+v", f.home)
	}
	m, err := f.store.GetMember(f.ctx, f.home.ID, owner)
	if err != nil || m.Role != domain.RoleOwner || m.Status != domain.StatusApproved {
		t.Fatalf("owner membership = %+v, %v", m, err)
	}
	if len(f.home.Code) != 6 || strings.Trim(f.home.Code, codeAlphabet) != "" {
		t.Fatalf("bad code %q", f.home.Code)
	}
}

func TestCreateLocationNesting(t *testing.T) {
	f := newFixture(t)
	b := f.loc(f.home, domain.KindBasement, "Basement")
	if b.AddressID != f.home.ID || b.ParentID == nil || *b.ParentID != f.home.ID {
		t.Fatalf("basement not attached: %+v", b)
	}
	box := f.loc(b, domain.KindContainer, "Box")
	cases := []struct {
		parent domain.Location
		kind   domain.Kind
	}{
		{f.home, domain.KindContainer},
		{box, domain.KindShelf},
		{b, domain.KindAddress},
	}
	for _, c := range cases {
		if _, err := f.inv.CreateLocation(f.ctx, owner, c.parent.ID, c.kind, "x"); !errors.Is(err, domain.ErrInvalidNesting) {
			t.Errorf("%s under %s: err = %v, want ErrInvalidNesting", c.kind, c.parent.Kind, err)
		}
	}
	if _, err := f.inv.CreateLocation(f.ctx, owner, b.ID, domain.KindShelf, "  "); !errors.Is(err, domain.ErrInvalidName) {
		t.Errorf("blank name: err = %v, want ErrInvalidName", err)
	}
	if _, err := f.inv.CreateLocation(f.ctx, stranger, b.ID, domain.KindShelf, "Row A"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("stranger create: err = %v, want ErrForbidden", err)
	}
}

func TestCreateLocationRetriesCode(t *testing.T) {
	f := newFixture(t)
	defer func(g func() string) { codeGen = g }(codeGen)

	taken := f.home.Code
	calls := 0
	codeGen = func() string {
		calls++
		if calls <= 2 {
			return taken
		}
		return "ZZZZZZ"
	}
	b := f.loc(f.home, domain.KindBasement, "Basement")
	if b.Code != "ZZZZZZ" || calls != 3 {
		t.Fatalf("code = %q after %d calls, want ZZZZZZ after 3", b.Code, calls)
	}

	calls = 0
	codeGen = func() string { calls++; return taken }
	if _, err := f.inv.CreateLocation(f.ctx, owner, f.home.ID, domain.KindBasement, "B2"); !errors.Is(err, domain.ErrDuplicateCode) {
		t.Fatalf("err = %v, want ErrDuplicateCode", err)
	}
	if calls != 5 {
		t.Fatalf("attempts = %d, want 5", calls)
	}
}

func TestViewPermissions(t *testing.T) {
	f := newFixture(t)
	pending := int64(4)
	f.join(f.home.ID, pending, domain.StatusPending)

	v, err := f.inv.View(f.ctx, member, f.home.ID)
	if err != nil || v.Role != domain.RoleMember {
		t.Fatalf("member view: %+v, %v", v.Role, err)
	}
	for _, u := range []int64{stranger, pending} {
		if _, err := f.inv.View(f.ctx, u, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("user %d: err = %v, want ErrForbidden", u, err)
		}
	}
}

func TestViewDeletedLocation(t *testing.T) {
	f := newFixture(t)
	b := f.loc(f.home, domain.KindBasement, "Basement")
	if err := f.inv.DeleteLocation(f.ctx, owner, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.inv.View(f.ctx, owner, b.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestViewEntriesOrder(t *testing.T) {
	f := newFixture(t)
	b := f.loc(f.home, domain.KindBasement, "Basement")
	shelf := f.loc(b, domain.KindShelf, "Row B")
	f.loc(b, domain.KindContainer, "Box A")
	f.loc(shelf, domain.KindContainer, "Inner")
	f.item(shelf, "Lamp")
	f.item(b, "Zebra")
	f.item(b, "apple")

	v, err := f.inv.View(f.ctx, owner, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range v.Entries {
		if e.Location != nil {
			names = append(names, "L:"+e.Location.Name)
		} else {
			names = append(names, "I:"+e.Item.Name)
		}
	}
	want := "L:Box A,L:Row B,I:apple,I:Zebra"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("entries = %s, want %s", got, want)
	}
	row := v.Entries[1]
	if row.Locations != 1 || row.Items != 1 {
		t.Fatalf("Row B counts = %d/%d, want 1/1", row.Locations, row.Items)
	}
	if len(v.Path) != 2 || v.Path[0].ID != f.home.ID || v.Path[1].ID != b.ID {
		t.Fatalf("path = %+v", v.Path)
	}
}

func TestDeleteLocationNotEmpty(t *testing.T) {
	f := newFixture(t)
	b := f.loc(f.home, domain.KindBasement, "Basement")
	shelf := f.loc(b, domain.KindShelf, "Row B")
	box := f.loc(shelf, domain.KindContainer, "Box")
	i1, i2 := f.item(shelf, "a"), f.item(shelf, "b")

	err := f.inv.DeleteLocation(f.ctx, member, shelf.ID)
	var ne *domain.NotEmptyError
	if !errors.As(err, &ne) || ne.Locations != 1 || ne.Items != 2 {
		t.Fatalf("err = %v, want NotEmptyError{1,2}", err)
	}
	for _, id := range []int64{i1.ID, i2.ID} {
		_ = f.store.DeleteItem(f.ctx, id)
	}
	if err := f.inv.DeleteLocation(f.ctx, member, box.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.inv.DeleteLocation(f.ctx, member, shelf.ID); err != nil {
		t.Fatalf("empty shelf delete: %v", err)
	}
}

func TestAddressOwnerOnly(t *testing.T) {
	f := newFixture(t)
	b := f.loc(f.home, domain.KindBasement, "Basement")
	if err := f.inv.RenameLocation(f.ctx, member, f.home.ID, "Other"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("member rename address: %v", err)
	}
	if err := f.inv.DeleteLocation(f.ctx, member, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("member delete address: %v", err)
	}
	if err := f.inv.RenameLocation(f.ctx, member, b.ID, " Cellar "); err != nil {
		t.Fatalf("member rename basement: %v", err)
	}
	if got := f.store.locs[b.ID].Name; got != "Cellar" {
		t.Fatalf("name = %q, want Cellar", got)
	}
	if err := f.inv.RenameLocation(f.ctx, stranger, b.ID, "x"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("stranger rename: %v", err)
	}
}

func TestDeleteAddress(t *testing.T) {
	f := newFixture(t)
	b := f.loc(f.home, domain.KindBasement, "Basement")
	var ne *domain.NotEmptyError
	if err := f.inv.DeleteLocation(f.ctx, owner, f.home.ID); !errors.As(err, &ne) {
		t.Fatalf("non-empty address: %v", err)
	}
	_ = f.inv.DeleteLocation(f.ctx, owner, b.ID)
	if err := f.inv.DeleteLocation(f.ctx, owner, f.home.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.inv.ListAddresses(f.ctx, member); len(list) != 0 {
		t.Fatalf("member still sees %d addresses", len(list))
	}
}

func TestByCode(t *testing.T) {
	f := newFixture(t)
	b := f.loc(f.home, domain.KindBasement, "Basement")
	v, err := f.inv.ByCode(f.ctx, member, " "+strings.ToLower(b.Code)+" ")
	if err != nil || v.Location.ID != b.ID {
		t.Fatalf("ByCode = %+v, %v", v.Location, err)
	}
	if _, err := f.inv.ByCode(f.ctx, stranger, b.Code); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("stranger: %v", err)
	}
	if _, err := f.inv.ByCode(f.ctx, member, "NOPE00"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown code: %v", err)
	}
}

func TestListAddresses(t *testing.T) {
	f := newFixture(t)
	other := f.must(f.inv.CreateAddress(f.ctx, stranger, "Dacha"))
	f.join(other.ID, member, domain.StatusPending)
	list, err := f.inv.ListAddresses(f.ctx, member)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if list[0].Address.Name != "Dacha" || list[0].Status != domain.StatusPending || list[1].Role != domain.RoleMember {
		t.Fatalf("list = %+v", list)
	}
}
