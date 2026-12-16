package bot

import (
	"regexp"
	"strings"
	"testing"
)

func TestInviteLink(t *testing.T) {
	got := inviteLink("stash_go_bot", "abcdEFGH1234-_xy")
	if got != "https://t.me/stash_go_bot?start=inv_abcdEFGH1234-_xy" {
		t.Fatalf("inviteLink = %q", got)
	}
}

func TestParseStartPayload(t *testing.T) {
	cases := []struct{ args, kind, value string }{
		{"inv_abc", "inv", "abc"},
		{"c_K7Q2XM", "c", "K7Q2XM"},
		{"", "", ""},
		{"other", "", ""},
		{"inv_", "", ""},
		{" inv_abc ", "inv", "abc"},
	}
	for _, c := range cases {
		kind, value := parseStartPayload(c.args)
		if kind != c.kind || value != c.value {
			t.Errorf("parseStartPayload(%q) = %q, %q; want %q, %q", c.args, kind, value, c.kind, c.value)
		}
	}
}

func TestInviteLinkPayloadLimit(t *testing.T) {
	link := inviteLink("bot", "abcdEFGH1234-_xy") // tokens are 16 base64url chars
	_, payload, _ := strings.Cut(link, "?start=")
	if len(payload) > 64 || !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(payload) {
		t.Fatalf("payload %q breaks Telegram's deep-link rules", payload)
	}
}
