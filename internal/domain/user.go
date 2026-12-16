package domain

import "time"

type TgUser struct {
	ID        int64
	FirstName *string
	LastName  *string
	UserName  *string
}

type StashedBotUser struct {
	Id          int64
	TgUser      TgUser
	Blocked     bool
	BlockedDate *time.Time
	CreatedAt   time.Time
}
