package misc

import (
	"auric/plugins/core"
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func wrapViewOnce(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		ViewOnceMessage: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapViewOnceV2(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		ViewOnceMessageV2: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapEphemeral(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		EphemeralMessage: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapViewOnceV2Extension(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		ViewOnceMessageV2Extension: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapDocumentWithCaption(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		DocumentWithCaptionMessage: &waProto.FutureProofMessage{Message: inner},
	}
}

func TestUnwrapForwardable(t *testing.T) {
	inner := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{ViewOnce: proto.Bool(true)},
	}
	cases := []struct {
		name string
		msg  *waProto.Message
	}{
		{"plain image", inner},
		{"view once", wrapViewOnce(inner)},
		{"view once v2", wrapViewOnceV2(inner)},
		{"view once v2 extension", wrapViewOnceV2Extension(inner)},
		{"ephemeral view once", wrapEphemeral(wrapViewOnce(inner))},
		{"document with caption view once", wrapDocumentWithCaption(wrapViewOnce(inner))},
		{"ephemeral v2 extension", wrapEphemeral(wrapViewOnceV2Extension(inner))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := core.UnwrapForwardable(tc.msg)
			if got.GetImageMessage() == nil {
				t.Fatal("expected image message after unwrap, got nil")
			}
		})
	}
	if got := core.UnwrapForwardable(nil); got != nil {
		t.Fatalf("expected nil for nil input, got %v", got)
	}
}

func TestMarkForwarded(t *testing.T) {
	msg := markForwarded(&waProto.Message{Conversation: proto.String("hello")})
	ext := msg.GetExtendedTextMessage()
	if ext == nil || !ext.GetContextInfo().GetIsForwarded() || ext.GetContextInfo().GetForwardingScore() != 1 {
		t.Fatalf("markForwarded did not set forwarding flags: %+v", msg)
	}
	if ext.GetText() != "hello" {
		t.Fatalf("markForwarded changed text: %q", ext.GetText())
	}
}
