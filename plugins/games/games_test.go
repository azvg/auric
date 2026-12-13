package games

import (
	"auric/plugins/core"
	"strings"
	"testing"
)

func TestGameCommandsRegistered(t *testing.T) {
	for _, name := range []string{"wcg", "wrg", "ttt", "tictactoe"} {
		if core.FindCommand(name) == nil {
			t.Errorf("command %q not registered", name)
		}
	}
}

func TestWCGValidateWord(t *testing.T) {
	dict := map[string]bool{"apple": true, "ant": true, "banana": true}
	used := map[string]bool{"apple": true}
	if got := wcgValidateWord("apple", "A", 3, used, dict); got != "used" {
		t.Errorf("used word: got %q, want used", got)
	}
	if got := wcgValidateWord("banana", "A", 3, used, dict); got != "letter" {
		t.Errorf("wrong letter: got %q, want letter", got)
	}
	if got := wcgValidateWord("ant", "A", 5, used, dict); got != "length" {
		t.Errorf("too short: got %q, want length", got)
	}
	if got := wcgValidateWord("avocado", "A", 3, used, dict); got != "dict" {
		t.Errorf("not in dict: got %q, want dict", got)
	}
	if got := wcgValidateWord("ant", "A", 3, used, dict); got != "" {
		t.Errorf("valid word: got %q, want empty", got)
	}
	if got := wcgValidateWord("", "A", 3, used, dict); got != "letter" {
		t.Errorf("empty word: got %q, want letter", got)
	}
}

func TestWCGRandomLetter(t *testing.T) {
	for i := 0; i < 50; i++ {
		l := wcgRandomLetter()
		if len(l) != 1 || l < "A" || l > "Z" {
			t.Fatalf("wcgRandomLetter: got %q", l)
		}
	}
}

func TestWCGLastLetter(t *testing.T) {
	if got := wcgLastLetter("apple"); got != "E" {
		t.Errorf("got %q, want E", got)
	}
	if got := wcgLastLetter(""); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestFormatWCGSeconds(t *testing.T) {
	cases := map[float64]string{0: "0:00", 5: "0:05", 65: "1:05", 600: "10:00"}
	for in, want := range cases {
		if got := formatWCGSeconds(in); got != want {
			t.Errorf("formatWCGSeconds(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestTTTCheckWin(t *testing.T) {
	win := [9]string{"X", "X", "X", "", "", "", "", "", ""}
	if !tttCheckWin(win, "X") {
		t.Error("top row should win for X")
	}
	diag := [9]string{"O", "", "", "", "O", "", "", "", "O"}
	if !tttCheckWin(diag, "O") {
		t.Error("diagonal should win for O")
	}
	none := [9]string{"X", "O", "X", "O", "X", "", "", "", ""}
	if tttCheckWin(none, "X") || tttCheckWin(none, "O") {
		t.Error("no line should win")
	}
}

func TestTTTRenderBoard(t *testing.T) {
	empty := [9]string{}
	got := tttRenderBoard(empty)
	if !strings.Contains(got, "1️⃣") || !strings.Contains(got, "9️⃣") {
		t.Errorf("empty board should show numbers, got %q", got)
	}
	board := [9]string{"X", "", "O", "", "X", "", "", "", ""}
	got = tttRenderBoard(board)
	if !strings.Contains(got, "❌") || !strings.Contains(got, "⭕") {
		t.Errorf("board should show X and O, got %q", got)
	}
	if strings.Count(got, "\n") != 2 {
		t.Errorf("board should have 3 rows, got %q", got)
	}
}

func TestParseGameJID(t *testing.T) {
	jid, ok := parseGameJID("923001234567")
	if !ok || jid != "923001234567@s.whatsapp.net" {
		t.Errorf("digits: got %q %v", jid, ok)
	}
	jid, ok = parseGameJID("@923001234567")
	if !ok || jid != "923001234567@s.whatsapp.net" {
		t.Errorf("@digits: got %q %v", jid, ok)
	}
	jid, ok = parseGameJID("923001234567@s.whatsapp.net")
	if !ok || jid != "923001234567@s.whatsapp.net" {
		t.Errorf("full jid: got %q %v", jid, ok)
	}
	if _, ok := parseGameJID("hello"); ok {
		t.Error("non-number should fail")
	}
	if _, ok := parseGameJID(""); ok {
		t.Error("empty should fail")
	}
}

func TestJIDNum(t *testing.T) {
	if got := jidNum("923001234567@s.whatsapp.net"); got != "923001234567" {
		t.Errorf("got %q", got)
	}
	if got := jidNum("123456@lid"); got != "123456" {
		t.Errorf("got %q", got)
	}
	if got := jidNum("plain"); got != "plain" {
		t.Errorf("got %q", got)
	}
}
