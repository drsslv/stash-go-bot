package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

type InventoryRepo interface {
	// CreateLocation inserts l; for KindAddress it sets AddressID to the new ID.
	// Returns domain.ErrDuplicateCode when l.Code is taken.
	CreateLocation(ctx context.Context, l domain.Location) (domain.Location, error)
	GetLocation(ctx context.Context, id int64) (domain.Location, error) // domain.ErrNotFound
	GetLocationByCode(ctx context.Context, code string) (domain.Location, error)
	Path(ctx context.Context, id int64) ([]domain.Location, error) // root first
	Entries(ctx context.Context, locationID int64) ([]domain.Entry, error)
	CountContents(ctx context.Context, locationID int64) (locations, items int, err error)
	RenameLocation(ctx context.Context, id int64, name string) error
	// DeleteLocation deletes an empty location; for an address also its members and invites.
	DeleteLocation(ctx context.Context, id int64) error
	// IsDescendant reports whether id is ancestorID or lies below it.
	IsDescendant(ctx context.Context, ancestorID, id int64) (bool, error)
	// MoveLocation re-parents id and rewrites address_id on its subtree and their items, in one transaction.
	MoveLocation(ctx context.Context, id, newParentID, newAddressID int64) error

	CreateItem(ctx context.Context, it domain.Item) (domain.Item, error)
	GetItem(ctx context.Context, id int64) (domain.Item, error)
	UpdateItem(ctx context.Context, it domain.Item) error // name, description, wrapped
	MoveItem(ctx context.Context, id, locationID, addressID int64) error
	DeleteItem(ctx context.Context, id int64) error
	SearchItems(ctx context.Context, addressIDs []int64, q string, limit int) ([]domain.Item, int, error)
	ListAddresses(ctx context.Context, userID int64) ([]domain.AddressSummary, error) // includes pending
}

const codeAttempts = 5

type InventoryService struct {
	repo    InventoryRepo
	members MembershipRepo
}

func NewInventoryService(r InventoryRepo, m MembershipRepo) *InventoryService {
	return &InventoryService{repo: r, members: m}
}

// role returns the actor's role in the address, or ErrForbidden unless they are an approved member.
func (s *InventoryService) role(ctx context.Context, actor, addressID int64) (domain.Role, error) {
	m, err := s.members.GetMember(ctx, addressID, actor)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && m.Status != domain.StatusApproved) {
		return "", domain.ErrForbidden
	}
	if err != nil {
		return "", err
	}
	return m.Role, nil
}

// location loads a location and checks the actor may access it.
func (s *InventoryService) location(ctx context.Context, actor, id int64) (domain.Location, domain.Role, error) {
	l, err := s.repo.GetLocation(ctx, id)
	if err != nil {
		return domain.Location{}, "", err
	}
	r, err := s.role(ctx, actor, l.AddressID)
	return l, r, err
}

func (s *InventoryService) createWithCode(ctx context.Context, l domain.Location) (domain.Location, error) {
	for range codeAttempts {
		l.Code = codeGen()
		created, err := s.repo.CreateLocation(ctx, l)
		if errors.Is(err, domain.ErrDuplicateCode) {
			continue
		}
		return created, err
	}
	return domain.Location{}, domain.ErrDuplicateCode
}

func (s *InventoryService) CreateAddress(ctx context.Context, actor int64, name string) (domain.Location, error) {
	name, err := domain.NormalizeName(name)
	if err != nil {
		return domain.Location{}, err
	}
	a, err := s.createWithCode(ctx, domain.Location{Kind: domain.KindAddress, Name: name, CreatedBy: actor})
	if err != nil {
		return domain.Location{}, err
	}
	err = s.members.AddMember(ctx, domain.Member{AddressID: a.ID, UserID: actor, Role: domain.RoleOwner, Status: domain.StatusApproved})
	if err != nil {
		return domain.Location{}, fmt.Errorf("add owner: %w", err)
	}
	return a, nil
}

func (s *InventoryService) CreateLocation(ctx context.Context, actor, parentID int64, kind domain.Kind, name string) (domain.Location, error) {
	parent, _, err := s.location(ctx, actor, parentID)
	if err != nil {
		return domain.Location{}, err
	}
	if !domain.CanContain(parent.Kind, kind) {
		return domain.Location{}, domain.ErrInvalidNesting
	}
	name, err = domain.NormalizeName(name)
	if err != nil {
		return domain.Location{}, err
	}
	return s.createWithCode(ctx, domain.Location{
		ParentID:  &parent.ID,
		AddressID: parent.AddressID,
		Kind:      kind,
		Name:      name,
		CreatedBy: actor,
	})
}

func (s *InventoryService) View(ctx context.Context, actor, locationID int64) (domain.LocationView, error) {
	l, r, err := s.location(ctx, actor, locationID)
	if err != nil {
		return domain.LocationView{}, err
	}
	return s.view(ctx, l, r)
}

func (s *InventoryService) view(ctx context.Context, l domain.Location, r domain.Role) (domain.LocationView, error) {
	path, err := s.repo.Path(ctx, l.ID)
	if err != nil {
		return domain.LocationView{}, err
	}
	entries, err := s.repo.Entries(ctx, l.ID)
	if err != nil {
		return domain.LocationView{}, err
	}
	slices.SortStableFunc(entries, compareEntries)
	return domain.LocationView{Location: l, Path: path, Entries: entries, Role: r}, nil
}

// compareEntries orders locations before items, each by case-insensitive name.
func compareEntries(a, b domain.Entry) int {
	if (a.Location == nil) != (b.Location == nil) {
		if a.Location != nil {
			return -1
		}
		return 1
	}
	return cmp.Compare(strings.ToLower(entryName(a)), strings.ToLower(entryName(b)))
}

func entryName(e domain.Entry) string {
	if e.Location != nil {
		return e.Location.Name
	}
	return e.Item.Name
}

func (s *InventoryService) ByCode(ctx context.Context, actor int64, code string) (domain.LocationView, error) {
	l, err := s.repo.GetLocationByCode(ctx, strings.ToUpper(strings.TrimSpace(code)))
	if err != nil {
		return domain.LocationView{}, err
	}
	r, err := s.role(ctx, actor, l.AddressID)
	if err != nil {
		return domain.LocationView{}, err
	}
	return s.view(ctx, l, r)
}

// editable loads a location the actor may modify: any approved member, except that
// an address itself may only be changed by its owner.
func (s *InventoryService) editable(ctx context.Context, actor, id int64) (domain.Location, error) {
	l, r, err := s.location(ctx, actor, id)
	if err != nil {
		return domain.Location{}, err
	}
	if l.Kind == domain.KindAddress && r != domain.RoleOwner {
		return domain.Location{}, domain.ErrForbidden
	}
	return l, nil
}

func (s *InventoryService) RenameLocation(ctx context.Context, actor, id int64, name string) error {
	l, err := s.editable(ctx, actor, id)
	if err != nil {
		return err
	}
	name, err = domain.NormalizeName(name)
	if err != nil {
		return err
	}
	return s.repo.RenameLocation(ctx, l.ID, name)
}

func (s *InventoryService) DeleteLocation(ctx context.Context, actor, id int64) error {
	l, err := s.editable(ctx, actor, id)
	if err != nil {
		return err
	}
	locs, items, err := s.repo.CountContents(ctx, l.ID)
	if err != nil {
		return err
	}
	if locs > 0 || items > 0 {
		return &domain.NotEmptyError{Locations: locs, Items: items}
	}
	return s.repo.DeleteLocation(ctx, l.ID)
}

func (s *InventoryService) ListAddresses(ctx context.Context, actor int64) ([]domain.AddressSummary, error) {
	return s.repo.ListAddresses(ctx, actor)
}
