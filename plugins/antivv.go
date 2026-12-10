package plugins

import (
	"context"
	"fmt"
	"os"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func init() {
	Register(&Command{Pattern: "setvv", IsSudo: true, Category: "utility", Func: setvvCmd})
	Register(&Command{Pattern: "getvv", Category: "utility", Func: getvvCmd})
	RegisterModerationHook(handleAntiVV)
}

func parseVVMode(arg string) (string, bool) {
	arg = strings.ToLower(strings.TrimSpace(arg))
	switch arg {
	case "g", "p":
		return arg, true
	case "null", "off":
		return "", true
	}
	var jid types.JID
	var err error
	if strings.Contains(arg, "@") {
		jid, err = types.ParseJID(arg)
	} else if isAllDigits(arg) {
		jid, err = types.ParseJID(arg + "@" + types.DefaultUserServer)
	} else {
		return "", false
	}
	if err != nil || jid.User == "" {
		return "", false
	}
	return jid.String(), true
}

func setvvCmd(ctx *Context) error {
	arg := strings.TrimSpace(ctx.Text)
	if arg == "" {
		ctx.Reply(T().SetVVUsage)
		return nil
	}
	mode, ok := parseVVMode(arg)
	if !ok {
		ctx.Reply(T().SetVVInvalid)
		return nil
	}
	setAntiVV(ctx.Event.Info.Chat.String(), mode)
	if mode == "" {
		ctx.Reply(T().SetVVDisabled)
		return nil
	}
	ctx.Reply(fmt.Sprintf(T().SetVVUpdated, mode))
	return nil
}

func getvvCmd(ctx *Context) error {
	mode := getAntiVV(ctx.Event.Info.Chat.String())
	if mode == "" {
		ctx.Reply(T().GetVVNotSet)
		return nil
	}
	ctx.Reply(fmt.Sprintf(T().GetVVValue, mode))
	return nil
}

type vvMedia struct {
	img *waProto.ImageMessage
	vid *waProto.VideoMessage
	aud *waProto.AudioMessage
}

func extractViewOnceMedia(msg *waProto.Message, isViewOnce bool) (vvMedia, bool) {
	inner := unwrapForwardable(msg)
	wrapped := inner != msg
	if img := inner.GetImageMessage(); img != nil && (wrapped || isViewOnce || img.GetViewOnce()) {
		return vvMedia{img: img}, true
	}
	if vid := inner.GetVideoMessage(); vid != nil && (wrapped || isViewOnce || vid.GetViewOnce()) {
		return vvMedia{vid: vid}, true
	}
	if aud := inner.GetAudioMessage(); aud != nil && (wrapped || isViewOnce || aud.GetViewOnce()) {
		return vvMedia{aud: aud}, true
	}
	return vvMedia{}, false
}

func resolveVVDestination(client *whatsmeow.Client, evt *events.Message, mode string) (types.JID, bool) {
	switch mode {
	case "g":
		return evt.Info.Chat, true
	case "p":
		if client.Store.ID == nil {
			return types.JID{}, false
		}
		return client.Store.ID.ToNonAD(), true
	default:
		jid, err := types.ParseJID(mode)
		if err != nil || jid.User == "" {
			return types.JID{}, false
		}
		return jid, true
	}
}

func attachVVQuote(msg *waProto.Message, evt *events.Message) {
	ci := &waProto.ContextInfo{
		StanzaID:      proto.String(evt.Info.ID),
		Participant:   proto.String(evt.Info.Sender.String()),
		RemoteJID:     proto.String(evt.Info.Chat.String()),
		QuotedMessage: evt.Message,
	}
	switch {
	case msg.GetImageMessage() != nil:
		msg.GetImageMessage().ContextInfo = ci
	case msg.GetVideoMessage() != nil:
		msg.GetVideoMessage().ContextInfo = ci
	case msg.GetAudioMessage() != nil:
		msg.GetAudioMessage().ContextInfo = ci
	}
}

func handleAntiVV(client *whatsmeow.Client, evt *events.Message) {
	if !evt.IsViewOnce {
		return
	}
	mode := getAntiVV(evt.Info.Chat.String())
	fmt.Fprintf(os.Stderr, "[AntiVV] view-once in %s mode=%q fromMe=%v\n", evt.Info.Chat, mode, evt.Info.IsFromMe)
	if evt.Info.IsFromMe {
		return
	}
	if mode == "" {
		client.SendMessage(context.Background(), evt.Info.Chat,
			&waProto.Message{Conversation: proto.String(T().SetVVNotSetHint)})
		return
	}
	media, ok := extractViewOnceMedia(evt.Message, evt.IsViewOnce)
	if !ok {
		fmt.Fprintf(os.Stderr, "[AntiVV] no media in view-once\n")
		return
	}
	dest, ok := resolveVVDestination(client, evt, mode)
	if !ok {
		fmt.Fprintf(os.Stderr, "[AntiVV] bad destination for mode %q\n", mode)
		return
	}
	rebuilt, _, err := rebuildViewOnceMedia(client, media.img, media.vid, media.aud)
	if err != nil || rebuilt == nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] rebuild failed: %v\n", err)
		return
	}
	attachVVQuote(rebuilt, evt)
	id := client.GenerateMessageID()
	if !enqueueSend(sendTask{
		client: client,
		to:     dest,
		msg:    rebuilt,
		id:     id,
	}) {
		return
	}
	fmt.Fprintf(os.Stderr, "[AntiVV] forwarded to %s\n", dest)
}
