package sticker

import (
	"auric/plugins/core"
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestAstickerRegistered(t *testing.T) {
	cmd := core.FindCommand("asticker")
	if cmd == nil {
		t.Fatal("expected asticker command to be registered")
	}
	if cmd.Category != "sticker" {
		t.Fatalf("asticker should be in sticker category, got %q", cmd.Category)
	}
}

func findField(data []byte, num protowire.Number) []byte {
	for len(data) > 0 {
		n, typ, tagLen := protowire.ConsumeTag(data)
		if tagLen < 0 {
			return nil
		}
		data = data[tagLen:]
		var v []byte
		var vLen int
		switch typ {
		case protowire.BytesType:
			v, vLen = protowire.ConsumeBytes(data)
		case protowire.VarintType:
			_, vLen = protowire.ConsumeVarint(data)
		case protowire.Fixed32Type:
			_, vLen = protowire.ConsumeFixed32(data)
		case protowire.Fixed64Type:
			_, vLen = protowire.ConsumeFixed64(data)
		default:
			return nil
		}
		if vLen < 0 {
			return nil
		}
		if n == num && typ == protowire.BytesType {
			return v
		}
		data = data[vLen:]
	}
	return nil
}

func TestSetStickerAudio(t *testing.T) {
	sticker := &waProto.StickerMessage{Mimetype: proto.String("image/webp")}
	audio := &waProto.AudioMessage{
		URL:      proto.String("https://example.com/audio.enc"),
		Mimetype: proto.String("audio/ogg; codecs=opus"),
		PTT:      proto.Bool(true),
	}
	if err := setStickerAudio(sticker, audio); err != nil {
		t.Fatal(err)
	}
	msg := &waProto.Message{
		AudioStickerMessage: &waProto.FutureProofMessage{
			Message: &waProto.Message{StickerMessage: sticker},
		},
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	wrapper := findField(data, 134)
	if wrapper == nil {
		t.Fatal("audioStickerMessage field 134 missing")
	}
	inner := findField(wrapper, 1)
	if inner == nil {
		t.Fatal("inner message missing")
	}
	stickerBytes := findField(inner, 26)
	if stickerBytes == nil {
		t.Fatal("stickerMessage field missing")
	}
	audioBytes := findField(stickerBytes, 26)
	if audioBytes == nil {
		t.Fatal("sticker audioMessage field 26 missing")
	}
	var decodedAudio waProto.AudioMessage
	if err := proto.Unmarshal(audioBytes, &decodedAudio); err != nil {
		t.Fatal(err)
	}
	if decodedAudio.GetURL() != audio.GetURL() || !decodedAudio.GetPTT() {
		t.Fatalf("audio message mismatch: %+v", &decodedAudio)
	}
}
