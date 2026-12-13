package core_test

import (
	"auric/plugins/core"

	_ "auric/plugins/ai"
	_ "auric/plugins/download"
	_ "auric/plugins/games"
	_ "auric/plugins/group"
	_ "auric/plugins/media"
	_ "auric/plugins/misc"
	_ "auric/plugins/owner"
	_ "auric/plugins/search"
	_ "auric/plugins/sticker"
	_ "auric/plugins/utility"
	"strings"
	"testing"
)

func TestToFancy_Letters(t *testing.T) {
	got := core.ToFancy("ping")
	if got != "ᴘɪɴɢ" {
		t.Fatalf("got %q", got)
	}
}

func TestToFancy_UppercaseNormalised(t *testing.T) {
	if core.ToFancy("PING") != core.ToFancy("ping") {
		t.Fatal("ToFancy should be case-insensitive")
	}
}

func TestToFancy_Digits(t *testing.T) {
	got := core.ToFancy("123")
	if got != "𝟷𝟸𝟹" {
		t.Fatalf("got %q", got)
	}
}

func TestToFancy_Mixed(t *testing.T) {
	got := core.ToFancy("ping1")
	if !strings.HasPrefix(got, "ᴘɪɴɢ") {
		t.Fatalf("unexpected result: %q", got)
	}
}

func TestToFancy_NonAlpha_PassThrough(t *testing.T) {
	got := core.ToFancy("!")
	if got != "!" {
		t.Fatalf("non-alpha char should pass through unchanged, got %q", got)
	}
}

func TestCategoryMenu_Known(t *testing.T) {
	result := core.CategoryMenu("utility")
	if result == "" {
		t.Fatal("expected non-empty menu for 'utility'")
	}
	if !strings.Contains(result, "ᴍᴇɴᴜ") {
		t.Fatalf("expected 'ᴍᴇɴᴜ' in result, got: %s", result)
	}
}

func TestCategoryMenu_CaseInsensitive(t *testing.T) {
	lower := core.CategoryMenu("utility")
	upper := core.CategoryMenu("UTILITY")
	if lower != upper {
		t.Fatal("core.CategoryMenu should be case-insensitive")
	}
}

func TestCategoryMenu_Unknown(t *testing.T) {
	if core.CategoryMenu("doesnotexist") != "" {
		t.Fatal("expected empty string for unknown category")
	}
}

func TestCategoryMenu_ContainsBoldHeader(t *testing.T) {
	result := core.CategoryMenu("owner")
	if !strings.Contains(result, "*✦") {
		t.Fatalf("expected bold header (contains *✦), got: %s", result)
	}
}

func TestCategoryMenu_GamesListsGamesNotAlias(t *testing.T) {
	result := core.CategoryMenu("games")
	for _, want := range []string{"ᴡᴄɢ", "ᴡʀɢ", "ᴛᴛᴛ"} {
		if !strings.Contains(result, want) {
			t.Fatalf("expected %q in games menu, got: %s", want, result)
		}
	}
	if strings.Contains(result, "ᴛɪᴄᴛᴀᴄᴛᴏᴇ") {
		t.Fatalf("tictactoe alias should be hidden from the menu, got: %s", result)
	}
	if core.FindCommand("tictactoe") == nil {
		t.Fatal("tictactoe command should still be registered")
	}
}

func TestCommandCount_ExcludesHidden(t *testing.T) {
	n := 0
	for _, cmd := range core.Registry {
		if !cmd.Hidden {
			n++
		}
	}
	if core.CommandCount() != n {
		t.Fatalf("core.CommandCount() = %d, want %d", core.CommandCount(), n)
	}
}

func TestCategoryMenu_ListsCommands(t *testing.T) {
	result := core.CategoryMenu("utility")
	if !strings.Contains(result, "◈") {
		t.Fatalf("expected bullet points in menu, got: %s", result)
	}
}
