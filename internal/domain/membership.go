package domain

import "time"

type Role string

const (
	RoleOwner  Role = "owner"
	RoleMember Role = "member"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
)

type Member struct {
	AddressID int64
	UserID    int64
	Role      Role
	Status    Status
}

// MemberInfo is a member joined with the Telegram identity needed to notify and display them.
type MemberInfo struct {
	Member
	TgID        int64
	DisplayName string // "@username", else first name
}

type Invite struct {
	Token     string
	AddressID int64
	CreatedBy int64
	ExpiresAt time.Time
}
