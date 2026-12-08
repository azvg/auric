package plugins

import (
	"strings"
	"testing"
)

func TestParseVoteNumber(t *testing.T) {
	cases := []struct {
		in    string
		count int
		want  int
		ok    bool
	}{
		{"1", 4, 0, true},
		{"4", 4, 3, true},
		{"8", 8, 7, true},
		{" 3 ", 4, 2, true},
		{"0", 4, 0, false},
		{"5", 4, 0, false},
		{"9", 8, 0, false},
		{"abc", 4, 0, false},
		{"", 4, 0, false},
		{"1.5", 4, 0, false},
		{"-1", 4, 0, false},
	}
	for _, c := range cases {
		got, ok := parseVoteNumber(c.in, c.count)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseVoteNumber(%q, %d) = %d, %v; want %d, %v", c.in, c.count, got, ok, c.want, c.ok)
		}
	}
}

func TestVoteTally(t *testing.T) {
	votes := map[string]int{
		"111": 0,
		"222": 1,
		"333": 1,
		"444": 2,
		"555": 1,
	}
	tally := voteTally(votes, 3)
	if len(tally) != 3 || tally[0] != 1 || tally[1] != 3 || tally[2] != 1 {
		t.Errorf("voteTally = %v, want [1 3 1]", tally)
	}
	votes["666"] = 99
	tally = voteTally(votes, 3)
	if tally[0] != 1 || tally[1] != 3 || tally[2] != 1 {
		t.Errorf("voteTally with stale index = %v", tally)
	}
	if got := voteTally(map[string]int{}, 2); len(got) != 2 || got[0] != 0 || got[1] != 0 {
		t.Errorf("empty tally = %v", got)
	}
}

func TestFormatVoteResult(t *testing.T) {
	options := []string{"Pizza", "Pasta", "Salad"}
	votes := map[string]int{"111": 0, "222": 0, "333": 1, "444": 1, "555": 1}
	out := formatVoteResult("What should we eat?", options, votes)
	if !strings.Contains(out, "What should we eat?") {
		t.Errorf("result missing question:\n%s", out)
	}
	if !strings.Contains(out, "1. Pasta — 3 vote(s) (60%)") {
		t.Errorf("result missing top option:\n%s", out)
	}
	if !strings.Contains(out, "2. Pizza — 2 vote(s) (40%)") {
		t.Errorf("result missing second option:\n%s", out)
	}
	if !strings.Contains(out, "3. Salad — 0 vote(s) (0%)") {
		t.Errorf("result missing third option:\n%s", out)
	}
	if !strings.Contains(out, "5 vote(s) total") {
		t.Errorf("result missing total:\n%s", out)
	}

	empty := formatVoteResult("Q?", []string{"A", "B"}, map[string]int{})
	if !strings.Contains(empty, "0 vote(s) (0%)") || !strings.Contains(empty, "0 vote(s) total") {
		t.Errorf("empty result:\n%s", empty)
	}
}
