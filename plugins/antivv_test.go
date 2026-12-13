package plugins

import (
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestAntiVVContextInfo(t *testing.T) {
	evt := &events.Message{
		Message: &waProto.Message{
			ImageMessage: &waProto.ImageMessage{ViewOnce: proto.Bool(true)},
		},
		RawMessage: wrapViewOnce(&waProto.Message{
			ImageMessage: &waProto.ImageMessage{ViewOnce: proto.Bool(true)},
		}),
	}
	evt.Info.ID = "TESTVVCTX1"
	evt.Info.Sender = types.NewJID("923001234567", types.DefaultUserServer)
	evt.Info.Chat = types.NewJID("120363011111111111", types.GroupServer)

	ci := antiVVContextInfo(evt)
	if ci.GetStanzaID() != "TESTVVCTX1" {
		t.Fatalf("expected the original message id, got %q", ci.GetStanzaID())
	}
	if ci.GetParticipant() != "923001234567@s.whatsapp.net" {
		t.Fatalf("expected the original sender, got %q", ci.GetParticipant())
	}
	if ci.GetRemoteJID() != "120363011111111111@g.us" {
		t.Fatalf("expected the original chat so the quote jumps to it, got %q", ci.GetRemoteJID())
	}
	if ci.GetQuotedMessage() != evt.RawMessage {
		t.Fatal("expected the original message quoted, so its view-once clock icon shows")
	}
	if ci.GetIsForwarded() || ci.GetForwardingScore() != 0 {
		t.Fatal("expected no forward marking — the revealed media is a reply, not a forward")
	}

	// Sender arrived as a LID: the quote must use the phone number so
	// WhatsApp shows the contact name, not "@<push name>".
	evt.Info.Sender = types.NewJID("123456789012345", types.HiddenUserServer)
	evt.Info.SenderAlt = types.NewJID("923001234567", types.DefaultUserServer)
	ci = antiVVContextInfo(evt)
	if ci.GetParticipant() != "923001234567@s.whatsapp.net" {
		t.Fatalf("expected the phone number as quoted participant for a LID sender, got %q", ci.GetParticipant())
	}
}

func TestAntiVVHeader(t *testing.T) {
	evt := &events.Message{}
	evt.Info.PushName = "zaelix"
	evt.Info.Sender = types.NewJID("923001234567", types.DefaultUserServer)
	if got := antiVVHeader(evt); got != "*View-once*\n👤 @~zaelix" {
		t.Fatalf("expected push-name header, got %q", got)
	}

	evt.Info.PushName = ""
	if got := antiVVHeader(evt); got != "*View-once*\n👤 @923001234567" {
		t.Fatalf("expected number header, got %q", got)
	}
}

func TestExtractViewOnceMedia(t *testing.T) {
	cases := []struct {
		name string
		msg  *waProto.Message
		isVO bool
		want string
	}{
		{"wrapped image", wrapViewOnce(vvImageMsg(true)), false, "image"},
		{"wrapped image no flag", wrapViewOnce(vvImageMsg(false)), false, "image"},
		{"v2 wrapped video", wrapViewOnceV2(vvVideoMsg(true)), false, "video"},
		{"v2 wrapped video no flag", wrapViewOnceV2(vvVideoMsg(false)), false, "video"},
		{"ephemeral wrapped image", wrapEphemeral(wrapViewOnce(vvImageMsg(true))), false, "image"},
		{"ephemeral wrapped audio", wrapEphemeral(wrapViewOnceV2(vvAudioMsg(true))), false, "audio"},
		{"direct image flag", vvImageMsg(true), false, "image"},
		{"direct video flag", vvVideoMsg(true), false, "video"},
		{"direct audio flag", vvAudioMsg(true), false, "audio"},
		{"direct image no flag", vvImageMsg(false), false, ""},
		{"direct video no flag", vvVideoMsg(false), false, ""},
		{"direct image no flag library viewonce", vvImageMsg(false), true, "image"},
		{"direct video no flag library viewonce", vvVideoMsg(false), true, "video"},
		{"direct audio no flag library viewonce", vvAudioMsg(false), true, "audio"},
		{"plain text", &waProto.Message{Conversation: proto.String("hello")}, false, ""},
		{"plain text library viewonce", &waProto.Message{Conversation: proto.String("hello")}, true, ""},
		{"empty", &waProto.Message{}, false, ""},
		{"nil", nil, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			media, ok := extractViewOnceMedia(tc.msg, tc.isVO)
			got := ""
			switch {
			case media.img != nil:
				got = "image"
			case media.vid != nil:
				got = "video"
			case media.aud != nil:
				got = "audio"
			}
			if tc.want == "" && ok {
				t.Fatalf("expected no view-once media, got %q", got)
			}
			if tc.want != "" {
				if !ok {
					t.Fatalf("expected %q view-once media, got none", tc.want)
				}
				if got != tc.want {
					t.Fatalf("expected %q, got %q", tc.want, got)
				}
			}
		})
	}
}

func TestDetectLiveViewOnceMedia(t *testing.T) {
	cases := []struct {
		name string
		msg  *waProto.Message
		isVO bool
		want string
	}{
		{"bare image with flag", vvImageMsg(true), false, "image"},
		{"bare video with flag", vvVideoMsg(true), false, "video"},
		{"bare audio with flag", vvAudioMsg(true), false, "audio"},
		{"bare image no flag", vvImageMsg(false), false, ""},
		{"bare image no flag library viewonce", vvImageMsg(false), true, "image"},
		{"wrapped view-once image", wrapViewOnce(vvImageMsg(true)), false, "image"},
		{"wrapped image no flag", wrapViewOnce(vvImageMsg(false)), false, "image"},
		{"v2 wrapped video no flag", wrapViewOnceV2(vvVideoMsg(false)), false, "video"},
		{"ephemeral wrapped image no flag", wrapEphemeral(wrapViewOnce(vvImageMsg(false))), false, "image"},
		{"ephemeral normal image is not view-once", wrapEphemeral(vvImageMsg(false)), false, ""},
		{"ephemeral view-once image", wrapEphemeral(wrapViewOnce(vvImageMsg(true))), false, "image"},
		{"plain text", &waProto.Message{Conversation: proto.String("hello")}, false, ""},
		{"plain text library viewonce", &waProto.Message{Conversation: proto.String("hello")}, true, ""},
		{"nil", nil, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			media, ok := detectLiveViewOnceMedia(tc.msg, tc.isVO)
			got := ""
			switch {
			case media.img != nil:
				got = "image"
			case media.vid != nil:
				got = "video"
			case media.aud != nil:
				got = "audio"
			}
			if tc.want == "" && ok {
				t.Fatalf("expected no view-once media, got %q", got)
			}
			if tc.want != "" {
				if !ok {
					t.Fatalf("expected %q view-once media, got none", tc.want)
				}
				if got != tc.want {
					t.Fatalf("expected %q, got %q", tc.want, got)
				}
			}
		})
	}
}

func TestParseVVMode(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"g", "g", true},
		{"G", "g", true},
		{"on", "g", true},
		{"ON", "g", true},
		{"enable", "g", true},
		{"group", "g", true},
		{"here", "g", true},
		{"p", "p", true},
		{"P", "p", true},
		{"pm", "p", true},
		{"me", "p", true},
		{"null", "off", true},
		{"NULL", "off", true},
		{"off", "off", true},
		{"disable", "off", true},
		{"none", "off", true},
		{"923001234567", "923001234567@s.whatsapp.net", true},
		{"923001234567@s.whatsapp.net", "923001234567@s.whatsapp.net", true},
		{"120363012345678901@g.us", "120363012345678901@g.us", true},
		{"  g  ", "g", true},
		{"abc", "", false},
		{"", "", false},
		{"12ab34", "", false},
		{"@s.whatsapp.net", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, ok := parseVVMode(tc.in)
			if ok != tc.ok {
				t.Fatalf("parseVVMode(%q): ok=%v, want %v", tc.in, ok, tc.ok)
			}
			if got != tc.want {
				t.Fatalf("parseVVMode(%q): got %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestAntiVVStorage(t *testing.T) {
	setupNotesTestDB(t)
	chat := fakeChatJID().String()

	if got := getAntiVV(chat); got != "" {
		t.Fatalf("expected empty mode, got %q", got)
	}
	setAntiVV(chat, "g")
	if got := getAntiVV(chat); got != "g" {
		t.Fatalf("expected mode g, got %q", got)
	}
	setAntiVV(chat, "923001234567@s.whatsapp.net")
	if got := getAntiVV(chat); got != "923001234567@s.whatsapp.net" {
		t.Fatalf("expected JID mode, got %q", got)
	}
	setAntiVV(chat, "off")
	if got := getAntiVV(chat); got != "off" {
		t.Fatalf("expected mode off, got %q", got)
	}
	setAntiVV(chat, "")
	if got := getAntiVV(chat); got != "" {
		t.Fatalf("expected mode cleared, got %q", got)
	}
}

func TestShouldRequestViewOnce(t *testing.T) {
	if shouldRequestViewOnce("") {
		t.Fatalf("expected no request for an empty message id")
	}
	if !shouldRequestViewOnce("TESTVVREQ1") {
		t.Fatalf("expected the first request for a message to be allowed")
	}
	if shouldRequestViewOnce("TESTVVREQ1") {
		t.Fatalf("expected a repeated request for the same message to be blocked")
	}
	if !shouldRequestViewOnce("TESTVVREQ2") {
		t.Fatalf("expected a request for a different message to be allowed")
	}
}

func TestRelayViewOnceMedia(t *testing.T) {
	img := &waProto.ImageMessage{
		ViewOnce:   proto.Bool(true),
		Mimetype:   proto.String("image/jpeg"),
		Caption:    proto.String("hello"),
		DirectPath: proto.String("/direct/path"),
		MediaKey:   []byte{1, 2, 3},
	}
	relayed := relayViewOnceMedia(vvMedia{img: img})
	if relayed == nil || relayed.GetImageMessage() == nil {
		t.Fatalf("expected a relayed image message")
	}
	if relayed.GetImageMessage().GetViewOnce() {
		t.Fatalf("expected viewOnce stripped on the relayed copy")
	}
	if got := relayed.GetImageMessage().GetCaption(); got != "hello" {
		t.Fatalf("expected caption preserved, got %q", got)
	}
	if got := relayed.GetImageMessage().GetDirectPath(); got != "/direct/path" {
		t.Fatalf("expected direct path preserved, got %q", got)
	}
	// The original must not be mutated.
	if !img.GetViewOnce() {
		t.Fatalf("expected the original image to still be view-once")
	}

	vid := &waProto.VideoMessage{ViewOnce: proto.Bool(true), Mimetype: proto.String("video/mp4")}
	relayed = relayViewOnceMedia(vvMedia{vid: vid})
	if relayed == nil || relayed.GetVideoMessage() == nil || relayed.GetVideoMessage().GetViewOnce() {
		t.Fatalf("expected a relayed video with viewOnce stripped")
	}

	aud := &waProto.AudioMessage{ViewOnce: proto.Bool(true), Mimetype: proto.String("audio/ogg")}
	relayed = relayViewOnceMedia(vvMedia{aud: aud})
	if relayed == nil || relayed.GetAudioMessage() == nil || relayed.GetAudioMessage().GetViewOnce() {
		t.Fatalf("expected a relayed audio with viewOnce stripped")
	}

	if relayed := relayViewOnceMedia(vvMedia{}); relayed != nil {
		t.Fatalf("expected nil for empty media, got %v", relayed)
	}
}

func TestDetectViewOnceFromEvent(t *testing.T) {
	// Live events arrive already unwrapped by whatsmeow: Message is the
	// inner image, RawMessage still holds the wrapper.
	evt := &events.Message{
		Message:    vvImageMsg(false),
		RawMessage: wrapViewOnce(vvImageMsg(false)),
	}
	if _, ok := detectViewOnceFromEvent(evt); !ok {
		t.Fatalf("expected detection via RawMessage wrapper")
	}

	evt = &events.Message{
		Message:    vvImageMsg(false),
		RawMessage: vvImageMsg(false),
		IsViewOnce: true,
	}
	if _, ok := detectViewOnceFromEvent(evt); !ok {
		t.Fatalf("expected detection via evt.IsViewOnce")
	}

	evt = &events.Message{
		Message: vvImageMsg(false),
	}
	if _, ok := detectViewOnceFromEvent(evt); ok {
		t.Fatalf("expected no detection for a plain image")
	}
}

func TestVVDownloadInfo(t *testing.T) {
	img := &waProto.ImageMessage{
		DirectPath: proto.String("abc"),
		MediaKey:   []byte{1, 2, 3},
	}
	if !vvMediaHasDownloadInfo(vvMedia{img: img}) {
		t.Fatalf("expected download info present")
	}
	img2 := &waProto.ImageMessage{}
	if vvMediaHasDownloadInfo(vvMedia{img: img2}) {
		t.Fatalf("expected no download info for a media-less image")
	}
	if vvMediaHasDownloadInfo(vvMedia{}) {
		t.Fatalf("expected no download info for empty media")
	}
}

// TestOwnerLIDSudo is the regression test for .setvv not working: the
// owner sends commands from a LID (@lid), not their phone number, and
// their LID was never added to the sudo list. They must still be treated
// as sudo/owner.
func TestOwnerLIDSudo(t *testing.T) {
	oldOwner := ownerPhone
	oldSudoers := BotSettings.Sudoers
	defer func() {
		ownerPhone = oldOwner
		BotSettings.Sudoers = oldSudoers
	}()
	ownerPhone = "923001234567"
	BotSettings.Sudoers = []string{}

	ownerEvt := &events.Message{}
	ownerEvt.Info.Sender = types.NewJID("123456789012345", types.HiddenUserServer)
	ownerEvt.Info.SenderAlt = types.NewJID("923001234567", types.DefaultUserServer)
	ownerEvt.Info.Chat = types.NewJID("120363012345678901", types.GroupServer)
	isSudo, isOwner := isSenderSudoOrOwner(ownerEvt)
	if !isOwner {
		t.Fatalf("expected LID owner to be recognised as owner")
	}
	if !isSudo {
		t.Fatalf("expected LID owner to be recognised as sudo")
	}

	otherEvt := &events.Message{}
	otherEvt.Info.Sender = types.NewJID("987654321098765", types.HiddenUserServer)
	otherEvt.Info.SenderAlt = types.NewJID("923009998877", types.DefaultUserServer)
	otherEvt.Info.Chat = types.NewJID("120363012345678901", types.GroupServer)
	isSudo, isOwner = isSenderSudoOrOwner(otherEvt)
	if isOwner || isSudo {
		t.Fatalf("expected non-owner to be neither owner nor sudo, got sudo=%v owner=%v", isSudo, isOwner)
	}
}
