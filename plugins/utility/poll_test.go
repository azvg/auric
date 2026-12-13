package utility

import (
	"auric/plugins/core"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func fakeChatJID() types.JID {
	return types.NewJID("1234567890", types.DefaultUserServer)
}

func TestParsePoll(t *testing.T) {
	q, opts, err := core.ParsePoll("Best day? | Monday | Friday")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q != "Best day?" {
		t.Fatalf("question = %q", q)
	}
	if len(opts) != 2 || opts[0] != "Monday" || opts[1] != "Friday" {
		t.Fatalf("options = %v", opts)
	}

	if _, _, err := core.ParsePoll("Only a question"); err == nil {
		t.Fatal("expected error for missing options")
	}
	if _, _, err := core.ParsePoll("Q? | only one"); err == nil {
		t.Fatal("expected error for a single option")
	}
	if _, _, err := core.ParsePoll(" | A | B"); err == nil {
		t.Fatal("expected error for empty question")
	}
	if _, _, err := core.ParsePoll("Q? | A |  | B |"); err != nil {
		t.Fatalf("empty options should be skipped, got error: %v", err)
	}
	many := "Q?"
	for i := 0; i < 13; i++ {
		many += " | opt"
	}
	if _, _, err := core.ParsePoll(many); err == nil {
		t.Fatal("expected error for >12 options")
	}
}
