package service

import (
	"errors"
	"testing"
	"time"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

var t0 = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newMembership(f *fixture) (*MembershipService, *clock) {
	c := &clock{now: t0}
	return NewMembershipService(f.store, f.store, c.Now), c
}

func TestCreateInviteOwnerOnly(t *testing.T) {
	f := newFixture(t)
	ms, _ := newMembership(f)
	token, err := ms.CreateInvite(f.ctx, owner, f.home.ID)
	if err != nil {
		t.Fatal(err)
	}
	inv := f.store.invites[token]
	if len(token) != 16 || inv.AddressID != f.home.ID || inv.CreatedBy != owner || !inv.ExpiresAt.Equal(t0.Add(7*24*time.Hour)) {
		t.Fatalf("token %q, invite %+v", token, inv)
	}
	if _, err := ms.CreateInvite(f.ctx, member, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("member: %v", err)
	}
	if _, err := ms.CreateInvite(f.ctx, stranger, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("stranger: %v", err)
	}
}

func TestRequestJoin(t *testing.T) {
	f := newFixture(t)
	ms, clk := newMembership(f)
	token, _ := ms.CreateInvite(f.ctx, owner, f.home.ID)

	req, err := ms.RequestJoin(f.ctx, stranger, token)
	if err != nil {
		t.Fatal(err)
	}
	if req.AddressID != f.home.ID || req.AddressName != "Home" || req.Owner.UserID != owner || req.Owner.TgID != 1000+owner || req.Requester.UserID != stranger {
		t.Fatalf("request = %+v", req)
	}
	if m := f.store.members[[2]int64{f.home.ID, stranger}]; m.Status != domain.StatusPending || m.Role != domain.RoleMember {
		t.Fatalf("membership = %+v", m)
	}

	for _, u := range []int64{owner, member, stranger} {
		if _, err := ms.RequestJoin(f.ctx, u, token); !errors.Is(err, domain.ErrAlreadyMember) {
			t.Errorf("user %d: %v, want ErrAlreadyMember", u, err)
		}
	}
	if _, err := ms.RequestJoin(f.ctx, 5, token); err != nil {
		t.Errorf("token reuse by a second user: %v", err)
	}
	if _, err := ms.RequestJoin(f.ctx, 6, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown token: %v", err)
	}
	clk.now = t0.Add(7*24*time.Hour + time.Second)
	if _, err := ms.RequestJoin(f.ctx, 6, token); !errors.Is(err, domain.ErrInviteExpired) {
		t.Errorf("expired: %v", err)
	}
}

func TestApproveDeny(t *testing.T) {
	f := newFixture(t)
	ms, _ := newMembership(f)
	f.join(f.home.ID, stranger, domain.StatusPending)
	f.join(f.home.ID, 5, domain.StatusPending)

	if _, err := ms.Approve(f.ctx, member, f.home.ID, stranger); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("member approving: %v", err)
	}
	info, err := ms.Approve(f.ctx, owner, f.home.ID, stranger)
	if err != nil || info.UserID != stranger || info.TgID != 1000+stranger {
		t.Fatalf("approve = %+v, %v", info, err)
	}
	if st := f.store.members[[2]int64{f.home.ID, stranger}].Status; st != domain.StatusApproved {
		t.Fatalf("status = %s", st)
	}
	if _, err := ms.Approve(f.ctx, owner, f.home.ID, stranger); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("approving an approved member: %v", err)
	}

	info, err = ms.Deny(f.ctx, owner, f.home.ID, 5)
	if err != nil || info.UserID != 5 {
		t.Fatalf("deny = %+v, %v", info, err)
	}
	if _, ok := f.store.members[[2]int64{f.home.ID, 5}]; ok {
		t.Fatal("denied membership still exists")
	}
	if _, err := ms.Deny(f.ctx, owner, f.home.ID, member); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("denying an approved member: %v", err)
	}
}

func TestRemoveAndLeave(t *testing.T) {
	f := newFixture(t)
	ms, _ := newMembership(f)
	f.join(f.home.ID, stranger, domain.StatusApproved)

	if err := ms.Remove(f.ctx, member, f.home.ID, stranger); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("member removing: %v", err)
	}
	if err := ms.Remove(f.ctx, owner, f.home.ID, owner); !errors.Is(err, domain.ErrOwnerCannotLeave) {
		t.Errorf("owner removing self: %v", err)
	}
	if err := ms.Leave(f.ctx, owner, f.home.ID); !errors.Is(err, domain.ErrOwnerCannotLeave) {
		t.Errorf("owner leaving: %v", err)
	}
	if err := ms.Remove(f.ctx, owner, f.home.ID, stranger); err != nil {
		t.Fatal(err)
	}
	if _, err := f.inv.View(f.ctx, stranger, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("removed user view: %v", err)
	}
	if err := ms.Leave(f.ctx, member, f.home.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.inv.View(f.ctx, member, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("left user view: %v", err)
	}
	if err := ms.Leave(f.ctx, member, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("leaving twice: %v", err)
	}
}

func TestMembers(t *testing.T) {
	f := newFixture(t)
	ms, _ := newMembership(f)
	f.join(f.home.ID, 5, domain.StatusPending)

	list, err := ms.Members(f.ctx, member, f.home.ID)
	if err != nil || len(list) != 3 {
		t.Fatalf("members = %+v, %v", list, err)
	}
	if list[0].Role != domain.RoleOwner || list[1].UserID != member || list[2].Status != domain.StatusPending {
		t.Fatalf("order = %+v", list)
	}
	if _, err := ms.Members(f.ctx, 5, f.home.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("pending user listing: %v", err)
	}
}
