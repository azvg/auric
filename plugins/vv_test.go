package plugins

import (
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestLookupCachedMessage(t *testing.T) {
	evt := &events.Message{
		Message: &waProto.Message{
			ImageMessage: &waProto.ImageMessage{
				URL:      proto.String("https://example.invalid/media"),
				Mimetype: proto.String("image/jpeg"),
				ViewOnce: proto.Bool(true),
			},
		},
	}
	evt.Info.ID = "TESTVVLOOKUP1"
	msgCache.Lock()
	msgCache.m["TESTVVLOOKUP1"] = &cachedMsg{msg: evt, expiresAt: time.Now().Add(10 * time.Minute)}
	msgCache.Unlock()
	defer func() {
		msgCache.Lock()
		delete(msgCache.m, "TESTVVLOOKUP1")
		msgCache.Unlock()
	}()

	got := lookupCachedMessage("TESTVVLOOKUP1")
	if got == nil || got.GetImageMessage() == nil {
		t.Fatal("expected cached image message, got nil")
	}
	if got.GetImageMessage().GetURL() != "https://example.invalid/media" {
		t.Fatalf("expected cached URL, got %q", got.GetImageMessage().GetURL())
	}
	if got := lookupCachedMessage("TESTVVLOOKUPMISSING"); got != nil {
		t.Fatalf("expected nil for missing id, got %v", got)
	}
	if got := lookupCachedMessage(""); got != nil {
		t.Fatalf("expected nil for empty id, got %v", got)
	}
}

func TestResolveRevealMedia(t *testing.T) {
	evt := &events.Message{
		Message: &waProto.Message{
			ImageMessage: &waProto.ImageMessage{
				URL:      proto.String("https://example.invalid/media"),
				Mimetype: proto.String("image/jpeg"),
				ViewOnce: proto.Bool(true),
			},
		},
	}
	evt.Info.ID = "TESTVVRESOLVE1"
	msgCache.Lock()
	msgCache.m["TESTVVRESOLVE1"] = &cachedMsg{msg: evt, expiresAt: time.Now().Add(10 * time.Minute)}
	msgCache.Unlock()
	defer func() {
		msgCache.Lock()
		delete(msgCache.m, "TESTVVRESOLVE1")
		msgCache.Unlock()
	}()

	strippedQuote := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			Mimetype: proto.String("image/jpeg"),
			ViewOnce: proto.Bool(true),
		},
	}
	media, ok := resolveRevealMedia(strippedQuote, "TESTVVRESOLVE1")
	if !ok || media.img == nil {
		t.Fatal("expected cached media, got none")
	}
	if media.img.GetURL() != "https://example.invalid/media" {
		t.Fatalf("expected cached URL, got %q", media.img.GetURL())
	}

	media, ok = resolveRevealMedia(wrapViewOnce(vvImageMsg(true)), "TESTVVRESOLVEMISSING")
	if !ok || media.img == nil {
		t.Fatal("expected media from wrapped quote, got none")
	}

	plain := &waProto.Message{Conversation: proto.String("hello")}
	if _, ok := resolveRevealMedia(plain, "TESTVVRESOLVEMISSING"); ok {
		t.Fatal("expected no media for plain text, got some")
	}
}
