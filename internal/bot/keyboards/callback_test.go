package keyboards

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/drsslv/stash-go-bot/internal/domain"
)

func TestDataRoundTrip(t *testing.T) {
	data := Data(ActApprove, "12", "34")
	if data != "ap:12:34" {
		t.Fatalf("Data = %q", data)
	}
	act, args := Parse(data)
	if act != ActApprove || !slices.Equal(args, []string{"12", "34"}) {
		t.Fatalf("Parse = %q %v", act, args)
	}
	if id, ok := ID(args, 1); !ok || id != 34 {
		t.Fatalf("ID = %d %v", id, ok)
	}
	for _, bad := range [][]string{nil, {"x"}, {"-1"}, {""}} {
		if _, ok := ID(bad, 0); ok {
			t.Errorf("ID(%q) should fail", bad)
		}
	}
	if act, args := Parse(ActAddrs); act != ActAddrs || len(args) != 0 {
		t.Fatalf("Parse(no args) = %q %v", act, args)
	}
}

func TestAllCallbacksFit64Bytes(t *testing.T) {
	max := strconv.FormatInt(math.MaxInt64, 10)
	all := []string{
		Data(ActNav, max, max), Data(ActAddrs), Data(ActNewAddr), Data(ActItem, max),
		Data(ActAddItems, max), Data(ActAddLoc, max, "c"), Data(ActRename, max), Data(ActEditItem, max, "w"),
		Data(ActMoveLoc, max), Data(ActMoveItem, max), Data(ActPut, max), Data(ActMoveCancel),
		Data(ActDelLoc, max), Data(ActDelLocOK, max), Data(ActDelItem, max), Data(ActDelItemOK, max),
		Data(ActMembers, max), Data(ActInvite, max), Data(ActApprove, max, max), Data(ActDeny, max, max),
		Data(ActRemoveMember, max, max), Data(ActLeave, max),
	}
	seen := map[string]bool{}
	for _, d := range all {
		if len(d) > 64 {
			t.Errorf("%q is %d bytes", d, len(d))
		}
		act, _ := Parse(d)
		if seen[act] {
			t.Errorf("duplicate action %q", act)
		}
		seen[act] = true
	}
}

func TestKindCodes(t *testing.T) {
	for _, k := range []domain.Kind{domain.KindBasement, domain.KindShelf, domain.KindContainer} {
		got, ok := ParseKind(KindCode(k))
		if !ok || got != k {
			t.Errorf("round trip %s → %q → %s %v", k, KindCode(k), got, ok)
		}
	}
	if _, ok := ParseKind("a"); ok {
		t.Error("address must not be creatable from a callback")
	}
}

func TestIsMenuButton(t *testing.T) {
	for _, b := range []string{BtnSearch, BtnBrowse, BtnAddresses, BtnHelp} {
		if !IsMenuButton(b) {
			t.Errorf("%q not recognised", b)
		}
	}
	if IsMenuButton("Search") || IsMenuButton("lamp") {
		t.Error("plain text treated as a menu button")
	}
	kb := MainReplyKeyboard()
	if len(kb.Keyboard) != 2 || len(kb.Keyboard[0]) != 2 || kb.Keyboard[0][0].Text != BtnSearch || !kb.IsPersistent {
		t.Fatalf("menu = %+v", kb)
	}
}
