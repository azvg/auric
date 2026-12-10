package plugins

import (
	"bytes"
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func testViewOnceEvent(id string) *events.Message {
	evt := &events.Message{
		IsViewOnce: true,
		Message: &waProto.Message{
			ImageMessage: &waProto.ImageMessage{
				DirectPath:    proto.String("test-direct-path"),
				MediaKey:      []byte("test-media-key-12345678901234"),
				FileSHA256:    []byte("test-file-sha256-123456789012"),
				FileEncSHA256: []byte("test-enc-sha256-1234567890123"),
				Mimetype:      proto.String("image/jpeg"),
				FileLength:    proto.Uint64(12345),
				Caption:       proto.String("hello"),
				ViewOnce:      proto.Bool(true),
			},
		},
	}
	evt.Info.ID = id
	return evt
}

func TestStoreGetViewOnceMedia(t *testing.T) {
	setupNotesTestDB(t)

	evt := testViewOnceEvent("TESTVVSTORE1")
	storeViewOnceMedia(evt)

	media, ok := getStoredViewOnceMedia("TESTVVSTORE1")
	if !ok || media.img == nil {
		t.Fatal("expected stored image media, got none")
	}
	if media.img.GetDirectPath() != "test-direct-path" {
		t.Fatalf("expected stored direct path, got %q", media.img.GetDirectPath())
	}
	if !bytes.Equal(media.img.GetMediaKey(), []byte("test-media-key-12345678901234")) {
		t.Fatal("expected stored media key to match")
	}
	if media.img.GetCaption() != "hello" {
		t.Fatalf("expected stored caption, got %q", media.img.GetCaption())
	}
	if media.img.GetFileLength() != 12345 {
		t.Fatalf("expected stored file length, got %d", media.img.GetFileLength())
	}

	if _, ok := getStoredViewOnceMedia("TESTVVSTOREMISSING"); ok {
		t.Fatal("expected no media for missing id")
	}

	plain := &events.Message{
		Message: &waProto.Message{Conversation: proto.String("hello")},
	}
	plain.Info.ID = "TESTVVSTOREPLAIN"
	storeViewOnceMedia(plain)
	if _, ok := getStoredViewOnceMedia("TESTVVSTOREPLAIN"); ok {
		t.Fatal("expected plain text not to be stored")
	}
}

func TestResolveRevealMediaStoredFallback(t *testing.T) {
	setupNotesTestDB(t)

	evt := testViewOnceEvent("TESTVVRESOLVE2")
	storeViewOnceMedia(evt)

	strippedQuote := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			Mimetype: proto.String("image/jpeg"),
			ViewOnce: proto.Bool(true),
		},
	}
	media, ok := resolveRevealMedia(strippedQuote, "TESTVVRESOLVE2")
	if !ok || media.img == nil {
		t.Fatal("expected stored media fallback, got none")
	}
	if media.img.GetDirectPath() != "test-direct-path" {
		t.Fatalf("expected stored direct path, got %q", media.img.GetDirectPath())
	}
}
