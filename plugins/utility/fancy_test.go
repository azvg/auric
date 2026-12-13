package utility

import (
	"auric/plugins/core"
	"testing"
)

func TestStylizeText(t *testing.T) {
	if got := stylizeText("abc", "bold"); got != "𝐚𝐛𝐜" {
		t.Errorf("stylizeText bold: got %q", got)
	}
	if got := stylizeText("Hi!", "bold"); got != "𝐇𝐢!" {
		t.Errorf("stylizeText keeps unknown chars: got %q", got)
	}
	if got := stylizeText("abc", "nope"); got != "abc" {
		t.Errorf("unknown font should pass through: got %q", got)
	}
}

func TestFancyFontOrder(t *testing.T) {
	if len(core.FancyFontOrder) != 47 {
		t.Fatalf("core.FancyFontOrder has %d entries, want 47", len(core.FancyFontOrder))
	}
	if len(core.FancyFonts) != 47 {
		t.Fatalf("core.FancyFonts has %d entries, want 47", len(core.FancyFonts))
	}
	for _, name := range core.FancyFontOrder {
		font, ok := core.FancyFonts[name]
		if !ok {
			t.Errorf("font %q missing from core.FancyFonts", name)
			continue
		}
		if len(font) < 10 {
			t.Errorf("font %q has only %d mappings", name, len(font))
		}
	}
}

func TestStylizeAll(t *testing.T) {
	out := stylizeAll("x")
	lines := 0
	for _, c := range out {
		if c == '\n' {
			lines++
		}
	}
	if lines != 46 {
		t.Errorf("stylizeAll should produce 47 lines, got %d newlines", lines)
	}
}
