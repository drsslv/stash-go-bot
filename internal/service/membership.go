package service

import (
	"context"
	"errors"
	"time"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

const inviteTTL = 7 * 24 * time.Hour

type MembershipRepo interface {
	GetMember(ctx context.Context, addressID, userID int64) (domain.Member, error) // domain.ErrNotFound
	AddMember(ctx context.Context, m domain.Member) error
	SetStatus(ctx context.Context, addressID, userID int64, st domain.Status) error
	RemoveMember(ctx context.Context, addressID, userID int64) error
	ListMembers(ctx context.Context, addressID int64) ([]domain.MemberInfo, error) // owner, approved, pending
	MemberInfo(ctx context.Context, addressID, userID int64) (domain.MemberInfo, error)
	Owner(ctx context.Context, addressID int64) (domain.MemberInfo, error)
	CreateInvite(ctx context.Context, inv domain.Invite) error
	GetInvite(ctx context.Context, token string) (domain.Invite, error) // domain.ErrNotFound
}

// approvedRole returns the actor's role in the address, or ErrForbidden unless they are an approved member.
func approvedRole(ctx context.Context, repo MembershipRepo, actor, addressID int64) (domain.Role, error) {
	m, err := repo.GetMember(ctx, addressID, actor)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && m.Status != domain.StatusApproved) {
		return "", domain.ErrForbidden
	}
	if err != nil {
		return "", err
	}
	return m.Role, nil
}

type MembershipService struct {
	members MembershipRepo
	inv     InventoryRepo
	now     func() time.Time
}

func NewMembershipService(m MembershipRepo, inv InventoryRepo, now func() time.Time) *MembershipService {
	return &MembershipService{members: m, inv: inv, now: now}
}

func (s *MembershipService) requireOwner(ctx context.Context, actor, addressID int64) error {
	r, err := approvedRole(ctx, s.members, actor, addressID)
	if err != nil {
		return err
	}
	if r != domain.RoleOwner {
		return domain.ErrForbidden
	}
	return nil
}

// CreateInvite returns a token for a join link to the address; owner only.
func (s *MembershipService) CreateInvite(ctx context.Context, actor, addressID int64) (string, error) {
	if err := s.requireOwner(ctx, actor, addressID); err != nil {
		return "", err
	}
	inv := domain.Invite{Token: newToken(), AddressID: addressID, CreatedBy: actor, ExpiresAt: s.now().Add(inviteTTL)}
	if err := s.members.CreateInvite(ctx, inv); err != nil {
		return "", err
	}
	return inv.Token, nil
}

// RequestJoin records a pending membership for the actor from an invite token.
func (s *MembershipService) RequestJoin(ctx context.Context, actor int64, token string) (domain.JoinRequest, error) {
	inv, err := s.members.GetInvite(ctx, token)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if s.now().After(inv.ExpiresAt) {
		return domain.JoinRequest{}, domain.ErrInviteExpired
	}
	switch _, err := s.members.GetMember(ctx, inv.AddressID, actor); {
	case err == nil:
		return domain.JoinRequest{}, domain.ErrAlreadyMember
	case !errors.Is(err, domain.ErrNotFound):
		return domain.JoinRequest{}, err
	}
	addr, err := s.inv.GetLocation(ctx, inv.AddressID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	m := domain.Member{AddressID: addr.ID, UserID: actor, Role: domain.RoleMember, Status: domain.StatusPending}
	if err := s.members.AddMember(ctx, m); err != nil {
		return domain.JoinRequest{}, err
	}
	owner, err := s.members.Owner(ctx, addr.ID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	requester, err := s.members.MemberInfo(ctx, addr.ID, actor)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	return domain.JoinRequest{AddressID: addr.ID, AddressName: addr.Name, Owner: owner, Requester: requester}, nil
}

// pending returns the pending request of userID, or ErrNotFound if there is none.
func (s *MembershipService) pending(ctx context.Context, addressID, userID int64) (domain.MemberInfo, error) {
	info, err := s.members.MemberInfo(ctx, addressID, userID)
	if err != nil {
		return domain.MemberInfo{}, err
	}
	if info.Status != domain.StatusPending {
		return domain.MemberInfo{}, domain.ErrNotFound
	}
	return info, nil
}

// Approve accepts a pending request; owner only. Returns the requester.
func (s *MembershipService) Approve(ctx context.Context, actor, addressID, userID int64) (domain.MemberInfo, error) {
	if err := s.requireOwner(ctx, actor, addressID); err != nil {
		return domain.MemberInfo{}, err
	}
	info, err := s.pending(ctx, addressID, userID)
	if err != nil {
		return domain.MemberInfo{}, err
	}
	if err := s.members.SetStatus(ctx, addressID, userID, domain.StatusApproved); err != nil {
		return domain.MemberInfo{}, err
	}
	info.Status = domain.StatusApproved
	return info, nil
}

// Deny rejects a pending request; owner only. Returns the requester.
func (s *MembershipService) Deny(ctx context.Context, actor, addressID, userID int64) (domain.MemberInfo, error) {
	if err := s.requireOwner(ctx, actor, addressID); err != nil {
		return domain.MemberInfo{}, err
	}
	info, err := s.pending(ctx, addressID, userID)
	if err != nil {
		return domain.MemberInfo{}, err
	}
	return info, s.members.RemoveMember(ctx, addressID, userID)
}

// Remove removes another member; owner only.
func (s *MembershipService) Remove(ctx context.Context, actor, addressID, userID int64) error {
	if err := s.requireOwner(ctx, actor, addressID); err != nil {
		return err
	}
	if userID == actor {
		return domain.ErrOwnerCannotLeave
	}
	return s.members.RemoveMember(ctx, addressID, userID)
}

// Leave removes the actor from the address; the owner cannot leave.
func (s *MembershipService) Leave(ctx context.Context, actor, addressID int64) error {
	r, err := approvedRole(ctx, s.members, actor, addressID)
	if err != nil {
		return err
	}
	if r == domain.RoleOwner {
		return domain.ErrOwnerCannotLeave
	}
	return s.members.RemoveMember(ctx, addressID, actor)
}

// Members lists the address's members and pending requests; any approved member may see it.
func (s *MembershipService) Members(ctx context.Context, actor, addressID int64) ([]domain.MemberInfo, error) {
	if _, err := approvedRole(ctx, s.members, actor, addressID); err != nil {
		return nil, err
	}
	return s.members.ListMembers(ctx, addressID)
}
