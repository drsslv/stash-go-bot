package bot

import (
	"errors"
	"fmt"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

// notice is an error whose text is shown to the user as is.
type notice string

func (n notice) Error() string { return string(n) }

var errorCopy = []struct {
	err  error
	text string
}{
	{domain.ErrForbidden, "🚫 No access."},
	{domain.ErrNotFound, "This no longer exists."},
	{domain.ErrInvalidNesting, "That can't go there."},
	{domain.ErrCycle, "Can't move a place inside itself."},
	{domain.ErrInvalidName, "Name must be 1–255 characters."},
	{domain.ErrEmptyQuery, "Type what you're looking for."},
	{domain.ErrInviteExpired, "This invite has expired."},
	{domain.ErrAlreadyMember, "You're already in this address."},
	{domain.ErrOwnerCannotLeave, "The owner can't leave."},
}

// userMessage maps an error to the text shown to the user. known is false for unexpected
// errors, which the caller should log.
func userMessage(err error) (msg string, known bool) {
	var ne *domain.NotEmptyError
	if errors.As(err, &ne) {
		return fmt.Sprintf("Not empty: %d places, %d items. Empty it first.", ne.Locations, ne.Items), true
	}
	var n notice
	if errors.As(err, &n) {
		return string(n), true
	}
	for _, c := range errorCopy {
		if errors.Is(err, c.err) {
			return c.text, true
		}
	}
	return "Something went wrong.", false
}
