package plugins

import (
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"923001234567", "923001234567"},
		{"+92 300 1234567", "923001234567"},
		{"(0300) 123-4567", "03001234567"},
		{"", ""},
		{"abc", ""},
	}
	for _, c := range cases {
		if got := normalizePhone(c.in); got != c.want {
			t.Errorf("normalizePhone(%q): got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestValidAllowedPhone(t *testing.T) {
	if !validAllowedPhone("923001234567") {
		t.Error("expected valid phone")
	}
	for _, bad := range []string{"1234", "1234567890123456", ""} {
		if validAllowedPhone(bad) {
			t.Errorf("validAllowedPhone(%q) = true", bad)
		}
	}
}

func TestIsAllowDenied(t *testing.T) {
	for _, cmd := range []string{"setvar", "setsudo", "plugin", "update", "getvar", "allow", "disallow"} {
		if !isAllowDenied(cmd) {
			t.Errorf("isAllowDenied(%q) = false, want true", cmd)
		}
	}
	if !isAllowDenied("SetVar") {
		t.Error("isAllowDenied(SetVar) = false, want true")
	}
	for _, cmd := range []string{"kick", "mute", "tog", "ping", "menu", "ban"} {
		if isAllowDenied(cmd) {
			t.Errorf("isAllowDenied(%q) = true, want false", cmd)
		}
	}
}

func TestAllowListCRUD(t *testing.T) {
	setupNotesTestDB(t)
	invalidateAllowedCache()

	if isUserAllowed("923001234567") {
		t.Fatal("user should not be allowed before adding")
	}
	if err := allowUser("923001234567"); err != nil {
		t.Fatalf("allowUser: %v", err)
	}
	if !isUserAllowed("923001234567") {
		t.Fatal("user should be allowed after adding")
	}
	if !isUserAllowed("+92 300 1234567") {
		t.Fatal("normalised lookup should match")
	}
	if err := allowUser("923001234567"); err != nil {
		t.Fatalf("allowUser twice: %v", err)
	}
	users := listAllowedUsers()
	if len(users) != 1 || users[0] != "923001234567" {
		t.Fatalf("listAllowedUsers = %v", users)
	}
	removed, err := disallowUser("923001234567")
	if err != nil || !removed {
		t.Fatalf("disallowUser: removed=%v err=%v", removed, err)
	}
	if isUserAllowed("923001234567") {
		t.Fatal("user should not be allowed after removal")
	}
	removed, err = disallowUser("923001234567")
	if err != nil || removed {
		t.Fatalf("second disallow should report false, removed=%v err=%v", removed, err)
	}
}

func TestGroupToggleCRUD(t *testing.T) {
	setupNotesTestDB(t)
	chat := fakeChatJID().String()
	invalidateToggleCache(chat)

	if isCommandToggledOff(chat, "kick") {
		t.Fatal("kick should be on by default")
	}
	if err := setGroupToggle(chat, "kick", true); err != nil {
		t.Fatalf("setGroupToggle off: %v", err)
	}
	if !isCommandToggledOff(chat, "kick") {
		t.Fatal("kick should be off after toggling off")
	}
	if !isCommandToggledOff(chat, "KICK") {
		t.Fatal("toggle lookup should be case-insensitive")
	}
	if isCommandToggledOff(chat, "mute") {
		t.Fatal("mute should still be on")
	}
	off := listGroupToggles(chat)
	if len(off) != 1 || off[0] != "kick" {
		t.Fatalf("listGroupToggles = %v", off)
	}
	if err := setGroupToggle(chat, "kick", false); err != nil {
		t.Fatalf("setGroupToggle on: %v", err)
	}
	if isCommandToggledOff(chat, "kick") {
		t.Fatal("kick should be on again")
	}
	if err := setGroupToggle(chat, "mute", true); err != nil {
		t.Fatalf("setGroupToggle mute off: %v", err)
	}
	if !isCommandToggledOff(chat, "mute") || isCommandToggledOff(chat, "kick") {
		t.Fatal("mute off should not affect kick")
	}
}

func TestGroupToggleCannotDisableTog(t *testing.T) {
	setupNotesTestDB(t)
	if err := setGroupToggle(fakeChatJID().String(), "tog", true); err == nil {
		t.Fatal("toggling off 'tog' should be rejected")
	}
}
