package owner

import (
	"auric/plugins/core"
	"bytes"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func vvImageMsg(viewOnce bool) *waProto.Message {
	return &waProto.Message{
		ImageMessage: &waProto.ImageMessage{ViewOnce: proto.Bool(viewOnce)},
	}
}

func vvVideoMsg(viewOnce bool) *waProto.Message {
	return &waProto.Message{
		VideoMessage: &waProto.VideoMessage{ViewOnce: proto.Bool(viewOnce)},
	}
}

func vvAudioMsg(viewOnce bool) *waProto.Message {
	return &waProto.Message{
		AudioMessage: &waProto.AudioMessage{ViewOnce: proto.Bool(viewOnce)},
	}
}

func TestVVVariableSaveAndGet(t *testing.T) {
	evt := testViewOnceEvent("TESTVVVAR1")
	media, ok := core.DetectLiveViewOnceMedia(evt.Message, evt.IsViewOnce)
	if !ok {
		t.Fatal("expected view-once media in the test event")
	}
	core.SaveVV(evt.Info.ID, evt.Message, media)

	msg, got, ok := core.GetVV("TESTVVVAR1")
	if !ok || msg == nil || got.Img == nil {
		t.Fatal("expected the saved view-once to be in VV")
	}
	if got.Img.GetDirectPath() != "test-direct-path" {
		t.Fatalf("expected saved direct path, got %q", got.Img.GetDirectPath())
	}
	if _, _, ok := core.GetVV("TESTVVVARMISSING"); ok {
		t.Fatal("expected no VV entry for a missing id")
	}

	plain := &events.Message{
		Message: &waProto.Message{Conversation: proto.String("hello")},
	}
	plain.Info.ID = "TESTVVVARPLAIN"
	core.SaveIncomingVV(plain)
	if _, _, ok := core.GetVV("TESTVVVARPLAIN"); ok {
		t.Fatal("expected a plain message not to be saved in VV")
	}
}

func TestResolveVVDownload(t *testing.T) {
	setupNotesTestDB(t)

	withKey := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			Mimetype: proto.String("image/jpeg"),
			ViewOnce: proto.Bool(true),
			MediaKey: []byte("quoted-media-key-1234567890"),
		},
	}
	media, ok := resolveVVDownload(withKey, "TESTVVDOWNMISSING")
	if !ok || media.Img == nil || !bytes.Equal(media.Img.GetMediaKey(), []byte("quoted-media-key-1234567890")) {
		t.Fatal("expected the quoted media with a key to be used directly")
	}

	evt := testViewOnceEvent("TESTVVDOWN1")
	core.StoreViewOnceMedia(evt)
	hollow := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			Mimetype: proto.String("image/jpeg"),
			ViewOnce: proto.Bool(true),
		},
	}
	media, ok = resolveVVDownload(hollow, "TESTVVDOWN1")
	if !ok || media.Img == nil || media.Img.GetDirectPath() != "test-direct-path" {
		t.Fatal("expected the saved copy to be used for a hollow quote")
	}

	if _, ok := resolveVVDownload(hollow, "TESTVVDOWNMISSING"); ok {
		t.Fatal("expected no media for a hollow quote with no saved copy")
	}
}

func TestResolveRevealMediaWithKey(t *testing.T) {
	setupNotesTestDB(t)

	evt := testViewOnceEvent("TESTVVKEY1")
	core.StoreViewOnceMedia(evt)
	hollow := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			Mimetype: proto.String("image/jpeg"),
			ViewOnce: proto.Bool(true),
		},
	}
	media, ok := resolveRevealMediaWithKey(hollow, "TESTVVKEY1")
	if !ok || media.Img == nil {
		t.Fatal("expected stored media fallback, got none")
	}
	if !core.VVMediaHasMediaKey(media) {
		t.Fatal("expected the resolved media to carry a media key")
	}

	if _, ok := resolveRevealMediaWithKey(hollow, "TESTVVKEYMISSING"); ok {
		t.Fatal("expected no media for a hollow quote with no stored copy")
	}

	withKey := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			Mimetype: proto.String("image/jpeg"),
			ViewOnce: proto.Bool(true),
			MediaKey: []byte("quoted-media-key-1234567890"),
		},
	}
	media, ok = resolveRevealMediaWithKey(withKey, "TESTVVKEYMISSING")
	if !ok || media.Img == nil || !core.VVMediaHasMediaKey(media) {
		t.Fatal("expected the quoted media with a key to be usable")
	}

	if core.VVMediaHasMediaKey(core.VVMedia{}) {
		t.Fatal("expected no media key for empty media")
	}
}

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
	if !ok || media.Img == nil {
		t.Fatal("expected cached media, got none")
	}
	if media.Img.GetURL() != "https://example.invalid/media" {
		t.Fatalf("expected cached URL, got %q", media.Img.GetURL())
	}

	media, ok = resolveRevealMedia(wrapViewOnce(vvImageMsg(true)), "TESTVVRESOLVEMISSING")
	if !ok || media.Img == nil {
		t.Fatal("expected media from wrapped quote, got none")
	}

	plain := &waProto.Message{Conversation: proto.String("hello")}
	if _, ok := resolveRevealMedia(plain, "TESTVVRESOLVEMISSING"); ok {
		t.Fatal("expected no media for plain text, got some")
	}
}

func TestResolveRevealMediaStoredFallback(t *testing.T) {
	setupNotesTestDB(t)

	evt := testViewOnceEvent("TESTVVRESOLVE2")
	core.StoreViewOnceMedia(evt)

	strippedQuote := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			Mimetype: proto.String("image/jpeg"),
			ViewOnce: proto.Bool(true),
		},
	}
	media, ok := resolveRevealMedia(strippedQuote, "TESTVVRESOLVE2")
	if !ok || media.Img == nil {
		t.Fatal("expected stored media fallback, got none")
	}
	if media.Img.GetDirectPath() != "test-direct-path" {
		t.Fatalf("expected stored direct path, got %q", media.Img.GetDirectPath())
	}
}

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
