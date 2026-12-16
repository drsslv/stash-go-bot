package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrForbidden        = errors.New("forbidden")
	ErrInvalidName      = errors.New("invalid name")
	ErrInvalidNesting   = errors.New("invalid nesting")
	ErrCycle            = errors.New("cannot move a location inside itself")
	ErrDuplicateCode    = errors.New("duplicate location code")
	ErrInviteExpired    = errors.New("invite expired")
	ErrAlreadyMember    = errors.New("already a member")
	ErrOwnerCannotLeave = errors.New("owner cannot leave")
	ErrEmptyQuery       = errors.New("empty search query")
)

// NotEmptyError is returned when deleting a location that still has contents.
type NotEmptyError struct {
	Locations int
	Items     int
}

func (e *NotEmptyError) Error() string {
	return fmt.Sprintf("not empty: %d locations, %d items", e.Locations, e.Items)
}
