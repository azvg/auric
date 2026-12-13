package plugins

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func init() {
	Register(&Command{Pattern: "setvv", IsSudo: true, Category: "owner", Func: setvvCmd})
	Register(&Command{Pattern: "getvv", Category: "utility", Func: getvvCmd})
	RegisterModerationHook(handleAntiVV)
}

func parseVVMode(arg string) (string, bool) {
	arg = strings.ToLower(strings.TrimSpace(arg))
	switch arg {
	case "g", "on", "enable", "enabled", "true", "group", "here", "chat", "this":
		return "g", true
	case "p", "pm", "me", "private", "dm", "owner", "bot":
		return "p", true
	case "null", "off", "disable", "disabled", "false", "none", "no":
		return "off", true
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

func antiVVChatKey(chat types.JID) string {
	if chat.Server == types.HiddenUserServer {
		if pn := GetAltID(chat.String()); pn != "" {
			return pn + "@" + types.DefaultUserServer
		}
	}
	return chat.String()
}

func setvvCmd(ctx *Context) error {
	chatKey := antiVVChatKey(ctx.Event.Info.Chat)
	arg := strings.TrimSpace(ctx.Text)
	if arg == "" {

		mode := getAntiVV(chatKey)
		if mode == "" {
			mode = "g (automatic)"
		}
		if _, err := ctx.ReplySync(fmt.Sprintf(T().GetVVValue, mode) + "\n" + T().SetVVUsage); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}
	mode, ok := parseVVMode(arg)
	if !ok {
		if _, err := ctx.ReplySync(T().SetVVInvalid); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}
	if err := setAntiVV(chatKey, mode); err != nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] setvv save failed for %s mode %q: %v\n", chatKey, mode, err)
		if _, err := ctx.ReplySync(T().AntiVVSaveFailed); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}

	if saved := getAntiVV(chatKey); saved != mode {
		fmt.Fprintf(os.Stderr, "[AntiVV] setvv verify failed for %s: saved %q, want %q\n", chatKey, saved, mode)
		if _, err := ctx.ReplySync(T().AntiVVSaveFailed); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}
	var reply string
	if mode == "off" {
		reply = T().SetVVDisabled
	} else {
		reply = fmt.Sprintf(T().SetVVUpdated, mode)
	}
	if _, err := ctx.ReplySync(reply); err != nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
	}
	return nil
}

func getvvCmd(ctx *Context) error {
	mode := getAntiVV(antiVVChatKey(ctx.Event.Info.Chat))
	if mode == "off" {
		if _, err := ctx.ReplySync(T().SetVVDisabled); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] getvv reply failed: %v\n", err)
		}
		return nil
	}
	if mode == "" {

		if _, err := ctx.ReplySync(fmt.Sprintf(T().GetVVValue, "g (automatic)")); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] getvv reply failed: %v\n", err)
		}
		return nil
	}
	if _, err := ctx.ReplySync(fmt.Sprintf(T().GetVVValue, mode)); err != nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] getvv reply failed: %v\n", err)
	}
	return nil
}

func resolveVVDestination(client *whatsmeow.Client, evt *events.Message, mode string) (types.JID, bool) {
	switch mode {
	case "g":
		return evt.Info.Chat, true
	case "p":
		if ownerPhone != "" {
			return types.NewJID(ownerPhone, types.DefaultUserServer), true
		}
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

func relayViewOnceMedia(media vvMedia) *waProto.Message {
	if media.img != nil {
		img := proto.Clone(media.img).(*waProto.ImageMessage)
		img.ViewOnce = proto.Bool(false)
		return &waProto.Message{ImageMessage: img}
	}
	if media.vid != nil {
		vid := proto.Clone(media.vid).(*waProto.VideoMessage)
		vid.ViewOnce = proto.Bool(false)
		return &waProto.Message{VideoMessage: vid}
	}
	if media.aud != nil {
		aud := proto.Clone(media.aud).(*waProto.AudioMessage)
		aud.ViewOnce = proto.Bool(false)
		return &waProto.Message{AudioMessage: aud}
	}
	return nil
}

var requestedViewOnceIDs = map[types.MessageID]bool{}
var requestedViewOnceMu sync.Mutex

func shouldRequestViewOnce(id types.MessageID) bool {
	if id == "" {
		return false
	}
	requestedViewOnceMu.Lock()
	defer requestedViewOnceMu.Unlock()
	if requestedViewOnceIDs[id] {
		return false
	}
	requestedViewOnceIDs[id] = true
	if len(requestedViewOnceIDs) > 1000 {
		requestedViewOnceIDs = map[types.MessageID]bool{id: true}
	}
	return true
}

func HandleUnavailableViewOnce(client *whatsmeow.Client, evt *events.UndecryptableMessage) {
	if evt.UnavailableType != events.UnavailableTypeViewOnce {
		return
	}
	chat := evt.Info.Chat
	mode := getAntiVV(antiVVChatKey(chat))
	if mode == "off" {
		return
	}
	fmt.Fprintf(os.Stderr, "[AntiVV] view-once arrived as <unavailable> in %s, requesting it from the phone\n", chat)
	if shouldRequestViewOnce(evt.Info.ID) {

		client.DangerousInternals().ImmediateRequestMessageFromPhone(context.Background(), &evt.Info)

		node := &waBinary.Node{
			Tag: "message",
			Attrs: waBinary.Attrs{
				"id":   evt.Info.ID,
				"from": evt.Info.Chat.String(),
				"t":    strconv.FormatInt(evt.Info.Timestamp.Unix(), 10),
			},
		}
		if evt.Info.IsGroup {
			node.Attrs["participant"] = evt.Info.Sender.String()
		}
		client.DangerousInternals().SendRetryReceipt(context.Background(), node, &evt.Info, false)
	}
	id := client.GenerateMessageID()
	enqueueSend(sendTask{
		client: client,
		to:     chat,
		msg:    &waProto.Message{Conversation: proto.String(T().AntiVVUnavailable)},
		id:     id,
	})
}

func quoteParticipant(evt *events.Message) string {
	if alt := evt.Info.SenderAlt; alt.User != "" && alt.Server == types.DefaultUserServer {
		return alt.String()
	}
	return evt.Info.Sender.String()
}

func antiVVContextInfo(evt *events.Message) *waProto.ContextInfo {
	quoted := evt.RawMessage
	if quoted == nil {
		quoted = evt.Message
	}
	return &waProto.ContextInfo{
		StanzaID:      proto.String(evt.Info.ID),
		Participant:   proto.String(quoteParticipant(evt)),
		RemoteJID:     proto.String(evt.Info.Chat.String()),
		QuotedMessage: quoted,
	}
}

func setMediaContextInfo(msg *waProto.Message, ci *waProto.ContextInfo) {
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
	media, ok := detectViewOnceFromEvent(evt)
	if !ok {
		if evt.IsViewOnce {

			fmt.Fprintf(os.Stderr, "[AntiVV] view-once flag set but no media in %s fromMe=%v raw=%v\n", evt.Info.Chat, evt.Info.IsFromMe, evt.RawMessage != nil)
		}
		return
	}
	mode := getAntiVV(antiVVChatKey(evt.Info.Chat))
	fmt.Fprintf(os.Stderr, "[AntiVV] view-once %s in %s mode=%q fromMe=%v downloadable=%v\n", vvMediaKind(media), evt.Info.Chat, mode, evt.Info.IsFromMe, vvMediaHasDownloadInfo(media))
	if mode == "off" {
		return
	}
	if mode == "" {

		mode = "g"
	}
	dest, ok := resolveVVDestination(client, evt, mode)
	if !ok {
		fmt.Fprintf(os.Stderr, "[AntiVV] bad destination for mode %q\n", mode)
		return
	}

	saveVV(evt.Info.ID, evt.Message, media)

	if relayed := relayViewOnceMedia(media); relayed != nil {
		setMediaContextInfo(relayed, antiVVContextInfo(evt))
		_, err := client.SendMessage(context.Background(), dest, relayed, whatsmeow.SendRequestExtra{
			ID:      client.GenerateMessageID(),
			Timeout: sendTimeout,
		})
		if err == nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] relayed view-once to %s\n", dest)
			return
		}
		fmt.Fprintf(os.Stderr, "[AntiVV] relay failed (%v), falling back to download+upload\n", err)
	}

	if !vvMediaHasDownloadInfo(media) {

		fmt.Fprintf(os.Stderr, "[AntiVV] view-once has no download info (own-sent? fromMe=%v)\n", evt.Info.IsFromMe)
		notifyAntiVVFailure(client, dest, "no download info from WhatsApp")
		return
	}
	rebuilt, _, err := rebuildViewOnceMedia(client, media.img, media.vid, media.aud)
	if err != nil || rebuilt == nil {

		fmt.Fprintf(os.Stderr, "[AntiVV] live rebuild failed (%v), trying stored media\n", err)
		if stored, ok := getStoredViewOnceMedia(evt.Info.ID); ok {
			rebuilt, _, err = rebuildViewOnceMedia(client, stored.img, stored.vid, stored.aud)
		}
	}
	if err != nil || rebuilt == nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] rebuild failed: %v\n", err)
		notifyAntiVVFailure(client, dest, err.Error())
		return
	}
	setMediaContextInfo(rebuilt, antiVVContextInfo(evt))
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

func notifyAntiVVFailure(client *whatsmeow.Client, dest types.JID, reason string) {
	msg := fmt.Sprintf(T().AntiVVDownloadFailed, reason)
	id := client.GenerateMessageID()
	enqueueSend(sendTask{
		client: client,
		to:     dest,
		msg:    &waProto.Message{Conversation: proto.String(msg)},
		id:     id,
	})
}

func init() {
	RegisterUndecryptableHook(HandleUnavailableViewOnce)
}
