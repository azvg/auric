package misc

import (
	"auric/plugins/core"
	"context"
	"time"

	"go.mau.fi/whatsmeow"
	waCommon "go.mau.fi/whatsmeow/proto/waCommon"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "dmsg",
		IsGroup:  true,
		Category: "misc",
		Func:     dmsgCmd,
	})
}

func dmsgCmd(ctx *core.Context) error {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	stanzaID := ci.GetStanzaID()
	if stanzaID == "" {
		ctx.Reply(core.T().DmsgUsage)
		return nil
	}
	chat := ctx.Event.Info.Chat
	bg := context.Background()
	tempID, err := ctx.Client.SendMessage(bg, chat, &waProto.Message{
		GroupStatusMessageV2: &waProto.FutureProofMessage{
			Message: &waProto.Message{
				ExtendedTextMessage: &waProto.ExtendedTextMessage{
					Text:        proto.String(""),
					ContextInfo: &waProto.ContextInfo{IsGroupStatus: proto.Bool(true)},
				},
			},
		},
	})
	if err != nil {
		ctx.Reply("dmsg1: " + err.Error())
		return nil
	}
	_, err = ctx.Client.SendMessage(bg, chat, &waProto.Message{
		ProtocolMessage: &waProto.ProtocolMessage{
			Key: &waCommon.MessageKey{
				RemoteJID: proto.String(chat.String()),
				FromMe:    proto.Bool(true),
				ID:        proto.String(tempID.ID),
			},
			Type: waProto.ProtocolMessage_MESSAGE_EDIT.Enum(),
			EditedMessage: &waProto.Message{
				ExtendedTextMessage: &waProto.ExtendedTextMessage{
					Text:        proto.String("\x00"),
					ContextInfo: &waProto.ContextInfo{IsGroupStatus: proto.Bool(false)},
				},
			},
		},
	}, whatsmeow.SendRequestExtra{ID: types.MessageID(stanzaID)})
	if err != nil {
		ctx.Reply("dmsg2: " + err.Error())
		return nil
	}
	time.Sleep(100 * time.Millisecond)
	ctx.Client.SendMessage(bg, chat, ctx.Client.BuildRevoke(chat, types.EmptyJID, tempID.ID))
	return nil
}
