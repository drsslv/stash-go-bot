package views

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tg "github.com/NicoNex/echotron/v3"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

func loc(id int64, parent *domain.Location, kind domain.Kind, name string) domain.Location {
	l := domain.Location{ID: id, Kind: kind, Name: name, Code: fmt.Sprintf("C%05d", id)}
	if parent != nil {
		l.ParentID, l.AddressID = &parent.ID, parent.AddressID
	} else {
		l.AddressID = id
	}
	return l
}

var (
	home  = loc(1, nil, domain.KindAddress, "Home")
	base  = loc(2, &home, domain.KindBasement, "Basement 3")
	shelf = loc(3, &base, domain.KindShelf, "Row B")
	box   = loc(4, &shelf, domain.KindContainer, "Box 12")
)

func buttons(kb tg.InlineKeyboardMarkup) []tg.InlineKeyboardButton {
	var out []tg.InlineKeyboardButton
	for _, row := range kb.InlineKeyboard {
		out = append(out, row...)
	}
	return out
}

func callbacks(kb tg.InlineKeyboardMarkup) []string {
	var out []string
	for _, b := range buttons(kb) {
		out = append(out, b.CallbackData)
	}
	return out
}

func hasText(kb tg.InlineKeyboardMarkup, sub string) bool {
	for _, b := range buttons(kb) {
		if strings.Contains(b.Text, sub) {
			return true
		}
	}
	return false
}

func TestPathString(t *testing.T) {
	if got := PathString([]domain.Location{home, base, shelf}); got != "Home › Basement 3 › Row B" {
		t.Fatalf("PathString = %q", got)
	}
}

// viewWithEntries returns a view of the shelf with 5 containers followed by n-5 items.
func viewWithEntries(n int) domain.LocationView {
	v := domain.LocationView{Location: shelf, Path: []domain.Location{home, base, shelf}, Role: domain.RoleMember}
	for i := range n {
		if i < 5 {
			l := loc(int64(100+i), &shelf, domain.KindContainer, fmt.Sprintf("Box %02d", i))
			v.Entries = append(v.Entries, domain.Entry{Location: &l, Items: 2})
		} else {
			it := domain.Item{ID: int64(200 + i), Name: fmt.Sprintf("Item %02d", i)}
			v.Entries = append(v.Entries, domain.Entry{Item: &it})
		}
	}
	return v
}

// entryCallbacks returns the callbacks pointing at the view's entries (not navigation/actions).
func entryCallbacks(v domain.LocationView, kb tg.InlineKeyboardMarkup) []string {
	want := map[string]bool{}
	for _, e := range v.Entries {
		if e.Location != nil {
			want[fmt.Sprintf("nav:%d", e.Location.ID)] = true
		} else {
			want[fmt.Sprintf("itm:%d", e.Item.ID)] = true
		}
	}
	var out []string
	for _, c := range callbacks(kb) {
		if want[c] {
			out = append(out, c)
		}
	}
	return out
}

func TestLocationViewPagination(t *testing.T) {
	v := viewWithEntries(23)
	_, kb := Location(v, 0, nil)
	cbs := callbacks(kb)
	if n := len(entryCallbacks(v, kb)); n != 10 {
		t.Fatalf("page 0: %d entry buttons, want 10", n)
	}
	if !slices.Contains(cbs, "nav:3:1") || slices.Contains(cbs, "nav:3:-1") {
		t.Fatalf("page 0 nav = %v", cbs)
	}
	_, kb = Location(v, 2, nil)
	cbs = callbacks(kb)
	if n := len(entryCallbacks(v, kb)); n != 3 {
		t.Fatalf("page 2: %d entry buttons, want 3", n)
	}
	if !slices.Contains(cbs, "nav:3:1") || slices.Contains(cbs, "nav:3:3") {
		t.Fatalf("page 2 nav = %v", cbs)
	}
	_, kb = Location(v, 99, nil) // out of range clamps to the last page
	if n := len(entryCallbacks(v, kb)); n != 3 {
		t.Fatalf("page 99: %d entry buttons, want 3", n)
	}
	_, kb = Location(viewWithEntries(4), 0, nil)
	for _, c := range callbacks(kb) {
		if strings.HasPrefix(c, "nav:3:") {
			t.Fatalf("single page must not paginate: %v", callbacks(kb))
		}
	}
}

func TestLocationViewText(t *testing.T) {
	v := viewWithEntries(7)
	text, kb := Location(v, 0, nil)
	for _, want := range []string{"Home › Basement 3 › Row B", "#" + shelf.Code, "5 places", "2 items"} {
		if !strings.Contains(text, want) {
			t.Errorf("text %q missing %q", text, want)
		}
	}
	if !hasText(kb, "Box 00 (2)") {
		t.Errorf("location entry should show its content count: %v", buttons(kb))
	}
}

func TestLocationViewActionsByKind(t *testing.T) {
	ownerHome := domain.LocationView{Location: home, Path: []domain.Location{home}, Role: domain.RoleOwner}
	_, kb := Location(ownerHome, 0, nil)
	cbs := callbacks(kb)
	for _, want := range []string{"al:1:b", "mb:1", "rn:1", "dl:1", "adr"} {
		if !slices.Contains(cbs, want) {
			t.Errorf("address (owner) missing %s: %v", want, cbs)
		}
	}
	for _, not := range []string{"ai:1", "ml:1"} {
		if slices.Contains(cbs, not) {
			t.Errorf("address must not offer %s", not)
		}
	}

	memberHome := ownerHome
	memberHome.Role = domain.RoleMember
	_, kb = Location(memberHome, 0, nil)
	cbs = callbacks(kb)
	if slices.Contains(cbs, "rn:1") || slices.Contains(cbs, "dl:1") || !slices.Contains(cbs, "mb:1") {
		t.Errorf("address (member) actions = %v", cbs)
	}

	boxView := domain.LocationView{Location: box, Path: []domain.Location{home, base, shelf, box}, Role: domain.RoleMember}
	_, kb = Location(boxView, 0, nil)
	cbs = callbacks(kb)
	for _, want := range []string{"ai:4", "al:4:c", "rn:4", "ml:4", "dl:4", "nav:3"} {
		if !slices.Contains(cbs, want) {
			t.Errorf("container missing %s: %v", want, cbs)
		}
	}
	if slices.Contains(cbs, "mb:4") || slices.Contains(cbs, "al:4:s") {
		t.Errorf("container offers members or shelves: %v", cbs)
	}

	baseView := domain.LocationView{Location: base, Path: []domain.Location{home, base}, Role: domain.RoleMember}
	_, kb = Location(baseView, 0, nil)
	cbs = callbacks(kb)
	if !slices.Contains(cbs, "al:2:s") || !slices.Contains(cbs, "al:2:c") || !slices.Contains(cbs, "ai:2") {
		t.Errorf("basement actions = %v", cbs)
	}
}

func TestLocationViewMoving(t *testing.T) {
	boxView := domain.LocationView{Location: box, Path: []domain.Location{home, base, shelf, box}, Role: domain.RoleMember}
	text, kb := Location(boxView, 0, &Moving{ItemID: 9, Name: "Lamp"})
	cbs := callbacks(kb)
	if !slices.Contains(cbs, "put:4") || !slices.Contains(cbs, "mx") || slices.Contains(cbs, "dl:4") || slices.Contains(cbs, "ai:4") {
		t.Fatalf("moving actions = %v", cbs)
	}
	if !strings.Contains(text, "Lamp") {
		t.Errorf("text should say what is being moved: %q", text)
	}
	if !slices.Contains(cbs, "nav:3") {
		t.Errorf("back navigation must stay available while moving: %v", cbs)
	}

	homeView := domain.LocationView{Location: home, Path: []domain.Location{home}, Role: domain.RoleOwner}
	_, kb = Location(homeView, 0, &Moving{ItemID: 9, Name: "Lamp"})
	if slices.Contains(callbacks(kb), "put:1") {
		t.Error("items cannot be put directly into an address")
	}
	_, kb = Location(boxView, 0, &Moving{LocationID: 4, Name: "Box 12"})
	if slices.Contains(callbacks(kb), "put:4") {
		t.Error("a location cannot be put into itself")
	}
}

func TestItemView(t *testing.T) {
	desc := "for the tree"
	v := domain.ItemView{
		Item: domain.Item{ID: 7, LocationID: box.ID, Name: "Lamp", Description: &desc, Wrapped: true},
		Path: []domain.Location{home, base, shelf, box},
	}
	text, kb := Item(v)
	for _, want := range []string{"Lamp", "Home › Basement 3 › Row B › Box 12", "#" + box.Code, desc} {
		if !strings.Contains(text, want) {
			t.Errorf("text %q missing %q", text, want)
		}
	}
	cbs := callbacks(kb)
	for _, want := range []string{"ie:7:n", "ie:7:d", "ie:7:w", "mi:7", "di:7", "nav:4"} {
		if !slices.Contains(cbs, want) {
			t.Errorf("item missing %s: %v", want, cbs)
		}
	}
}

func TestSearchView(t *testing.T) {
	r := domain.SearchResult{Total: 15}
	for i := range 10 {
		r.Hits = append(r.Hits, domain.SearchHit{
			Item: domain.Item{ID: int64(i), LocationID: box.ID, Name: fmt.Sprintf("Light %d", i)},
			Path: []domain.Location{home, base, shelf, box},
		})
	}
	r.Hits[9].Path = []domain.Location{home, base, shelf}
	r.Hits[9].Item.LocationID = shelf.ID

	text, kb := Search("light", r)
	for _, want := range []string{"Light 0", "Home › Basement 3 › Row B › Box 12", "#" + box.Code, "and 5 more"} {
		if !strings.Contains(text, want) {
			t.Errorf("text missing %q", want)
		}
	}
	if cbs := callbacks(kb); !slices.Equal(cbs, []string{"nav:4", "nav:3"}) {
		t.Fatalf("open buttons = %v, want one per distinct location", cbs)
	}

	text, kb = Search("xyz", domain.SearchResult{})
	if !strings.Contains(text, "Nothing found for “xyz”") || len(buttons(kb)) != 0 {
		t.Fatalf("empty search = %q, %v", text, buttons(kb))
	}
}

func TestAddressesView(t *testing.T) {
	list := []domain.AddressSummary{
		{Address: loc(5, nil, domain.KindAddress, "Dacha"), Role: domain.RoleMember, Status: domain.StatusPending},
		{Address: home, Role: domain.RoleOwner, Status: domain.StatusApproved},
	}
	text, kb := Addresses(list)
	cbs := callbacks(kb)
	if !slices.Contains(cbs, "nav:1") || slices.Contains(cbs, "nav:5") || !slices.Contains(cbs, "na") {
		t.Fatalf("buttons = %v", cbs)
	}
	if !strings.Contains(text, "Dacha") {
		t.Errorf("pending address should be listed in text: %q", text)
	}
	text, kb = Addresses(nil)
	if !slices.Equal(callbacks(kb), []string{"na"}) || text == "" {
		t.Fatalf("empty = %q %v", text, callbacks(kb))
	}
}

func member(user int64, role domain.Role, st domain.Status, name string) domain.MemberInfo {
	return domain.MemberInfo{Member: domain.Member{AddressID: 1, UserID: user, Role: role, Status: st}, DisplayName: name}
}

func TestMembersView(t *testing.T) {
	ms := []domain.MemberInfo{
		member(10, domain.RoleOwner, domain.StatusApproved, "@olga"),
		member(11, domain.RoleMember, domain.StatusApproved, "@anna"),
		member(12, domain.RoleMember, domain.StatusPending, "Petr"),
	}
	text, kb := Members(1, 10, ms, true)
	for _, n := range []string{"@olga", "@anna", "Petr"} {
		if !strings.Contains(text, n) {
			t.Errorf("text missing %s", n)
		}
	}
	cbs := callbacks(kb)
	for _, want := range []string{"ap:1:12", "dn:1:12", "rm:1:11", "iv:1", "nav:1"} {
		if !slices.Contains(cbs, want) {
			t.Errorf("owner view missing %s: %v", want, cbs)
		}
	}
	if slices.Contains(cbs, "rm:1:10") || slices.Contains(cbs, "lv:1") {
		t.Errorf("owner can neither remove nor leave themselves: %v", cbs)
	}

	_, kb = Members(1, 11, ms, false)
	if cbs := callbacks(kb); !slices.Equal(cbs, []string{"lv:1", "nav:1"}) {
		t.Fatalf("member view = %v", cbs)
	}
}

func TestJoinRequestView(t *testing.T) {
	r := domain.JoinRequest{AddressID: 1, AddressName: "Home", Requester: member(12, domain.RoleMember, domain.StatusPending, "Petr")}
	text, kb := JoinRequest(r)
	if !strings.Contains(text, "Petr") || !strings.Contains(text, "Home") {
		t.Errorf("text = %q", text)
	}
	if cbs := callbacks(kb); !slices.Equal(cbs, []string{"ap:1:12", "dn:1:12"}) {
		t.Fatalf("buttons = %v", cbs)
	}
}
