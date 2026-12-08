package plugins

import (
	"strings"
	"testing"
	"unicode"
)

func TestWordChainWordList(t *testing.T) {
	if len(wordChainWordList) < 200 {
		t.Fatalf("word list has %d words, want at least 200", len(wordChainWordList))
	}
	seen := map[string]bool{}
	for _, w := range wordChainWordList {
		if w == "" || len(w) < 3 {
			t.Errorf("word %q is too short", w)
		}
		if w != strings.ToLower(w) {
			t.Errorf("word %q is not lowercase", w)
		}
		for _, r := range w {
			if !unicode.IsLetter(r) {
				t.Errorf("word %q contains non-letter %q", w, r)
			}
		}
		if seen[w] {
			t.Errorf("duplicate word %q", w)
		}
		seen[w] = true
	}
	if len(wordChainDict) != len(wordChainWordList) {
		t.Errorf("dictionary size %d != list size %d", len(wordChainDict), len(wordChainWordList))
	}
}

func TestIsChainWord(t *testing.T) {
	valid := []string{"apple", "hello", "xylophone", "Zebra"}
	for _, w := range valid {
		if !isChainWord(w) {
			t.Errorf("isChainWord(%q) = false", w)
		}
	}
	invalid := []string{"", "ok", "a", "hi!", "well-done", "hello world", "abc123", "it's"}
	for _, w := range invalid {
		if isChainWord(w) {
			t.Errorf("isChainWord(%q) = true", w)
		}
	}
}

func TestLastLetter(t *testing.T) {
	if got := lastLetter("apple"); got != "e" {
		t.Errorf("lastLetter(apple) = %q", got)
	}
	if got := lastLetter("Zebra"); got != "a" {
		t.Errorf("lastLetter(Zebra) = %q", got)
	}
	if got := lastLetter(""); got != "" {
		t.Errorf("lastLetter(\"\") = %q", got)
	}
}

func TestValidWordChainMove(t *testing.T) {
	used := map[string]bool{"apple": true, "elephant": true}
	if !validWordChainMove("tiger", "elephant", used) {
		t.Error("tiger after elephant should be valid")
	}
	if validWordChainMove("apple", "elephant", used) {
		t.Error("apple is already used")
	}
	if validWordChainMove("eagle", "elephant", used) {
		t.Error("eagle does not start with 't'")
	}
	if validWordChainMove("to", "elephant", used) {
		t.Error("two-letter word should be invalid")
	}
	if validWordChainMove("t1ger", "elephant", used) {
		t.Error("word with a digit should be invalid")
	}
	if !validWordChainMove("egg", "apple", map[string]bool{"apple": true}) {
		t.Error("egg after apple should be valid")
	}
}

func TestTTTWinner(t *testing.T) {
	cases := []struct {
		board [9]string
		want  string
	}{
		{[9]string{"X", "X", "X", "", "", "", "", "", ""}, "X"},
		{[9]string{"", "", "", "O", "O", "O", "", "", ""}, "O"},
		{[9]string{"", "", "", "", "", "", "X", "X", "X"}, "X"},
		{[9]string{"X", "", "", "X", "", "", "X", "", ""}, "X"},
		{[9]string{"", "O", "", "", "O", "", "", "O", ""}, "O"},
		{[9]string{"", "", "X", "", "", "X", "", "", "X"}, "X"},
		{[9]string{"X", "", "", "", "X", "", "", "", "X"}, "X"},
		{[9]string{"", "", "O", "", "O", "", "O", "", ""}, "O"},
		{[9]string{"X", "O", "X", "X", "O", "O", "O", "X", "X"}, ""},
		{[9]string{"X", "", "", "", "O", "", "", "", ""}, ""},
		{[9]string{"", "", "", "", "", "", "", "", ""}, ""},
	}
	for i, c := range cases {
		if got := tttWinner(c.board); got != c.want {
			t.Errorf("case %d: tttWinner = %q, want %q", i, got, c.want)
		}
	}
}

func TestTTTIsDraw(t *testing.T) {
	full := [9]string{"X", "O", "X", "X", "O", "O", "O", "X", "X"}
	if !tttIsDraw(full) {
		t.Error("full board with no winner should be a draw")
	}
	winBoard := [9]string{"X", "X", "X", "O", "O", "", "", "", ""}
	if tttIsDraw(winBoard) {
		t.Error("board with a winner is not a draw")
	}
	partial := [9]string{"X", "", "", "", "", "", "", "", ""}
	if tttIsDraw(partial) {
		t.Error("partial board is not a draw")
	}
}

func TestRenderTTTBoard(t *testing.T) {
	empty := renderTTTBoard([9]string{})
	if empty != "1 | 2 | 3\n---------\n4 | 5 | 6\n---------\n7 | 8 | 9" {
		t.Errorf("empty board:\n%s", empty)
	}
	played := renderTTTBoard([9]string{"X", "", "O", "", "X", "", "", "", "O"})
	if !strings.Contains(played, "X | 2 | O") || !strings.Contains(played, "4 | X | 6") {
		t.Errorf("played board:\n%s", played)
	}
}
