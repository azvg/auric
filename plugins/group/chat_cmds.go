package group

import (
	"auric/plugins/core"
	"context"
	"time"

	"go.mau.fi/whatsmeow/appstate"
	"google.golang.org/protobuf/proto"

	waCommon "go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "star",
		Category: "utility",
		Func:     starCmd,
	})
	core.Register(&core.Command{
		Pattern:  "unstar",
		Category: "utility",
		Func:     unstarCmd,
	})
	core.Register(&core.Command{
		Pattern:  "pin",
		Category: "utility",
		Func:     pinCmd,
	})
	core.Register(&core.Command{
		Pattern:  "unpin",
		Category: "utility",
		Func:     unpinCmd,
	})
	core.Register(&core.Command{
		Pattern:  "archive",
		Category: "utility",
		Func:     archiveCmd,
	})
	core.Register(&core.Command{
		Pattern:  "unarchive",
		Category: "utility",
		Func:     unarchiveCmd,
	})
	core.Register(&core.Command{
		Pattern:  "leave",
		Category: "group",
		IsGroup:  true,
		IsAdmin:  true,
		Func:     leaveCmd,
	})
	core.Register(&core.Command{
		Pattern:  "clear",
		Category: "utility",
		Func:     clearCmd,
	})
}

func pinCmd(ctx *core.Context) error {
	return pinToggle(ctx, true)
}

func unpinCmd(ctx *core.Context) error {
	return pinToggle(ctx, false)
}

func pinToggle(ctx *core.Context, pin bool) error {
	chat := ctx.Event.Info.Chat
	rawMsg := ctx.Event.Message

	ci := rawMsg.GetExtendedTextMessage().GetContextInfo()
	msgID := ci.GetStanzaID()
	participant := ci.GetParticipant()

	if msgID != "" {
		var senderJID types.JID
		if participant != "" {
			if parsed, err := types.ParseJID(participant); err == nil {
				senderJID = parsed.ToNonAD()
			} else {
				senderJID = ctx.Event.Info.Sender.ToNonAD()
			}
		} else {
			senderJID = ctx.Event.Info.Sender.ToNonAD()
		}

		isFromMe := isOwnJID(ctx.Client, senderJID.User)
		key := &waCommon.MessageKey{
			RemoteJID: proto.String(chat.String()),
			FromMe:    proto.Bool(isFromMe),
			ID:        proto.String(msgID),
		}
		if chat.Server == types.GroupServer {
			s := senderJID.String()
			key.Participant = proto.String(s)
		}

		pinType := waE2E.PinInChatMessage_PIN_FOR_ALL
		var duration uint32 = 604800
		if !pin {
			pinType = waE2E.PinInChatMessage_UNPIN_FOR_ALL
			duration = 0
		}

		msg := &waE2E.Message{
			MessageContextInfo: &waE2E.MessageContextInfo{
				MessageAddOnDurationInSecs: proto.Uint32(duration),
			},
			PinInChatMessage: &waE2E.PinInChatMessage{
				Key:               key,
				Type:              pinType.Enum(),
				SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
			},
		}

		if _, err := ctx.Client.SendMessage(context.Background(), chat, msg); err != nil {
			if pin {
				ctx.Reply(core.T().MsgPinFailed)
			} else {
				ctx.Reply(core.T().MsgUnpinFailed)
			}
			return nil
		}
		if pin {
			ctx.Reply(core.T().MsgPinOK)
		} else {
			ctx.Reply(core.T().MsgUnpinOK)
		}
		return nil
	}

	patch := appstate.BuildPin(chat, pin)
	if err := ctx.Client.SendAppState(context.Background(), patch); err != nil {
		if pin {
			ctx.Reply(core.T().PinFailed)
		} else {
			ctx.Reply(core.T().UnpinFailed)
		}
		return nil
	}
	if pin {
		ctx.Reply(core.T().PinOK)
	} else {
		ctx.Reply(core.T().UnpinOK)
	}
	return nil
}

func archiveCmd(ctx *core.Context) error {
	patch := appstate.BuildArchive(ctx.Event.Info.Chat, true, ctx.Event.Info.Timestamp, nil)
	if err := ctx.Client.SendAppState(context.Background(), patch); err != nil {
		ctx.Reply(core.T().ArchiveFailed)
		return nil
	}
	ctx.Reply(core.T().ArchiveOK)
	return nil
}

func unarchiveCmd(ctx *core.Context) error {
	patch := appstate.BuildArchive(ctx.Event.Info.Chat, false, ctx.Event.Info.Timestamp, nil)
	if err := ctx.Client.SendAppState(context.Background(), patch); err != nil {
		ctx.Reply(core.T().UnarchiveFailed)
		return nil
	}
	ctx.Reply(core.T().UnarchiveOK)
	return nil
}

func leaveCmd(ctx *core.Context) error {
	ctx.Reply(core.T().LeaveOK)
	return ctx.Client.LeaveGroup(context.Background(), ctx.Event.Info.Chat)
}

func clearCmd(ctx *core.Context) error {
	ctx.Reply(core.T().ChatClearUnsupported)
	return nil
}

func starCmd(ctx *core.Context) error {
	return starToggle(ctx, true)
}

func unstarCmd(ctx *core.Context) error {
	return starToggle(ctx, false)
}

func starToggle(ctx *core.Context, starred bool) error {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	msgID := types.MessageID(ci.GetStanzaID())
	participant := ci.GetParticipant()
	if msgID == "" {
		if starred {
			ctx.Reply(core.T().StarUsage)
		} else {
			ctx.Reply(core.T().UnstarUsage)
		}
		return nil
	}

	chat := ctx.Event.Info.Chat
	var senderJID types.JID
	if participant != "" {
		if parsed, err := types.ParseJID(participant); err == nil {
			senderJID = parsed.ToNonAD()
		}
	} else {
		senderJID = ctx.Event.Info.Sender.ToNonAD()
	}
	fromMe := isOwnJID(ctx.Client, senderJID.User)

	patch := appstate.BuildStar(chat, senderJID, msgID, fromMe, starred)
	if err := ctx.Client.SendAppState(context.Background(), patch); err != nil {
		if starred {
			ctx.Reply(core.T().StarFailed)
		} else {
			ctx.Reply(core.T().UnstarFailed)
		}
		return nil
	}
	if starred {
		ctx.Reply(core.T().StarOK)
	} else {
		ctx.Reply(core.T().UnstarOK)
	}
	return nil
}
