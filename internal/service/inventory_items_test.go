package service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

func ptr[T any](v T) *T { return &v }

// tree builds Home › Basement › Row B › Box and returns them.
func (f *fixture) tree() (basement, shelf, box domain.Location) {
	basement = f.loc(f.home, domain.KindBasement, "Basement")
	shelf = f.loc(basement, domain.KindShelf, "Row B")
	box = f.loc(shelf, domain.KindContainer, "Box")
	return
}

func TestAddItem(t *testing.T) {
	f := newFixture(t)
	b, shelf, box := f.tree()
	if _, err := f.inv.AddItem(f.ctx, owner, f.home.ID, "Lamp"); !errors.Is(err, domain.ErrInvalidNesting) {
		t.Fatalf("item at address: err = %v, want ErrInvalidNesting", err)
	}
	for _, l := range []domain.Location{b, shelf, box} {
		it, err := f.inv.AddItem(f.ctx, member, l.ID, "  Lamp ")
		if err != nil {
			t.Fatalf("add to %s: %v", l.Kind, err)
		}
		if it.Name != "Lamp" || it.LocationID != l.ID || it.AddressID != f.home.ID || it.CreatedBy != member {
			t.Fatalf("item = %+v", it)
		}
	}
	if _, err := f.inv.AddItem(f.ctx, owner, box.ID, ""); !errors.Is(err, domain.ErrInvalidName) {
		t.Errorf("blank: %v", err)
	}
	if _, err := f.inv.AddItem(f.ctx, stranger, box.ID, "x"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("stranger: %v", err)
	}
}

func TestItemView(t *testing.T) {
	f := newFixture(t)
	_, _, box := f.tree()
	it := f.item(box, "Lamp")
	v, err := f.inv.Item(f.ctx, member, it.ID)
	if err != nil || v.Item.ID != it.ID || len(v.Path) != 4 || v.Path[3].ID != box.ID || v.Role != domain.RoleMember {
		t.Fatalf("view = %+v, %v", v, err)
	}
	_ = f.store.DeleteItem(f.ctx, it.ID)
	if _, err := f.inv.Item(f.ctx, member, it.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("deleted item: %v", err)
	}
}

func TestItemForgedID(t *testing.T) {
	f := newFixture(t)
	_, _, box := f.tree()
	it := f.item(box, "Lamp")
	strangerHome := f.must(f.inv.CreateAddress(f.ctx, stranger, "Elsewhere"))
	strangerBase := f.must(f.inv.CreateLocation(f.ctx, stranger, strangerHome.ID, domain.KindBasement, "B"))

	checks := map[string]error{
		"Item":       func() error { _, err := f.inv.Item(f.ctx, stranger, it.ID); return err }(),
		"UpdateItem": f.inv.UpdateItem(f.ctx, stranger, it.ID, ItemUpdate{Name: ptr("x")}),
		"MoveItem":   f.inv.MoveItem(f.ctx, stranger, it.ID, strangerBase.ID),
		"DeleteItem": f.inv.DeleteItem(f.ctx, stranger, it.ID),
	}
	for name, err := range checks {
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s: err = %v, want ErrForbidden", name, err)
		}
	}
	if got := f.store.items[it.ID]; got.Name != "Lamp" || got.LocationID != box.ID {
		t.Fatalf("item changed: %+v", got)
	}
}

func TestUpdateItem(t *testing.T) {
	f := newFixture(t)
	_, _, box := f.tree()
	it := f.item(box, "Lamp")

	err := f.inv.UpdateItem(f.ctx, member, it.ID, ItemUpdate{Description: ptr(" for the tree "), Wrapped: ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	got := f.store.items[it.ID]
	if got.Name != "Lamp" || got.Description == nil || *got.Description != "for the tree" || !got.Wrapped {
		t.Fatalf("after update: %+v", got)
	}
	if err := f.inv.UpdateItem(f.ctx, member, it.ID, ItemUpdate{Description: ptr("")}); err != nil {
		t.Fatal(err)
	}
	if d := f.store.items[it.ID].Description; d != nil {
		t.Fatalf("description = %q, want nil", *d)
	}
	if err := f.inv.UpdateItem(f.ctx, member, it.ID, ItemUpdate{Name: ptr(" ")}); !errors.Is(err, domain.ErrInvalidName) {
		t.Fatalf("blank name: %v", err)
	}
	if err := f.inv.UpdateItem(f.ctx, member, it.ID, ItemUpdate{Name: ptr("Lights")}); err != nil || f.store.items[it.ID].Name != "Lights" {
		t.Fatalf("rename: %v", err)
	}
}

func TestDeleteItem(t *testing.T) {
	f := newFixture(t)
	_, _, box := f.tree()
	it := f.item(box, "Lamp")
	if err := f.inv.DeleteItem(f.ctx, member, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.store.items[it.ID]; ok {
		t.Fatal("item still exists")
	}
}

func TestMoveItemAcrossAddresses(t *testing.T) {
	f := newFixture(t)
	_, _, box := f.tree()
	it := f.item(box, "Lamp")
	dacha := f.must(f.inv.CreateAddress(f.ctx, stranger, "Dacha"))
	dachaBase := f.must(f.inv.CreateLocation(f.ctx, stranger, dacha.ID, domain.KindBasement, "Cellar"))

	if err := f.inv.MoveItem(f.ctx, member, it.ID, dachaBase.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("member of source only: %v", err)
	}
	f.join(dacha.ID, member, domain.StatusApproved)
	if err := f.inv.MoveItem(f.ctx, member, it.ID, dacha.ID); !errors.Is(err, domain.ErrInvalidNesting) {
		t.Fatalf("item into address: %v", err)
	}
	if err := f.inv.MoveItem(f.ctx, member, it.ID, dachaBase.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.store.items[it.ID]; got.LocationID != dachaBase.ID || got.AddressID != dacha.ID {
		t.Fatalf("moved item = %+v", got)
	}
}

func TestMoveLocationCycle(t *testing.T) {
	f := newFixture(t)
	b, shelf, box := f.tree()
	for _, target := range []domain.Location{box, shelf} {
		if err := f.inv.MoveLocation(f.ctx, owner, shelf.ID, target.ID); !errors.Is(err, domain.ErrCycle) {
			t.Errorf("shelf into %s: err = %v, want ErrCycle", target.Name, err)
		}
	}
	if p := f.store.locs[shelf.ID].ParentID; *p != b.ID {
		t.Fatalf("shelf parent changed to %d", *p)
	}
}

func TestMoveLocationNesting(t *testing.T) {
	f := newFixture(t)
	b, shelf, _ := f.tree()
	b2 := f.loc(f.home, domain.KindBasement, "Garage")
	if err := f.inv.MoveLocation(f.ctx, owner, b2.ID, shelf.ID); !errors.Is(err, domain.ErrInvalidNesting) {
		t.Errorf("basement under shelf: %v", err)
	}
	other := f.must(f.inv.CreateAddress(f.ctx, owner, "Other"))
	if err := f.inv.MoveLocation(f.ctx, owner, other.ID, b.ID); !errors.Is(err, domain.ErrInvalidNesting) {
		t.Errorf("moving an address: %v", err)
	}
}

func TestMoveLocationSameAddress(t *testing.T) {
	f := newFixture(t)
	_, shelf, box := f.tree()
	garage := f.loc(f.home, domain.KindBasement, "Garage")
	if err := f.inv.MoveLocation(f.ctx, member, box.ID, garage.ID); err != nil {
		t.Fatal(err)
	}
	if p := *f.store.locs[box.ID].ParentID; p != garage.ID {
		t.Fatalf("box parent = %d, want %d (was under %d)", p, garage.ID, shelf.ID)
	}
}

func TestMoveLocationAcrossAddresses(t *testing.T) {
	f := newFixture(t)
	_, shelf, box := f.tree()
	it1, it2 := f.item(shelf, "Ladder"), f.item(box, "Lamp")

	dacha := f.must(f.inv.CreateAddress(f.ctx, stranger, "Dacha"))
	f.join(dacha.ID, owner, domain.StatusApproved) // owner of Home, only member of Dacha
	cellar := f.must(f.inv.CreateLocation(f.ctx, stranger, dacha.ID, domain.KindBasement, "Cellar"))
	if err := f.inv.MoveLocation(f.ctx, owner, shelf.ID, cellar.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("member of target: %v", err)
	}

	mine := f.must(f.inv.CreateAddress(f.ctx, owner, "Flat"))
	storage := f.must(f.inv.CreateLocation(f.ctx, owner, mine.ID, domain.KindBasement, "Storage"))
	if err := f.inv.MoveLocation(f.ctx, member, shelf.ID, storage.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-owner across addresses: %v", err)
	}
	if err := f.inv.MoveLocation(f.ctx, owner, shelf.ID, storage.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{shelf.ID, box.ID} {
		l := f.store.locs[id]
		if l.AddressID != mine.ID {
			t.Errorf("%s address = %d, want %d", l.Name, l.AddressID, mine.ID)
		}
	}
	if f.store.locs[box.ID].Code != box.Code {
		t.Error("code changed")
	}
	for _, id := range []int64{it1.ID, it2.ID} {
		if got := f.store.items[id].AddressID; got != mine.ID {
			t.Errorf("item %d address = %d, want %d", id, got, mine.ID)
		}
	}
}

func TestSearchScope(t *testing.T) {
	f := newFixture(t)
	_, shelf, box := f.tree()
	f.item(box, "Christmas lights")
	desc := f.item(shelf, "Garland")
	_ = f.inv.UpdateItem(f.ctx, owner, desc.ID, ItemUpdate{Description: ptr("LED lights")})

	dacha := f.must(f.inv.CreateAddress(f.ctx, stranger, "Dacha"))
	f.join(dacha.ID, member, domain.StatusPending)
	cellar := f.must(f.inv.CreateLocation(f.ctx, stranger, dacha.ID, domain.KindBasement, "Cellar"))
	f.item(cellar, "Fairy lights")

	r, err := f.inv.Search(f.ctx, member, " LIGHTS ")
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 2 || len(r.Hits) != 2 {
		t.Fatalf("hits = %+v", r)
	}
	if r.Hits[0].Item.Name != "Christmas lights" || r.Hits[1].Item.Name != "Garland" {
		t.Fatalf("order = %s, %s", r.Hits[0].Item.Name, r.Hits[1].Item.Name)
	}
	if p := r.Hits[0].Path; len(p) != 4 || p[3].ID != box.ID {
		t.Fatalf("path = %+v", p)
	}
	if _, err := f.inv.Search(f.ctx, member, "   "); !errors.Is(err, domain.ErrEmptyQuery) {
		t.Errorf("blank query: %v", err)
	}
	if r, err := f.inv.Search(f.ctx, stranger+10, "lights"); err != nil || r.Total != 0 {
		t.Errorf("user without addresses: %+v, %v", r, err)
	}
}

func TestSearchLimit(t *testing.T) {
	f := newFixture(t)
	_, _, box := f.tree()
	for i := range 15 {
		f.item(box, fmt.Sprintf("Bolt %02d", i))
	}
	r, err := f.inv.Search(f.ctx, owner, "bolt")
	if err != nil || len(r.Hits) != 10 || r.Total != 15 {
		t.Fatalf("hits=%d total=%d err=%v, want 10/15", len(r.Hits), r.Total, err)
	}
}
