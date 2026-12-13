package media

import (
	"auric/plugins/core"
	"strings"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "caption",
		Category: "media",
		Func: func(ctx *core.Context) error {
			ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
			if ci == nil || ci.GetQuotedMessage() == nil {
				ctx.Reply(core.T().CaptionUsage)
				return nil
			}

			newCaption := strings.TrimSpace(ctx.Text)
			quoted := ci.GetQuotedMessage()
			msg := proto.Clone(quoted).(*waProto.Message)

			switch {
			case msg.GetImageMessage() != nil:
				msg.ImageMessage.Caption = proto.String(newCaption)
			case msg.GetVideoMessage() != nil:
				msg.VideoMessage.Caption = proto.String(newCaption)
			case msg.GetDocumentMessage() != nil:
				msg.DocumentMessage.Caption = proto.String(newCaption)
			default:
				ctx.Reply(core.T().CaptionUnsupported)
				return nil
			}

			id := ctx.Client.GenerateMessageID()
			core.EnqueueSend(core.SendTask{
				Client: ctx.Client,
				To:     ctx.Event.Info.Chat,
				Msg:    msg,
				ID:     id,
			})
			return nil
		},
	})
}
