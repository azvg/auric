package plugins

import (
	"strings"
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
	if len(fancyFontOrder) != 47 {
		t.Fatalf("fancyFontOrder has %d entries, want 47", len(fancyFontOrder))
	}
	if len(fancyFonts) != 47 {
		t.Fatalf("fancyFonts has %d entries, want 47", len(fancyFonts))
	}
	for _, name := range fancyFontOrder {
		font, ok := fancyFonts[name]
		if !ok {
			t.Errorf("font %q missing from fancyFonts", name)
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

func TestParseIsonNumbers(t *testing.T) {
	got := parseIsonNumbers("+92 300 1234567, 923001234568 and 123")
	want := []string{"923001234567", "923001234568"}
	if len(got) != len(want) {
		t.Fatalf("parseIsonNumbers: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("parseIsonNumbers[%d]: got %q, want %q", i, got[i], want[i])
		}
	}
	if got := parseIsonNumbers("+92 300 1234567 +92 300 1234567"); len(got) != 1 {
		t.Errorf("duplicates should be removed: got %v", got)
	}
}

func TestParseChannelLink(t *testing.T) {
	invite, id, ok := parseChannelLink("https://whatsapp.com/channel/0029VaAbCdEf/42")
	if !ok || invite != "0029VaAbCdEf" || id != 42 {
		t.Errorf("parseChannelLink: got %q %d %v", invite, id, ok)
	}
	if _, _, ok := parseChannelLink("https://whatsapp.com/channel/0029VaAbCdEf"); ok {
		t.Error("missing server id should fail")
	}
	if _, _, ok := parseChannelLink("not a link"); ok {
		t.Error("garbage should fail")
	}
}

func TestSplitTTSChunks(t *testing.T) {
	long := "hello world this is a fairly long sentence that should be split into smaller pieces for google tts"
	chunks := splitTTSChunks(long, 20)
	for _, c := range chunks {
		if len(c) > 20 {
			t.Errorf("chunk too long: %q", c)
		}
	}
	if got := strings.Join(chunks, " "); got != long {
		t.Errorf("chunks should rejoin to original: got %q", got)
	}
	if got := splitTTSChunks("", 200); len(got) != 0 {
		t.Errorf("empty input should give no chunks: %v", got)
	}
}

func TestParseTranslateResponse(t *testing.T) {
	body := []byte(`[[["Hola","Hello",null,null,1]],null,"en"]`)
	got, err := parseTranslateResponse(body)
	if err != nil {
		t.Fatalf("parseTranslateResponse: %v", err)
	}
	if got != "Hola" {
		t.Errorf("got %q, want %q", got, "Hola")
	}
	if _, err := parseTranslateResponse([]byte(`not json`)); err == nil {
		t.Error("invalid json should fail")
	}
}

func TestParseNRCommands(t *testing.T) {
	got := parseNRCommands("Ping MENU ping kick-all")
	want := []string{"ping", "menu", "kick", "all"}
	if len(got) != len(want) {
		t.Fatalf("parseNRCommands: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("parseNRCommands[%d]: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestNRAddRemove(t *testing.T) {
	setupNotesTestDB(t)
	uid := "923001234567@s.whatsapp.net"
	added, dups, invalid, err := nrAddCommands(uid, []string{"ping", "menu", "nosuchcmd"})
	if err != nil {
		t.Fatalf("nrAddCommands: %v", err)
	}
	if len(added) != 2 || len(dups) != 0 || len(invalid) != 1 {
		t.Fatalf("nrAddCommands: added=%v dups=%v invalid=%v", added, dups, invalid)
	}
	added, dups, invalid, err = nrAddCommands(uid, []string{"ping", "sticker"})
	if err != nil {
		t.Fatalf("nrAddCommands: %v", err)
	}
	if len(added) != 1 || len(dups) != 1 {
		t.Fatalf("second add: added=%v dups=%v invalid=%v", added, dups, invalid)
	}
	restricted, allowed := nrIsCommandAllowed(uid, "ping")
	if !restricted || !allowed {
		t.Error("ping should be allowed after adding")
	}
	restricted, allowed = nrIsCommandAllowed(uid, "kick")
	if !restricted || allowed {
		t.Error("kick should be blocked by the whitelist")
	}
	removed, notFound, err := nrRemoveCommands(uid, []string{"ping", "kick"})
	if err != nil {
		t.Fatalf("nrRemoveCommands: %v", err)
	}
	if len(removed) != 1 || len(notFound) != 1 {
		t.Fatalf("nrRemoveCommands: removed=%v notFound=%v", removed, notFound)
	}
	if _, _, err := nrRemoveCommands(uid, []string{"menu", "sticker"}); err != nil {
		t.Fatalf("nrRemoveCommands: %v", err)
	}
	restricted, allowed = nrIsCommandAllowed(uid, "ping")
	if restricted || !allowed {
		t.Error("empty whitelist should allow everything")
	}
}

func TestRandomChainLetter(t *testing.T) {
	for i := 0; i < 50; i++ {
		l := randomChainLetter()
		if len(l) != 1 || l < "a" || l > "z" {
			t.Fatalf("randomChainLetter: got %q", l)
		}
	}
}

func TestValidWordChainLetter(t *testing.T) {
	used := map[string]bool{"apple": true}
	if !validWordChainLetter("ant", "a", used) {
		t.Error("ant starting with a should be valid")
	}
	if validWordChainLetter("apple", "a", used) {
		t.Error("apple already used")
	}
	if validWordChainLetter("bear", "a", used) {
		t.Error("bear does not start with a")
	}
}
