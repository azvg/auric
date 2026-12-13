package plugins

import (
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestHasGroupStatusWrapper(t *testing.T) {
	inner := &waProto.FutureProofMessage{Message: &waProto.Message{Conversation: proto.String("hi")}}
	if !hasGroupStatusWrapper(&waProto.Message{GroupStatusMessageV2: inner}) {
		t.Fatal("expected group status v2 to be detected")
	}
	if !hasGroupStatusWrapper(&waProto.Message{GroupStatusMessage: inner}) {
		t.Fatal("expected group status v1 to be detected")
	}
	if hasGroupStatusWrapper(&waProto.Message{Conversation: proto.String("hi")}) {
		t.Fatal("plain text must not be detected")
	}
	if hasGroupStatusWrapper(nil) {
		t.Fatal("nil message must not be detected")
	}
}

func TestAntistatusRegistered(t *testing.T) {
	cmd := findCommand("antistatus")
	if cmd == nil {
		t.Fatal("expected antistatus command to be registered")
	}
	if !cmd.IsGroup || cmd.Category != "group" {
		t.Fatalf("antistatus should be a group command, got IsGroup=%v Category=%q", cmd.IsGroup, cmd.Category)
	}
}
