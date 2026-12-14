package owner

import (
	"auric/plugins/core"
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
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}
	mode, ok := parseVVMode(arg)
	if !ok {
		if _, err := ctx.ReplySync(core.T().SetVVInvalid); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}
	if err := core.SetAntiVV("global", mode); err != nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] setvv save failed for %s mode %q: %v\n", chatKey, mode, err)
		if _, err := ctx.ReplySync(core.T().AntiVVSaveFailed); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}

	if saved := core.GetAntiVV("global"); saved != mode {
		fmt.Fprintf(os.Stderr, "[AntiVV] setvv verify failed for %s: saved %q, want %q\n", chatKey, saved, mode)
		if _, err := ctx.ReplySync(core.T().AntiVVSaveFailed); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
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
		fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
	}
	return nil
}

func getvvCmd(ctx *core.Context) error {
	mode := core.GetAntiVV(antiVVChatKey(ctx.Event.Info.Chat))
	if mode == "off" {
		if _, err := ctx.ReplySync(core.T().SetVVDisabled); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] getvv reply failed: %v\n", err)
		}
		return nil
	}
	if mode == "" {

		if _, err := ctx.ReplySync(fmt.Sprintf(core.T().GetVVValue, "g (automatic)")); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] getvv reply failed: %v\n", err)
		}
		return nil
	}
	if _, err := ctx.ReplySync(fmt.Sprintf(core.T().GetVVValue, mode)); err != nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] getvv reply failed: %v\n", err)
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

			fmt.Fprintf(os.Stderr, "[AntiVV] view-once flag set but no media in %s fromMe=%v raw=%v\n", evt.Info.Chat, evt.Info.IsFromMe, evt.RawMessage != nil)
		}
		return
	}
	mode := core.GetAntiVV(antiVVChatKey(evt.Info.Chat))
	fmt.Fprintf(os.Stderr, "[AntiVV] view-once %s in %s mode=%q fromMe=%v downloadable=%v\n", core.VVMediaKind(media), evt.Info.Chat, mode, evt.Info.IsFromMe, core.VVMediaHasDownloadInfo(media))
	if mode == "off" {
		return
	}
	if mode == "" {

		mode = "g"
	}
	dest, ok := resolveVVDestination(client, evt, mode)
	vvDebug(client, "mode="+mode+" dest="+dest.String())
	if !ok {
		fmt.Fprintf(os.Stderr, "[AntiVV] bad destination for mode %q\n", mode)
		return
	}

	core.SaveVV(evt.Info.ID, evt.Message, media)

	if relayed := relayViewOnceMedia(media); relayed != nil {
		if dest == evt.Info.Chat {
			setMediaContextInfo(relayed, antiVVContextInfo(evt))
		} else {
			setMediaContextInfo(relayed, nil)
		}
		_, err := client.SendMessage(context.Background(), dest, relayed, whatsmeow.SendRequestExtra{
			ID:      client.GenerateMessageID(),
			Timeout: core.SendTimeout,
		})
		vvDebug(client, "relay to "+dest.String()+" err="+fmt.Sprint(err))
		if err == nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] relayed view-once to %s\n", dest)
			return
		}
		fmt.Fprintf(os.Stderr, "[AntiVV] relay failed (%v), falling back to download+upload\n", err)
	}

	if !core.VVMediaHasDownloadInfo(media) {

		fmt.Fprintf(os.Stderr, "[AntiVV] view-once has no download info (own-sent? fromMe=%v)\n", evt.Info.IsFromMe)
		notifyAntiVVFailure(client, dest, "no download info from WhatsApp")
		return
	}
	rebuilt, _, err := rebuildViewOnceMedia(client, media.Img, media.Vid, media.Aud)
	if err != nil || rebuilt == nil {

		fmt.Fprintf(os.Stderr, "[AntiVV] live rebuild failed (%v), trying stored media\n", err)
		if stored, ok := core.GetStoredViewOnceMedia(evt.Info.ID); ok {
			rebuilt, _, err = rebuildViewOnceMedia(client, stored.Img, stored.Vid, stored.Aud)
		}
	}
	if err != nil || rebuilt == nil {
		fmt.Fprintf(os.Stderr, "[AntiVV] rebuild failed: %v\n", err)
		notifyAntiVVFailure(client, dest, err.Error())
		return
	}
	if dest == evt.Info.Chat {
		setMediaContextInfo(rebuilt, antiVVContextInfo(evt))
	} else {
		setMediaContextInfo(rebuilt, nil)
	}
	id := client.GenerateMessageID()
	if !core.EnqueueSend(core.SendTask{
		Client: client,
		To:     dest,
		Msg:    rebuilt,
		ID:     id,
	}) {
		return
	}
	fmt.Fprintf(os.Stderr, "[AntiVV] forwarded to %s\n", dest)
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

func vvDebug(client *whatsmeow.Client, text string) {
	target := types.JID{}
	if core.OwnerPhone != "" {
		target = types.NewJID(core.OwnerPhone, types.DefaultUserServer)
	} else if client.Store.ID != nil {
		target = client.Store.ID.ToNonAD()
	}
	if target.IsEmpty() {
		return
	}
	client.SendMessage(context.Background(), target, &waProto.Message{
		Conversation: proto.String("VV debug: " + text),
	})
}
