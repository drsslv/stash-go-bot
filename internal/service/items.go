package service

import (
	"context"
	"strings"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

const searchLimit = 10

// ItemUpdate holds optional changes; nil fields are left as they are.
// An empty (after trimming) Description clears it.
type ItemUpdate struct {
	Name        *string
	Description *string
	Wrapped     *bool
}

// item loads an item and checks the actor is an approved member of its address.
func (s *InventoryService) item(ctx context.Context, actor, id int64) (domain.Item, domain.Role, error) {
	it, err := s.repo.GetItem(ctx, id)
	if err != nil {
		return domain.Item{}, "", err
	}
	r, err := s.role(ctx, actor, it.AddressID)
	return it, r, err
}

func (s *InventoryService) AddItem(ctx context.Context, actor, locationID int64, name string) (domain.Item, error) {
	l, _, err := s.location(ctx, actor, locationID)
	if err != nil {
		return domain.Item{}, err
	}
	if !l.Kind.HoldsItems() {
		return domain.Item{}, domain.ErrInvalidNesting
	}
	name, err = domain.NormalizeName(name)
	if err != nil {
		return domain.Item{}, err
	}
	return s.repo.CreateItem(ctx, domain.Item{LocationID: l.ID, AddressID: l.AddressID, Name: name, CreatedBy: actor})
}

func (s *InventoryService) Item(ctx context.Context, actor, id int64) (domain.ItemView, error) {
	it, r, err := s.item(ctx, actor, id)
	if err != nil {
		return domain.ItemView{}, err
	}
	path, err := s.repo.Path(ctx, it.LocationID)
	if err != nil {
		return domain.ItemView{}, err
	}
	return domain.ItemView{Item: it, Path: path, Role: r}, nil
}

func (s *InventoryService) UpdateItem(ctx context.Context, actor, id int64, u ItemUpdate) error {
	it, _, err := s.item(ctx, actor, id)
	if err != nil {
		return err
	}
	if u.Name != nil {
		if it.Name, err = domain.NormalizeName(*u.Name); err != nil {
			return err
		}
	}
	if u.Description != nil {
		it.Description = nil
		if d := strings.TrimSpace(*u.Description); d != "" {
			it.Description = &d
		}
	}
	if u.Wrapped != nil {
		it.Wrapped = *u.Wrapped
	}
	return s.repo.UpdateItem(ctx, it)
}

// MoveItem moves an item into targetLocationID; the actor must be an approved member of both addresses.
func (s *InventoryService) MoveItem(ctx context.Context, actor, id, targetLocationID int64) error {
	it, _, err := s.item(ctx, actor, id)
	if err != nil {
		return err
	}
	target, _, err := s.location(ctx, actor, targetLocationID)
	if err != nil {
		return err
	}
	if !target.Kind.HoldsItems() {
		return domain.ErrInvalidNesting
	}
	return s.repo.MoveItem(ctx, it.ID, target.ID, target.AddressID)
}

func (s *InventoryService) DeleteItem(ctx context.Context, actor, id int64) error {
	it, _, err := s.item(ctx, actor, id)
	if err != nil {
		return err
	}
	return s.repo.DeleteItem(ctx, it.ID)
}

// MoveLocation re-parents a location with everything inside it. Within one address any
// approved member may do it; across addresses the actor must own both.
func (s *InventoryService) MoveLocation(ctx context.Context, actor, id, targetParentID int64) error {
	l, srcRole, err := s.location(ctx, actor, id)
	if err != nil {
		return err
	}
	if l.Kind == domain.KindAddress {
		return domain.ErrInvalidNesting
	}
	target, dstRole, err := s.location(ctx, actor, targetParentID)
	if err != nil {
		return err
	}
	inside, err := s.repo.IsDescendant(ctx, l.ID, target.ID)
	if err != nil {
		return err
	}
	if inside {
		return domain.ErrCycle
	}
	if !domain.CanContain(target.Kind, l.Kind) {
		return domain.ErrInvalidNesting
	}
	if target.AddressID != l.AddressID && (srcRole != domain.RoleOwner || dstRole != domain.RoleOwner) {
		return domain.ErrForbidden
	}
	return s.repo.MoveLocation(ctx, l.ID, target.ID, target.AddressID)
}

// Search finds items whose name or description contains q, across the actor's approved addresses.
func (s *InventoryService) Search(ctx context.Context, actor int64, q string) (domain.SearchResult, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return domain.SearchResult{}, domain.ErrEmptyQuery
	}
	addrs, err := s.repo.ListAddresses(ctx, actor)
	if err != nil {
		return domain.SearchResult{}, err
	}
	var ids []int64
	for _, a := range addrs {
		if a.Status == domain.StatusApproved {
			ids = append(ids, a.Address.ID)
		}
	}
	if len(ids) == 0 {
		return domain.SearchResult{}, nil
	}
	items, total, err := s.repo.SearchItems(ctx, ids, q, searchLimit)
	if err != nil {
		return domain.SearchResult{}, err
	}
	res := domain.SearchResult{Total: total, Hits: make([]domain.SearchHit, 0, len(items))}
	for _, it := range items {
		path, err := s.repo.Path(ctx, it.LocationID)
		if err != nil {
			return domain.SearchResult{}, err
		}
		res.Hits = append(res.Hits, domain.SearchHit{Item: it, Path: path})
	}
	return res, nil
}
