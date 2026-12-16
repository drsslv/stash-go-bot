package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCanContain(t *testing.T) {
	allowed := map[[2]Kind]bool{
		{KindAddress, KindBasement}:    true,
		{KindBasement, KindShelf}:      true,
		{KindBasement, KindContainer}:  true,
		{KindShelf, KindContainer}:     true,
		{KindContainer, KindContainer}: true,
	}
	kinds := []Kind{KindAddress, KindBasement, KindShelf, KindContainer}
	for _, p := range kinds {
		for _, c := range kinds {
			want := allowed[[2]Kind{p, c}]
			if got := CanContain(p, c); got != want {
				t.Errorf("CanContain(%s, %s) = %v, want %v", p, c, got, want)
			}
		}
	}
}

func TestHoldsItems(t *testing.T) {
	if KindAddress.HoldsItems() {
		t.Error("address must not hold items")
	}
	for _, k := range []Kind{KindBasement, KindShelf, KindContainer} {
		if !k.HoldsItems() {
			t.Errorf("%s should hold items", k)
		}
	}
}

func TestChildKinds(t *testing.T) {
	cases := map[Kind][]Kind{
		KindAddress:   {KindBasement},
		KindBasement:  {KindShelf, KindContainer},
		KindShelf:     {KindContainer},
		KindContainer: {KindContainer},
	}
	for parent, want := range cases {
		if got := ChildKinds(parent); !slices.Equal(got, want) {
			t.Errorf("ChildKinds(%s) = %v, want %v", parent, got, want)
		}
	}
}

func TestNormalizeName(t *testing.T) {
	got, err := NormalizeName("  Box 12 ")
	if err != nil || got != "Box 12" {
		t.Fatalf("NormalizeName trims: got %q, %v", got, err)
	}
	if got, err := NormalizeName(strings.Repeat("я", 255)); err != nil || len([]rune(got)) != 255 {
		t.Fatalf("255 runes must be accepted: %v", err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("я", 256)} {
		if _, err := NormalizeName(bad); !errors.Is(err, ErrInvalidName) {
			t.Errorf("NormalizeName(%d runes) err = %v, want ErrInvalidName", len([]rune(bad)), err)
		}
	}
}

func TestNotEmptyError(t *testing.T) {
	var err error = &NotEmptyError{Locations: 1, Items: 2}
	var ne *NotEmptyError
	if !errors.As(err, &ne) || ne.Locations != 1 || ne.Items != 2 {
		t.Fatalf("errors.As failed: %v", err)
	}
	if err.Error() != "not empty: 1 locations, 2 items" {
		t.Errorf("Error() = %q", err.Error())
	}
}
