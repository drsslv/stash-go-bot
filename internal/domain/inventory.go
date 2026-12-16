package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Kind is the level of a location in the storage tree.
type Kind string

const (
	KindAddress   Kind = "address"
	KindBasement  Kind = "basement"
	KindShelf     Kind = "shelf"
	KindContainer Kind = "container"
)

const MaxNameLen = 255

// childKinds lists, per parent kind, which kinds may be placed directly inside it (display order).
var childKinds = map[Kind][]Kind{
	KindAddress:   {KindBasement},
	KindBasement:  {KindShelf, KindContainer},
	KindShelf:     {KindContainer},
	KindContainer: {KindContainer},
}

// CanContain reports whether a location of kind child may be placed directly inside parent.
func CanContain(parent, child Kind) bool {
	for _, k := range childKinds[parent] {
		if k == child {
			return true
		}
	}
	return false
}

// ChildKinds returns the kinds that may be created directly inside parent.
func ChildKinds(parent Kind) []Kind {
	return append([]Kind(nil), childKinds[parent]...)
}

// HoldsItems reports whether items may be placed directly in a location of this kind.
func (k Kind) HoldsItems() bool {
	return k != KindAddress
}

// NormalizeName trims s and checks it is 1..MaxNameLen characters.
func NormalizeName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n == 0 || n > MaxNameLen {
		return "", ErrInvalidName
	}
	return s, nil
}

type Location struct {
	ID          int64
	ParentID    *int64 // nil only for KindAddress
	AddressID   int64  // root address; equals ID for KindAddress
	Kind        Kind
	Name        string
	Description *string
	Code        string
	CreatedBy   int64
	CreatedAt   time.Time
}

type Item struct {
	ID          int64
	LocationID  int64
	AddressID   int64
	Name        string
	Description *string
	Wrapped     bool
	CreatedBy   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
