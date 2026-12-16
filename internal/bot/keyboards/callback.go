package keyboards

import (
	"strconv"
	"strings"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

// Callback actions. Data format is "<action>:<arg>[:<arg>]" and must stay within
// Telegram's 64-byte limit, so arguments are numeric IDs or one-letter codes.
const (
	ActNav          = "nav" // nav:<locationID>[:<page>]  open a location view
	ActAddrs        = "adr" // adr                        list addresses
	ActNewAddr      = "na"  // na                         create an address
	ActItem         = "itm" // itm:<itemID>               open an item view
	ActAddItems     = "ai"  // ai:<locationID>            start adding items
	ActAddLoc       = "al"  // al:<locationID>:<kind code> add a child location
	ActRename       = "rn"  // rn:<locationID>
	ActEditItem     = "ie"  // ie:<itemID>:<n|d|w>        edit name / description / toggle wrapped
	ActMoveLoc      = "ml"  // ml:<locationID>            start moving a location
	ActMoveItem     = "mi"  // mi:<itemID>                start moving an item
	ActPut          = "put" // put:<targetLocationID>     finish a move here
	ActMoveCancel   = "mx"  // mx
	ActDelLoc       = "dl"  // dl:<locationID>            ask to delete
	ActDelLocOK     = "dly" // dly:<locationID>           confirmed
	ActDelItem      = "di"  // di:<itemID>
	ActDelItemOK    = "diy" // diy:<itemID>
	ActMembers      = "mb"  // mb:<addressID>
	ActInvite       = "iv"  // iv:<addressID>
	ActApprove      = "ap"  // ap:<addressID>:<userID>
	ActDeny         = "dn"  // dn:<addressID>:<userID>
	ActRemoveMember = "rm"  // rm:<addressID>:<userID>
	ActLeave        = "lv"  // lv:<addressID>
)

// Item edit fields used as the last argument of ActEditItem.
const (
	FieldName        = "n"
	FieldDescription = "d"
	FieldWrapped     = "w"
)

// Deprecated: used only by the old /setname and /stash flows, removed in Task 9.
const (
	ActConfirmName = "cn"
	ActStashMenu   = "sm"
	MenuProfile    = "profile"
)

func Data(action string, args ...string) string {
	return strings.Join(append([]string{action}, args...), ":")
}

func Parse(data string) (action string, args []string) {
	parts := strings.Split(data, ":")
	return parts[0], parts[1:]
}

// ID parses args[i] as a non-negative int64.
func ID(args []string, i int) (int64, bool) {
	if i >= len(args) {
		return 0, false
	}
	n, err := strconv.ParseInt(args[i], 10, 64)
	return n, err == nil && n >= 0
}

// Itoa formats an ID for callback data.
func Itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}

var kindCodes = map[domain.Kind]string{
	domain.KindBasement:  "b",
	domain.KindShelf:     "s",
	domain.KindContainer: "c",
}

// KindCode returns the one-letter callback code for a creatable kind ("" for an address).
func KindCode(k domain.Kind) string {
	return kindCodes[k]
}

// ParseKind is the inverse of KindCode; addresses are never created from a callback.
func ParseKind(code string) (domain.Kind, bool) {
	for k, c := range kindCodes {
		if c == code {
			return k, true
		}
	}
	return "", false
}
