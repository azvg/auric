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
	Register(&Command{Pattern: "setvv", IsSudo: true, Category: "utility", Func: setvvCmd})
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

// antiVVChatKey is the DB key for a chat. A DM chat may arrive as a LID
// (@lid) one time and as a phone number (@s.whatsapp.net) another, so
// resolve a LID chat to its phone number when the mapping is known.
// Groups (@g.us) are returned unchanged.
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
		// No argument: show the current setting instead of failing.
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
		if _, err := ctx.ReplySync("Failed to save VV setting. Check the bot logs."); err != nil {
			fmt.Fprintf(os.Stderr, "[AntiVV] setvv reply failed: %v\n", err)
		}
		return nil
	}
	// Verify the write actually stuck before telling the user it worked.
	if saved := getAntiVV(chatKey); saved != mode {
		fmt.Fprintf(os.Stderr, "[AntiVV] setvv verify failed for %s: saved %q, want %q\n", chatKey, saved, mode)
		if _, err := ctx.ReplySync("Failed to save VV setting. Check the bot logs."); err != nil {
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
		// Not set = automatic, defaults to this chat.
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

// isViewOnceWrapper reports whether msg itself is wrapped as a view-once
// message — ViewOnceMessage, ViewOnceMessageV2, or
// ViewOnceMessageV2Extension — possibly inside an ephemeral /
// document-with-caption wrapper.
//
// This is the "message wrapper" check: WhatsApp often sends view-once
// media with the wrapper as the only marker, and the inner
// Image/Video/AudioMessage's ViewOnce flag unset, so checking only
// evt.IsViewOnce or GetViewOnce() misses those messages.

// relayViewOnceMedia builds a normal (non-view-once) media message from
// the original view-once media proto, with only the viewOnce flag
// stripped. This is how the reference bot does it: it forwards the
// original message with viewOnce set to false, using the original
// direct path / media key — it never downloads or re-uploads the bytes.
//
// That matters because a linked device often cannot download view-once
// media at all (own-sent, or already opened elsewhere), but it can still
// relay the proto: the media already sits on WhatsApp's servers, and the
// recipient downloads it from there with the same key.
//
// The input is cloned, so the original event message is never mutated.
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

// requestedViewOnceIDs remembers which unavailable view-once messages
// we already asked the phone to resend, so a repeated <unavailable>
// node for the same message does not spam the phone with requests.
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

// HandleUnavailableViewOnce is called when WhatsApp sends an
// <unavailable> node instead of a message. For view-once, WhatsApp
// sends <unavailable type="view_once"> to linked devices — the media is
// only delivered to the primary phone.
//
// This is the exact place Baileys and whatsmeow differ, and why the
// user saw "Baileys working, whatsmeow not": Baileys asks the phone to
// resend an unavailable message, and the phone re-sends the ciphertext
// (the media key travels in it, so the bot can then download/relay
// it). whatsmeow deliberately skips that request for view-once, and
// Auric had AutomaticMessageRerequestFromPhone off by default, so the
// bot never got the photo at all.
//
// So do what Baileys does: ask the phone to resend it, via
// DangerousInternals().ImmediateRequestMessageFromPhone. When the
// phone re-sends it, whatsmeow dispatches it as a normal message and
// handleAntiVV relays it. Tell the chat we are asking, so the user
// sees the bot is working on it instead of staying silent.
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
		// 1. Ask our own phone to resend it from its message store
		// (the peer-data request Baileys also uses).
		client.DangerousInternals().ImmediateRequestMessageFromPhone(context.Background(), &evt.Info)
		// 2. Send a retry receipt to the sender, the other half of
		// what Baileys does: the sender's phone re-encrypts and
		// re-sends the message to this device. whatsmeow never sends
		// this for <unavailable> nodes, so build the node from the
		// event info — buildBaseReceipt only needs from/participant.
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
		msg:    &waProto.Message{Conversation: proto.String("AntiVV: that view-once wasn't delivered to this device — asking for it to be resent, like Baileys does. If nothing arrives, it couldn't be resent.")},
		id:     id,
	})
}

// antiVVHeader is the "upper part" of a revealed view-once, exactly
// like the anti-delete posts (*Deleted Message* / 👤 @sender): a bold
// heading and the sender. Anti-delete sends this as its own text
// message first (for audio/sticker), then the media below it —
// handleAntiVV does the same, so the header sits above the view-once
// instead of inside its caption.
func antiVVHeader(evt *events.Message) string {
	if name := evt.Info.PushName; name != "" {
		return "*View-once*\n👤 @~" + name
	}
	num := evt.Info.Sender.User
	if num == "" {
		num = evt.Info.SenderAlt.User
	}
	if num != "" {
		return "*View-once*\n👤 @" + num
	}
	return "*View-once*\n👤 " + evt.Info.Sender.String()
}

// quoteParticipant returns the identity WhatsApp should show for the
// original sender in the quote: the phone-number JID when the sender
// arrived as a LID (SenderAlt), otherwise the sender JID itself. A LID
// participant renders as "@<push name>" instead of the contact name.
func quoteParticipant(evt *events.Message) string {
	if alt := evt.Info.SenderAlt; alt.User != "" && alt.Server == types.DefaultUserServer {
		return alt.String()
	}
	return evt.Info.Sender.String()
}

// antiVVContextInfo builds the reply ContextInfo for a revealed
// view-once — the same 4 fields as the anti-delete makeContextInfo:
// StanzaID, Participant, RemoteJID, QuotedMessage. No IsForwarded /
// ForwardingScore, so it shows as a reply preview (sender name, group
// name, clock icon for the view-once) instead of "Forwarded" — and
// tapping the quote jumps to the original message, like replying
// privately. RemoteJID is the original chat, so the jump works even
// when the revealed copy was sent to the DM.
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

// setMediaContextInfo sets the ContextInfo on an image/video/audio message.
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
			// The library said view-once, but there is no image/video/
			// audio in it. Log it so a new view-once shape is visible
			// in the bot logs instead of silently doing nothing.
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
		// Automatic: no .setvv needed. Default to forwarding
		// the view-once media back to the same chat.
		// .setvv p / <jid> overrides this, .setvv off disables it.
		mode = "g"
	}
	dest, ok := resolveVVDestination(client, evt, mode)
	if !ok {
		fmt.Fprintf(os.Stderr, "[AntiVV] bad destination for mode %q\n", mode)
		return
	}
	// Save it in VV first, then send it right away — so the data is
	// kept even if the send below fails, and .vv can open it.
	saveVV(evt.Info.ID, evt.Message, media)
	header := antiVVHeader(evt)
	// 1. Relay the original media proto with viewOnce stripped — no
	// download, no upload. This is the reference bot's approach and
	// works even when this device cannot download the media itself.
	// Like a deleted-message post: the header text first, then the
	// view-once media below it as a reply to the original — tap the
	// quote to jump to the original message, like replying privately.
	if relayed := relayViewOnceMedia(media); relayed != nil {
		client.SendMessage(context.Background(), dest, &waProto.Message{Conversation: proto.String(header)}, whatsmeow.SendRequestExtra{
			ID:      client.GenerateMessageID(),
			Timeout: sendTimeout,
		})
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
	// 2. Fallback: download the media and re-upload it as a normal
	// media message. This needs the direct path / media key.
	if !vvMediaHasDownloadInfo(media) {
		// WhatsApp did not give this device the media key / direct
		// path — this happens for a view-once sent from this same
		// account, where the linked device never receives the key.
		// Say so in the chat instead of failing silently.
		fmt.Fprintf(os.Stderr, "[AntiVV] view-once has no download info (own-sent? fromMe=%v)\n", evt.Info.IsFromMe)
		notifyAntiVVFailure(client, dest, "no download info from WhatsApp")
		return
	}
	rebuilt, _, err := rebuildViewOnceMedia(client, media.img, media.vid, media.aud)
	if err != nil || rebuilt == nil {
		// Live download failed (e.g. the media was already opened
		// elsewhere). Fall back to the copy stored on receipt, which
		// carries the same direct path / media key.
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
	// Header text first, then the view-once media below it as a reply
	// to the original — like a deleted-message post.
	enqueueSend(sendTask{
		client: client,
		to:     dest,
		msg:    &waProto.Message{Conversation: proto.String(header)},
		id:     client.GenerateMessageID(),
	})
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

// notifyAntiVVFailure tells the destination chat that a view-once was
// seen but could not be downloaded, so a failure is visible in the chat
// instead of looking like the bot never saw the message at all.
func notifyAntiVVFailure(client *whatsmeow.Client, dest types.JID, reason string) {
	msg := fmt.Sprintf("AntiVV: I saw a view-once here but couldn't download it (%s). It may have been opened already, or sent from this same account — WhatsApp doesn't let a linked device download those. Ask someone else to send a fresh view-once without opening it first.", reason)
	id := client.GenerateMessageID()
	enqueueSend(sendTask{
		client: client,
		to:     dest,
		msg:    &waProto.Message{Conversation: proto.String(msg)},
		id:     id,
	})
}
