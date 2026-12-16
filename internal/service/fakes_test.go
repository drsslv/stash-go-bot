package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

type fakeUser struct {
	tgID int64
	name string
}

// fakeStore is an in-memory implementation of InventoryRepo and MembershipRepo.
type fakeStore struct {
	nextID  int64
	locs    map[int64]domain.Location
	items   map[int64]domain.Item
	members map[[2]int64]domain.Member // key: address, user
	invites map[string]domain.Invite
	users   map[int64]fakeUser
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		locs:    map[int64]domain.Location{},
		items:   map[int64]domain.Item{},
		members: map[[2]int64]domain.Member{},
		invites: map[string]domain.Invite{},
		users:   map[int64]fakeUser{},
	}
}

func (f *fakeStore) id() int64 { f.nextID++; return f.nextID }

// ---- InventoryRepo ----

func (f *fakeStore) CreateLocation(_ context.Context, l domain.Location) (domain.Location, error) {
	for _, x := range f.locs {
		if x.Code == l.Code {
			return domain.Location{}, domain.ErrDuplicateCode
		}
	}
	l.ID = f.id()
	if l.Kind == domain.KindAddress {
		l.AddressID = l.ID
	}
	l.CreatedAt = time.Now()
	f.locs[l.ID] = l
	return l, nil
}

func (f *fakeStore) GetLocation(_ context.Context, id int64) (domain.Location, error) {
	l, ok := f.locs[id]
	if !ok {
		return domain.Location{}, domain.ErrNotFound
	}
	return l, nil
}

func (f *fakeStore) GetLocationByCode(_ context.Context, code string) (domain.Location, error) {
	for _, l := range f.locs {
		if l.Code == code {
			return l, nil
		}
	}
	return domain.Location{}, domain.ErrNotFound
}

func (f *fakeStore) Path(_ context.Context, id int64) ([]domain.Location, error) {
	var path []domain.Location
	for cur, ok := f.locs[id]; ok; {
		path = append(path, cur)
		if cur.ParentID == nil {
			break
		}
		cur, ok = f.locs[*cur.ParentID]
	}
	if len(path) == 0 {
		return nil, domain.ErrNotFound
	}
	slices.Reverse(path)
	return path, nil
}

func (f *fakeStore) children(id int64) []domain.Location {
	var out []domain.Location
	for _, l := range f.locs {
		if l.ParentID != nil && *l.ParentID == id {
			out = append(out, l)
		}
	}
	return out
}

func (f *fakeStore) itemsIn(id int64) []domain.Item {
	var out []domain.Item
	for _, it := range f.items {
		if it.LocationID == id {
			out = append(out, it)
		}
	}
	return out
}

func (f *fakeStore) Entries(_ context.Context, locationID int64) ([]domain.Entry, error) {
	var out []domain.Entry
	// deliberately unordered: the service is responsible for ordering
	for _, it := range f.itemsIn(locationID) {
		out = append(out, domain.Entry{Item: &it})
	}
	for _, l := range f.children(locationID) {
		out = append(out, domain.Entry{Location: &l, Locations: len(f.children(l.ID)), Items: len(f.itemsIn(l.ID))})
	}
	return out, nil
}

func (f *fakeStore) CountContents(_ context.Context, locationID int64) (int, int, error) {
	return len(f.children(locationID)), len(f.itemsIn(locationID)), nil
}

func (f *fakeStore) RenameLocation(_ context.Context, id int64, name string) error {
	l, ok := f.locs[id]
	if !ok {
		return domain.ErrNotFound
	}
	l.Name = name
	f.locs[id] = l
	return nil
}

func (f *fakeStore) DeleteLocation(_ context.Context, id int64) error {
	l, ok := f.locs[id]
	if !ok {
		return domain.ErrNotFound
	}
	if len(f.children(id)) > 0 || len(f.itemsIn(id)) > 0 {
		return fmt.Errorf("fake: FK violation deleting %d", id)
	}
	if l.Kind == domain.KindAddress {
		for k := range f.members {
			if k[0] == id {
				delete(f.members, k)
			}
		}
		for t, inv := range f.invites {
			if inv.AddressID == id {
				delete(f.invites, t)
			}
		}
	}
	delete(f.locs, id)
	return nil
}

func (f *fakeStore) IsDescendant(_ context.Context, ancestorID, id int64) (bool, error) {
	for cur, ok := f.locs[id]; ok; {
		if cur.ID == ancestorID {
			return true, nil
		}
		if cur.ParentID == nil {
			return false, nil
		}
		cur, ok = f.locs[*cur.ParentID]
	}
	return false, nil
}

func (f *fakeStore) MoveLocation(_ context.Context, id, newParentID, newAddressID int64) error {
	l, ok := f.locs[id]
	if !ok {
		return domain.ErrNotFound
	}
	l.ParentID = &newParentID
	f.locs[id] = l
	var rewrite func(int64)
	rewrite = func(lid int64) {
		x := f.locs[lid]
		x.AddressID = newAddressID
		f.locs[lid] = x
		for _, it := range f.itemsIn(lid) {
			it.AddressID = newAddressID
			f.items[it.ID] = it
		}
		for _, c := range f.children(lid) {
			rewrite(c.ID)
		}
	}
	rewrite(id)
	return nil
}

func (f *fakeStore) CreateItem(_ context.Context, it domain.Item) (domain.Item, error) {
	it.ID = f.id()
	it.CreatedAt, it.UpdatedAt = time.Now(), time.Now()
	f.items[it.ID] = it
	return it, nil
}

func (f *fakeStore) GetItem(_ context.Context, id int64) (domain.Item, error) {
	it, ok := f.items[id]
	if !ok {
		return domain.Item{}, domain.ErrNotFound
	}
	return it, nil
}

func (f *fakeStore) UpdateItem(_ context.Context, it domain.Item) error {
	old, ok := f.items[it.ID]
	if !ok {
		return domain.ErrNotFound
	}
	old.Name, old.Description, old.Wrapped = it.Name, it.Description, it.Wrapped
	f.items[it.ID] = old
	return nil
}

func (f *fakeStore) MoveItem(_ context.Context, id, locationID, addressID int64) error {
	it, ok := f.items[id]
	if !ok {
		return domain.ErrNotFound
	}
	it.LocationID, it.AddressID = locationID, addressID
	f.items[id] = it
	return nil
}

func (f *fakeStore) DeleteItem(_ context.Context, id int64) error {
	if _, ok := f.items[id]; !ok {
		return domain.ErrNotFound
	}
	delete(f.items, id)
	return nil
}

func (f *fakeStore) SearchItems(_ context.Context, addressIDs []int64, q string, limit int) ([]domain.Item, int, error) {
	q = strings.ToLower(q)
	var byName, byDesc []domain.Item
	for _, it := range f.items {
		if !slices.Contains(addressIDs, it.AddressID) {
			continue
		}
		switch {
		case strings.Contains(strings.ToLower(it.Name), q):
			byName = append(byName, it)
		case it.Description != nil && strings.Contains(strings.ToLower(*it.Description), q):
			byDesc = append(byDesc, it)
		}
	}
	byNameFn := func(a, b domain.Item) int { return cmp.Compare(a.Name, b.Name) }
	slices.SortFunc(byName, byNameFn)
	slices.SortFunc(byDesc, byNameFn)
	all := append(byName, byDesc...)
	return all[:min(limit, len(all))], len(all), nil
}

func (f *fakeStore) ListAddresses(_ context.Context, userID int64) ([]domain.AddressSummary, error) {
	var out []domain.AddressSummary
	for k, m := range f.members {
		if k[1] == userID {
			out = append(out, domain.AddressSummary{Address: f.locs[k[0]], Role: m.Role, Status: m.Status})
		}
	}
	slices.SortFunc(out, func(a, b domain.AddressSummary) int { return cmp.Compare(a.Address.Name, b.Address.Name) })
	return out, nil
}

// ---- MembershipRepo ----

func (f *fakeStore) GetMember(_ context.Context, addressID, userID int64) (domain.Member, error) {
	m, ok := f.members[[2]int64{addressID, userID}]
	if !ok {
		return domain.Member{}, domain.ErrNotFound
	}
	return m, nil
}

func (f *fakeStore) AddMember(_ context.Context, m domain.Member) error {
	f.members[[2]int64{m.AddressID, m.UserID}] = m
	return nil
}

func (f *fakeStore) SetStatus(_ context.Context, addressID, userID int64, st domain.Status) error {
	k := [2]int64{addressID, userID}
	m, ok := f.members[k]
	if !ok {
		return domain.ErrNotFound
	}
	m.Status = st
	f.members[k] = m
	return nil
}

func (f *fakeStore) RemoveMember(_ context.Context, addressID, userID int64) error {
	k := [2]int64{addressID, userID}
	if _, ok := f.members[k]; !ok {
		return domain.ErrNotFound
	}
	delete(f.members, k)
	return nil
}

func (f *fakeStore) info(m domain.Member) domain.MemberInfo {
	u, ok := f.users[m.UserID]
	if !ok {
		u = fakeUser{tgID: 1000 + m.UserID, name: fmt.Sprintf("user%d", m.UserID)}
	}
	return domain.MemberInfo{Member: m, TgID: u.tgID, DisplayName: u.name}
}

func memberRank(m domain.Member) int {
	switch {
	case m.Role == domain.RoleOwner:
		return 0
	case m.Status == domain.StatusApproved:
		return 1
	}
	return 2
}

func (f *fakeStore) ListMembers(_ context.Context, addressID int64) ([]domain.MemberInfo, error) {
	var out []domain.MemberInfo
	for k, m := range f.members {
		if k[0] == addressID {
			out = append(out, f.info(m))
		}
	}
	slices.SortFunc(out, func(a, b domain.MemberInfo) int {
		return cmp.Or(cmp.Compare(memberRank(a.Member), memberRank(b.Member)), cmp.Compare(a.DisplayName, b.DisplayName))
	})
	return out, nil
}

func (f *fakeStore) MemberInfo(ctx context.Context, addressID, userID int64) (domain.MemberInfo, error) {
	m, err := f.GetMember(ctx, addressID, userID)
	if err != nil {
		return domain.MemberInfo{}, err
	}
	return f.info(m), nil
}

func (f *fakeStore) Owner(_ context.Context, addressID int64) (domain.MemberInfo, error) {
	for k, m := range f.members {
		if k[0] == addressID && m.Role == domain.RoleOwner {
			return f.info(m), nil
		}
	}
	return domain.MemberInfo{}, domain.ErrNotFound
}

func (f *fakeStore) CreateInvite(_ context.Context, inv domain.Invite) error {
	f.invites[inv.Token] = inv
	return nil
}

func (f *fakeStore) GetInvite(_ context.Context, token string) (domain.Invite, error) {
	inv, ok := f.invites[token]
	if !ok {
		return domain.Invite{}, domain.ErrNotFound
	}
	return inv, nil
}
