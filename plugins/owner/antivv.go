package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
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
	core.Register(&core.Command{Pattern: "setvv", IsSudo: true, Category: "owner", Func: setvvCmd})
	core.Register(&core.Command{Pattern: "getvv", Category: "utility", Func: getvvCmd})
	core.RegisterModerationHook(handleAntiVV)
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
	} else if core.IsAllDigits(arg) {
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
		if pn := core.GetAltID(chat.String()); pn != "" {
			return pn + "@" + types.DefaultUserServer
		}
	}
	return chat.String()
}

func setvvCmd(ctx *core.Context) error {
	chatKey := antiVVChatKey(ctx.Event.Info.Chat)
	arg := strings.TrimSpace(ctx.Text)
	if arg == "" {

		mode := core.GetAntiVV(chatKey)
		if mode == "" {
			mode = "g (automatic)"
		}
		if _, err := ctx.ReplySync(fmt.Sprintf(core.T().GetVVValue, mode) + "\n" + core.T().SetVVUsage); err != nil {
		}
		return nil
	}
	mode, ok := parseVVMode(arg)
	if !ok {
		if _, err := ctx.ReplySync(core.T().SetVVInvalid); err != nil {
		}
		return nil
	}
	if err := core.SetAntiVV("global", mode); err != nil {
		if _, err := ctx.ReplySync(core.T().AntiVVSaveFailed); err != nil {
		}
		return nil
	}

	if saved := core.GetAntiVV("global"); saved != mode {
		if _, err := ctx.ReplySync(core.T().AntiVVSaveFailed); err != nil {
		}
		return nil
	}
	var reply string
	if mode == "off" {
		reply = core.T().SetVVDisabled
	} else {
		reply = fmt.Sprintf(core.T().SetVVUpdated, mode)
	}
	if _, err := ctx.ReplySync(reply); err != nil {
	}
	return nil
}

func getvvCmd(ctx *core.Context) error {
	mode := core.GetAntiVV(antiVVChatKey(ctx.Event.Info.Chat))
	if mode == "off" {
		if _, err := ctx.ReplySync(core.T().SetVVDisabled); err != nil {
		}
		return nil
	}
	if mode == "" {

		if _, err := ctx.ReplySync(fmt.Sprintf(core.T().GetVVValue, "g (automatic)")); err != nil {
		}
		return nil
	}
	if _, err := ctx.ReplySync(fmt.Sprintf(core.T().GetVVValue, mode)); err != nil {
	}
	return nil
}

func resolveVVDestination(client *whatsmeow.Client, evt *events.Message, mode string) (types.JID, bool) {
	switch mode {
	case "g":
		return evt.Info.Chat, true
	case "p":
		if core.OwnerPhone != "" {
			return types.NewJID(core.OwnerPhone, types.DefaultUserServer), true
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

func relayViewOnceMedia(media core.VVMedia) *waProto.Message {
	if media.Img != nil {
		img := proto.Clone(media.Img).(*waProto.ImageMessage)
		img.ViewOnce = proto.Bool(false)
		return &waProto.Message{ImageMessage: img}
	}
	if media.Vid != nil {
		vid := proto.Clone(media.Vid).(*waProto.VideoMessage)
		vid.ViewOnce = proto.Bool(false)
		return &waProto.Message{VideoMessage: vid}
	}
	if media.Aud != nil {
		aud := proto.Clone(media.Aud).(*waProto.AudioMessage)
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
	mode := core.GetAntiVV(antiVVChatKey(chat))
	if mode == "off" {
		return
	}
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
	core.EnqueueSend(core.SendTask{
		Client: client,
		To:     chat,
		Msg:    &waProto.Message{Conversation: proto.String(core.T().AntiVVUnavailable)},
		ID:     id,
	})
}

func quoteParticipant(evt *events.Message) string {
	if alt := evt.Info.SenderAlt; alt.User != "" && alt.Server == types.DefaultUserServer {
		return alt.String()
	}
	return evt.Info.Sender.String()
}

func antiVVContextInfo(evt *events.Message) *waProto.ContextInfo {
	return antiVVContextInfoFor(evt, evt.Info.Chat)
}

func antiVVContextInfoFor(evt *events.Message, dest types.JID) *waProto.ContextInfo {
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
	media, ok := core.DetectViewOnceFromEvent(evt)
	if !ok {
		if evt.IsViewOnce {

		}
		return
	}
	mode := core.GetAntiVV(antiVVChatKey(evt.Info.Chat))
	if mode == "off" {
		return
	}
	if mode == "" {

		mode = "g"
	}
	dest, ok := resolveVVDestination(client, evt, mode)
	if !ok {
		return
	}

	core.SaveVV(evt.Info.ID, evt.Message, media)

	if relayed := relayViewOnceMedia(media); relayed != nil {
		setMediaContextInfo(relayed, antiVVContextInfoFor(evt, dest))
		_, err := client.SendMessage(context.Background(), dest, relayed, whatsmeow.SendRequestExtra{
			ID:      client.GenerateMessageID(),
			Timeout: core.SendTimeout,
		})
		if err == nil {
			return
		}
	}

	if !core.VVMediaHasDownloadInfo(media) {

		notifyAntiVVFailure(client, dest, "no download info from WhatsApp")
		return
	}
	rebuilt, _, err := rebuildViewOnceMedia(client, media.Img, media.Vid, media.Aud)
	if err != nil || rebuilt == nil {

		if stored, ok := core.GetStoredViewOnceMedia(evt.Info.ID); ok {
			rebuilt, _, err = rebuildViewOnceMedia(client, stored.Img, stored.Vid, stored.Aud)
		}
	}
	if err != nil || rebuilt == nil {
		notifyAntiVVFailure(client, dest, err.Error())
		return
	}
	setMediaContextInfo(rebuilt, antiVVContextInfoFor(evt, dest))
	id := client.GenerateMessageID()
	if !core.EnqueueSend(core.SendTask{
		Client: client,
		To:     dest,
		Msg:    rebuilt,
		ID:     id,
	}) {
		return
	}
}

func notifyAntiVVFailure(client *whatsmeow.Client, dest types.JID, reason string) {
	msg := fmt.Sprintf(core.T().AntiVVDownloadFailed, reason)
	id := client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{
		Client: client,
		To:     dest,
		Msg:    &waProto.Message{Conversation: proto.String(msg)},
		ID:     id,
	})
}

func init() {
	core.RegisterUndecryptableHook(HandleUnavailableViewOnce)
}
