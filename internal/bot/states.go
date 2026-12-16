package bot

import (
	"github.com/drsslv/stash-go-bot/internal/bot/keyboards"
	"github.com/drsslv/stash-go-bot/internal/domain"
)

// stateKind is what the bot expects from the next plain text message in this chat.
type stateKind int

const (
	stIdle        stateKind = iota // text is a search query
	stAwaitSearch                  // asked "what are you looking for?"
	stAddingItems                  // each message is a new item in flow.target
	stAwaitText                    // answering flow.prompt
)

// promptKind says what an stAwaitText answer is for.
type promptKind int

const (
	promptNewAddress  promptKind = iota
	promptNewLocation            // child of flow.target with flow.kind
	promptRename                 // location flow.target
	promptItemName               // item flow.target
	promptItemDesc               // item flow.target
)

// flow is the per-chat conversation state.
type flow struct {
	state  stateKind
	prompt promptKind
	target int64       // location or item ID the flow acts on
	kind   domain.Kind // for promptNewLocation
	name   string      // display name of target, e.g. for "Added to Box 12"
}

// textAction is how a plain text message is handled.
type textAction int

const (
	actMenuSearch textAction = iota
	actMenuBrowse
	actMenuAddresses
	actMenuHelp
	actSearch
	actAddItem
	actAnswer
)

// classify decides how to handle a plain text message. Main menu buttons always win,
// so pressing one mid-flow ends the flow instead of being stored as data.
func classify(text string, st stateKind) textAction {
	switch text {
	case keyboards.BtnSearch:
		return actMenuSearch
	case keyboards.BtnBrowse:
		return actMenuBrowse
	case keyboards.BtnAddresses:
		return actMenuAddresses
	case keyboards.BtnHelp:
		return actMenuHelp
	}
	switch st {
	case stAddingItems:
		return actAddItem
	case stAwaitText:
		return actAnswer
	}
	return actSearch
}
