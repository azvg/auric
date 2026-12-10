package plugins

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestShouldRemoveFakeBlacklist(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		pattern string
		number  string
		want    bool
	}{
		{"default blocks 92", true, "", "923001234567", true},
		{"default blocks 1", true, "", "12025550134", true},
		{"default blocks 44", true, "", "447700900123", true},
		{"default allows 999", true, "", "999123456", false},
		{"default allows 880", true, "", "880171234567", false},
		{"disabled blocks nothing", false, "", "923001234567", false},
		{"custom blacklist blocks 92", true, "^(92|93)", "923001234567", true},
		{"custom blacklist allows 91", true, "^(92|93)", "919876543210", false},
		{"empty pattern removes nothing", true, "^()", "923001234567", false},
		{"plus stripped", true, "^(92)", "+923001234567", true},
	}
	for _, c := range cases {
		if got := shouldRemoveFake(c.enabled, c.pattern, c.number); got != c.want {
			t.Errorf("%s: shouldRemoveFake(%v, %q, %q) = %v, want %v", c.name, c.enabled, c.pattern, c.number, got, c.want)
		}
	}
}

func TestShouldRemoveFakeWhitelist(t *testing.T) {
	pattern := "^(!92|!91)"
	cases := []struct {
		number string
		want   bool
	}{
		{"923001234567", false},
		{"919876543210", false},
		{"12025550134", true},
		{"447700900123", true},
	}
	for _, c := range cases {
		if got := shouldRemoveFake(true, pattern, c.number); got != c.want {
			t.Errorf("whitelist %q: got %v, want %v", c.number, got, c.want)
		}
	}
}

func TestParseFakeCodes(t *testing.T) {
	codes, whitelist := parseFakeCodes(antifakeDefaultCodes)
	if whitelist {
		t.Errorf("default pattern should be blacklist mode")
	}
	if len(codes) != 18 {
		t.Errorf("default pattern: got %d codes, want 18", len(codes))
	}
	if codes[0] != "1" || codes[6] != "92" {
		t.Errorf("unexpected codes: %v", codes)
	}
	codes, whitelist = parseFakeCodes("^(!1|!91)")
	if !whitelist || len(codes) != 2 || codes[0] != "!1" {
		t.Errorf("whitelist parse: codes=%v whitelist=%v", codes, whitelist)
	}
	codes, _ = parseFakeCodes("")
	if len(codes) != 0 {
		t.Errorf("empty pattern should parse to no codes, got %v", codes)
	}
}

func TestBuildFakePatternRoundTrip(t *testing.T) {
	pattern := buildFakePattern([]string{"!92", "!91"})
	codes, whitelist := parseFakeCodes(pattern)
	if !whitelist || len(codes) != 2 {
		t.Errorf("round trip failed: pattern=%q codes=%v whitelist=%v", pattern, codes, whitelist)
	}
}

func TestIntersectMembers(t *testing.T) {
	a := types.NewJID("111", types.DefaultUserServer)
	b := types.NewJID("222", types.DefaultUserServer)
	c := types.NewJID("333", types.DefaultUserServer)
	got := intersectMembers([][]types.JID{{a, b}, {b, c}})
	if len(got) != 1 || got[0] != b {
		t.Errorf("intersectMembers = %v, want [%v]", got, b)
	}
	if got := intersectMembers([][]types.JID{{a}, {b}}); len(got) != 0 {
		t.Errorf("disjoint intersect = %v, want empty", got)
	}
}

func TestAnyMembers(t *testing.T) {
	a := types.NewJID("111", types.DefaultUserServer)
	b := types.NewJID("222", types.DefaultUserServer)
	c := types.NewJID("333", types.DefaultUserServer)
	got := anyMembers([][]types.JID{{a, b}, {b, c}, {c}})
	if len(got) != 2 {
		t.Fatalf("anyMembers = %v, want 2 members", got)
	}
	seen := map[string]bool{}
	for _, j := range got {
		seen[j.String()] = true
	}
	if !seen[b.String()] || !seen[c.String()] {
		t.Errorf("anyMembers = %v, want b and c", got)
	}
}

func TestInviteCodeFromText(t *testing.T) {
	code := inviteCodeFromText("join https://chat.whatsapp.com/AbCdEfGhIjKlMnOpQrStUv")
	if code != "AbCdEfGhIjKlMnOpQrStUv" {
		t.Errorf("got %q", code)
	}
	if code := inviteCodeFromText("no link here"); code != "" {
		t.Errorf("got %q, want empty", code)
	}
}
