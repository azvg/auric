package plugins

import (
	"fmt"

	"google.golang.org/protobuf/proto"
)

func init() {
	Register(&Command{Pattern: "rvv", IsSudo: true, Category: "utility", Func: rvvCmd})
}

func rvvCmd(ctx *Context) error {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	if ci == nil || ci.GetQuotedMessage() == nil {
		ctx.Reply(T().RvvUsage)
		return nil
	}
	media, ok := resolveRevealMedia(ci.GetQuotedMessage(), ci.GetStanzaID())
	if !ok {
		ctx.Reply(T().RvvNoCopy)
		return nil
	}
	msg, _, err := rebuildViewOnceMedia(ctx.Client, media.img, media.vid, media.aud)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().RvvFailed, err.Error()))
		return nil
	}
	if msg == nil {
		ctx.Reply(T().RvvNoCopy)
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
	dm := ctx.Event.Info.Chat
	if ctx.Client.Store.ID != nil {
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
