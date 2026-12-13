package misc

import "testing"

func TestParseForwardTargets(t *testing.T) {
	targets := parseForwardTargets("923001234567, 120363025555555555@g.us, 923001234568@s.whatsapp.net")
	if len(targets) != 3 {
		t.Fatalf("expected 3 targets, got %d: %v", len(targets), targets)
	}
	if targets[0].Server != "s.whatsapp.net" || targets[0].User != "923001234567" {
		t.Fatalf("phone target = %v", targets[0])
	}
	if targets[1].Server != "g.us" {
		t.Fatalf("group target = %v", targets[1])
	}
	if targets[2].User != "923001234568" {
		t.Fatalf("jid target = %v", targets[2])
	}
	if len(parseForwardTargets("not-a-number")) != 0 {
		t.Fatal("invalid target should be dropped")
	}
}
