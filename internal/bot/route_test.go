package bot

import (
	"testing"

	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
)

func TestClassifyMenuWinsMidFlow(t *testing.T) {
	menu := map[string]textAction{
		keyboards.BtnSearch:    actMenuSearch,
		keyboards.BtnBrowse:    actMenuBrowse,
		keyboards.BtnAddresses: actMenuAddresses,
		keyboards.BtnHelp:      actMenuHelp,
	}
	for _, st := range []stateKind{stIdle, stAwaitSearch, stAddingItems, stAwaitText} {
		for text, want := range menu {
			if got := classify(text, st); got != want {
				t.Errorf("classify(%q, %v) = %v, want %v", text, st, got, want)
			}
		}
	}
}

func TestClassifyIdleTextIsSearch(t *testing.T) {
	for _, st := range []stateKind{stIdle, stAwaitSearch} {
		if got := classify("lights", st); got != actSearch {
			t.Errorf("classify(lights, %v) = %v, want actSearch", st, got)
		}
	}
}

func TestClassifyAddingItemsText(t *testing.T) {
	if got := classify("Christmas lights", stAddingItems); got != actAddItem {
		t.Fatalf("got %v, want actAddItem", got)
	}
	if got := classify("Box 12", stAwaitText); got != actAnswer {
		t.Fatalf("got %v, want actAnswer", got)
	}
}
