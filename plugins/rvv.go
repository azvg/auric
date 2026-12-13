package plugins

import (
	"fmt"
	"os"

	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func init() {
	Register(&Command{Pattern: "rvv", IsSudo: true, Category: "utility", Func: rvvCmd})
}

// rvvCmd is the reference bot's .rvv method, in Go: reply to a
// view-once message and save it to your DM.
//
//  1. Unwrap the quoted view-once (viewOnce / ephemeral /
//     document-with-caption wrappers).
//  2. If that copy has no media key — WhatsApp strips the media from
//     quotes of a view-once, so the quoted copy is often just
//     {imageMessage: {viewOnce: true}} — fall back to the full message
//     saved when it was received (in-memory cache, then the vv_media
//     table), the equivalent of the reference bot's getTMessage().
//  3. Download it (whatsmeow's Download is the equivalent of Baileys'
//     downloadMediaMessage, with the saved copy as the second attempt),
//     then send the bytes to your DM as a normal photo/video/voice,
//     with "View-once saved" + the original caption.
//
// Error replies are sent synchronously, so the user actually sees why
// it failed instead of the reply being dropped in the send queue.
func rvvCmd(ctx *Context) error {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	if ci == nil || ci.GetQuotedMessage() == nil {
		if _, err := ctx.ReplySync(T().RvvUsage); err != nil {
			fmt.Fprintf(os.Stderr, "[RVV] reply failed: %v\n", err)
		}
		return nil
	}
	stanzaID := ci.GetStanzaID()
	media, ok := resolveRevealMediaWithKey(ci.GetQuotedMessage(), stanzaID)
	if !ok {
		if _, err := ctx.ReplySync(T().RvvNoCopy); err != nil {
			fmt.Fprintf(os.Stderr, "[RVV] reply failed: %v\n", err)
		}
		return nil
	}
	msg, _, err := rebuildViewOnceWithFallback(ctx.Client, media, stanzaID)
	if err != nil {
		if _, err := ctx.ReplySync(fmt.Sprintf(T().RvvFailed, err.Error())); err != nil {
			fmt.Fprintf(os.Stderr, "[RVV] reply failed: %v\n", err)
		}
		return nil
	}
	if msg == nil {
		if _, err := ctx.ReplySync(T().RvvNoCopy); err != nil {
			fmt.Fprintf(os.Stderr, "[RVV] reply failed: %v\n", err)
		}
		return nil
	}
	caption := T().RvvCaption
	if media.img != nil {
		if c := media.img.GetCaption(); c != "" {
			caption += "\n" + c
		}
		if img := msg.GetImageMessage(); img != nil {
			img.Caption = proto.String(caption)
		}
	}
	if media.vid != nil {
		if c := media.vid.GetCaption(); c != "" {
			caption += "\n" + c
		}
		if vid := msg.GetVideoMessage(); vid != nil {
			vid.Caption = proto.String(caption)
		}
	}
	// DM target, like the reference bot's
	// client.user.jid || participant || jid: your own DM first.
	dm := ctx.Event.Info.Chat
	if ownerPhone != "" {
		dm = types.NewJID(ownerPhone, types.DefaultUserServer)
	} else if ctx.Client.Store.ID != nil {
		dm = ctx.Client.Store.ID.ToNonAD()
	}
	id := ctx.Client.GenerateMessageID()
	enqueueSend(sendTask{
		client: ctx.Client,
		to:     dm,
		msg:    msg,
		id:     id,
	})
	return nil
}
