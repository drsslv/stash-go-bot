package bot

import (
	"fmt"
	"io"
	"testing"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

func TestUserMessage(t *testing.T) {
	cases := map[error]string{
		domain.ErrForbidden:                           "🚫 No access.",
		domain.ErrNotFound:                            "This no longer exists.",
		&domain.NotEmptyError{Locations: 3, Items: 2}: "Not empty: 3 places, 2 items. Empty it first.",
		domain.ErrInvalidNesting:                      "That can't go there.",
		domain.ErrCycle:                               "Can't move a place inside itself.",
		domain.ErrInvalidName:                         "Name must be 1–255 characters.",
		domain.ErrEmptyQuery:                          "Type what you're looking for.",
		domain.ErrInviteExpired:                       "This invite has expired.",
		domain.ErrAlreadyMember:                       "You're already in this address.",
		domain.ErrOwnerCannotLeave:                    "The owner can't leave.",
		notice("Nothing is being moved."):             "Nothing is being moved.",
	}
	for err, want := range cases {
		for _, e := range []error{err, fmt.Errorf("wrapped: %w", err)} {
			got, known := userMessage(e)
			if !known || got != want {
				t.Errorf("userMessage(%v) = %q, %v; want %q, true", e, got, known, want)
			}
		}
	}
	if got, known := userMessage(io.EOF); known || got != "Something went wrong." {
		t.Errorf("unknown error = %q, %v", got, known)
	}
}
