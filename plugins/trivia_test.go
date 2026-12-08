package plugins

import (
	"testing"
)

func TestParseTriviaAnswer(t *testing.T) {
	cases := map[string]int{
		"A": 0, "a": 0, "1": 0,
		"B": 1, "b": 1, "2": 1,
		"C": 2, "c": 2, "3": 2,
		"D": 3, "d": 3, "4": 3,
		"": -1, "E": -1, "5": -1, "AB": -1, "yes": -1, " A ": 0,
	}
	for in, want := range cases {
		if got := parseTriviaAnswer(in); got != want {
			t.Errorf("parseTriviaAnswer(%q): got %d, want %d", in, got, want)
		}
	}
}

func TestTriviaBank(t *testing.T) {
	if len(triviaBank) < 30 {
		t.Fatalf("trivia bank has %d questions, want at least 30", len(triviaBank))
	}
	seen := map[string]bool{}
	for i, q := range triviaBank {
		if q.Question == "" {
			t.Errorf("question %d: empty text", i)
		}
		if seen[q.Question] {
			t.Errorf("question %d: duplicate question %q", i, q.Question)
		}
		seen[q.Question] = true
		for j, opt := range q.Options {
			if opt == "" {
				t.Errorf("question %d: option %d is empty", i, j)
			}
		}
		if q.Answer < 0 || q.Answer > 3 {
			t.Errorf("question %d: answer index %d out of range", i, q.Answer)
		}
		if got := formatTriviaQuestion(q); got == "" {
			t.Errorf("question %d: formatted output empty", i)
		}
	}
}
